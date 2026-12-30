package hostui

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/locale"
)

type pairTest struct {
	*fake
	starts    int
	startErr  error
	cancelled []string
	cancelErr error
	// joins is the Mac that got in just before a cancel arrived.
	joins *Mac
}

func (p *pairTest) StartPairing() error {
	p.starts++
	if p.startErr != nil {
		return p.startErr
	}
	p.Pair = &access.PairView{Code: "000000", Ticket: "waiting", Expires: time.Now().Add(2 * time.Minute)}
	return nil
}

func (p *pairTest) CancelPairing(ticket string) error {
	p.cancelled = append(p.cancelled, ticket)
	if p.cancelErr != nil {
		return p.cancelErr
	}
	p.Pair = &access.PairView{}
	if p.joins != nil {
		p.join(*p.joins)
		p.joins = nil
	}
	return nil
}

func (p *pairTest) join(mac Mac) {
	p.Pair = &access.PairView{}
	p.Macs = append([]Mac{mac}, p.Macs...)
	p.Notices = append([]Notice{{Mac: mac, Live: true, Used: mac.Waiting.IsZero()}}, p.Notices...)
}

func (p *pairTest) Dismiss(mac Mac) error {
	p.Notices = slices.DeleteFunc(slices.Clone(p.Notices), func(n Notice) bool { return n.Mac.Enrollment == mac.Enrollment })
	return p.writeErr
}

func (p *pairTest) Revoke(mac Mac) error {
	p.Dismiss(mac)
	return p.fake.Revoke(mac)
}

func code() *pairTest {
	return &pairTest{fake: &fake{Installed: true, Announced: "Windows PC ABCD", Pair: &access.PairView{
		Ticket: "open", Code: "000123", Expires: time.Now().Add(2 * time.Minute),
	}}}
}

// The code is enough, so nothing on this PC may ask for more, and only a
// click opens one.
func TestOneCode(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &pairTest{fake: &fake{Installed: true, Pair: &access.PairView{}}}
		a, tt := render(t, f, width, height)
		for range 3 {
			a.poll()
			settle(tt)
		}
		if f.starts != 0 {
			t.Fatal("opened without an action")
		}
		click(t, tt, "Connect a Mac")
		if f.starts != 1 || !tt.HasText("000 000") || !tt.HasText("Commands") || !tt.HasText("File transfer") || !tt.HasText("Window capture") {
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
		if !slices.Equal(f.cancelled, []string{"waiting"}) || a.data.Peek().pending() {
			t.Fatal("cancel", f.cancelled)
		}
		for text, view := range map[string]access.PairView{
			"code has expired": {Expired: true}, "too many wrong attempts": {Exhausted: true}, "couldn’t be connected": {Failed: true},
		} {
			f.Pair = &view
			a.poll()
			settle(tt)
			if !tt.HasText(text) || !tt.HasText("Press “Connect a Mac” to get a new code.") || tt.HasText("000 000") || f.starts != 1 {
				t.Fatal("renewed or unexplained", text, tt.Texts())
			}
		}
	})
}

func TestConsentRequiresExchange(t *testing.T) {
	f := &fake{Installed: true, Pair: &access.PairView{Code: "000000", Ticket: "sample"}, Notices: []Notice{{Mac: registered("one", "Mac AAAA", ""), Live: true}}}
	_, tt := render(t, f, 500, 420)
	if tt.HasText("000 000") || tt.HasText("Connect a Mac") || tt.HasText("Disconnect") {
		t.Fatal(tt.Texts())
	}
}

func TestCodeDeadlineHidesDigitsWithoutPoll(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &pairTest{fake: &fake{Installed: true, Pair: &access.PairView{Ticket: "only", Code: "012345", Expires: time.Now().Add(2 * time.Second)}}}
		_, tt := render(t, f, 484, 411)
		if !tt.HasText("012 345") {
			t.Fatal("leading zero missing", tt.Texts())
		}
		time.Sleep(2 * time.Second)
		tt.Advance(2 * time.Second)
		if tt.HasText("012 345") || !tt.HasText("code has expired") {
			t.Fatal(tt.Texts())
		}
	})
}

