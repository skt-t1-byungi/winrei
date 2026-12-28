package hostui

import (
	"errors"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"unsafe"

	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"golang.org/x/sys/windows"
)

func added(id, name, label string, made time.Time) Mac {
	m := registered(id, name, label)
	m.Made = made
	return m
}

func stamp(t time.Time) string { return t.Local().Format("2006-01-02 15:04") }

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
		if opened != 1 || !tt.HasText("Check the new Mac") || !tt.HasText("Connecting") || tt.HasExactText("Connected") || !tt.HasText("Programs it already started may keep running") {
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
		if !tt.HasExactText("Connected") || tt.HasText("Connecting") || opened != 1 {
			t.Fatal(opened, tt.Texts())
		}
		f.Macs, f.Notices = nil, []Notice{{Mac: mac, Used: true}}
		sync()
		if tt.HasExactText("Connected") || !tt.HasText("This Mac’s access was removed.") || tt.HasText("without being used") || slices.ContainsFunc(tt.Texts(), func(s string) bool { return strings.HasPrefix(s, "Disconnect ·") }) {
			t.Fatal(tt.Texts())
		}
		f.Notices = []Notice{{Mac: mac}}
		sync()
		if !tt.HasText("without being used") || !tt.HasText("Earlier registrations stay") || tt.HasText("Connect it again") || tt.HasText("pair again") || opened != 1 {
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
		if opened != 0 || !tt.HasExactText("Connected") || !a.told[first.Enrollment] {
			t.Fatal(opened, tt.Texts())
		}
		click(t, tt, "Connect a new Mac")
		if !tt.HasText("000 000") || !tt.HasText("haven’t confirmed yet: 1") || len(f.Notices) != 1 {
			t.Fatal("another code took the notice away", tt.Texts())
		}
		time.Sleep(settling)
		f.join(second)
		a.poll()
		settle(tt)
		if opened != 1 || !tt.HasText("Mac AAAA") || !tt.HasText("Mac BBBB") {
			t.Fatal(opened, tt.Texts())
		}
		ok := "OK · Mac AAAA · " + stamp(first.Made)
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
		held := slices.Clone(f.Notices)
		f.Notices = held
		a.apply(a.data.Peek().words.DismissFailure, func() error { return f.writeErr })
		settle(tt)
		if !tt.HasText("Couldn’t close this notice") || !tt.HasText("Mac BBBB") || tt.HasText("private") {
			t.Fatal(tt.Texts())
		}
	})
}

// Two grants of one Mac look the same. The button acts on the one it is on.
func TestNoticeDisconnectsExactGrant(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		now := time.Now()
		older, newer := added("one", "Mac AAAA", "Studio", now.Add(-time.Hour)), added("two", "Mac AAAA", "Studio", now)
		newer.Waiting = now.Add(time.Minute) // before its first sign-in too
		f := &pairTest{fake: &fake{Installed: true, Pair: &access.PairView{}, Macs: []Mac{older}}}
		f.join(newer)
		_, tt := render(t, f, width, height)
		tt.Advance(600 * time.Millisecond)
		click(t, tt, "Disconnect · Mac AAAA · "+stamp(newer.Made))
		if tt.HasText("may keep running") || f.enrollment != newer.Enrollment || len(f.Macs) != 1 || len(f.Notices) != 0 || tt.HasText("Check the new Mac") {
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
		click(t, tt, "Connect a new Mac")
		if f.starts != 0 || !tt.HasText("Check the new Macs above") {
			t.Fatal(tt.Texts())
		}
	})
}

