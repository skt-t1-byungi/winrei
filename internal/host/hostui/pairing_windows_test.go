package hostui

import (
	"encoding/json"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/host/access"
)

type pairTest struct {
	*fake
	ticket string
	allow  bool
}

func (p *pairTest) StartPairing() error {
	p.Pair = &access.PairView{Code: "000000", Ticket: "waiting", Expires: time.Now().Add(2 * time.Minute)}
	return nil
}
func (p *pairTest) DecidePairing(ticket string, allow bool) error {
	p.ticket, p.allow = ticket, allow
	p.Pair = &access.PairView{}
	return nil
}

func TestLocalConsent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &pairTest{fake: &fake{State: State{Installed: true, Pair: &access.PairView{}}}}
		a, tt := render(t, f, width, height)
		click(t, tt, "Pair a Mac")
		if !tt.HasText("000 000") || tt.HasText("Allow access") {
			t.Fatal(tt.Texts())
		}
		cancelRect, ok := tt.Find("Cancel")
		if !ok {
			t.Fatal(tt.Texts())
		}
		time.Sleep(time.Second)
		tt.Advance(time.Second)
		if !tt.HasText("1:59") {
			t.Fatal("missing timer", tt.Texts())
		}
		data, err := json.Marshal(f.State)
		if err != nil || strings.Contains(string(data), "000000") || strings.Contains(string(data), "waiting") {
			t.Fatal("prompt leaked")
		}
		click(t, tt, "Cancel")
		if f.ticket != "waiting" || f.allow {
			t.Fatal("cancel")
		}
		f.Pair = &access.PairView{Name: "Studio", Fingerprint: "sample-only", Ticket: "review"}
		a.poll()
		synctest.Wait()
		tt.Frame()
		if tt.HasText("000 000") || !tt.HasText("sample-only") || !tt.HasText("run commands") || !tt.HasText("File transfer") || !tt.HasText("Window capture") || !tt.Focused("Decline") {
			t.Fatal(tt.Texts())
		}
		r, ok := tt.Find("Allow access")
		if !ok || !r.Intersect(cancelRect).Empty() {
			t.Fatal("approval must not replace Cancel", cancelRect, r)
		}
		tt.ClickAt(r.Center())
		synctest.Wait()
		if f.allow {
			t.Fatal("accidental approval")
		}
		tt.Advance(700 * time.Millisecond)
		click(t, tt, "Allow access")
		if !f.allow || f.ticket != "review" {
			t.Fatal("wrong prompt")
		}
		f.Pair = &access.PairView{Expired: true}
		a.poll()
		synctest.Wait()
		tt.Frame()
		if !tt.HasText("Code expired") || tt.HasText("sample-only") {
			t.Fatal(tt.Texts())
		}
	})
}

func TestConsentRequiresExchange(t *testing.T) {
	f := &fake{State: State{Installed: true, Pair: &access.PairView{Code: "000000", Ticket: "sample"}}}
	_, tt := render(t, f, 500, 420)
	if tt.HasText("000 000") || tt.HasText("Pair a Mac") {
		t.Fatal(tt.Texts())
	}
}

func TestCodeDeadlineHidesDigitsWithoutPoll(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &pairTest{fake: &fake{State: State{Installed: true, Pair: &access.PairView{Ticket: "only", Code: "012345", Expires: time.Now().Add(2 * time.Second)}}}}
		_, tt := render(t, f, 484, 411)
		if !tt.HasText("012 345") {
			t.Fatal("leading zero missing", tt.Texts())
		}
		time.Sleep(2 * time.Second)
		tt.Advance(2 * time.Second)
		if tt.HasText("012 345") || !tt.HasText("Code expired") {
			t.Fatal(tt.Texts())
		}
	})
}
