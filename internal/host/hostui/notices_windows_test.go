package hostui

import (
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"unsafe"

	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/locale"
	"golang.org/x/sys/windows"
)

func added(id, name, label string, made time.Time) Mac {
	m := registered(id, name, label)
	m.Made = made
	return m
}

func stamp(t time.Time) string { return "Connected on " + t.Local().Format("2006-01-02") }

func TestPollVisibleMacs(t *testing.T) {
	d := screen{State: State{Installed: true, Macs: []Mac{{Name: "Mac AAAA"}}}}
	visible := true
	a := app{shown: func() bool { return visible }}
	now := time.Unix(1, 0)
	if !a.pollDue(d, now) {
		t.Fatal("open list did not refresh on the next tick")
	}
	visible = false
	if a.pollDue(d, now) || !a.pollDue(d, time.Unix(15, 0)) {
		t.Fatal("background polling changed")
	}
}

// Connecting until the first verified sign-in, and only then connected. A
// grant that lapses was never used, and nobody is sent to pair again.
func TestNoticeStates(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mac := added("one", "Mac AAAA", "", time.Now())
		mac.Waiting = time.Now().Add(90 * time.Second)
		f := &pairTest{fake: &fake{Installed: true, Pair: &access.PairView{}}}
		a, tt := render(t, f, width, height)
		opened := 0
		a.show = func() { opened++ }
		sync := func() { a.poll(); settle(tt); tt.Advance(600 * time.Millisecond) }
		f.join(mac)
		sync()
		if opened != 1 || !tt.HasText("A new Mac is connecting") || !tt.HasText("If you don’t know this Mac") || tt.HasText("It can already use this PC") {
			t.Fatal(opened, tt.Texts())
		}
		if d := a.data.Peek(); !d.due(time.Unix(1, 0)) || (screen{}).due(time.Unix(1, 0)) || !(screen{}).due(time.Unix(15, 0)) {
			t.Fatal("polls too slowly to see it connect")
		}
		if !tt.HasText("1:30") {
			t.Fatal("no countdown", tt.Texts())
		}
		time.Sleep(20 * time.Second)
		tt.Advance(20 * time.Second)
		if !tt.HasText("1:10") || tt.HasText("1:30") {
			t.Fatal("countdown stands still", tt.Texts())
		}
		mac.Waiting = time.Time{}
		f.Macs, f.Notices = []Mac{mac}, []Notice{{Mac: mac, Live: true, Used: true}}
		sync()
		if !tt.HasExactText("A new Mac connected") || !tt.HasText("It can already use this PC") || tt.HasText("connecting") || opened != 1 {
			t.Fatal(opened, tt.Texts())
		}
		f.Macs, f.Notices = nil, []Notice{{Mac: mac, Used: true}}
		sync()
		if !tt.HasText("connected and left") || !tt.HasText("no longer in the list") || tt.HasText("can already use") || slices.ContainsFunc(tt.Texts(), func(s string) bool { return strings.HasPrefix(s, "Disconnect ·") }) {
			t.Fatal(tt.Texts())
		}
		f.Notices = []Notice{{Mac: mac}}
		sync()
		if !tt.HasText("didn’t finish connecting") || !tt.HasText("its access was removed") || opened != 1 {
			t.Fatal(tt.Texts())
		}
	})
}

