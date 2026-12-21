package access

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/sys/windows"
)

// readThenBegin stands in for the shared adapter: one byte is a complete
// request, and only then may the attempt be charged.
func readThenBegin(accept bool, name string, key ssh.PublicKey) HostExchange {
	return func(_ context.Context, c net.Conn, _ string, begin func() error) (string, []byte, error) {
		var b [1]byte
		if _, err := c.Read(b[:]); err != nil {
			return "", nil, err
		}
		if err := begin(); err != nil {
			return "", nil, err
		}
		if !accept {
			return "", nil, ErrDenied
		}
		return name, key.Marshal(), nil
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
		first <- c.verify(t.Context(), v.Ticket, nil, func(_ string, begin func() error) (string, []byte, error) {
			err := begin()
			close(inside)
			<-release
			if err == nil {
				err = ErrDenied
			}
			return "", nil, err
		})
	}()
	<-inside
	short, cancel := context.WithTimeout(t.Context(), 30*time.Millisecond)
	defer cancel()
	waited := func(ctx context.Context) error {
		return c.verify(ctx, v.Ticket, nil, func(_ string, begin func() error) (string, []byte, error) {
			err := begin()
			if err == nil {
				t.Error("two attempts ran together")
			}
			return "", nil, err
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
	if c.verify(t.Context(), v.Ticket, nil, func(string, func() error) (string, []byte, error) {
		return "uncharged", testMacKey(t).Marshal(), nil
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