// Whoever reads the code must also see what it grants, without scrolling.
// That holds with a failure line above the footer too.
func TestCodeShowsAuthority(t *testing.T) {
	for _, lang := range locale.Tags() {
		for _, warned := range []struct{ administrator, public bool }{{}, {administrator: true}, {public: true}, {true, true}} {
			for _, failure := range []bool{false, true} {
				for _, size := range [][2]float32{{484, 411}, {484, roomyCode - 1}, {484, roomyCode}, {484, roomyCode + failureLine}, {608, 631}, {1200, 411}, {1089, 925}} {
					for _, scale := range []float32{1, 1.5, 2, 2.25} {
						f := code()
						f.Administrator, f.Public = warned.administrator, warned.public
						f.Address = "192.0.2.123"
						a, tt := renderIn(t, lang, f, size[0], size[1])
						tt.SetScale(scale)
						tt.SetPreferences(ui.Preferences{TextScale: scale})
						m := a.words
						cancel, ok := tt.Find(m.Cancel)
						if !ok || !inside(cancel, size[0]) || cancel.Y+cancel.H > size[1] {
							t.Fatal("unreachable cancel", lang, size, scale, cancel)
						}
						zoom := cancel.H / 36
						end := cancel.Y - 16*zoom
						if failure {
							a.failures.Set([]string{m.CancelFailure})
							tt.Frame()
							r, ok := tt.Find(m.CancelFailure)
							if !ok {
								t.Fatal("no failure line")
							}
							end = r.Y - 4*zoom
						}
						tt.Advance(time.Second)
						labels := []string{"000 123", fmt.Sprintf(m.FromList, "Windows PC ABCD"), m.MacRights, m.RunCommand, m.Authority, m.Transfer, m.FileScope, m.Capture, m.WindowScope}
						if warned.administrator {
							labels = append(labels, m.AdminTitle, m.AdminLimit)
						}
						if warned.public {
							labels = append(labels, m.PublicTitle, m.PublicDetail)
						}
						for _, label := range labels {
							r, ok := part(tt, label)
							if !ok || r.Y < 40*zoom || r.Y+r.H > end || r.X < 0 || r.X+r.W > size[0] || r.H < 10 {
								t.Error(lang, size, scale, failure, warned, label, r, end)
							}
						}
						if !tt.HasExactText(m.HideHint) || !tt.HasText("192.0.2.123") {
							t.Error("no address or no hint about hiding")
						}
					}
				}
			}
		}
	}
}

// Only new Macs that wait for an answer can push something out of a small
// window. The keyboard reaches it.
func TestCodePageKeyboard(t *testing.T) {
	f := code()
	f.Administrator, f.Public, f.Address = true, true, "192.0.2.123"
	f.Notices = []Notice{{Mac: registered("one", "Mac AAAA", "")}}
	_, tt := renderIn(t, "en", f, 484, 411)
	visible := func(label string) bool {
		r, ok := tt.Find(label)
		return ok && r.Y >= 40 && r.Y+r.H <= 342
	}
	const last = "New Macs you haven’t checked yet: 1"
	if visible(last) || !visible("000 123") {
		t.Fatal("nothing to scroll")
	}
	top, _ := tt.Find("000 123")
	tt.Key(0, ui.KeyPageDown)
	tt.Frame()
	if !visible(last) {
		t.Fatal("page down")
	}
	tt.Key(0, ui.KeyPageUp)
	tt.Frame()
	if back, _ := tt.Find("000 123"); back != top {
		t.Fatal("page up", back, top)
	}
	if !(screen{State: State{Pair: &access.PairView{Ticket: "t"}}}).due(time.Unix(1, 0)) {
		t.Fatal("reads an open code too rarely")
	}
}

// The first Mac needs one click. If it fails half way, no access stays open
// that nobody asked for, and the page tells what did not work.
func TestConnectEndsFirstPause(t *testing.T) {
	refused := errors.New("private")
	for name, test := range map[string]struct {
		resume, start, pause error
		starts               int
		paused               bool
		says                 []string
	}{
		"works":               {starts: 1, says: []string{"000 000"}},
		"resume fails":        {resume: refused, paused: true, says: []string{"Couldn’t resume access"}},
		"code fails":          {start: refused, starts: 1, paused: true, says: []string{"Couldn’t open a connection code"}},
		"code and pause fail": {start: refused, pause: refused, starts: 1, says: []string{"Couldn’t open a connection code", "Couldn’t pause access"}},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := &stubborn{&pairTest{fake: &fake{Installed: true, Paused: true}, startErr: test.start}, map[bool]error{false: test.resume, true: test.pause}}
				_, tt := render(t, f, width, height)
				if !tt.HasText("It turns on when you connect a Mac.") || tt.HasText("Resume access") {
					t.Fatal(tt.Texts())
				}
				click(t, tt, "Connect a Mac")
				if f.starts != test.starts || f.Paused != test.paused || tt.HasText("private") {
					t.Fatal(f.starts, f.Paused, tt.Texts())
				}
				for _, text := range test.says {
					if !tt.HasText(text) {
						t.Error(text, tt.Texts())
					}
				}
				if tt.HasText("can still use this PC") {
					t.Error("no Mac is connected")
				}
			})
		})
	}
	// With a Mac connected, access starts again only on its own button.
	f := &pairTest{fake: &fake{Installed: true, Paused: true, Macs: []Mac{registered("one", "Mac AAAA", "")}}}
	a, tt := render(t, f, width, height)
	a.connect()
	if tt.HasExactText("Connect a Mac") || !f.Paused || f.starts != 0 {
		t.Fatal(tt.Texts())
	}
}

type stubborn struct {
	*pairTest
	refuses map[bool]error
}

func (f *stubborn) SetPaused(paused bool) error {
	if err := f.refuses[paused]; err != nil {
		return err
	}
	return f.pairTest.SetPaused(paused)
}