// Each new grant brings a hidden window back once. Neither a poll, a restart
// of the window nor another code takes a notice away.
func TestNoticeStaysUntilDismissed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		now := time.Now()
		first, second := added("one", "Mac AAAA", "", now), added("two", "Mac BBBB", "", now.Add(time.Minute))
		f := &pairTest{fake: &fake{Installed: true, Pair: &access.PairView{}}}
		f.join(first) // it signed in between two polls or before a restart
		a, tt := render(t, f, width, 960)
		opened := 0
		a.show = func() { opened++ }
		for range 3 {
			a.poll()
			settle(tt)
		}
		if opened != 0 || !tt.HasExactText("A new Mac connected") || !a.told[first.Enrollment] {
			t.Fatal(opened, tt.Texts())
		}
		click(t, tt, "Connect a Mac")
		if !tt.HasText("000 000") || !tt.HasText("haven’t checked yet: 1") || len(f.Notices) != 1 {
			t.Fatal("another code took the notice away", tt.Texts())
		}
		time.Sleep(settling)
		f.join(second)
		a.poll()
		settle(tt)
		if opened != 1 || !tt.HasText("Mac AAAA") || !tt.HasText("Mac BBBB") {
			t.Fatal(opened, tt.Texts())
		}
		ok := "Close · Mac AAAA · " + stamp(first.Made)
		r, found := tt.Find(ok)
		if !found {
			t.Fatal(tt.Texts())
		}
		tt.ClickAt(r.Center()) // it moved under the pointer
		settle(tt)
		if len(f.Notices) != 2 {
			t.Fatal("dismissed by a click for something else")
		}
		time.Sleep(settling)
		tt.Advance(600 * time.Millisecond)
		click(t, tt, ok)
		if len(f.Notices) != 1 || f.Notices[0].Mac.Enrollment != second.Enrollment || len(f.Macs) != 2 {
			t.Fatal("wrong notice, or access changed")
		}
		// A failed write keeps it.
		f.writeErr = errors.New("private")
		tt.Advance(600 * time.Millisecond)
		a.apply(a.data.Peek().words.DismissFailure, func() error { return f.writeErr })
		settle(tt)
		if !tt.HasText("Couldn’t close the notice") || !tt.HasText("Mac BBBB") || tt.HasText("private") {
			t.Fatal(tt.Texts())
		}
	})
}

// Two grants of one Mac look the same. The button acts on the one it is on.
func TestNoticeDisconnectsExactGrant(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		now := time.Now()
		older, newer := added("one", "Mac AAAA", "Studio", now.Add(-48*time.Hour)), added("two", "Mac AAAA", "Studio", now)
		newer.Waiting = now.Add(time.Minute) // before its first sign-in too
		f := &pairTest{fake: &fake{Installed: true, Pair: &access.PairView{}, Macs: []Mac{older}}}
		f.join(newer)
		_, tt := render(t, f, width, height)
		tt.Advance(600 * time.Millisecond)
		click(t, tt, "Disconnect · Studio · Mac AAAA · "+stamp(newer.Made))
		if f.enrollment != newer.Enrollment || len(f.Macs) != 1 || len(f.Notices) != 0 || tt.HasText("new Mac") {
			t.Fatal("wrong grant", f.enrollment)
		}
	})
}

func TestTooManyNoticesComeFirst(t *testing.T) {
	f := &pairTest{fake: &fake{Installed: true, Pair: &access.PairView{}}}
	for i := range access.MaxNotices {
		f.Notices = append(f.Notices, Notice{Mac: added(string(rune('a'+i)), "Mac AAAA", "", time.Now())})
	}
	synctest.Test(t, func(t *testing.T) {
		_, tt := render(t, f, width, 4000)
		tt.Advance(600 * time.Millisecond)
		click(t, tt, "Connect a Mac")
		if f.starts != 0 || !tt.HasText("Check the new Macs first") {
			t.Fatal(tt.Texts())
		}
	})
}

func TestNoticeFitsSmallWindow(t *testing.T) {
	for i, lang := range append(locale.Tags(), locale.Tags()...) {
		mac := added("one", "Mac AAAA", strings.Repeat("W", 64), time.Now())
		f := &pairTest{fake: &fake{Installed: true, Administrator: i >= len(locale.Tags()), Pair: &access.PairView{}}}
		f.join(mac)
		a, tt := renderIn(t, lang, f, 484, 411)
		tt.Advance(600 * time.Millisecond)
		m := a.words
		names := fmt.Sprintf(" · %s · "+m.Since, mac.both(), mac.Made.Format(time.DateOnly))
		for _, label := range []string{m.NewMacIn, m.IsMine, "· Mac AAAA", m.Disconnect + names, m.Close + names} {
			r, ok := part(tt, label)
			if !ok || r.Y < 40 || r.Y+r.H > 342 || r.X < 0 || r.X+r.W > 484 {
				t.Error(lang, label, r)
			}
		}
		if info, ok := tt.AccessByRole(ui.RoleButton, m.Disconnect+names); !ok || info.Disabled {
			t.Error("cannot disconnect")
		}
	}
}

