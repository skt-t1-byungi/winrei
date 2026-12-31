package hostui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/locale"
)

type fake struct {
	State
	readErr, writeErr error
	installs          int
	revoked           string
	enrollment        access.Principal
}

func (f *fake) Snapshot() (State, error) { return f.State, f.readErr }

func (f *fake) Install() error {
	f.installs++
	if f.writeErr == nil {
		f.Installed = true
	}
	return f.writeErr
}

func (f *fake) SetPaused(paused bool) error {
	if f.writeErr == nil {
		f.Paused = paused
	}
	return f.writeErr
}

func (f *fake) Revoke(mac Mac) error {
	id := mac.ID
	f.revoked = id
	f.enrollment = mac.Enrollment
	f.Macs = slices.DeleteFunc(slices.Clone(f.Macs), func(m Mac) bool { return m.ID == id })
	return nil
}

func render(t *testing.T, f Backend, w, h float32) (*app, *ui.Tester) {
	t.Helper()
	return renderIn(t, "en", f, w, h)
}

func renderIn(t *testing.T, lang string, f Backend, w, h float32) (*app, *ui.Tester) {
	t.Helper()
	a := newApp(f, lang)
	a.quit = func() { t.Error("unexpected quit") }
	a.show = func() {}
	a.updateTray = func() {}
	tt := ui.NewTester(func() {
		a.post = ui.Current().Post
		a.view()
	}, w, h)
	t.Cleanup(func() {
		defer tt.Close()
		if len(tt.Untracked())+len(tt.StaticEffects()) != 0 {
			t.Fatalf("invalid bindings %v %v", tt.Untracked(), tt.StaticEffects())
		}
	})
	return a, tt
}

func settle(tt *ui.Tester) {
	synctest.Wait()
	tt.Frame()
}

func click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("click %q: %v, %v", label, err, tt.Texts())
	}
	settle(tt)
}

func TestInstallationAndPause(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fake{}
		a, tt := render(t, f, width, height)
		if f.installs != 0 || !tt.HasText("Install for") {
			t.Fatal(tt.Texts())
		}
		click(t, tt, "Install")
		if !tt.HasText("Installation complete") || !tt.HasText("WinRei Host is running") || tt.HasText("Pause access") {
			t.Fatal(tt.Texts())
		}
		tt.Advance(550 * time.Millisecond)
		click(t, tt, "Open WinRei Host")
		// This preview has no service, so no Mac can connect to it.
		if !tt.HasText("No Mac is connected yet.") || !tt.HasText("Mac connections are unavailable in this preview") || tt.HasText("Connect a Mac") || f.installs != 1 {
			t.Fatal(tt.Texts())
		}
		tt.Advance(550 * time.Millisecond)
		click(t, tt, "Pause access")
		if !f.Paused || !tt.HasText("Resume access") {
			t.Fatal(tt.Texts())
		}
		toggle := a.menu(a.data.Peek()).Items()[2]
		if toggle.Label != "Resume access" {
			t.Fatal(toggle.Label)
		}
		toggle.Click(toggle, nil)
		settle(tt)
		if f.Paused || !tt.HasText("Pause access") {
			t.Fatal(tt.Texts())
		}
	})
}

func TestDisconnectByIdentity(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &pairTest{fake: &fake{Installed: true, Pair: &access.PairView{}, Macs: []Mac{registered("one", "first", ""), registered("two", "second", "")}}}
		_, tt := render(t, f, width, height)
		rename, ok1 := tt.Find("Rename · second · two")
		r, ok2 := tt.Find("Disconnect… · second · two")
		if !ok1 || !ok2 {
			t.Fatal(tt.Texts())
		}
		tt.ClickAt(r.Center())
		confirm, ok := tt.Find("Disconnect · second · two")
		if !ok || !confirm.Intersect(r).Empty() || confirm.Intersect(rename).Empty() || tt.HasText("Rename · second") {
			t.Fatal("unsafe confirmation target", r, rename, confirm)
		}
		if cancel, ok := tt.Find("Cancel · second · two"); !ok || cancel != r {
			t.Fatal("the clicked place must take it back", r, cancel)
		}
		tt.ClickAt(r.Center()) // the second half of a double click
		if f.revoked != "" || !tt.HasText("Disconnect… · second · two") {
			t.Fatal(tt.Texts())
		}
		if err := tt.Focus("Disconnect… · second · two"); err != nil {
			t.Fatal(err)
		}
		tt.Key(0, ui.KeySpace)
		if !tt.Focused("Cancel · second · two") {
			t.Fatal("focus lost")
		}
		tt.Key(0, ui.KeyEscape)
		if !tt.Focused("Disconnect… · second · two") || f.revoked != "" {
			t.Fatal("Escape didn't return to the selected Mac")
		}
		click(t, tt, "Disconnect… · second · two")
		click(t, tt, "Disconnect · second · two")
		if f.revoked != "two" || f.enrollment.Generation != "g-two" || !tt.HasText("first") || tt.HasText("second") {
			t.Fatal(tt.Texts())
		}
	})
}