// Hiding, minimizing or closing calls hideCode. A hide that comes while the
// code is still being opened must not get lost.
func TestUnseenCodeIsCancelled(t *testing.T) {
	for _, event := range []string{"hide", "hide-during-start", "hidden-window", "hide-during-write", "read-error", "pause-and-hide"} {
		t.Run(event, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := code()
				if event == "hide-during-start" {
					f.Pair = &access.PairView{}
				}
				a, tt := render(t, f, width, height)
				shown := true
				a.shown = func() bool { return shown }
				want := "open"
				wait := make(chan struct{})
				switch event {
				case "hide":
					a.hideCode()
				case "hide-during-start":
					want = "waiting"
					a.apply("", func() error { <-wait; return f.StartPairing() })
					a.hideCode()
					close(wait)
				case "hide-during-write":
					a.apply("", func() error { <-wait; return nil })
					a.hideCode()
					close(wait)
				case "hidden-window":
					// No event told us. The next snapshot must still end it.
					shown = false
					a.poll()
				case "read-error":
					f.readErr = errors.New("failure")
					a.poll()
				case "pause-and-hide":
					a.apply("", func() error { <-wait; return nil })
					a.pause(true)
					a.hideCode()
					close(wait)
				}
				for range 4 {
					settle(tt)
				}
				f.readErr = nil
				if event == "pause-and-hide" {
					if !f.Paused || a.data.Peek().pending() {
						t.Fatal("pause lost")
					}
					return
				}
				if !slices.Equal(f.cancelled, []string{want}) || f.Pair.Ticket != "" || a.data.Peek().pending() {
					t.Fatal("code stayed open", f.cancelled, f.Pair.Ticket)
				}
				if a.codeHidden || f.starts > 1 {
					t.Fatal("a later code would be cancelled")
				}
			})
		})
	}
}

// A cancel has one outcome. If a Mac was faster, the PC shows that Mac.
func TestCancelShowsMacThatGotIn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := code()
		mac := registered("one", "Mac AAAA", "")
		mac.Waiting = time.Now().Add(time.Minute)
		f.joins = &mac
		a, tt := render(t, f, width, height)
		opened := 0
		a.show = func() { opened++ }
		tt.Advance(time.Second)
		click(t, tt, "Cancel")
		if tt.HasText("000 123") || !tt.HasText("A new Mac is connecting") || !tt.HasText("Mac AAAA") || opened != 1 {
			t.Fatal(opened, tt.Texts())
		}
		for _, text := range tt.Texts() {
			if strings.Contains(strings.ToLower(text), "cancel") {
				t.Fatal("reported a cancellation next to a grant", text)
			}
		}
		// The service may also refuse. Then the code must stay visible.
		f = code()
		f.cancelErr = errors.New("private")
		a, tt = render(t, f, width, height)
		opened = 0
		a.show = func() { opened++ }
		tt.Advance(time.Second)
		a.hideCode()
		settle(tt)
		if opened != 1 || !tt.HasText("000 123") || !tt.HasText("Couldn’t cancel the code") || tt.HasText("private") {
			t.Fatal("hid an open code", tt.Texts())
		}
	})
}

func TestConsentTransitions(t *testing.T) {
	for _, event := range []string{"expiry", "pause", "joined", "cancel", "repeated", "read-error"} {
		t.Run(event, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := code()
				f.Macs = []Mac{registered("old", "Mac OLD2", "")}
				a, tt := render(t, f, 484, 411)
				tt.Advance(time.Second)
				// Cancel, and then the button that opens a code or ends a pause.
				center := ui.Point{X: 420, Y: 377}
				switch event {
				case "cancel":
					tt.ClickAt(center)
				case "joined":
					f.join(registered("one", "Mac AAAA", ""))
					a.poll()
				case "read-error":
					f.readErr = errors.New("read failure")
					a.poll()
					settle(tt)
					// The failed poll posts a second operation to cancel the
					// exposed code. Drain its result before changing the fake
					// or starting a poll that would be skipped while busy.
					settle(tt)
					if a.busy.Peek() || !slices.Equal(f.cancelled, []string{"open"}) {
						t.Fatal("expected one completed cancellation after read failure")
					}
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
				settle(tt)
				if event == "repeated" {
					tt.Advance(300 * time.Millisecond)
					f.Paused = false
					f.Pair = &access.PairView{}
					a.poll()
					settle(tt)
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
					settle(tt)
					if f.Paused != (event == "pause") || f.starts != 0 {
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

// A click that was aimed at the page before must not end a newer code.
func TestReplacementTicketNeedsNewClick(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := code()
		a, tt := render(t, f, 484, 411)
		tt.Advance(time.Second)
		f.Pair = &access.PairView{Ticket: "other", Code: "000456", Expires: time.Now().Add(time.Minute)}
		a.poll()
		settle(tt)
		tt.ClickAt(ui.Point{X: 420, Y: 377})
		settle(tt)
		if len(f.cancelled) != 0 || !tt.HasText("000 456") {
			t.Fatal("cancelled the new code")
		}
		tt.Advance(time.Second)
		click(t, tt, "Cancel")
		if !slices.Equal(f.cancelled, []string{"other"}) {
			t.Fatal("new cancel failed")
		}
	})
}
