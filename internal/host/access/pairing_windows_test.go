package access

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func newPairing(t *testing.T) *Pairing {
	t.Helper()
	p := &Pairing{Policy: Policy{Dir: t.TempDir()}}
	if err := p.Policy.Initialize(); err != nil {
		t.Fatal(err)
	}
	return p
}

func syntheticExchange() (string, string, string, string, error) {
	return "테스트 Mac", "sample-mac", "test-key", "HKT-RWX", nil
}

func request(t *testing.T, p *Pairing) PairView {
	t.Helper()
	if err := p.Start("000123"); err != nil {
		t.Fatal(err)
	}
	initial := p.View()
	if initial.Ticket == "" || initial.Code != "000123" || initial.Name != "" || initial.Check != "" || initial.Expired {
		t.Fatal("invalid initial prompt")
	}
	if p.Start("000124") == nil {
		t.Fatal("replaced active prompt")
	}
	if _, err := p.Decide(initial.Ticket, true); err == nil {
		t.Fatal("approved before exchange")
	}
	if err := p.Attempt(initial.Ticket, syntheticExchange); err != nil {
		t.Fatal(err)
	}
	view := p.View()
	if view.Code != "" || view.Ticket == "" || view.Ticket == initial.Ticket || view.Name != "테스트 Mac" || view.Check != "HKT-RWX" || view.Expired {
		t.Fatal("invalid approval prompt")
	}
	if _, err := p.Decide(initial.Ticket, true); err == nil || p.View() != view {
		t.Fatal("old prompt approved or replaced pending request")
	}
	for _, v := range []any{initial, view, p, PairView{Expired: true}} {
		if b, err := json.Marshal(v); err != nil || string(b) != "{}" {
			t.Fatal("prompt exposed through JSON")
		}
	}
	return view
}

func TestPairingDecisions(t *testing.T) {
	p := newPairing(t)
	if p.View() != (PairView{}) {
		t.Fatal("prompt before start")
	}
	for _, code := range []string{"", "12345", "1234567", "１２３４５６", "1234é", "12345 ", "12345\n"} {
		if p.Start(code) == nil {
			t.Fatal("invalid code accepted")
		}
	}
	first := request(t, p)
	if who, err := p.Decide(first.Ticket, false); err != nil || who != (Principal{}) || p.View() != (PairView{}) {
		t.Fatal("rejection failed")
	}
	second := request(t, p)
	if _, err := p.Decide(first.Ticket, true); err == nil {
		t.Fatal("stale approval accepted")
	}
	if state, err := p.Policy.Snapshot(); err != nil || len(state.Macs) != 0 {
		t.Fatal("granted before approval")
	}

	done := make(chan Principal, 2)
	for range 2 {
		go func() {
			who, _ := p.Decide(second.Ticket, true)
			done <- who
		}()
	}
	a, b := <-done, <-done
	if a == (Principal{}) {
		a, b = b, a
	}
	if b != (Principal{}) || a.Mac != "sample-mac" || p.Policy.Admit(a, func() error { return nil }) != nil {
		t.Fatal("expected exactly one grant")
	}
	if again, err := p.Decide(second.Ticket, true); err == nil || again != (Principal{}) {
		t.Fatal("replayed approval")
	}
	duplicate := request(t, p)
	if _, err := p.Decide(duplicate.Ticket, true); err == nil || p.View() != (PairView{}) {
		t.Fatal("replaced credential or retained failed prompt")
	}
}

func TestPairingLimits(t *testing.T) {
	p := newPairing(t)
	if err := p.Start("000123"); err != nil {
		t.Fatal(err)
	}
	ticket := p.View().Ticket
	calls := 0
	for range 8 {
		err := p.Attempt(ticket, func() (string, string, string, string, error) {
			calls++
			return "private", "", "", "", errors.New("sensitive adapter response")
		})
		if err != ErrDenied {
			t.Fatal("adapter failure was exposed")
		}
	}
	if calls != 5 || p.View() != (PairView{Exhausted: true}) {
		t.Fatal("attempt limit")
	}
	view := request(t, p)
	p.active.expires = time.Now().Add(-time.Second)
	if _, err := p.Decide(view.Ticket, true); err == nil || p.View() != (PairView{Expired: true}) {
		t.Fatal("accepted expired approval")
	}
	if err := p.Start("000124"); err != nil {
		t.Fatal(err)
	}
	ticket = p.View().Ticket
	p.active.expires = time.Now().Add(-time.Second)
	if p.Attempt(ticket, func() (string, string, string, string, error) {
		t.Fatal("ran expired exchange")
		return syntheticExchange()
	}) == nil || p.View() != (PairView{Expired: true}) {
		t.Fatal("expired code")
	}
}

