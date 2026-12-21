//go:build unix

package devices

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"testing"
	"time"

	bootstrap "github.com/skt-t1-byungi/winrei/internal/transport/enroll"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
)

// Every failure stops before SSH. After mutual confirmation Windows may
// hold a grant, so the user must also be told to look for it there.
func TestExchangeFailures(t *testing.T) {
	for _, tc := range []struct {
		name, code string
		decide     func(context.CancelFunc, net.Conn)
		want       error
		untracked  bool
	}{
		{"wrong code", "012346", nil, ErrCode, false},
		{"malformed marker", "012345", func(_ context.CancelFunc, c net.Conn) { c.Write([]byte("\x00\x00\x00\x02{}")) }, ErrDenied, true},
		{"paired at another address", "012345", nil, ErrIdentity, false},
		{"canceled during approval", "012345", func(cancel context.CancelFunc, c net.Conn) {
			c.Write([]byte{0}) // returns once the Mac is waiting for the marker
			cancel()
			c.Read(make([]byte, 1))
		}, context.Canceled, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			s, h, vault, identity := enrollmentFixture(t)
			paired := 0
			if tc.want == ErrIdentity {
				paired = 1
				old := pairing{Scope: "old", Device: Device{ID: h.ID, Alias: "lab-pc", Address: "old.local", OS: "Windows 11", Arch: "x64"}, HostKey: "old", Credential: "old"}
				if err := s.update(func(c *settings) error { c.Paired = append(c.Paired, old); return nil }); err != nil {
					t.Fatal(err)
				}
			}
			s.exchange = func(ctx context.Context, _, code, macID string, key []byte, known func(verifiedPC) error) (verifiedPC, error) {
				a, b := net.Pipe()
				go func() {
					defer b.Close()
					_, err := bootstrap.Host(t.Context(), b, "012345", bootstrap.PC{DeviceID: h.ID, Name: "lab-pc", Arch: "x64", User: identity.user, HostKey: identity.hostKey}, func() error { return nil })
					if err == nil && tc.decide != nil {
						tc.decide(cancel, b)
					} else if n, _ := b.Read(make([]byte, 1)); err == nil && n != 0 {
						t.Error("left the Windows prompt open")
					}
				}()
				return exchangeOver(ctx, a, code, macID, key, known)
			}
			id, err := s.MacID()
			if err != nil {
				t.Fatal(err)
			}
			_, err = s.register(ctx, id, h.Address, tc.code, func(string, string) error { return nil }, func(context.Context, sshwire.Config) error {
				t.Error("authenticated after a failed exchange")
				return nil
			})
			list, listErr := s.List()
			if !errors.Is(err, tc.want) || errors.Is(err, ErrUntracked) != tc.untracked || listErr != nil || len(list) != paired || len(vault) != 0 {
				t.Fatal("unexpected failure state", err)
			}
		})
	}
}

func TestExchangeRoute(t *testing.T) {
	if name := macName(rand.Text()); len(name) != len("Mac ABCD") {
		t.Fatal(name)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := exchangePC(ctx, "127.0.0.1", "012345", "M1", nil, nil); err != context.Canceled {
		t.Fatal(err)
	}
}
