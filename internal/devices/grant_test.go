//go:build unix

package devices

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net"
	"testing"
	"time"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	bootstrap "github.com/skt-t1-byungi/winrei/internal/transport/enroll"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
	"golang.org/x/crypto/ssh"
)

// Exercise both confirmations and the separate SSH grant check. The peer
// uses synthetic in-memory identities and accepts only hello and status.
func TestEnrollmentGrantBridge(t *testing.T) {
	signer := func() ssh.Signer {
		_, k, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		s, err := ssh.NewSignerFromKey(k)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	host := signer()
	for _, tc := range []struct {
		name, access string
		lost         bool
		want         error
	}{
		{"approved", "allowed", false, nil},
		{"refused", "denied", false, ErrDenied},
		{"paused", "paused", false, ErrPaused},
		{"wrong pin", "allowed", false, ErrIdentity},
		{"dropped", "allowed", true, nil},
		{"dropped-no-grant", "denied", true, ErrDenied},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			s, h, vault, identity := enrollmentFixture(t)
			pc := bootstrap.PC{DeviceID: h.ID, Name: h.Alias, Arch: "x64", User: identity.user, HostKey: host.PublicKey().Marshal()}
			if tc.want == ErrIdentity {
				pc.HostKey = signer().PublicKey().Marshal()
			}
			h.facts.hostKey = base64.StdEncoding.EncodeToString(pc.HostKey)
			id, err := s.MacID()
			if err != nil {
				t.Fatal(err)
			}
			type request struct {
				bootstrap.Mac
				check string
			}
			var accepted request
			var shown string
			var attempts, proofs int
			s.exchange = func(ctx context.Context, addr, code, macID string, key []byte, known func(verifiedPC, string) error) (verifiedPC, error) {
				attempts++
				a, b := net.Pipe()
				defer a.Close()
				defer b.Close()
				response := make(chan request, 1)
				go func() {
					defer close(response)
					defer b.Close()
					m, check, err := bootstrap.Host(ctx, b, "012345", pc, func() error { return nil })
					if err != nil || m.MacID != id || !bytes.Equal(m.ClientKey, key) {
						return
					}
					if !tc.lost && bootstrap.Complete(ctx, b) != nil {
						return
					}
					response <- request{m, check}
				}()
				peer, err := exchangeOver(ctx, a, code, macID, key, known)
				if err != nil {
					t.Fatal("exchange", err)
				}
				var ok bool
				accepted, ok = <-response
				if !ok {
					t.Fatal("no confirmed peer")
				}
				if accepted.check == "" || shown != accepted.Name+" "+accepted.check {
					t.Fatal("screens differ")
				}
				return peer, nil
			}
			prove := func(ctx context.Context, cfg sshwire.Config) error {
				proofs++
				srv := &ssh.ServerConfig{PublicKeyCallback: func(meta ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
					if meta.User() != pc.User || !bytes.Equal(k.Marshal(), accepted.ClientKey) {
						return nil, ErrDenied
					}
					return &ssh.Permissions{}, nil
				}}
				srv.AddHostKey(host)
				ln, err := net.Listen("tcp4", "127.0.0.1:0")
				if err != nil {
					t.Fatal(err)
				}
				defer ln.Close()
				done := make(chan error, 1)
				go func() { done <- serveGrant(ln, srv, pc.DeviceID, tc.access) }()
				if cfg.Address != net.JoinHostPort(h.Address, "49732") {
					t.Fatal("changed route")
				}
				cfg.Address = ln.Addr().String()
				err = proveGrant(ctx, cfg)
				ln.Close()
				if serverErr := <-done; (tc.want == ErrIdentity) != (serverErr != nil) {
					t.Fatal("SSH server", serverErr)
				}
				return err
			}
			// Readiness after storage uses the synthetic Host. Only the
			// registration and the separate SSH grant check are exercised here.
			_, err = s.register(ctx, id, h.Address, "012345", func(_ context.Context, name, check string, _ bool) error { shown = name + " " + check; return nil }, prove)
			if !errors.Is(err, tc.want) || attempts != 1 || proofs != 1 || (len(vault) == 1) != (tc.want == nil) || (h.commands == 1) != (tc.want == nil) {
				t.Fatalf("grant %v, %d attempts, %d checks, %d keys", err, attempts, proofs, len(vault))
			}
		})
	}
}

func serveGrant(ln net.Listener, srv *ssh.ServerConfig, id, access string) error {
	raw, err := ln.Accept()
	if err != nil {
		return err
	}
	defer raw.Close()
	raw.SetDeadline(time.Now().Add(5 * time.Second))
	conn, in, requests, err := ssh.NewServerConn(raw, srv)
	if err != nil {
		return err
	}
	defer conn.Close()
	go ssh.DiscardRequests(requests)
	incoming, ok := <-in
	if !ok || incoming.ChannelType() != "session" {
		return ErrDenied
	}
	ch, reqs, err := incoming.Accept()
	if err != nil {
		return err
	}
	req, ok := <-reqs
	var sub struct{ Name string }
	if !ok || req.Type != "subsystem" || ssh.Unmarshal(req.Payload, &sub) != nil || sub.Name != "winrei-v1" {
		return ErrDenied
	}
	if err := req.Reply(true, nil); err != nil {
		return err
	}
	go ssh.DiscardRequests(reqs)
	for i, op := range []string{"hello", "status"} {
		f, err := v1.Read(ch)
		if err != nil || f.Reply || f.Op != op || f.Seq != uint32(i+1) {
			return ErrDenied
		}
		f.Reply = true
		if op == "hello" {
			f.Body = &v1.Hello{DeviceID: id}
		} else {
			f.Body = &v1.Status{Access: access, Desktop: "locked", RDP: "disabled"}
		}
		data, err := v1.Encode(f)
		if err != nil {
			return err
		}
		if _, err := ch.Write(data); err != nil {
			return err
		}
	}
	return ch.Close()
}