func TestErrors(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fake{Installed: true, readErr: errors.New("private path")}
		a, tt := render(t, f, width, height)
		if tt.HasText("private") || tt.HasText("Pause access") || tt.HasText("Install") || !tt.HasText("Couldn’t read the status") {
			t.Fatal(tt.Texts())
		}
		f.writeErr = f.readErr
		f.readErr = nil
		click(t, tt, "Try again")
		if button, ok := tt.AccessByRole(ui.RoleButton, "Pause access"); !ok || !button.Disabled {
			t.Fatal("unguarded action after recovery")
		}
		tt.Advance(550 * time.Millisecond)
		click(t, tt, "Pause access")
		if !tt.HasText("Couldn’t pause access") || tt.HasText("private") || a.data.Peek().Paused {
			t.Fatal(tt.Texts())
		}
	})
}

// A pause that failed leaves this PC open. The page says so first and offers
// the pause again.
func TestFailedPause(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &pairTest{fake: &fake{Installed: true, Pair: &access.PairView{}, writeErr: errors.New("private")}}
		for i := range 12 {
			f.Macs = append(f.Macs, registered(fmt.Sprint(i), fmt.Sprint("Mac ", i), ""))
		}
		_, tt := render(t, f, 484, 411)
		tt.Scroll(ui.Point{X: 100, Y: 205}, 0, 2000)
		tt.Advance(400 * time.Millisecond)
		click(t, tt, "Pause access")
		tt.Frame()
		r, ok := tt.Find("Couldn’t pause access")
		if !ok || r.Y < 40 || r.Y+r.H > 342 || !tt.HasText("Connected Macs can still use this PC.") {
			t.Fatal("out of view", r, tt.Texts())
		}
		f.writeErr = nil
		click(t, tt, "Try again")
		if !f.Paused || tt.HasText("Couldn’t pause access") {
			t.Fatal(tt.Texts())
		}
	})
}

func TestFooterAndLongNames(t *testing.T) {
	for _, lang := range locale.Tags() {
		f := &pairTest{fake: &fake{Pair: &access.PairView{}}}
		a, tt := renderIn(t, lang, f, 484, 411)
		check := func(name string) ui.Rect {
			t.Helper()
			r, ok := tt.Find(name)
			if !ok || r.X < 0 || r.X+r.W > 484 || r.Y < 0 || r.Y+r.H > 411 || r.H < 32 {
				t.Fatal(name, r)
			}
			return r
		}
		d := a.data.Peek()
		check(d.words.Install)
		check(d.words.Cancel)
		d.Macs = []Mac{{ID: "one", Name: strings.Repeat("기기", 100)}}
		// A code that ended without a Mac makes connecting the next step.
		d.Installed, d.Pair = true, &access.PairView{Expired: true}
		a.data.Set(d)
		tt.Frame()
		fixed := check(d.toggle())
		if next := check(d.words.ConnectMac); next.Y != fixed.Y || next.Intersect(fixed).W > 0 {
			t.Fatal("buttons", next, fixed)
		}
		// Otherwise it is the last row of the list, which scrolls.
		d.Pair = &access.PairView{}
		a.data.Set(d)
		tt.Frame()
		fixed = check(d.toggle())
		tt.Scroll(ui.Point{X: 100, Y: 205}, 0, 1000)
		tt.Advance(400 * time.Millisecond)
		if check(d.toggle()) != fixed {
			t.Fatal("footer moved")
		}
		if row := check(d.words.ConnectMac); row.Y+row.H > fixed.Y {
			t.Fatal("row under the footer", row, fixed)
		}
	}
}

