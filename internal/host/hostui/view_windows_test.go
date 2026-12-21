package hostui

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/egoist/mygo/ui"
)

type fake struct {
	State
	readErr, writeErr error
	installs          int
	revoked           string
}

func (f *fake) Snapshot() (State, error) { return f.State, f.readErr }
func (f *fake) Install() error           { f.installs++; f.Installed = true; return nil }
func (f *fake) SetPaused(paused bool) error {
	if f.writeErr == nil {
		f.Paused = paused
	}
	return f.writeErr
}
func (f *fake) SetLanguage(lang string) error { f.Language = lang; return nil }
func (f *fake) Revoke(id string) error {
	f.revoked = id
	f.Macs = slices.DeleteFunc(slices.Clone(f.Macs), func(m Mac) bool { return m.ID == id })
	return nil
}

func render(t *testing.T, f *fake, w, h float32) (*app, *ui.Tester) {
	t.Helper()
	a := newApp(f, "en")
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

func click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("click %q: %v, %v", label, err, tt.Texts())
	}
	synctest.Wait()
	tt.Frame()
}

func TestInstallationAndPause(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fake{}
		a, tt := render(t, f, width, height)
		if !tt.HasText("Unverified") || !tt.HasText("Mac connections") || f.installs != 0 {
			t.Fatal(tt.Texts())
		}
		click(t, tt, "한국어")
		if !tt.HasText("트레이에서 자동 시작") || f.installs != 0 {
			t.Fatal(tt.Texts())
		}
		click(t, tt, "설치")
		if !tt.HasText("등록된 Mac이 없습니다.") || f.installs != 1 {
			t.Fatal(tt.Texts())
		}
		click(t, tt, "일시 중지")
		if !f.Paused || !tt.HasText("접근 재개") {
			t.Fatal(tt.Texts())
		}
		click(t, tt, "English")
		menu := a.menu(a.data.Peek())
		toggle := menu.Items()[2]
		if toggle.Label != "Resume access" {
			t.Fatal(toggle.Label)
		}
		toggle.Click(toggle, nil)
		synctest.Wait()
		tt.Frame()
		if f.Paused || !tt.HasText("Pause access") {
			t.Fatal(tt.Texts())
		}
	})
}

func TestRevokeByIdentity(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fake{State: State{Installed: true, Macs: []Mac{{ID: "one", Name: "first"}, {ID: "two", Name: "second"}}}}
		_, tt := render(t, f, width, height)
		r, ok := tt.Find("Revoke… second")
		if !ok {
			t.Fatal(tt.Texts())
		}
		tt.ClickAt(r.Center())
		confirm, ok := tt.Find("Revoke")
		if !ok || !confirm.Intersect(r).Empty() {
			t.Fatal("unsafe confirmation target", r, confirm)
		}
		tt.ClickAt(r.Center())
		if f.revoked != "" || !tt.HasText("Revoke…") {
			t.Fatal(tt.Texts())
		}
		if err := tt.Focus("Revoke… second"); err != nil {
			t.Fatal(err)
		}
		tt.Key(0, ui.KeySpace)
		if !tt.Focused("Cancel second") {
			t.Fatal("focus lost")
		}
		tt.Key(0, ui.KeySpace)
		click(t, tt, "Revoke… second")
		click(t, tt, "Revoke")
		if f.revoked != "two" || !tt.HasText("first") || tt.HasText("second") {
			t.Fatal(tt.Texts())
		}
	})
}

func TestErrors(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fake{State: State{Installed: true}, readErr: errors.New("private path")}
		a, tt := render(t, f, width, height)
		if tt.HasText("private") || tt.HasText("Pause access") || tt.HasText("Install") || !tt.HasText("Changes blocked") {
			t.Fatal(tt.Texts())
		}
		f.writeErr = f.readErr
		f.readErr = nil
		click(t, tt, "Refresh")
		click(t, tt, "Pause access")
		if !tt.HasText("Could not apply") || tt.HasText("private") || a.data.Peek().Paused {
			t.Fatal(tt.Texts())
		}
	})
}

func TestFooterAndLongNames(t *testing.T) {
	for _, lang := range []string{"ko", "en"} {
		f := &fake{State: State{Language: lang, RDPEnabled: true}}
		a, tt := render(t, f, 500, 420)
		check := func(name string) ui.Rect {
			t.Helper()
			r, ok := tt.Find(name)
			if !ok || r.X < 0 || r.X+r.W > 500 || r.Y < 0 || r.Y+r.H > 420 || r.H < 32 {
				t.Fatal(name, r)
			}
			return r
		}
		d := a.data.Peek()
		check(d.t("설치", "Install"))
		check(d.t("English", "한국어"))
		d.Installed = true
		d.Macs = []Mac{{ID: "one", Name: strings.Repeat("기기", 100)}}
		a.data.Set(d)
		tt.Frame()
		fixed := check(d.toggle())
		tt.Scroll(ui.Point{X: 100, Y: 205}, 0, 1000)
		tt.Advance(400 * time.Millisecond)
		if check(d.toggle()) != fixed {
			t.Fatal("footer moved")
		}
	}
}

func TestPauseTwiceAndDelayedSnapshot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fake{State: State{Installed: true}}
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
		synctest.Wait()
		tt.Frame()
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
		f := &fake{State: State{Installed: true}}
		a, tt := render(t, f, width, height)
		wait := make(chan struct{})
		a.apply(func() error { <-wait; return nil })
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
		synctest.Wait()
		tt.Frame()
		if tt.HasText("Working…") {
			t.Fatal("stale indicator")
		}
	})
}

func TestCheckRowsFit(t *testing.T) {
	for _, lang := range []string{"en", "ko"} {
		f := &fake{State: State{Language: lang, Installed: true, Paused: true, Macs: []Mac{{ID: "lab-01", Name: "studio-mac"}, {ID: "lab-02", Name: "work-mac"}}}}
		a, tt := render(t, f, width, height)
		d := a.data.Peek()
		rdp, ok := tt.Find(d.t("원격 데스크톱 (RDP 호스트)", "Remote Desktop (RDP host)"))
		if !ok {
			t.Fatal("missing RDP check")
		}
		footer, ok := tt.Find(d.toggle())
		if !ok || rdp.Y+rdp.H+24 > footer.Y {
			t.Fatal("RDP clipped by footer", rdp, footer)
		}
	}
}
