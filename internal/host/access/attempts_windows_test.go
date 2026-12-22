package access

import (
	"context"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/host/local"
	"golang.org/x/crypto/ssh"
	"golang.org/x/sys/windows"
)

// readThenBegin stands in for the shared adapter: one byte is a complete
// request, and only then may the attempt be charged.
func readThenBegin(accept bool, name string, key ssh.PublicKey) HostExchange {
	return func(_ context.Context, c net.Conn, _ string, begin func() error) (string, []byte, string, error) {
		var b [1]byte
		if _, err := c.Read(b[:]); err != nil {
			return "", nil, "", err
		}
		if err := begin(); err != nil {
			return "", nil, "", err
		}
		if !accept {
			return "", nil, "", ErrDenied
		}
		return name, key.Marshal(), "HKT-RWX", nil
	}
}

func noComplete(context.Context, net.Conn) error { return nil }

// Independent review B1. Neither silence nor early disconnects may spend
// the code or keep the intended Mac out.
func TestIncompletePeersCostNothing(t *testing.T) {
	_, c := consentFixture(t)
	v, err := c.Start()
	if err != nil {
		t.Fatal(err)
	}
	silent, held := net.Pipe()
	defer held.Close()
	stuck := make(chan error, 1)
	go func() { stuck <- c.exchange(t.Context(), silent, v.Ticket, readThenBegin(false, "", nil), noComplete) }()
	for range 12 {
		server, peer := net.Pipe()
		peer.Close()
		if c.exchange(t.Context(), server, v.Ticket, readThenBegin(false, "", nil), noComplete) != ErrDenied {
			t.Fatal("disconnected peer accepted")
		}
	}
	if c.View() != v || c.pair.active.attempts != 5 {
		t.Fatal("incomplete peers were charged")
	}
	server, mac := net.Pipe()
	defer mac.Close()
	done := make(chan error, 1)
	go func() {
		done <- c.exchange(t.Context(), server, v.Ticket, readThenBegin(true, "Mac 0001", testMacKey(t)), noComplete)
	}()
	if _, err := mac.Write([]byte{1}); err != nil {
		t.Fatal(err)
	}
	var pending PairView
	for until := time.Now().Add(2 * time.Second); pending.Name == "" && time.Now().Before(until); time.Sleep(time.Millisecond) {
		pending = c.View()
	}
	if pending.Name != "Mac 0001" {
		t.Fatal("a silent peer blocked the intended Mac")
	}
	// The held connection cannot be charged against the consumed code.
	if _, err := held.Write([]byte{1}); err != nil {
		t.Fatal(err)
	}
	if err := <-stuck; err != ErrDenied || c.View() != pending {
		t.Fatal("late peer disturbed the pending approval", err)
	}
	if _, err := c.Decide(pending.Ticket, true); err != nil || <-done != nil {
		t.Fatal("approval", err)
	}
}

// Charged attempts run one at a time, and a wait never becomes a charge
// once the caller has gone.
func TestAttemptsAreSerialized(t *testing.T) {
	_, c := consentFixture(t)
	v, err := c.Start()
	if err != nil {
		t.Fatal(err)
	}
	inside, release := make(chan struct{}), make(chan struct{})
	first := make(chan error, 1)
	go func() {
		first <- c.verify(t.Context(), v.Ticket, nil, func(_ string, begin func() error) (string, []byte, string, error) {
			err := begin()
			close(inside)
			<-release
			if err == nil {
				err = ErrDenied
			}
			return "", nil, "", err
		})
	}()
	<-inside
	short, cancel := context.WithTimeout(t.Context(), 30*time.Millisecond)
	defer cancel()
	waited := func(ctx context.Context) error {
		return c.verify(ctx, v.Ticket, nil, func(_ string, begin func() error) (string, []byte, string, error) {
			err := begin()
			if err == nil {
				t.Error("two attempts ran together")
			}
			return "", nil, "", err
		})
	}
	if waited(short) != ErrDenied || c.pair.active.attempts != 4 {
		t.Fatal("abandoned wait was charged")
	}
	close(release)
	if <-first != ErrDenied || c.pair.active.attempts != 4 {
		t.Fatal("charge count")
	}
	// Reporting success without a charge must never verify a peer.
	if c.verify(t.Context(), v.Ticket, nil, func(string, func() error) (string, []byte, string, error) {
		return "uncharged", testMacKey(t).Marshal(), "HKT-RWX", nil
	}) != ErrDenied || c.View() != v {
		t.Fatal("uncharged exchange verified")
	}
}

// Independent review B2.
func TestAccountBinding(t *testing.T) {
	l, c := consentFixture(t)
	me := testOwner(t)
	user, err := l.Policy.BindAccount(me)
	if err != nil || len(user) != 26 {
		t.Fatal(err)
	}
	pub := testMacKey(t)
	held := pendingConsent(t, c, pub)
	who, err := c.Decide(held.Ticket, true)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := l.Policy.BindAccount(me); err != nil || again != user {
		t.Fatal("selector changed for the same account", err)
	}
	if got, err := l.Policy.SSHPrincipal(pub); err != nil || got != who {
		t.Fatal("grant lost without an account change", err)
	}
	waiting := pendingConsent(t, c, testMacKey(t))
	other, err := windows.CreateWellKnownSid(windows.WinLocalServiceSid)
	if err != nil {
		t.Fatal(err)
	}
	next, err := l.Policy.BindAccount(other)
	if err != nil || next == user || len(next) != 26 {
		t.Fatal("selector reused", err)
	}
	if _, err := l.Policy.SSHPrincipal(pub); err != ErrDenied {
		t.Fatal("grant moved to another account", err)
	}
	if _, err := c.Decide(waiting.Ticket, true); err == nil {
		t.Fatal("approval survived an account change")
	}
	if l.Policy.record(false, func(r *policyRecord) error {
		if len(r.Macs) != 0 || len(r.Credentials) != 0 {
			return ErrDenied
		}
		return nil
	}) != nil {
		t.Fatal("credential retained")
	}
	if _, err := l.Policy.BindAccount(nil); err == nil {
		t.Fatal("missing account")
	}
}