func TestPauseTwiceAndDelayedSnapshot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fake{Installed: true}
		a, tt := render(t, f, width, height)
		// Hold an old poll until after the user's action completes.
		post := a.post
		var stale func()
		a.post = func(fn func()) { stale = fn }
		a.poll()
		synctest.Wait()
		a.post = post
		r, ok := tt.Find("Pause access")
		if !ok {
			t.Fatal("missing Pause")
		}
		click(t, tt, "Pause access")
		post(stale)
		tt.Frame()
		tt.ClickAt(r.Center())
		settle(tt)
		if !f.Paused || !tt.HasText("Resume access") {
			t.Fatal("unintended resume or stale status")
		}
		tt.Advance(550 * time.Millisecond)
		click(t, tt, "Resume access")
		if f.Paused || tt.HasText("Working…") {
			t.Fatal(tt.Texts())
		}
	})
}

func TestProgressOnlyDuringSlowAction(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fake{Installed: true}
		a, tt := render(t, f, width, height)
		wait := make(chan struct{})
		a.apply("test", func() error { <-wait; return nil })
		tt.Frame()
		tt.Advance(160 * time.Millisecond)
		if tt.HasText("Working…") {
			t.Fatal("early indicator")
		}
		tt.Advance(250 * time.Millisecond)
		if !tt.HasText("Working…") {
			t.Fatal(tt.Texts())
		}
		close(wait)
		settle(tt)
		if tt.HasText("Working…") {
			t.Fatal("stale indicator")
		}
	})
}

func TestRetryCannotAuthorizeNextAction(t *testing.T) {
	for _, installed := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			f := &fake{Installed: installed, Paused: installed, readErr: errors.New("unavailable")}
			_, tt := render(t, f, 484, 411)
			retry, ok := tt.Find("Try again")
			if !ok {
				t.Fatal(tt.Texts())
			}
			f.readErr = nil
			click(t, tt, "Try again")
			tt.ClickAt(retry.Center())
			settle(tt)
			if f.installs != 0 || f.Paused != installed || tt.HasText("Try again") {
				t.Fatal("second click", tt.Texts())
			}
		})
	}
}

func TestScrollAndTabAtScale(t *testing.T) {
	for _, lang := range locale.Tags() {
		for _, scale := range []float32{1, 1.5, 2.25} {
			f := &pairTest{fake: &fake{Installed: true, Pair: &access.PairView{}}}
			for i := range 6 {
				f.Macs = append(f.Macs, registered(fmt.Sprintf("lab-%d", i), fmt.Sprint("Mac ", i), strings.Repeat("mac", 20)))
			}
			a, tt := renderIn(t, lang, f, 484, 411)
			tt.SetScale(scale)
			tt.SetPreferences(ui.Preferences{TextScale: scale})
			m := a.data.Peek().words
			last := fmt.Sprintf("%s… · %s · lab-5", m.Disconnect, f.Macs[5].title())
			assertVisible := func(method string) {
				t.Helper()
				tt.Advance(400 * time.Millisecond)
				row, ok := tt.Find(last)
				footer, exists := tt.Find(m.Pause)
				if !ok || !exists || row.Y < 40 || row.Y+row.H+16 > footer.Y || footer.Y+footer.H > 411 {
					t.Fatal(lang, scale, method, row, footer)
				}
			}
			if err := tt.Focus(fmt.Sprintf("%s · %s · lab-5", m.Rename, f.Macs[5].title())); err != nil {
				t.Fatal(err)
			}
			tt.Key(0, ui.KeyTab)
			if !tt.Focused(last) {
				t.Fatal("Tab missed the last button")
			}
			assertVisible("Tab")
			tt.Scroll(ui.Point{X: 100, Y: 205}, 0, -2000)
			tt.Advance(400 * time.Millisecond)
			tt.Scroll(ui.Point{X: 100, Y: 205}, 0, 2000)
			assertVisible("wheel")
		}
	}
}

