package access

import (
	"errors"
	"net"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/transport/enroll"
	"golang.org/x/crypto/ssh"
)

// frames closes the connection instead of sending more than left frames.
type frames struct {
	net.Conn
	left int
}

func (f *frames) Write(b []byte) (int, error) {
	if f.left--; f.left < 0 {
		f.Close()
		return 0, net.ErrClosed
	}
	return f.Conn.Write(b)
}

// Once the Mac has proved the code, a failure must use it up and must not
// open an approval. Before that it costs one attempt only.
func TestFailureAfterVerifiedCode(t *testing.T) {
	for sent, consumed := range map[int]bool{2: false, 3: true} {
		l, c := consentFixture(t)
		if _, err := l.Policy.BindAccount(testOwner(t)); err != nil {
			t.Fatal(err)
		}
		host, err := l.Exchange("Test PC")
		if err != nil {
			t.Fatal(err)
		}
		v, err := c.Start()
		if err != nil {
			t.Fatal(err)
		}
		server, peer := net.Pipe()
		done := make(chan error, 1)
		go func() { done <- c.exchange(t.Context(), server, v.Ticket, host, noComplete) }()
		mac := enroll.Mac{MacID: "synthetic", Name: "Mac AB23", ClientKey: testMacKey(t).Marshal()}
		if _, check, err := enroll.Client(t.Context(), &frames{peer, sent}, v.Code, mac); err == nil || check != "" {
			t.Fatal("incomplete exchange succeeded")
		}
		if err := <-done; err != ErrDenied {
			t.Fatal(err)
		}
		after := c.View()
		if after.Name != "" || after.Check != "" || consumed != (after.Ticket == "") || !consumed && (after != v || c.pair.active.attempts != 4) {
			t.Fatal("code or prompt after frame", sent)
		}
	}
}

// The Mac proves its key only after its own user has compared the letters.
func TestUnprovenApproval(t *testing.T) {
	setup := func() (*ServiceLedger, *Consent, Principal, func(time.Time)) {
		l, c := consentFixture(t)
		pub := testMacKey(t)
		who, err := c.Decide(pendingConsent(t, c, pub).Ticket, true)
		if err != nil {
			t.Fatal(err)
		}
		return l, c, who, func(end time.Time) {
			if err := l.Policy.record(true, func(r *policyRecord) error {
				if left := time.Until(r.Unproven[who.Generation]); len(r.Unproven) != 1 || left <= 0 || left > EnrollmentLifetime {
					return errors.New("wrong deadline")
				}
				r.Unproven[who.Generation] = end
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		}
	}
	key := func(l *ServiceLedger) (out []byte) {
		l.Policy.record(false, func(r *policyRecord) error {
			for _, v := range r.Credentials {
				out = append(out, v...)
			}
			return nil
		})
		return
	}

	t.Run("late", func(t *testing.T) {
		l, _, who, deadline := setup()
		end := time.Now().Add(300 * time.Millisecond)
		deadline(end)
		time.Sleep(100 * time.Millisecond)
		// A restarted service has only the ledger.
		pub := parseKey(t, key(l))
		if got, err := (Policy{Dir: l.Policy.Dir}).SSHPrincipal(pub); err != nil || got != who {
			t.Fatal("proof before expiry", err)
		}
		time.Sleep(time.Until(end) + 20*time.Millisecond)
		if got, err := l.Policy.SSHPrincipal(pub); err != nil || got != who {
			t.Fatal("proven grant lapsed", err)
		}
	})
	for name, end := range map[string]time.Duration{"expired": -time.Millisecond, "clock set back": time.Hour} {
		t.Run(name, func(t *testing.T) {
			l, c, who, deadline := setup()
			pub := parseKey(t, key(l))
			deadline(time.Now().Add(end))
			if _, err := l.Policy.SSHPrincipal(pub); err != ErrDenied {
				t.Fatal("proof after expiry", err)
			}
			if l.Policy.Admit(who, func() error { return nil }) == nil {
				t.Fatal("work after expiry")
			}
			if s, err := l.Policy.Snapshot(); err != nil || len(s.Macs) != 0 {
				t.Fatal("still listed", err)
			}
			// The same Mac can enroll again, and nothing of the old one stays.
			if _, err := c.Decide(pendingConsent(t, c, pub).Ticket, true); err != nil {
				t.Fatal(err)
			}
			if err := l.Policy.record(false, func(r *policyRecord) error {
				if len(r.Macs) != 1 || len(r.Credentials) != 1 || len(r.Unproven) != 1 {
					return errors.New("leftovers")
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
	t.Run("revoked", func(t *testing.T) {
		l, _, who, _ := setup()
		if err := l.Policy.RevokeEnrollment(who); err != nil {
			t.Fatal(err)
		}
		if err := l.Policy.record(false, func(r *policyRecord) error {
			if len(r.Macs)+len(r.Credentials)+len(r.Unproven) != 0 {
				return errors.New("leftovers")
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	})
}

func parseKey(t *testing.T, blob []byte) ssh.PublicKey {
	t.Helper()
	pub, err := ssh.ParsePublicKey(blob)
	if err != nil {
		t.Fatal(err)
	}
	return pub
}
