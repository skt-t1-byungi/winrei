//go:build unix

package devices

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net"
	"testing"
	"testing/synctest"
	"time"

	bootstrap "github.com/skt-t1-byungi/winrei/internal/transport/enroll"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
	"golang.org/x/crypto/ssh"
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
			served := make(chan struct{})
			s.exchange = func(ctx context.Context, _, code, macID string, key []byte, known func(verifiedPC, string) error) (verifiedPC, error) {
				a, b := net.Pipe()
				go func() {
					defer close(served)
					defer b.Close()
					_, _, err := bootstrap.Host(t.Context(), b, "012345", bootstrap.PC{DeviceID: h.ID, Name: "lab-pc", Arch: "x64", User: identity.user, HostKey: identity.hostKey}, func() error { return nil })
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
			_, err = s.register(ctx, id, h.Address, tc.code, func(context.Context, string, string) error { return nil }, func(context.Context, sshwire.Config) error {
				t.Error("authenticated after a failed exchange")
				return nil
			})
			select {
			case <-served:
			case <-time.After(5 * time.Second):
				t.Fatal("left the Windows prompt open")
			}
			list, listErr := s.List()
			if !errors.Is(err, tc.want) || errors.Is(err, ErrUntracked) != tc.untracked || listErr != nil || len(list) != paired || len(vault) != 0 {
				t.Fatal("unexpected failure state", err)
			}
		})
	}
}

func TestExchangeRoute(t *testing.T) {
	if name := macName("WXYZ" + rand.Text()); name != "Mac WXYZ" {
		t.Fatal(name)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := exchangePC(ctx, "127.0.0.1", "012345", "M1", nil, nil); err != context.Canceled {
		t.Fatal(err)
	}
}

func TestAlreadyPaired(t *testing.T) {
	s, _, _, pc := enrollmentFixture(t)
	key := base64.StdEncoding.EncodeToString(pc.hostKey)
	for _, tc := range []struct {
		id, key, state string
		want           error
	}{
		{"other", "other", "", nil},
		{pc.id, "other", "", ErrIdentity},
		{"other", key, "", ErrIdentity},
		{"other", key, "revocation-pending", ErrPending},
	} {
		if err := s.update(func(c *settings) error {
			c.Paired = []pairing{{Scope: "old", Device: Device{ID: tc.id, Alias: "lab-pc", Address: "old.local", OS: "Windows 11", Arch: "x64", State: tc.state}, HostKey: tc.key, Credential: "old"}}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if err := s.unpaired(pc); err != tc.want {
			t.Fatal(tc, err)
		}
	}
}

// Only a rejection received from the pinned Host may count as removal.
func TestRefusalMapping(t *testing.T) {
	for _, tc := range []struct {
		err     error
		refused bool
	}{{sshwire.ErrRefused, true}, {sshwire.ErrDenied, false}, {sshwire.Fault("denied"), false}, {sshwire.ErrConnection, false}, {sshwire.ErrIdentity, false}} {
		if errors.Is(wireError(tc.err), errRefused) != tc.refused {
			t.Fatal(tc.err)
		}
	}
}

// A PC that knows the code can complete and accept any key at once. Nothing
// may follow until the user has compared the letters on this Mac.
func TestCompareBeforeTrust(t *testing.T) {
	for name, answer := range map[string]error{"same": nil, "different": ErrCheck, "closed": context.Canceled} {
		t.Run(name, func(t *testing.T) {
			s, h, vault, identity := enrollmentFixture(t)
			completed := make(chan error, 1)
			s.exchange = func(ctx context.Context, _, code, macID string, key []byte, known func(verifiedPC, string) error) (verifiedPC, error) {
				a, b := net.Pipe()
				go func() {
					_, _, err := bootstrap.Host(ctx, b, "012345", bootstrap.PC{DeviceID: h.ID, Name: "lab-pc", Arch: "x64", User: identity.user, HostKey: identity.hostKey}, func() error { return nil })
					if err == nil {
						err = bootstrap.Complete(ctx, b)
					}
					completed <- err
				}()
				return exchangeOver(ctx, a, code, macID, key, known)
			}
			id, err := s.MacID()
			if err != nil {
				t.Fatal(err)
			}
			proofs := 0
			_, err = s.register(t.Context(), id, h.Address, "012345", func(context.Context, string, string) error {
				time.Sleep(50 * time.Millisecond) // the marker is already on its way
				if proofs != 0 || len(vault) != 0 {
					t.Error("trusted before the comparison")
				}
				return answer
			}, func(context.Context, sshwire.Config) error { proofs++; return nil })
			<-completed
			list, _ := s.List()
			if answer == nil {
				if err != nil || proofs != 1 || len(list) != 1 || len(vault) != 1 {
					t.Fatal("not paired", err)
				}
			} else if !errors.Is(err, answer) || !errors.Is(err, ErrUntracked) || proofs != 0 || len(list) != 0 || len(vault) != 0 {
				t.Fatal("trusted an impostor", err)
			}
		})
	}
}

// Silence is no reason to ask the user for the digits again.
func TestSilentPC(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, b := net.Pipe()
		defer b.Close()
		_, private, _ := ed25519.GenerateKey(nil)
		signer, _ := ssh.NewSignerFromKey(private)
		_, err := exchangeOver(t.Context(), a, "012345", rand.Text(), signer.PublicKey().Marshal(), func(verifiedPC, string) error { return nil })
		if err != ErrOffline {
			t.Fatal(err)
		}
	})
}

func TestExpiredComparison(t *testing.T) {
	s, h, vault, identity := enrollmentFixture(t)
	id, err := s.MacID()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	s.exchange = func(_ context.Context, _, _, _ string, _ []byte, known func(verifiedPC, string) error) (verifiedPC, error) {
		return identity, known(identity, "KMR-TWX")
	}
	_, err = s.register(ctx, id, h.Address, "012345", func(context.Context, string, string) error { cancel(); return nil },
		func(context.Context, sshwire.Config) error { t.Error("proved after the end"); return nil })
	if !errors.Is(err, context.Canceled) || !errors.Is(err, ErrUntracked) || len(vault) != 0 {
		t.Fatal(err)
	}
}
