//go:build unix

package devices

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"strings"
	"testing"
	"time"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
	"golang.org/x/crypto/ssh"
)

func TestDisplayName(t *testing.T) {
	for in, want := range map[string]string{
		"정현수의 MacBook Pro\n":    "정현수의 MacBook Pro",
		" a\t b\r\n":            "a b",
		"Mac\u202e\u200b\x00":   "Mac",
		"\u3164\u2800\ufe0f":    "",
		"\xff\u200b \n":         "",
		strings.Repeat("가", 80): strings.Repeat("가", 64),
	} {
		got := displayName(in)
		if got != want || got != "" && !v1.ValidName(got) {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestNameFollowsOnlyASuccessfulPairing(t *testing.T) {
	for _, ready := range []error{nil, ErrCommand} {
		s, h, _, pc := enrollmentFixture(t)
		sent := 0
		s.introduce = func(_ context.Context, cfg sshwire.Config) {
			if sent++; cfg.DeviceID != pc.id || string(cfg.HostKey) != string(pc.hostKey) || h.commands == 0 {
				t.Error("sent before the checks or to another PC")
			}
		}
		h.commandErr = ready
		id, err := s.MacID()
		if err != nil {
			t.Fatal(err)
		}
		_, err = s.register(t.Context(), id, h.Address, "000017", func(context.Context, string, string, bool) error { return nil },
			func(context.Context, sshwire.Config) error {
				if sent != 0 {
					t.Error("sent before the grant was proved")
				}
				return nil
			})
		if err != ready || (sent == 1) != (ready == nil) {
			t.Fatal(err, sent)
		}
	}
}

func TestSendLabel(t *testing.T) {
	signer := func() ssh.Signer {
		_, k, _ := ed25519.GenerateKey(rand.Reader)
		s, err := ssh.NewSignerFromKey(k)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	host, mac := signer(), signer()
	srv := &ssh.ServerConfig{PublicKeyCallback: func(ssh.ConnMetadata, ssh.PublicKey) (*ssh.Permissions, error) { return nil, nil }}
	srv.AddHostKey(host)
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	got := make(chan string, 1)
	go func() {
		defer close(got)
		raw, err := ln.Accept()
		if err != nil {
			return
		}
		defer raw.Close()
		raw.SetDeadline(time.Now().Add(5 * time.Second))
		_, in, reqs, err := ssh.NewServerConn(raw, srv)
		if err != nil {
			return
		}
		go ssh.DiscardRequests(reqs)
		ch, sub, err := (<-in).Accept()
		if err != nil {
			return
		}
		(<-sub).Reply(true, nil)
		for range 2 {
			f, err := v1.Read(ch)
			if err != nil {
				return
			}
			if l, ok := f.Body.(*v1.Label); ok {
				got <- l.Name
				f.Body = &v1.Empty{}
			}
			f.Reply = true
			b, _ := v1.Encode(f)
			ch.Write(b)
		}
	}()
	cfg := sshwire.Config{DeviceID: "pc", User: "user", Address: ln.Addr().String(), Signer: mac, HostKey: host.PublicKey().Marshal()}
	if err := sendLabel(t.Context(), cfg, "작업용 Mac"); err != nil || <-got != "작업용 Mac" {
		t.Fatal(err)
	}
}

func TestOpenPairsAndSendsTheName(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if s, err := Open(""); err != nil || !s.PairingAvailable() || s.introduce == nil {
		t.Fatal(err)
	}
}
