package access

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"os"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func (c *Consent) attempt(ticket string, exchange func(string) (string, []byte, string, error)) error {
	if exchange == nil {
		return c.verify(context.Background(), ticket, nil, nil)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	return c.verify(ctx, ticket, nil, func(code string, begin func() error) (string, []byte, string, error) {
		if err := begin(); err != nil {
			return "", nil, "", err
		}
		return exchange(code)
	})
}

func consentFixture(t *testing.T) (*ServiceLedger, *Consent) {
	t.Helper()
	sid := testOwner(t)
	dir := testLedger(t, sid)
	if _, err := serviceLedger(dir, sid, true); err != nil {
		t.Fatal(err)
	}
	l, err := serviceLedger(dir, sid, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if l.HostKey != nil {
			l.Close()
		}
	})
	c, err := NewConsent(l)
	if err != nil {
		t.Fatal(err)
	}
	if !c.Supported() || c.View() != (PairView{}) {
		t.Fatal("no code source or an active prompt")
	}
	c.newCode = nil
	if _, err = c.Start(); err != ErrUnsupported {
		t.Fatal("enrollment without a code source")
	}
	if _, err = c.Decide("stale", true); err != ErrUnsupported {
		t.Fatal("unsupported decision")
	}
	if err = c.attempt("", nil); err != ErrUnsupported {
		t.Fatal("unavailable provider accepted an attempt")
	}
	c.newCode = func() (string, error) { return "000123", nil }
	return l, c
}