func TestCompletion(t *testing.T) {
	for _, lang := range locale.Tags() {
		synctest.Test(t, func(t *testing.T) {
			f := &fake{}
			a, tt := renderIn(t, lang, f, width-16, setupHeight-9)
			m := a.data.Peek().words
			hidden := false
			a.hide = func() { hidden = true }
			button, ok := tt.Find(m.Install)
			if !ok {
				t.Fatal(tt.Texts())
			}
			click(t, tt, m.Install)
			tt.ClickAt(button.Center())
			if !tt.HasText(m.Completed) || !tt.HasText(m.TrayHint) || tt.HasText(m.Preview) || hidden || f.Paused {
				t.Fatal(tt.Texts())
			}
			tt.Advance(550 * time.Millisecond)
			click(t, tt, m.Done)
			if !hidden {
				t.Fatal("Done should hide to tray")
			}
			click(t, tt, m.Open)
			if !tt.HasText(m.ThisPC) || !tt.HasText(m.NoMacs) {
				t.Fatal(tt.Texts())
			}
		})
	}
}

func TestInstallFailureAndPausedReinstall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fake{writeErr: errors.New("private installation error")}
		a, tt := render(t, f, width, setupHeight)
		m := a.data.Peek().words
		click(t, tt, m.Install)
		if tt.HasText(m.Completed) || !tt.HasText(m.InstallFailure) || tt.HasText("private") {
			t.Fatal(tt.Texts())
		}
		f.writeErr = nil
		f.Paused = true
		click(t, tt, m.Install)
		if !tt.HasText(m.Completed) || !tt.HasText(m.ResumeHint) || tt.HasText(m.Done) || tt.HasText(m.TrayHint) || tt.HasText(m.InstallFailure) {
			t.Fatal(tt.Texts())
		}
		tt.Advance(550 * time.Millisecond)
		button, ok := tt.Find(m.Open)
		if !ok {
			t.Fatal(tt.Texts())
		}
		click(t, tt, m.Open)
		tt.ClickAt(button.Center())
		settle(tt)
		if !f.Paused || !tt.HasText(m.Resume) {
			t.Fatal(tt.Texts())
		}
	})
}

func TestTrayPauseDuringWrite(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fake{Installed: true}
		a, tt := render(t, f, width, height)
		wait := make(chan struct{})
		a.apply("Save failed", func() error { <-wait; return errors.New("private") })
		toggle := a.menu(a.data.Peek()).Items()[2]
		toggle.Click(toggle, nil)
		close(wait)
		for range 2 {
			settle(tt)
		}
		if !tt.HasText("Save failed") {
			t.Fatal("lost earlier write failure", tt.Texts())
		}
		if !f.Paused || !tt.HasText("Resume access") {
			t.Fatal("tray pause dropped", tt.Texts())
		}
	})
}

type repairFake struct {
	*fake
	err error
}

func (f repairFake) Repair() error {
	if f.err == nil {
		f.Repairable, f.Installed = false, true
	}
	return f.err
}

func TestRepairOnly(t *testing.T) {
	for _, err := range []error{nil, errors.New("private")} {
		synctest.Test(t, func(t *testing.T) {
			f := repairFake{&fake{Repairable: true}, err}
			_, tt := render(t, f, width, setupHeight)
			if !tt.HasText("Repair WinRei Host") || tt.HasText("Install WinRei Host") {
				t.Fatal(tt.Texts())
			}
			click(t, tt, "Repair")
			if tt.HasText("This PC") != (err == nil) || tt.HasText("Repair failed") != (err != nil) || tt.HasText("private") || f.installs != 0 {
				t.Fatal(tt.Texts())
			}
		})
	}
}

func TestSmallSetupShowsScopeBeforeApproval(t *testing.T) {
	for _, lang := range locale.Tags() {
		a, tt := renderIn(t, lang, &fake{}, 484, 411)
		m := a.data.Peek().words
		for _, scale := range []float32{1, 1.5} {
			tt.SetScale(scale)
			tt.Frame()
			install, ok := tt.Find(m.Install)
			if !ok {
				t.Fatal(tt.Texts())
			}
			for _, label := range []string{m.SetupDetail, m.Scope, m.Startup, m.Preview} {
				r, ok := tt.Find(label)
				if !ok || r.Y < 40 || r.Y+r.H > install.Y-16 || r.X+r.W > 484 {
					t.Fatal(lang, scale, label, r, install)
				}
			}
		}
	}
}

