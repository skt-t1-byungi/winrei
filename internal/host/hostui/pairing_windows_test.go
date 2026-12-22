package hostui

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/egoist/mygo/ui"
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
		click(t, tt, "Connect a new Mac")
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
		f.Pair = &access.PairView{Name: "Studio", Check: "sample-only", Ticket: "review"}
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
		f.Pair = &access.PairView{Exhausted: true}
		a.poll()
		synctest.Wait()
		tt.Frame()
		if !tt.HasText("Too many incorrect attempts") || tt.HasText("Code expired") {
			t.Fatal(tt.Texts())
		}
	})
}

func TestConsentRequiresExchange(t *testing.T) {
	f := &fake{State: State{Installed: true, Pair: &access.PairView{Code: "000000", Ticket: "sample"}}}
	_, tt := render(t, f, 500, 420)
	if tt.HasText("000 000") || tt.HasText("Connect a new Mac") {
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

func request(lang string) *pairTest {
	name := strings.Repeat("W", 256)
	if lang == "ko" {
		name = strings.Repeat("워크스테이션", 10)
	}
	return &pairTest{fake: &fake{State: State{Installed: true, Language: lang, Pair: &access.PairView{
		Name: name, Ticket: "review", Check: "HKT-RWX",
	}}}}
}

func TestReviewAtMinimumSize(t *testing.T) {
	for _, lang := range []string{"en", "ko"} {
		for i, scale := range []float32{1, 1.5, 2, 1, 1.5, 2} {
			f := request(lang)
			f.Administrator = i > 2
			a, tt := render(t, f, 484, 411)
			tt.SetScale(scale)
			tt.Advance(time.Second)
			m := a.data.Peek().words
			authority := m.Authority
			if f.Administrator {
				authority = m.FullControl
			}
			for _, label := range []string{f.Pair.Name, f.Pair.Check, authority, m.FileScope, m.WindowScope} {
				r, ok := tt.Find(label)
				if !ok || r.Y < 40 || r.Y+r.H > 342 || r.X < 0 || r.X+r.W > 484 {
					t.Error(lang, scale, label, r)
				}
			}
			info, ok := tt.AccessByRole(ui.RoleButton, m.Approve)
			if !ok || info.Disabled || !tt.Focused(m.Decline) {
				t.Fatal("decision unavailable or unsafe default", lang, scale)
			}
		}
	}
}

func TestConsentTransitions(t *testing.T) {
	for _, event := range []string{"expiry", "pause", "decline", "cancel", "repeated", "read-error"} {
		t.Run(event, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := request("en")
				if event == "cancel" {
					f.StartPairing()
				}
				a, tt := render(t, f, 484, 411)
				tt.Advance(time.Second)
				center := ui.Point{X: 420, Y: 377}
				switch event {
				case "decline", "cancel":
					tt.ClickAt(center)
				case "read-error":
					f.readErr = errors.New("read failure")
					a.poll()
					synctest.Wait()
					tt.Frame()
					if !tt.HasText("Try again") {
						t.Fatal("expected recovery view")
					}
					f.readErr = nil
					fallthrough
				case "expiry":
					f.Pair = &access.PairView{Expired: true}
					a.poll()
				case "pause", "repeated":
					f.Paused = true
					a.poll()
				}
				synctest.Wait()
				tt.Frame()
				if event == "repeated" {
					tt.Advance(300 * time.Millisecond)
					f.Paused = false
					f.Pair = &access.PairView{}
					a.poll()
					synctest.Wait()
					tt.Frame()
					tt.Advance(300 * time.Millisecond)
				}
				if event == "expiry" || event == "read-error" {
					r, ok := tt.Find(a.data.Peek().words.Expired)
					if !ok || r.Y < 40 || r.Y+r.H > 342 {
						t.Fatal("expiry feedback hidden", r)
					}
				}
				if a.data.Peek().pending() || !tt.HasText(a.data.Peek().toggle()) {
					t.Fatal("did not leave request")
				}
				for range 2 {
					tt.ClickAt(center)
					synctest.Wait()
					tt.Frame()
					if f.Paused != (event == "pause") {
						t.Fatal("access changed after transition", f.Paused)
					}
				}
				tt.Advance(550 * time.Millisecond)
				click(t, tt, a.data.Peek().toggle())
				if f.Paused == (event == "pause") {
					t.Fatal("access control stayed disabled")
				}
			})
		})
	}
}

func TestReviewKeyboardOverflow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := request("ko")
		f.Pair.Check = strings.Repeat("M", 256)
		a, tt := render(t, f, 484, 411)
		tt.Advance(time.Second)
		m := a.data.Peek().words
		if info, ok := tt.AccessByRole(ui.RoleButton, m.Approve); !ok || !info.Disabled {
			t.Fatal("approval offered before complete scope shown")
		}
		tt.Key(0, ui.KeyPageDown)
		tt.Frame()
		last, ok := tt.Find(m.WindowScope)
		if !ok || last.Y < 40 || last.Y+last.H > 342 {
			t.Fatal("missing final permission", last)
		}
		tt.Key(0, ui.KeyPageUp)
		tt.Frame()
		key, ok := tt.Find(f.Pair.Check)
		if !ok || key.Y < 40 || key.Y+key.H > 342 || key.X < 0 || key.X+key.W > 484 {
			t.Fatal("missing key", key)
		}
		tt.Key(ui.Shift, ui.KeyTab)
		if !tt.Focused(m.Approve) {
			t.Fatal("approval unreachable")
		}
		tt.Key(0, ui.KeySpace)
		synctest.Wait()
		tt.Frame()
		if !f.allow {
			t.Fatal("approval failed")
		}
	})
}

func TestReplacementTicketResetsConsent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := request("en")
		a, tt := render(t, f, 484, 411)
		tt.Advance(time.Second)
		f.Pair = &access.PairView{Ticket: "other", Name: "Other", Check: strings.Repeat("W", 256)}
		a.poll()
		synctest.Wait()
		tt.Frame()
		tt.ClickAt(ui.Point{X: 420, Y: 377})
		synctest.Wait()
		tt.Frame()
		if f.ticket != "" || !tt.HasText("Other") {
			t.Fatal("dismissed new ticket")
		}
		tt.Advance(time.Second)
		if b, ok := tt.AccessByRole(ui.RoleButton, "Allow access"); !ok || !b.Disabled {
			t.Fatal("reused previous review")
		}
		click(t, tt, "Decline")
		if f.ticket != "other" || f.allow {
			t.Fatal("new decline failed")
		}
	})
}
