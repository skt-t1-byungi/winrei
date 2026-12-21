package sshhost

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"golang.org/x/crypto/ssh"
)

func newKey(t *testing.T) ssh.Signer {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

func fixture(t *testing.T) (Server, ssh.ClientConfig, access.Principal) {
	t.Helper()
	host, mac := newKey(t), newKey(t)
	who := access.Principal{Mac: "test", Device: "pc", Generation: "one", Fingerprint: ssh.FingerprintSHA256(mac.PublicKey())}
	server := Server{HostKey: host, Account: "standard", Authorize: func(k ssh.PublicKey) (access.Principal, error) {
		if !bytes.Equal(k.Marshal(), mac.PublicKey().Marshal()) {
			return access.Principal{}, access.ErrDenied
		}
		return who, nil
	}}
	client := ssh.ClientConfig{User: server.Account, Auth: []ssh.AuthMethod{ssh.PublicKeys(mac)}, HostKeyCallback: ssh.FixedHostKey(host.PublicKey())}
	return server, client, who
}

type handler func(context.Context, access.Principal, io.ReadWriteCloser, io.ReadWriteCloser) error

func connect(t *testing.T, s Server, config ssh.ClientConfig, serve handler) (*ssh.Client, error) {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
	done := make(chan error, 1)
	go func() {
		c, err := l.Accept()
		l.Close()
		if err == nil {
			err = s.ServeConn(ctx, c, serve)
		}
		done <- err
	}()
	t.Cleanup(func() {
		cancel()
		l.Close()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("connection did not drain")
		}
	})
	raw, err := (&net.Dialer{}).DialContext(ctx, "tcp4", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	raw.SetDeadline(time.Now().Add(5 * time.Second))
	conn, chans, reqs, err := ssh.NewClientConn(raw, l.Addr().String(), &config)
	if err != nil {
		raw.Close()
		return nil, err
	}
	client := ssh.NewClient(conn, chans, reqs)
	t.Cleanup(func() { client.Close() })
	return client, nil
}

func session(t *testing.T, c *ssh.Client) ssh.Channel {
	t.Helper()
	ch, reqs, err := c.OpenChannel("session", nil)
	if err != nil {
		t.Fatal(err)
	}
	go ssh.DiscardRequests(reqs)
	return ch
}

func subsystem(name string) []byte { return ssh.Marshal(struct{ Name string }{name}) }

func open(t *testing.T, c *ssh.Client, name string) ssh.Channel {
	t.Helper()
	ch := session(t, c)
	if ok, err := ch.SendRequest("subsystem", true, subsystem(name)); !ok || err != nil {
		t.Fatal(name, err)
	}
	return ch
}

func TestSubsystemPair(t *testing.T) {
	s, cc, want := fixture(t)
	observed := make(chan error, 1)
	client, err := connect(t, s, cc, func(ctx context.Context, who access.Principal, control, objects io.ReadWriteCloser) error {
		if who != want {
			t.Error("wrong grant")
			return access.ErrDenied
		}
		// The codec can start reading SFTP before the client opens that
		// subsystem. This must not block the independent hello exchange.
		go func() {
			_, e := io.CopyN(control, objects, 3)
			observed <- e
		}()
		if _, err := io.CopyN(control, control, 2); err != nil {
			return err
		}
		<-ctx.Done()
		return ctx.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	if ok, _, err := client.SendRequest("tcpip-forward", true, nil); err != nil || ok {
		t.Fatal("global request", err)
	}
	if _, _, err := client.OpenChannel("direct-tcpip", nil); err == nil {
		t.Fatal("forwarding allowed")
	}
	ctl := open(t, client, "winrei-v1")
	for _, kind := range []string{"exec", "pty-req", "auth-agent-req@openssh.com", "env", "shell", "subsystem"} {
		if ok, err := ctl.SendRequest(kind, true, nil); err != nil || ok {
			t.Fatal("unexpected action", kind, err)
		}
	}
	exchange := func(stream ssh.Channel, b string) {
		t.Helper()
		if _, err := io.WriteString(stream, b); err != nil {
			t.Fatal(err)
		}
		buf := make([]byte, len(b))
		if _, err := io.ReadFull(ctl, buf); err != nil || string(buf) != b {
			t.Fatal("wrong stream", err)
		}
	}
	exchange(ctl, "ok")
	objects := open(t, client, "sftp")
	exchange(objects, "a\x00b")
	if err := <-observed; err != nil {
		t.Fatal(err)
	}
	if _, _, err := client.OpenChannel("session", nil); err == nil {
		t.Fatal("extra session accepted")
	}
}

func TestRequiredCredentials(t *testing.T) {
	for _, mode := range []string{"host pin", "account", "unapproved key", "no key", "bad fingerprint", "missing generation", "same key"} {
		t.Run(mode, func(t *testing.T) {
			s, c, p := fixture(t)
			switch mode {
			case "host pin":
				c.HostKeyCallback = ssh.FixedHostKey(newKey(t).PublicKey())
			case "account":
				c.User = "different"
			case "unapproved key":
				c.Auth = []ssh.AuthMethod{ssh.PublicKeys(newKey(t))}
			case "no key":
				c.Auth = nil
			default:
				switch mode {
				case "same key":
					c.Auth = []ssh.AuthMethod{ssh.PublicKeys(s.HostKey)}
					p.Fingerprint = ssh.FingerprintSHA256(s.HostKey.PublicKey())
				case "bad fingerprint":
					p.Fingerprint = "stale"
				case "missing generation":
					p.Generation = ""
				}
				s.Authorize = func(ssh.PublicKey) (access.Principal, error) { return p, nil }
			}
			if _, err := connect(t, s, c, func(context.Context, access.Principal, io.ReadWriteCloser, io.ReadWriteCloser) error {
				t.Error("unauthorized dispatch")
				return nil
			}); err == nil {
				t.Fatal("accepted wrong credentials")
			}
		})
	}
}

// A pinned refusal is the Mac's proof of removal. An unreadable ledger must
// never look like one, and neither may dispatch.
func TestRefusalIsEvidence(t *testing.T) {
	for _, tc := range []struct {
		err     error
		refused bool
	}{{access.ErrDenied, true}, {access.ErrLedger, false}, {io.ErrUnexpectedEOF, false}} {
		s, c, _ := fixture(t)
		s.Authorize = func(ssh.PublicKey) (access.Principal, error) { return access.Principal{}, tc.err }
		_, err := connect(t, s, c, func(context.Context, access.Principal, io.ReadWriteCloser, io.ReadWriteCloser) error {
			t.Error("unauthorized dispatch")
			return nil
		})
		if err == nil {
			t.Fatal("connected without a grant")
		}
		if got := strings.Contains(err.Error(), "unable to authenticate"); got != tc.refused {
			t.Fatalf("%v: authentication answer %v, %v", tc.err, got, err)
		}
	}
}

func TestInvalidRequest(t *testing.T) {
	for _, mode := range []string{"shell", "exec", "unknown", "trailing", "duplicate", "revoked"} {
		t.Run(mode, func(t *testing.T) {
			s, cc, who := fixture(t)
			var replace atomic.Bool
			s.Authorize = func(ssh.PublicKey) (access.Principal, error) {
				g := who
				if replace.Load() {
					g.Generation = "new"
				}
				return g, nil
			}
			client, err := connect(t, s, cc, func(ctx context.Context, _ access.Principal, _, objects io.ReadWriteCloser) error {
				var b [1]byte
				if _, err := objects.Read(b[:]); err == nil {
					t.Error("unauthorized object access")
				}
				return ctx.Err()
			})
			if err != nil {
				t.Fatal(err)
			}
			kind, data := "subsystem", subsystem("sftp")
			switch mode {
			case "exec", "shell":
				kind = mode
			case "unknown":
				data = subsystem("other")
			case "trailing":
				data = append(data, 0)
			case "duplicate":
				open(t, client, "winrei-v1")
				data = subsystem("winrei-v1")
			case "revoked":
				open(t, client, "winrei-v1")
				replace.Store(true)
			}
			if ok, _ := session(t, client).SendRequest(kind, true, data); ok {
				t.Fatal("accepted invalid request")
			}
		})
	}
}

func TestControlDisconnect(t *testing.T) {
	s, cc, _ := fixture(t)
	entered := make(chan struct{})
	left := make(chan error, 1)
	client, err := connect(t, s, cc, func(ctx context.Context, _ access.Principal, _, objects io.ReadWriteCloser) error {
		close(entered)
		_, err := objects.Read(make([]byte, 1))
		left <- err
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	ctl := open(t, client, "winrei-v1")
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("blocked on absent objects channel")
	}
	ctl.Close()
	select {
	case err := <-left:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("channel closure did not cancel waiting reader")
	}
}