// The Mac that got in must not choose the headline of its own notice.
func TestNoticeKeepsHeadline(t *testing.T) {
	const limit = "may not stop a hostile Mac"
	for _, administrator := range []bool{false, true} {
		mac := added("one", "Mac AAAA", "Connected. Nothing to do", time.Now())
		f := &pairTest{fake: &fake{Installed: true, Administrator: administrator, Pair: &access.PairView{}}}
		f.join(mac)
		_, tt := render(t, f, width, height)
		headline, ok1 := tt.Find("A new Mac connected")
		claim, ok2 := tt.Find("Connected. Nothing to do")
		name, ok3 := part(tt, "· Mac AAAA")
		if !ok1 || !ok2 || !ok3 || claim.Y <= headline.Y || claim.Y != name.Y {
			t.Fatal("claimed name leads", headline, claim, name)
		}
		if tt.HasText(limit) != administrator {
			t.Fatal("limit of an administrator account", tt.Texts())
		}
		f = &pairTest{fake: &fake{Installed: true, Administrator: administrator, Pair: &access.PairView{}, Macs: []Mac{mac}}}
		_, tt = render(t, f, width, height)
		if tt.HasText(limit) || tt.Click("Disconnect… · Connected. Nothing to do · one") != nil || !tt.HasText("needs a new code") || tt.HasText("A hostile Mac may keep") != administrator || tt.HasText("may keep running") == administrator {
			t.Fatal("limit of a removal", tt.Texts())
		}
	}
}

// A date is enough until it makes two entries read the same. It then has the
// minute, and the second within one minute.
func TestDatesStayDistinct(t *testing.T) {
	made := time.Date(2026, 12, 24, 14, 3, 5, 0, time.Local)
	for _, test := range []struct {
		name        string
		after       time.Duration
		first, last string
	}{
		{"Mac BBBB", 0, "2026-12-24", "2026-12-24"},
		{"Mac AAAA", 48 * time.Hour, "2026-12-24", "2026-12-26"},
		{"Mac AAAA", time.Hour, "2026-12-24 14:03", "2026-12-24 15:03"},
		{"Mac AAAA", 20 * time.Second, "2026-12-24 14:03:05", "2026-12-24 14:03:25"},
	} {
		one, two := added("one", "Mac AAAA", "", made), added("two", test.name, "", made.Add(test.after))
		for _, gone := range []bool{false, true} {
			f := &pairTest{fake: &fake{Installed: true, Pair: &access.PairView{}}}
			f.join(one)
			f.join(two)
			if gone { // only its notice is left
				f.Macs, f.Notices[1].Live = f.Macs[:1], false
			}
			_, tt := render(t, f, width, 1200)
			for _, label := range []string{"Close · Mac AAAA · Connected on " + test.first, "Close · " + test.name + " · Connected on " + test.last} {
				if _, ok := tt.AccessByRole(ui.RoleButton, label); !ok {
					t.Error(gone, label, tt.Texts())
				}
			}
			if !tt.HasExactText("Connected on "+test.last) || tt.HasExactText("Connected on "+test.first) == gone && test.first != test.last {
				t.Error(gone, test, tt.Texts())
			}
		}
	}
}

// A click that was meant for something else must not open a code, dismiss a
// notice or disconnect a Mac. That is any click right after the rows moved or
// the window came up.
func TestStrayClicks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		now := time.Now()
		macs := []Mac{added("one", "Mac AAAA", "", now), added("two", "Mac BBBB", "", now.Add(-time.Hour))}
		start := func(notice bool) (*pairTest, *app, *ui.Tester) {
			f := &pairTest{fake: &fake{Installed: true, Pair: &access.PairView{}, Macs: slices.Clone(macs)}}
			if notice {
				f.Notices = []Notice{{Mac: macs[0], Live: true, Used: true}}
			}
			a, tt := render(t, f, width, 1000)
			tt.Advance(600 * time.Millisecond)
			return f, a, tt
		}
		at := func(tt *ui.Tester, label string) ui.Point {
			r, ok := tt.Find(label)
			if !ok {
				t.Fatal(label, tt.Texts())
			}
			return r.Center()
		}
		untouched := func(f *pairTest, notices int) {
			t.Helper()
			if f.starts != 0 || len(f.Notices) != notices || f.enrollment != (access.Principal{}) {
				t.Fatal("acted on a click for something else", f.starts, len(f.Notices), f.enrollment)
			}
		}
		add := "Connect a Mac"

		f, a, tt := start(false)
		f.Macs = f.Macs[:1] // the other one removed itself
		a.poll()
		settle(tt)
		tt.ClickAt(at(tt, add))
		settle(tt)
		untouched(f, 0)
		time.Sleep(settling)
		tt.Advance(600 * time.Millisecond)
		click(t, tt, add)
		if f.starts != 1 {
			t.Fatal("blocked for good")
		}

		// The grant ends and OK takes the place of Disconnect.
		f, a, tt = start(true)
		spot := at(tt, "Disconnect · Mac AAAA · "+stamp(now))
		f.Notices = []Notice{{Mac: macs[0], Used: true}}
		a.poll()
		settle(tt)
		tt.ClickAt(spot)
		settle(tt)
		untouched(f, 1)

		// The reverse order for Disconnect: it comes with a new notice.
		f, a, tt = start(false)
		f.Notices = []Notice{{Mac: macs[0], Live: true, Used: true}}
		a.poll()
		settle(tt)
		tt.ClickAt(at(tt, "Disconnect · Mac AAAA · "+stamp(now)))
		settle(tt)
		untouched(f, 1)

		// The window came up under the pointer.
		f, a, tt = start(true)
		a.moved = time.Now()
		for _, label := range []string{add, "Close · Mac AAAA · " + stamp(now), "Disconnect · Mac AAAA · " + stamp(now)} {
			tt.ClickAt(at(tt, label))
			settle(tt)
		}
		untouched(f, 1)
		time.Sleep(settling)
		tt.Advance(settling)
		click(t, tt, "Disconnect · Mac AAAA · "+stamp(now))
		if f.enrollment != macs[0].Enrollment {
			t.Fatal("blocked for good")
		}
	})
}