func TestNoticeFitsSmallWindow(t *testing.T) {
	for i, lang := range []string{"en", "ko", "en", "ko"} {
		mac := added("one", "Mac AAAA", strings.Repeat("W", 64), time.Now())
		f := &pairTest{fake: &fake{Installed: true, Administrator: i > 1, Language: lang, Pair: &access.PairView{}}}
		f.join(mac)
		a, tt := render(t, f, 484, 411)
		tt.Advance(600 * time.Millisecond)
		m := a.data.Peek().words
		for _, label := range []string{m.Connected, m.Disconnect + " · Mac AAAA · " + stamp(mac.Made), m.Dismiss + " · Mac AAAA · " + stamp(mac.Made)} {
			r, ok := tt.Find(label)
			if !ok || r.Y < 40 || r.Y+r.H > 342 || r.X < 0 || r.X+r.W > 484 {
				t.Error(lang, label, r)
			}
		}
		if info, ok := tt.AccessByRole(ui.RoleButton, m.Disconnect+" · Mac AAAA · "+stamp(mac.Made)); !ok || info.Disabled {
			t.Error("cannot disconnect")
		}
	}
}

// The Mac that got in must not choose the headline of its own notice. Its user
// was told the generated name.
func TestNoticeKeepsGeneratedName(t *testing.T) {
	const limit = "a hostile Mac can get around this"
	for _, administrator := range []bool{false, true} {
		// Next to Revoke in the list too.
		mac := added("one", "Mac AAAA", "Connected. Nothing to do", time.Now())
		f := &pairTest{fake: &fake{Installed: true, Administrator: administrator, Pair: &access.PairView{}}}
		f.join(mac)
		_, tt := render(t, f, width, height)
		name, ok1 := tt.Find("Mac AAAA")
		own, ok2 := tt.Find("Name sent by the Mac: Connected. Nothing to do")
		row, ok3 := tt.Find("Connected. Nothing to do") // in the list, further down
		if !ok1 || !ok2 || !ok3 || own.Y <= name.Y || row.Y <= own.Y || !tt.HasText("Disconnect · Mac AAAA · ") {
			t.Fatal("claimed name leads", name, own, row)
		}
		if tt.HasText("a hostile Mac can get around this") != administrator {
			t.Fatal("limit of an administrator account", tt.Texts())
		}
		f = &pairTest{fake: &fake{Installed: true, Administrator: administrator, Pair: &access.PairView{}, Macs: []Mac{mac}}}
		_, tt = render(t, f, width, height)
		if tt.HasText(limit) || tt.Click("Revoke… · Connected. Nothing to do · one") != nil || tt.HasText(limit) != administrator || !tt.HasText("may keep running") {
			t.Fatal("limit of a removal", tt.Texts())
		}
	}
}