func TestTaskHeights(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fake{}
		a, tt := render(t, f, width, setupHeight)
		var sizes []int
		a.fitHeight = func(h int) { sizes = append(sizes, h) }
		click(t, tt, "Install")
		tt.Advance(600 * time.Millisecond)
		click(t, tt, "Open WinRei Host")
		if !slices.Equal(sizes, []int{420, height}) {
			t.Fatal(sizes)
		}
	})
}

// The window, the icon and its menu tell the same state. Its icon has an
// exclamation mark only if somebody has to act.
func TestStatus(t *testing.T) {
	macs := []Mac{{ID: "one", Name: "Mac AAAA"}}
	open := &access.PairView{}
	for name, test := range map[string]struct {
		state         State
		glyph, says   string
		pause, opens  bool // the buttons
		title, detail string
	}{
		"open":                   {State{Pair: open, Macs: macs}, "normal", "Available", true, true, "", ""},
		"open, no Mac":           {State{Pair: open}, "normal", "Available", true, true, "", ""},
		"before the service":     {State{Macs: macs}, "normal", "Available", true, false, "", ""},
		"after the installation": {State{Paused: true}, "paused", "Paused", false, true, "", ""},
		"paused":                 {State{Paused: true, Macs: macs}, "paused", "Paused", true, false, "", ""},
		"port":                   {State{Route: "port-conflict", Pair: open, Macs: macs}, "needs-you", "Unreachable", true, false, "Another program", "49731"},
		"port, new":              {State{Route: "port-conflict", Paused: true}, "needs-you", "Unreachable", false, false, "Another program", "49731"},
		"port, paused":           {State{Route: "port-conflict", Paused: true, Macs: macs}, "paused", "Paused", true, false, "", ""},
		"network":                {State{Route: "other-network", Macs: macs}, "offline", "Unreachable", true, false, "network from setup", "Switch back"},
		"route":                  {State{Route: "failed", Macs: macs}, "offline", "Unreachable", true, false, "isn’t available", "keeps trying"},
		"ready":                  {State{Route: "listening", Pair: open, Macs: macs}, "normal", "Available", true, true, "", ""},
		"new Mac, network":       {State{Route: "other-network", Macs: macs, Notices: []Notice{{Mac: macs[0], Live: true}}}, "needs-you", "Unreachable", true, false, "network from setup", ""},
	} {
		t.Run(name, func(t *testing.T) {
			f := &pairTest{fake: &fake{State: test.state}}
			f.Installed, f.Name = true, "STUDIO-PC"
			a, tt := render(t, f, width, 900)
			d := a.data.Peek()
			glyph, says := d.status()
			if glyph != test.glyph || says != test.says || !tt.HasExactText(test.says) || !tt.HasExactText("STUDIO-PC") {
				t.Error(glyph, says, tt.Texts())
			}
			toggle, opens := d.words.Pause, d.words.ConnectMac
			if d.Paused {
				toggle = d.words.Resume
			}
			if tt.HasExactText(toggle) != test.pause || tt.HasExactText(opens) != test.opens {
				t.Error("buttons", tt.Texts())
			}
			if title, _ := d.trouble(); test.title == "" && title != "" && tt.HasText(title) || !tt.HasText(test.title) || !tt.HasText(test.detail) {
				t.Error("problem", tt.Texts())
			}
			items := a.menu(d).Items()
			if items[0].Label != "WinRei Host · "+says || !items[0].Disabled {
				t.Error(items[0].Label)
			}
			if found := slices.ContainsFunc(items, func(i *mygo.MenuItem) bool { return i.Label == toggle }); found != test.pause {
				t.Error("menu item", toggle, found)
			}
			if want := map[bool]string{false: d.words.Open, true: d.words.Check}[len(d.Notices) > 0]; items[1].Label != want {
				t.Error(items[1].Label)
			}
		})
	}
	for _, d := range []State{{}, {Repairable: true}} {
		a := newApp(repairFake{&fake{State: d}, nil}, "en")
		if items := a.menu(a.data.Peek()).Items(); len(items) != 4 {
			t.Error("access before the installation", len(items))
		}
	}
}