func TestRandomCode(t *testing.T) {
	var first [10]int
	for range 4000 {
		code, err := randomCode()
		if err != nil || len(code) != 6 || strings.Trim(code, "0123456789") != "" {
			t.Fatal("bad code shape", err)
		}
		first[code[0]-'0']++
	}
	// Expected 400 each. The bounds are over eight standard deviations.
	for digit, n := range first {
		if n < 240 || n > 560 {
			t.Fatal("leading digit is not uniform", digit, n)
		}
	}
}

// The two limits a guesser meets. Changing either needs a new review.
func TestPairingBudget(t *testing.T) {
	p := newPairing(t)
	before := time.Now()
	e, err := p.Policy.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if EnrollmentLifetime != 120*time.Second || e.attempts != 5 {
		t.Fatal("pairing limits changed", EnrollmentLifetime, e.attempts)
	}
	if e.expires.Before(before.Add(120*time.Second)) || e.expires.After(time.Now().Add(120*time.Second)) {
		t.Fatal("the code doesn't expire after two minutes")
	}
}

// The ledger as the service opens it, with nothing replaced.
func TestOpenedLedgerCodes(t *testing.T) {
	sid := testOwner(t)
	dir := testLedger(t, sid)
	if _, err := serviceLedger(dir, sid, true); err != nil {
		t.Fatal(err)
	}
	l, err := serviceLedger(dir, sid, false)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	c, err := NewConsent(l)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for range 20 {
		v, err := c.Start()
		if err != nil || len(v.Code) != 6 {
			t.Fatal("no code", err)
		}
		seen[v.Code] = true
		c.Cancel()
	}
	// Two equal ones are possible. Five or more practically never happen.
	if len(seen) < 16 {
		t.Fatal("codes repeat", len(seen))
	}
}

// Another process holds the ledger. Neither a waiting peer nor the local
// window may hang on it, and nothing is charged or granted meanwhile.
func TestBusyLedgerHoldsNobody(t *testing.T) {
	l, c := consentFixture(t)
	v, err := c.Start()
	if err != nil {
		t.Fatal(err)
	}
	lock, err := local.Lock(filepath.Join(l.Policy.Dir, "access.lock"), true)
	if err != nil {
		t.Fatal(err)
	}
	held := true
	defer func() {
		if held {
			lock.Close()
		}
	}()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- c.verify(ctx, v.Ticket, nil, func(string, func() error) (string, []byte, string, error) {
			t.Error("exchange started without a readable ledger")
			return "", nil, "", ErrDenied
		})
	}()
	time.Sleep(50 * time.Millisecond)
	free := make(chan struct{})
	go func() { c.pair.mu.Lock(); c.pair.mu.Unlock(); close(free) }()
	select {
	case <-free:
	case <-time.After(time.Second):
		t.Fatal("prompt locked while waiting for the ledger")
	}
	cancel()
	select {
	case err := <-done:
		if err != ErrDenied {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("cancel ignored while waiting for the ledger")
	}
	lock.Close()
	held = false
	if c.View() != v || c.pair.active.attempts != 5 {
		t.Fatal("busy ledger changed the prompt")
	}
}

// Events between the click and the ledger write.
func TestDecisionGap(t *testing.T) {
	for _, event := range []string{"none", "pause", "pause-resume", "panel-exit", "disconnect", "start", "expiry"} {
		t.Run(event, func(t *testing.T) {
			l, c := consentFixture(t)
			pub := testMacKey(t)
			pending := pendingConsent(t, c, pub)
			link, cancel := context.WithCancel(t.Context())
			defer cancel()
			c.pair.link = &confirmation{ctx: link, cancel: cancel, approved: make(chan struct{})}
			panel, leave := context.WithCancel(t.Context())
			defer leave()
			d, err := c.pair.take(panel, pending.Ticket, true)
			if err != nil {
				t.Fatal(err)
			}
			switch event {
			case "pause", "pause-resume":
				err = l.Policy.Pause(true)
				if event == "pause-resume" && err == nil {
					err = l.Policy.Pause(false)
				}
			case "panel-exit":
				leave()
			case "disconnect":
				cancel()
			case "expiry":
				d.expires = time.Now()
			case "start":
				if _, e := c.Start(); e != ErrDenied {
					t.Fatal("prompt opened over an approval", e)
				}
			}
			if err != nil {
				t.Fatal(err)
			}
			kept := event == "none" || event == "start"
			if _, err := c.pair.commit(panel, d); (err == nil) != kept {
				t.Fatal("commit", err)
			}
			if _, err := l.Policy.SSHPrincipal(pub); (err == nil) != kept {
				t.Fatal("grant", err)
			}
			if link.Err() == nil && !kept {
				t.Fatal("refused connection stays open")
			}
			if event == "none" {
				if _, err := c.Start(); err != nil {
					t.Fatal("prompt stays blocked", err)
				}
			}
		})
	}
}
