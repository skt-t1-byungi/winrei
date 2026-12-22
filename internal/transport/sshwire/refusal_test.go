package sshwire

import (
	"bytes"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// relay passes one connection to address. It cuts or alters the nth chunk
// that the Host sends.
func relay(t *testing.T, address string, n int, alter bool) string {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		mac, err := ln.Accept()
		if err != nil {
			return
		}
		defer mac.Close()
		host, err := net.Dial("tcp4", address)
		if err != nil {
			return
		}
		defer host.Close()
		go func() { io.Copy(host, mac); host.Close() }()
		b := make([]byte, 64<<10)
		for i := 0; ; i++ {
			size, err := host.Read(b)
			if err != nil || i == n && !alter {
				return
			}
			if i == n {
				b[size-1] ^= 1
			}
			if _, err := mac.Write(b[:size]); err != nil {
				return
			}
		}
	}()
	return ln.Addr().String()
}

// A Host that still holds the grant must never look like one that removed
// it, wherever the network fails.
func TestLossIsNotRefusal(t *testing.T) {
	for _, alter := range []bool{false, true} {
		connected := false
		for n := 0; n < 40 && !connected; n++ {
			cfg := loopback(t, false, func(_ string, ch ssh.Channel) { control(ch, nil) })
			cfg.Address = relay(t, cfg.Address, n, alter)
			c, err := dial(t.Context(), cfg, nil, 5*time.Second)
			if connected = err == nil; connected {
				c.Close()
			}
			if errors.Is(err, ErrRefused) {
				t.Fatalf("chunk %d altered=%t: %v", n, alter, err)
			}
		}
		if !connected {
			t.Fatal("never reached an untouched handshake")
		}
	}
}

func TestOnlyRejectionIsRefusal(t *testing.T) {
	for _, tc := range []struct {
		name string
		want error
	}{
		{"rejected", ErrRefused},
		{"closed during lookup", ErrConnection},
		{"closed after signature", ErrConnection},
		{"rejected after signature", ErrRefused},
		{"password only", ErrDenied},
		{"second factor", ErrDenied},
		{"second key", ErrDenied},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host, mac := signer(t), signer(t)
			ln, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer ln.Close()
			go func() {
				raw, err := ln.Accept()
				if err != nil {
					return
				}
				defer raw.Close()
				no := errors.New("no")
				password := func(ssh.ConnMetadata, []byte) (*ssh.Permissions, error) { return nil, no }
				srv := &ssh.ServerConfig{PublicKeyCallback: func(_ ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
					switch tc.name {
					case "closed during lookup":
						raw.Close()
						return nil, no
					case "rejected":
						return nil, no
					case "second key":
						return nil, &ssh.PartialSuccessError{Next: ssh.ServerAuthCallbacks{PublicKeyCallback: func(ssh.ConnMetadata, ssh.PublicKey) (*ssh.Permissions, error) { return nil, no }}}
					case "second factor":
						return nil, &ssh.PartialSuccessError{Next: ssh.ServerAuthCallbacks{PasswordCallback: password}}
					}
					return &ssh.Permissions{}, nil
				}, VerifiedPublicKeyCallback: func(ssh.ConnMetadata, ssh.PublicKey, *ssh.Permissions, string) (*ssh.Permissions, error) {
					if tc.name == "closed after signature" {
						raw.Close()
					}
					return nil, no
				}}
				if tc.want == ErrDenied {
					srv.VerifiedPublicKeyCallback = nil
				}
				if tc.name == "password only" {
					srv.PublicKeyCallback, srv.VerifiedPublicKeyCallback, srv.PasswordCallback = nil, nil, password
				}
				srv.AddHostKey(host)
				ssh.NewServerConn(raw, srv)
			}()
			c, err := Dial(t.Context(), Config{Address: ln.Addr().String(), User: "user", HostKey: bytes.Clone(host.PublicKey().Marshal()), Signer: mac, DeviceID: "pc"}, nil)
			if c != nil || !errors.Is(err, tc.want) || errors.Is(err, ErrRefused) != (tc.want == ErrRefused) {
				t.Fatal(err)
			}
		})
	}
}