// Two grants within a minute need more than the minute to tell them apart.
func TestDatesStayDistinct(t *testing.T) {
	made := time.Date(2026, 12, 24, 14, 3, 5, 0, time.Local)
	one, two := added("one", "Mac AAAA", "", made), added("two", "Mac AAAA", "", made.Add(20*time.Second))
	for _, gone := range []bool{false, true} {
		f := &pairTest{fake: &fake{Installed: true, Pair: &access.PairView{}}}
		f.join(one)
		f.join(two)
		if gone { // only its notice is left
			f.Macs, f.Notices[1].Live = f.Macs[:1], false
		}
		_, tt := render(t, f, width, 1200)
		if !tt.HasExactText("2026-12-24 14:03:05") || !tt.HasExactText("2026-12-24 14:03:25") || tt.HasExactText("2026-12-24 14:03") {
			t.Fatal(gone, tt.Texts())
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
		add := "Connect a new Mac"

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
		for _, label := range []string{add, "OK · Mac AAAA · " + stamp(now), "Disconnect · Mac AAAA · " + stamp(now)} {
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

// The first half of a double click can close something above a button, so
// that the second half hits that button.
func TestDoubleClick(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		now := time.Now()
		first, last := added("one", "Mac AAAA", "Studio", now), added("two", "Mac BBBB", "", now.Add(-time.Hour))
		first.Alias = "Desk"
		f := &pairTest{fake: &fake{Installed: true, Pair: &access.PairView{}, Macs: []Mac{first, last}}}
		_, tt := render(t, f, width, 1200)
		add := "Connect a new Mac"
		within := func(label string, p ui.Point) bool {
			r, ok := tt.Find(label)
			return ok && p.Y >= r.Y && p.Y < r.Y+r.H
		}
		hits := 0
		for offset := float32(1); offset < 36; offset += 2 {
			time.Sleep(settling)
			click(t, tt, "Details · Desk · one")
			time.Sleep(settling)
			r, ok := tt.Find("Details · Mac BBBB · two")
			if !ok {
				t.Fatal(tt.Texts())
			}
			p := ui.Point{X: r.Center().X, Y: r.Y + offset}
			tt.ClickAt(p) // closes the upper details
			if within(add, p) {
				hits++
			}
			tt.ClickAt(p)
			settle(tt)
			if f.starts != 0 {
				t.Fatal("double click opened a code", offset)
			}
			for _, label := range []string{"Close · Mac BBBB · two", "Close · Desk · one"} {
				if _, open := tt.Find(label); open {
					time.Sleep(settling)
					click(t, tt, label)
				}
			}
		}
		if hits == 0 {
			t.Fatal("never hit the button") // the layout has changed
		}
		// The same after a press on anything else.
		time.Sleep(settling)
		click(t, tt, "Registered Macs")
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

// A click on Save closes the details only when the write ends. The next click
// comes long after the first, but right after the page has moved.
func TestSlowSaveMovesPage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &pairTest{fake: &fake{Installed: true, Pair: &access.PairView{}, Macs: []Mac{added("one", "Mac AAAA", "", time.Now())}}}
		a, tt := render(t, f, width, 1200)
		time.Sleep(settling)
		click(t, tt, "Details · Mac AAAA · one")
		wait := make(chan struct{})
		a.perform("", func() error { <-wait; return nil }, func(screen) { a.opened.Set("") })
		time.Sleep(700 * time.Millisecond)
		close(wait)
		settle(tt)
		time.Sleep(settling / 2)
		click(t, tt, "Connect a new Mac")
		if f.starts != 0 {
			t.Fatal("opened a code")
		}
		time.Sleep(settling)
		click(t, tt, "Connect a new Mac")
		if f.starts != 1 {
			t.Fatal("blocked for good")
		}
	})
}

// A pause that is chosen while Quit ends the code goes first.
func TestPauseDuringQuit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := code("en")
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
		f := code("en")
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
			f := code("en")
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
	a.data.Set(a.read(""))
	a.news(a.data.Peek())
	a.leave(func() { quits++ })
	if quits != 1 || shown != 2 {
		t.Fatal("quit with another unseen Mac")
	}
	for name, change := range map[string]func(*screen){
		"open": func(*screen) {}, "paused": func(d *screen) { d.Paused, d.Pair = true, nil },
		"code": func(d *screen) { d.Pair = &access.PairView{Ticket: "t", Code: "000000"} },
	} {
		d := a.data.Peek()
		change(&d)
		if glyph, _, _ := d.status(); glyph != "needs-you" {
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
	synctest.Test(t, func(t *testing.T) {
		made := time.Date(2026, 12, 24, 14, 3, 0, 0, time.Local)
		f := &pairTest{fake: &fake{Installed: true, Pair: &access.PairView{}, Macs: []Mac{added("one", "Mac AAAA", "Studio", made), registered("two", "Mac AAAA", "Studio"), registered("three", "Mac CCCC", "")}}}
		_, tt := render(t, f, width, height)
		date, ok1 := tt.Find("2026-12-24 14:03")
		first, ok2 := tt.Find("Mac AAAA")
		if !ok1 || !ok2 || date.Y != first.Y || !tt.HasExactText("Added before dates were recorded") {
			t.Fatal(tt.Texts())
		}
		if tt.HasText("may keep running") {
			t.Fatal("shown without need")
		}
		click(t, tt, "Revoke… · Studio · one")
		if !tt.HasText("Programs it already started may keep running") {
			t.Fatal("revoking hides its limit", tt.Texts())
		}
	})
}