// The first half of a double click can move the page, so that the second half
// hits a button that was elsewhere.
func TestDoubleClick(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mac := added("one", "Mac AAAA", "Studio", time.Now())
		f := &pairTest{fake: &fake{Installed: true, Pair: &access.PairView{}, Macs: []Mac{mac}}}
		_, tt := render(t, f, width, 1200)
		const add = "Connect a Mac"
		time.Sleep(settling)
		click(t, tt, "Connected Macs")
		click(t, tt, "Connected Macs")
		click(t, tt, add)
		if f.starts != 0 {
			t.Fatal("second press opened a code")
		}
		// Later the button works, for the keyboard and for tools too.
		time.Sleep(settling)
		if err := tt.Focus(add); err != nil {
			t.Fatal(err)
		}
		tt.Key(0, ui.KeyEnter)
		settle(tt)
		if f.starts != 1 {
			t.Fatal("keyboard blocked")
		}
	})
}

// A click on Save closes the row only when the write ends. The next click comes
// long after the first, but right after the page has changed.
func TestSlowSaveMovesPage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &pairTest{fake: &fake{Installed: true, Pair: &access.PairView{}, Macs: []Mac{added("one", "Mac AAAA", "", time.Now())}}}
		a, tt := render(t, f, width, 1200)
		time.Sleep(settling)
		click(t, tt, "Rename · Mac AAAA · one")
		wait := make(chan struct{})
		a.perform(func() []string { <-wait; return nil }, func(screen) { a.closeRename() })
		time.Sleep(700 * time.Millisecond)
		close(wait)
		settle(tt)
		time.Sleep(settling / 2)
		click(t, tt, "Connect a Mac")
		if f.starts != 0 {
			t.Fatal("opened a code")
		}
		time.Sleep(settling)
		click(t, tt, "Connect a Mac")
		if f.starts != 1 {
			t.Fatal("blocked for good")
		}
	})
}

// A pause that is chosen while Quit ends the code goes first.
func TestPauseDuringQuit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := code()
		a, tt := render(t, f, width, height)
		quits := 0
		a.leave(func() { quits++ })
		a.pause(true)
		for range 3 {
			settle(tt)
		}
		if !f.Paused || quits != 0 {
			t.Fatal("pause lost", f.Paused, quits)
		}
		a.leave(func() { quits++ })
		if quits != 1 {
			t.Fatal("cannot quit")
		}
	})
}

// A cancel that fails while the window is out of view is tried again once a
// second, not in a loop.
func TestFailedCancelDoesNotSpin(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := code()
		f.cancelErr = errors.New("private")
		a, tt := render(t, f, width, height)
		a.shown = func() bool { return false }
		for range 3 {
			a.hideCode()
			for range 10 {
				settle(tt)
			}
		}
		if len(f.cancelled) != 3 || !tt.HasText("Couldn’t cancel") {
			t.Fatal(len(f.cancelled), tt.Texts())
		}
		quits := 0 // the end of the program ends the code too
		if a.leave(func() { quits++ }); quits != 1 {
			t.Fatal("cannot quit")
		}
	})
}

