//go:build unix

package devices

import (
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
	"golang.org/x/crypto/ssh"
)

func TestDisplayName(t *testing.T) {
	for in, want := range map[string]string{
		"홍길동의 MacBook Pro\n":    "홍길동의 MacBook Pro",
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

func TestNamesFollowOnlyASuccessfulPairing(t *testing.T) {
	for _, ready := range []error{nil, ErrCommand} {
		s, h, _, pc := enrollmentFixture(t)
		sent := 0
		s.names = func(_ context.Context, cfg sshwire.Config, introduce bool) (string, *v1.Account) {
			if sent++; !introduce || cfg.DeviceID != pc.id || string(cfg.HostKey) != string(pc.hostKey) || h.commands == 0 {
				t.Error("sent before the checks or to another PC")
			}
			return "STUDIO-PC", &v1.Account{Name: "demo"}
		}
		h.commandErr = ready
		id, err := s.MacID()
		if err != nil {
			t.Fatal(err)
		}
		d, err := s.register(t.Context(), id, h.Address, "000017", nil,
			func(context.Context, sshwire.Config) error {
				if sent != 0 {
					t.Error("sent before the grant was proved")
				}
				return nil
			})
		if err != ready || (sent == 1) != (ready == nil) || (d.Alias == "STUDIO-PC") != (ready == nil) || (d.Account.Name == "demo") != (ready == nil) {
			t.Fatal(err, sent, d)
		}
		if list, _ := s.List(); len(list) != 1 || list[0] != d.Device {
			t.Fatal("not saved", list)
		}
	}
}

func TestPCName(t *testing.T) {
	s, h, _, pc, pair := pairFixture(t)
	announced := h.Alias
	if d, err := s.Resolve("", ""); err != nil || d.Alias != announced || d.PCName != "" {
		t.Fatal(d, err)
	}
	answer, login := "STUDIO-PC", &v1.Account{Name: "demo@example.com", Microsoft: true}
	s.names = func(_ context.Context, cfg sshwire.Config, introduce bool) (string, *v1.Account) {
		if cfg.DeviceID != h.ID {
			t.Error("asked another PC")
		}
		return answer, login
	}
	shows := func(alias, name string) {
		t.Helper()
		d, err := s.Check(t.Context(), h.ID)
		if err != nil || d.Alias != alias || d.PCName != name {
			t.Fatal(d, err)
		}
		if list, _ := s.List(); len(list) != 1 || list[0] != d {
			t.Fatal("not saved", list, d)
		}
		if got := stored(t, s).Paired[0]; got.Alias != announced {
			t.Fatal("lost the announced name", got.Alias)
		}
		if d.Account.Name != "demo@example.com" || !d.Account.Microsoft {
			t.Fatal("lost the account", d.Account)
		}
		if b, err := json.Marshal(d); err != nil || strings.Contains(string(b), "demo@") {
			t.Fatal("told the account in CLI output", string(b), err)
		}
	}
	shows("STUDIO-PC", "STUDIO-PC")
	// A PC that cannot answer or sends something odd keeps its last name.
	for _, answer = range []string{"", "\u202eOIDUTS", strings.Repeat("x", 65)} {
		if login = nil; answer != "" {
			login = &v1.Account{Name: answer}
		}
		shows("STUDIO-PC", "STUDIO-PC")
	}
	if err := s.Rename(h.ID, " Studio "); err != nil {
		t.Fatal(err)
	}
	answer = "DESK"
	shows("Studio", "DESK")
	for _, name := range []string{"a\nb", "\u3164", strings.Repeat("x", 65)} {
		if err := s.Rename(h.ID, name); err != ErrName {
			t.Fatal(name, err)
		}
	}
	if err := s.Rename("missing", "x"); err != ErrNotFound {
		t.Fatal(err)
	}
	for _, again := range []bool{true, false} {
		h.connectErr = nil
		if again {
			h.connectErr = errRefused // removed on the PC, then paired again
		}
		if d, _, err := pair(); err != nil || d.Alias != "Studio" || d.PCName != "DESK" || d.Kept == again {
			t.Fatal("lost the names", d, err)
		}
	}
	// The new installation may be called differently. The user's name stays.
	reinstall(s, h, pc)
	answer = "FRESH"
	if d, _, err := pair(); err != nil || !d.Replaced || d.Alias != "Studio" || d.PCName != "FRESH" {
		t.Fatal(d, err)
	}
	for _, name := range []string{"", "FRESH"} {
		if s.Rename(h.ID, "other") != nil || s.Rename(h.ID, name) != nil {
			t.Fatal("rename")
		}
		if d, err := s.Resolve("fresh", ""); err != nil || d.Alias != "FRESH" || stored(t, s).Paired[1].Name != "" {
			t.Fatal("did not go back to the name of the PC", d, err)
		}
	}
	// Nothing of the account stays once the PC has none to tell, or is gone.
	for _, last := range []func(){
		func() { login = &v1.Account{} },
		func() { h.connectErr = ErrOffline },
	} {
		login = &v1.Account{Name: "demo"}
		if d, err := s.Check(t.Context(), h.ID); err != nil || d.Account != *login {
			t.Fatal(d, err)
		}
		last()
		if h.connectErr == nil {
			if d, err := s.Check(t.Context(), h.ID); err != nil || d.Account.Name != "" {
				t.Fatal(d, err)
			}
		} else if err := s.Revoke(t.Context(), h.ID); !errors.Is(err, ErrPending) {
			t.Fatal(err)
		}
		for _, p := range stored(t, s).Paired {
			if p.Login.Name != "" {
				t.Fatal("kept the account", p.State)
			}
		}
	}
	if err := s.Rename(h.ID, "x"); err != ErrNotFound {
		t.Fatal("renamed an unpaired PC", err)
	}
}

// A rename or another check that ends first is not a changed pairing.
func TestCheckToleratesARename(t *testing.T) {
	s, h := testStore(t), host("one")
	other := enroll(t, s, h)
	s.host = interrupted{h, func() {
		if err := s.Rename(h.ID, "Studio"); err != nil {
			t.Error(err)
		}
		s.learn(&other, "", &v1.Account{Name: "demo"})
		if err := s.update(func(c *settings) error { c.Paired[0].Checked = time.Now().Add(-time.Hour); return nil }); err != nil {
			t.Error(err)
		}
	}}
	d, err := s.Check(t.Context(), h.ID)
	if err != nil || d.Alias != "Studio" || d.Account.Name != "demo" || time.Since(d.Checked) > time.Minute || d.Checked.IsZero() {
		t.Fatal(d, err)
	}
	if list, _ := s.List(); list[0] != d {
		t.Fatal(list[0], d)
	}
}

// What a slower check did not hear must not undo what another one has learned.
func TestLearnBesideAnotherCheck(t *testing.T) {
	s, h := testStore(t), host("one")
	d := enroll(t, s, h)
	first, second, third := d, d, d
	login := v1.Account{Name: "demo"}
	s.learn(&second, "", &login)
	s.learn(&first, "STUDIO-PC", nil)
	s.learn(&second, "", nil)
	if got := stored(t, s).Paired[0]; got.Login != login || got.PCName != "STUDIO-PC" || first.Account != login {
		t.Fatal(got.Login, got.PCName, first)
	}
	s.learn(&third, "", &v1.Account{}) // which it already believed
	if got := stored(t, s).Paired[0].Login; got.Name != "" {
		t.Fatal("kept", got)
	}
}

func TestCallNames(t *testing.T) {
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
	for _, tc := range []struct {
		name, mac, want string
		knows           []string
		ops             []string
		refuse          string
	}{
		{"after pairing", "작업용 Mac", "STUDIO-PC", []string{"label", "name", "account"}, []string{"label", "name", "account"}, ""},
		{"check", "", "STUDIO-PC", []string{"label", "name", "account"}, []string{"name", "account"}, ""},
		{"locked PC", "", "STUDIO-PC", []string{"label", "name", "account"}, []string{"name", "account"}, "signin=unavailable"},
		{"Settings did not open", "", "STUDIO-PC", []string{"label", "name", "account"}, []string{"name", "account"}, "signin=unknown"},
		{"no account to tell", "", "STUDIO-PC", []string{"label", "name", "account"}, []string{"name", "account"}, "account=unavailable"},
		{"name refused", "", "", []string{"label", "name", "account"}, []string{"name", "account"}, "name"},
		{"only the name", "", "STUDIO-PC", []string{"label", "name", "account"}, []string{"name", "account"}, "account"},
		{"Host without accounts", "작업용 Mac", "STUDIO-PC", []string{"label", "name"}, []string{"label", "name"}, ""},
		{"check without accounts", "", "STUDIO-PC", []string{"label", "name"}, []string{"name"}, ""},
		{"old Host", "작업용 Mac", "", []string{"label"}, []string{"label"}, ""},
		{"check of an old Host", "", "", []string{"label"}, nil, ""},
		{"old Host that goes away", "", "", []string{"label", "name"}, nil, "hello"},
		{"paused", "", "", []string{"label", "name"}, []string{"name"}, "name"},
		{"unusable Mac name", "\u202e", "STUDIO-PC", []string{"label", "name"}, []string{"name"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ln, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			var ops []string
			serve := func(raw net.Conn) {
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
				for {
					f, err := v1.Read(ch)
					if err != nil {
						return
					}
					f.Reply = true
					switch q := f.Body.(type) {
					case *v1.Hello:
						if slices.ContainsFunc(q.Capabilities, func(c string) bool { return !slices.Contains(tc.knows, c) }) {
							f.Body, f.Fault = &v1.Empty{}, "unsupported"
						} else if tc.refuse == "hello" {
							return
						}
					case *v1.Label:
						if ops = append(ops, f.Op); q.Name != tc.mac {
							t.Error(q.Name)
						}
						f.Body = &v1.Empty{}
					case *v1.Empty:
						ops = append(ops, f.Op)
						f.Body = &v1.Label{Name: "STUDIO-PC"}
						if f.Op == "account" {
							f.Body = &v1.Account{Name: "demo"}
						}
						if f.Op == "signin" {
							f.Body = &v1.Empty{}
						}
						if op, reason, _ := strings.Cut(tc.refuse, "="); op == f.Op {
							f.Body, f.Fault = &v1.Empty{}, cmp.Or(reason, "paused")
						}
					}
					b, err := v1.Encode(f)
					if err != nil {
						t.Error(err)
					}
					ch.Write(b)
				}
			}
			done := make(chan struct{})
			go func() {
				defer close(done)
				for {
					raw, err := ln.Accept()
					if err != nil {
						return
					}
					serve(raw)
				}
			}()
			cfg := sshwire.Config{DeviceID: "pc", User: "user", Address: ln.Addr().String(), Signer: mac, HostKey: host.PublicKey().Marshal()}
			got, login := callNames(t.Context(), cfg, tc.mac)
			opened, wantOpen, wantOps := openSignInOptions(t.Context(), cfg), ErrSettings, tc.ops
			if slices.Contains(tc.knows, "account") {
				wantOpen, wantOps = nil, append(slices.Clone(tc.ops), "signin")
				switch tc.refuse {
				case "signin=unavailable":
					wantOpen = ErrScreen
				case "signin=unknown":
					wantOpen = ErrSettings
				}
			}
			ln.Close()
			<-done
			known := "demo"
			switch {
			case tc.refuse == "account":
				known = "nothing heard"
			case tc.refuse == "account=unavailable", !slices.Contains(tc.ops, "account"):
				known = ""
			}
			if login == nil {
				login = &v1.Account{Name: "nothing heard"}
			}
			if got != tc.want || login.Name != known || !slices.Equal(ops, wantOps) || opened != wantOpen {
				t.Fatalf("%q %v %v after %v", got, login, opened, ops)
			}
		})
	}
}

func TestOpenPairsAndExchangesNames(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if s, err := Open(""); err != nil || !s.PairingAvailable() || s.names == nil || s.answers == nil {
		t.Fatal(err)
	}
}