func TestUnsafeLabels(t *testing.T) {
	for _, s := range []string{"", "\x00", "\n", " ab", "ab ", "a\u202eb", "\u2066", "\u200b", "\u0301", "\xff", strings.Repeat("x", 257)} {
		if validLabel(s) {
			t.Fatal("accepted unsafe label")
		}
	}
	p := newPairing(t)
	if err := p.Start("000123"); err != nil {
		t.Fatal(err)
	}
	initial := p.View()
	for i := range 4 {
		fields := []string{"mac", "mac-id", "key", "check"}
		fields[i] = "name\u202eX"
		err := p.Attempt(initial.Ticket, func() (string, string, string, string, error) { return fields[0], fields[1], fields[2], fields[3], nil })
		if err == nil || p.View() != initial {
			t.Fatal("untrusted field displayed")
		}
	}
}

func TestPairingInvalidation(t *testing.T) {
	p := newPairing(t)
	other := Policy{Dir: p.Policy.Dir}
	check := func(v PairView) {
		t.Helper()
		if _, err := p.Decide(v.Ticket, true); err == nil || p.View() != (PairView{}) {
			t.Fatal("retained invalid approval")
		}
	}
	v := request(t, p)
	if other.Pause(true) != nil || other.Pause(false) != nil {
		t.Fatal("pause/resume")
	}
	check(v)
	v = request(t, p)
	if other.Pause(true) != nil || p.Start("000123") == nil {
		t.Fatal("started while paused")
	}
	check(v)
	if other.Pause(false) != nil {
		t.Fatal("resume")
	}
	v = request(t, p)
	if other.with(true, func(s *State) error { s.Device = "other-device"; return nil }) != nil {
		t.Fatal("device change")
	}
	check(v)
	v = request(t, p)
	if err := os.Remove(other.path()); err != nil {
		t.Fatal(err)
	}
	check(v)
}

func TestCancelDuringExchange(t *testing.T) {
	p := newPairing(t)
	if err := p.Start("000123"); err != nil {
		t.Fatal(err)
	}
	ticket := p.View().Ticket
	entered, release := make(chan struct{}), make(chan struct{})
	defer close(release)
	done := make(chan error, 1)
	go func() {
		done <- p.Attempt(ticket, func() (string, string, string, string, error) {
			close(entered)
			<-release
			return syntheticExchange()
		})
	}()
	<-entered
	if p.Attempt(ticket, syntheticExchange) == nil {
		t.Fatal("parallel exchange")
	}
	if _, err := p.Decide(ticket, false); err != nil {
		t.Fatal("cancel", err)
	}
	next := request(t, p)
	release <- struct{}{}
	if <-done == nil || p.View() != next {
		t.Fatal("late exchange displaced newer prompt")
	}
	if _, err := p.Decide(next.Ticket, true); err != nil {
		t.Fatal(err)
	}
}

func TestPauseInvalidatesApprovalAtCommit(t *testing.T) {
	p := newPairing(t)
	request(t, p)
	// A separate process can pause between the prompt check and the
	// policy write. Revalidate inside the serialized grant operation.
	e := p.active
	if p.Policy.Pause(true) != nil || p.Policy.Pause(false) != nil {
		t.Fatal("pause/resume")
	}
	if _, err := e.Decide("test", true); err == nil {
		t.Fatal("stale approval committed")
	}
	if state, err := p.Policy.Snapshot(); err != nil || len(state.Macs) != 0 {
		t.Fatal("stale credential persisted")
	}
}