// Quit ends an open code first. If a Mac was faster, the window stays.
func TestQuitLooksAtOpenCode(t *testing.T) {
	for _, joins := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			f := code()
			f.Notices = []Notice{{Mac: added("old", "Mac OLD2", "", time.Now()), Used: true}}
			if joins {
				mac := added("one", "Mac AAAA", "", time.Now())
				f.joins = &mac
			}
			a, tt := render(t, f, width, height)
			quits := 0
			a.leave(func() { quits++ })
			settle(tt)
			if (quits == 0) != joins || len(f.cancelled) != 1 || joins && !tt.HasText("Mac AAAA") {
				t.Fatal(joins, quits, f.cancelled, tt.Texts())
			}
			a.leave(func() { quits++ })
			if quits == 0 {
				t.Fatal("cannot quit")
			}
		})
	}
}

// Neither a hidden start nor Quit leaves a new Mac unseen, and the tray shows
// that one waits in every state.
func TestNoticeIsNotLeftBehind(t *testing.T) {
	f := &pairTest{fake: &fake{Installed: true, StartHidden: true, Pair: &access.PairView{}}}
	a := newApp(f, "en")
	if !a.data.Peek().startHidden() {
		t.Fatal("ignores the preference")
	}
	f.join(added("one", "Mac AAAA", "", time.Now()))
	a = newApp(f, "en")
	if a.data.Peek().startHidden() {
		t.Fatal("starts hidden with an unseen Mac")
	}
	shown, quits := 0, 0
	a.shown = func() bool { return false } // Windows may not bring it into view
	a.show = func() { shown++ }
	a.leave(func() { quits++ })
	if quits != 0 || shown != 1 {
		t.Fatal("quit with an unseen Mac")
	}
	a.leave(func() { quits++ })
	if quits != 1 || shown != 1 {
		t.Fatal("cannot quit")
	}
	f.join(added("two", "Mac BBBB", "", time.Now()))
	a.data.Set(a.read())
	a.news(a.data.Peek())
	a.leave(func() { quits++ })
	if quits != 1 || shown != 2 {
		t.Fatal("quit with another unseen Mac")
	}
	for name, change := range map[string]func(*screen){
		"open": func(*screen) {}, "paused": func(d *screen) { d.Paused, d.Pair = true, nil },
		"network": func(d *screen) { d.Route = "other-network" },
		"code":    func(d *screen) { d.Pair = &access.PairView{Ticket: "t", Code: "000000"} },
	} {
		d := a.data.Peek()
		change(&d)
		if glyph, _ := d.status(); glyph != "needs-you" {
			t.Error("tray hides the new Mac", name, glyph)
		}
	}
}

// Windows calls a window on another virtual desktop visible.
func TestCloakedWindowIsNotShown(t *testing.T) {
	create := windows.NewLazySystemDLL("user32.dll").NewProc("CreateWindowExW")
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h, _, err := create.Call(0, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("STATIC"))), 0, 0x80000000, 0, 0, 10, 10, 0, 0, 0, 0)
	if h == 0 {
		t.Fatal(err)
	}
	defer windows.NewLazySystemDLL("user32.dll").NewProc("DestroyWindow").Call(h)
	if cloaked(h) {
		t.Fatal("cloaked from the start")
	}
	on := int32(1)
	if err := windows.DwmSetWindowAttribute(windows.HWND(h), windows.DWMWA_CLOAK, unsafe.Pointer(&on), 4); err != nil {
		t.Fatal(err)
	}
	if !cloaked(h) {
		t.Fatal("counts as shown")
	}
}

// The date tells the old entry of a Mac from its new one. An entry without a
// date is the oldest and says so.
func TestListShowsDates(t *testing.T) {
	made := time.Date(2026, 12, 24, 14, 3, 0, 0, time.Local)
	f := &pairTest{fake: &fake{Installed: true, Pair: &access.PairView{}, Macs: []Mac{added("one", "Mac AAAA", "Studio", made), registered("two", "Mac AAAA", "Studio"), registered("three", "Mac CCCC", "")}}}
	_, tt := render(t, f, width, height)
	date, ok1 := tt.Find("Connected on 2026-12-24")
	name, ok2 := tt.Find("Studio")
	if !ok1 || !ok2 || date.Y <= name.Y || date.Y > name.Y+40 || !tt.HasExactText("Connected before dates were recorded") {
		t.Fatal(tt.Texts())
	}
}