func testMacKey(t *testing.T) ssh.PublicKey {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	k, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func pendingConsent(t *testing.T, c *Consent, pub ssh.PublicKey) PairView {
	t.Helper()
	first, err := c.Start()
	if err != nil || first.Ticket == "" || first.Code != "000123" {
		t.Fatal("no code prompt", err)
	}
	blob := pub.Marshal()
	err = c.attempt(first.Ticket, func(code string) (string, []byte, string, error) {
		if code != first.Code {
			t.Fatal("wrong provider input")
		}
		return "테스트 Mac", blob, "HKT-RWX", nil
	})
	clear(blob) // the provider owns its scratch space
	view := c.View()
	if err != nil || view.Ticket == "" || view.Ticket == first.Ticket || view.Expires != first.Expires || view.Name != "테스트 Mac" ||
		view.Code != "" || view.Check != "HKT-RWX" {
		t.Fatal("bad verified prompt", err)
	}
	if _, err := c.Decide(first.Ticket, true); err == nil {
		t.Fatal("code ticket approved a key")
	}
	return view
}

func TestConsentExactGrant(t *testing.T) {
	l, c := consentFixture(t)
	pub := testMacKey(t)
	pending := pendingConsent(t, c, pub)
	again, err := NewConsent(l)
	if err != nil || again != c || again.View() != pending {
		t.Fatal("independent consent controller")
	}
	if _, err = l.Policy.SSHPrincipal(pub); err == nil {
		t.Fatal("used key before approval")
	}
	ready := make(chan Principal, 8)
	for range cap(ready) {
		go func() {
			who, _ := c.Decide(pending.Ticket, true)
			ready <- who
		}()
	}
	var granted Principal
	for range cap(ready) {
		if who := <-ready; who != (Principal{}) {
			if granted != (Principal{}) {
				t.Fatal("multiple approvals")
			}
			granted = who
		}
	}
	p := Policy{Dir: l.Policy.Dir}
	if who, err := p.SSHPrincipal(pub); err != nil || who != granted ||
		who.Fingerprint != ssh.FingerprintSHA256(pub) || who.Generation == "" || who.Mac == "" {
		t.Fatal("did not persist verified key with generation")
	}
	if state, err := p.Snapshot(); err != nil || state.Macs[granted.Mac].Name != pending.Name {
		t.Fatal("displayed name differs from grant")
	}
	if _, err := p.SSHPrincipal(testMacKey(t)); err == nil {
		t.Fatal("accepted a different key")
	}
	if _, err = c.Decide(pending.Ticket, true); err == nil {
		t.Fatal("reused consent")
	}
	if _, err = c.Decide(pendingConsent(t, c, pub).Ticket, true); err == nil {
		t.Fatal("duplicate key")
	}
	if p.RevokeEnrollment(granted) != nil {
		t.Fatal("revocation")
	}
	if _, err := p.SSHPrincipal(pub); err == nil {
		t.Fatal("revoked key retained")
	}
	fresh, err := c.Decide(pendingConsent(t, c, pub).Ticket, true)
	if err != nil || fresh.Generation == granted.Generation || p.RevokeEnrollment(granted) == nil {
		t.Fatal("revived or lost replacement grant")
	}
}

func TestConsentFailedCommit(t *testing.T) {
	l, c := consentFixture(t)
	pub := testMacKey(t)
	pending := pendingConsent(t, c, pub)
	// Windows allows the policy read but rejects replacement while the
	// destination is open without FILE_SHARE_DELETE.
	f, err := os.Open(l.Policy.path())
	if err != nil {
		t.Fatal(err)
	}
	who, err := c.Decide(pending.Ticket, true)
	f.Close()
	if err != ErrDenied || who != (Principal{}) || c.View() != (PairView{}) {
		t.Fatal("failed write reported an approval")
	}
	if _, err := c.Decide(pending.Ticket, true); err == nil {
		t.Fatal("retried a failed publication")
	}
	if err := l.Policy.record(false, func(r *policyRecord) error {
		if len(r.Macs) != 0 || len(r.Credentials) != 0 {
			t.Fatal("partial credential publication")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestConsentRejectionBoundaries(t *testing.T) {
	l, c := consentFixture(t)
	pub := testMacKey(t)
	for _, tc := range []struct {
		name string
		blob []byte
	}{
		{"Mac", nil},
		{"Mac", make([]byte, len(pub.Marshal()))},
		{"Mac", append(pub.Marshal(), 0)},
		{"Mac", l.HostKey.PublicKey().Marshal()},
		{"bad\u202ename", pub.Marshal()},
	} {
		v, err := c.Start()
		if err != nil {
			t.Fatal(err)
		}
		if c.attempt(v.Ticket, func(string) (string, []byte, string, error) {
			return tc.name, tc.blob, "HKT-RWX", nil
		}) != ErrDenied || c.View().Ticket != "" {
			t.Fatal("invalid identity accepted or verified code retained")
		}
	}
	v, err := c.Start()
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	for range 7 {
		other, err := NewConsent(l)
		if err != nil {
			t.Fatal(err)
		}
		if other.attempt(v.Ticket, func(string) (string, []byte, string, error) {
			calls++
			return "", nil, "", errors.New("private provider failure")
		}) != ErrDenied {
			t.Fatal("provider error leaked")
		}
	}
	if calls != 5 || !c.View().Exhausted {
		t.Fatal("attempt budget reset")
	}
	pending := pendingConsent(t, c, pub)
	if _, err = c.Decide(pending.Ticket, false); err != nil {
		t.Fatal("refusal")
	}
	if _, err = c.Decide(pending.Ticket, true); err == nil {
		t.Fatal("refusal reversed")
	}
	pending = pendingConsent(t, c, pub)
	c.pair.active.expires = time.Now()
	if _, err = c.Decide(pending.Ticket, true); err == nil || !c.View().Expired {
		t.Fatal("expired approval")
	}
	pending = pendingConsent(t, c, pub)
	if l.Policy.Pause(true) != nil || l.Policy.Pause(false) != nil {
		t.Fatal("pause or resume")
	}
	if _, err = c.Decide(pending.Ticket, true); err == nil {
		t.Fatal("approval survived pause")
	}
	pending = pendingConsent(t, c, pub)
	if err = l.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Decide(pending.Ticket, true); err == nil {
		t.Fatal("closed ledger approved")
	}
	if _, err := c.Start(); err == nil {
		t.Fatal("closed ledger started enrollment")
	}
	if state, err := l.Policy.Snapshot(); err != nil || len(state.Macs) != 0 {
		t.Fatal("unexpected grant")
	}
}

func TestConsentInterruptedExchange(t *testing.T) {
	_, c := consentFixture(t)
	pub := testMacKey(t)
	v, err := c.Start()
	if err != nil {
		t.Fatal(err)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	defer close(release)
	done := make(chan error, 1)
	go func() {
		done <- c.attempt(v.Ticket, func(string) (string, []byte, string, error) {
			close(entered)
			<-release
			return "old", pub.Marshal(), "HKT-RWX", nil
		})
	}()
	<-entered
	if c.attempt(v.Ticket, func(string) (string, []byte, string, error) {
		t.Fatal("concurrent exchange")
		return "", nil, "", nil
	}) == nil {
		t.Fatal("unserialized attempt")
	}
	c.Cancel()
	next := pendingConsent(t, c, pub)
	release <- struct{}{}
	if <-done != ErrDenied || c.View() != next {
		t.Fatal("stale exchange replaced newer prompt")
	}
}
