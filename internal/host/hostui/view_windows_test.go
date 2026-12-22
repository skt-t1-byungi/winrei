package hostui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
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

func (f *fake) SetLanguage(lang string) error {
	if f.writeErr == nil {
		f.Language = lang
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
		if tt.HasText("Connection untested") || tt.HasText("PowerShell") || tt.HasText("Refresh") || !tt.HasText("Mac connections") || f.installs != 0 {
			t.Fatal(tt.Texts())
		}
		click(t, tt, "Display language")
		click(t, tt, "한국어")
		if !tt.HasText("알림 영역에서 자동 시작") || f.installs != 0 {
			t.Fatal(tt.Texts())
		}
		click(t, tt, "설치")
		if !tt.HasText("설치 완료") || !tt.HasText("WinRei Host가 실행 중입니다") || tt.HasText("PowerShell") || tt.HasText("일시 중지") {
			t.Fatal(tt.Texts())
		}
		tt.Advance(550 * time.Millisecond)
		click(t, tt, "설정 열기")
		if !tt.HasText("등록된 Mac이 없습니다.") || tt.HasText("Git") || f.installs != 1 {
			t.Fatal(tt.Texts())
		}
		tt.Advance(550 * time.Millisecond)
		click(t, tt, "일시 중지")
		if !f.Paused || !tt.HasText("접근 재개") {
			t.Fatal(tt.Texts())
		}
		click(t, tt, "표시 언어")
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
		f := &fake{State: State{Installed: true, Macs: []Mac{{ID: "one", Name: "first"}, {ID: "two", Name: "second", Enrollment: access.Principal{Mac: "two", Generation: "displayed"}}}}}
		_, tt := render(t, f, width, height)
		r, ok := tt.Find("Revoke… · second · two")
		if !ok {
			t.Fatal(tt.Texts())
		}
		tt.ClickAt(r.Center())
		confirm, ok := tt.Find("Revoke · second · two")
		if !ok || !confirm.Intersect(r).Empty() {
			t.Fatal("unsafe confirmation target", r, confirm)
		}
		tt.ClickAt(r.Center())
		if f.revoked != "" || !tt.HasText("Revoke…") {
			t.Fatal(tt.Texts())
		}
		if err := tt.Focus("Revoke… · second · two"); err != nil {
			t.Fatal(err)
		}
		tt.Key(0, ui.KeySpace)
		if !tt.Focused("Cancel · second · two") {
			t.Fatal("focus lost")
		}
		tt.Key(0, ui.KeyEscape)
		if !tt.Focused("Revoke… · second · two") || f.revoked != "" {
			t.Fatal("Escape didn't return to the selected Mac")
		}
		click(t, tt, "Revoke… · second · two")
		click(t, tt, "Revoke · second · two")
		if f.revoked != "two" || f.enrollment.Generation != "displayed" || !tt.HasText("first") || tt.HasText("second") {
			t.Fatal(tt.Texts())
		}
	})
}

func TestRegisteredFingerprint(t *testing.T) {
	const print = "SHA256:abcdefghijklmnopqrstuvwxyz0123456789ABCDEFG"
	mac := func(id, name string) Mac {
		return Mac{ID: id, Name: name, Enrollment: access.Principal{Mac: id, Fingerprint: print, Generation: "g"}}
	}
	for _, size := range [][2]float32{{width, height}, {484, 411}} {
		f := &fake{State: State{Installed: true, Macs: []Mac{mac("internal-id", "Mac ABCD")}}}
		_, tt := render(t, f, size[0], size[1])
		if tt.HasText(print) {
			t.Fatal("fingerprint belongs in the details")
		}
		if err := tt.Focus("Details · Mac ABCD · internal-id"); err != nil {
			t.Fatal(err)
		}
		tt.Key(0, ui.KeySpace)
		tt.Frame()
		r, ok := tt.Find(print)
		action, found := tt.Find("Revoke… · Mac ABCD · internal-id")
		if !ok || !found {
			t.Fatal("fingerprint missing", tt.Texts())
		}
		if r.X < 0 || r.X+r.W > size[0] || !r.Intersect(action).Empty() {
			t.Fatal("fingerprint clipped or covered", size, r, action)
		}
	}
}

func TestErrors(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fake{State: State{Installed: true}, readErr: errors.New("private path")}
		a, tt := render(t, f, width, height)
		if tt.HasText("private") || tt.HasText("Pause access") || tt.HasText("Install") || !tt.HasText("Can’t read Host settings") {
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
		check(d.words.Install)
		check(d.words.Language)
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
		synctest.Wait()
		tt.Frame()
		if tt.HasText("Working…") {
			t.Fatal("stale indicator")
		}
	})
}

func TestLanguageKeyboard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fake{State: State{Language: "ko"}}
		a, tt := render(t, f, width, height)
		if err := tt.Focus("표시 언어"); err != nil {
			t.Fatal(err)
		}
		keys := func(keys ...ui.Key) {
			for _, k := range keys {
				tt.Key(0, k)
			}
			synctest.Wait()
			tt.Frame()
		}
		keys(ui.KeySpace, ui.KeyHome, ui.KeyEscape)
		if !tt.Focused("표시 언어") || f.Language != "ko" {
			t.Fatal("dismiss", tt.Texts())
		}
		keys(ui.KeySpace, ui.KeyHome, ui.KeyDown, ui.KeyEnter)
		if !tt.Focused("Display language") || f.Language != "en" {
			t.Fatal("select", f.Language, tt.Texts())
		}
		f.writeErr = errors.New("private")
		keys(ui.KeySpace, ui.KeyHome, ui.KeyEnter)
		if !tt.Focused("Display language") || a.choice.Peek() != "en" || !tt.HasText(a.data.Peek().words.LanguageFailure) {
			t.Fatal("rollback", tt.Texts())
		}
		f.writeErr = nil
		keys(ui.KeySpace, ui.KeyHome, ui.KeyEnter)
		if f.Language != "" || !tt.HasText("System · English") || f.installs != 0 {
			t.Fatal("system", tt.Texts())
		}
	})
}

func TestRefreshIsInformational(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fake{State: State{Language: "ko"}}
		a, tt := render(t, f, width, height)
		m := a.data.Peek().words
		click(t, tt, m.Install)
		tt.Advance(550 * time.Millisecond)
		click(t, tt, m.Settings)
		click(t, tt, m.Environment)
		f.Git = true
		if err := tt.Focus(m.Refresh); err != nil {
			t.Fatal(err)
		}
		tt.Key(0, ui.KeySpace)
		synctest.Wait()
		tt.Frame()
		if !tt.Focused(m.Refresh) || !slices.Contains(tt.Announcements(), m.Refreshed) {
			t.Fatal("refresh focus or announcement", tt.Focused(m.Refresh), tt.Announcements())
		}
		if !tt.HasText(m.Refreshed) || !tt.HasText(m.Detected) || !tt.HasText(m.Undetected) || f.installs != 1 {
			t.Fatal(tt.Texts())
		}
		tt.Advance(1600 * time.Millisecond)
		if tt.HasText(m.Refreshed) || !tt.HasText(m.Refresh) {
			t.Fatal(tt.Texts())
		}
		f.readErr = errors.New("private")
		click(t, tt, m.Refresh)
		if !tt.HasText(m.Retry) || slices.Contains(tt.Texts(), m.Install) || tt.HasText("private") {
			t.Fatal(tt.Texts())
		}
		f.readErr = nil
		click(t, tt, m.Retry)
		if f.installs != 1 || !tt.HasText(m.Environment) || tt.HasText(m.Refresh) {
			t.Fatal("missing binaries blocked installation")
		}
	})
}

func TestCheckRowsFit(t *testing.T) {
	for _, lang := range []string{"en", "ko"} {
		f := &fake{State: State{Language: lang, Installed: true, Paused: true, Macs: []Mac{{ID: "lab-01", Name: "studio-mac"}, {ID: "lab-02", Name: "work-mac"}}}}
		a, tt := render(t, f, width-16, height-9)
		d := a.data.Peek()
		rdp, ok := tt.Find(d.words.RDP)
		if !ok {
			t.Fatal("missing RDP check")
		}
		footer, ok := tt.Find(d.toggle())
		if !ok || rdp.Y+rdp.H+24 > footer.Y {
			t.Fatal("RDP clipped by footer", rdp, footer)
		}
		if tt.HasText(d.words.SFTP) {
			t.Fatal("PC details open by default")
		}
		if err := tt.Click(d.words.Environment); err != nil {
			t.Fatal(err)
		}
		tt.Advance(300 * time.Millisecond)
		last, ok := tt.Find(d.words.SFTP)
		if !ok || last.Y+last.H+32 > footer.Y || !tt.HasText(d.words.Commands) || !tt.HasText(d.words.Unlock) {
			t.Fatal("missing status or clipped environment", last, footer, tt.Texts())
		}
	}
}

func TestRetryCannotAuthorizeNextAction(t *testing.T) {
	for _, installed := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			f := &fake{State: State{Installed: installed, Paused: installed}, readErr: errors.New("unavailable")}
			_, tt := render(t, f, 484, 411)
			retry, ok := tt.Find("Try again")
			if !ok {
				t.Fatal(tt.Texts())
			}
			f.readErr = nil
			click(t, tt, "Try again")
			tt.ClickAt(retry.Center())
			synctest.Wait()
			tt.Frame()
			if f.installs != 0 || f.Paused != installed || tt.HasText("Try again") {
				t.Fatal("second click", tt.Texts())
			}
		})
	}
}

func TestEnvironmentReflows(t *testing.T) {
	for _, lang := range []string{"ko", "en"} {
		a, tt := render(t, &fake{State: State{Language: lang, Installed: true, RDPEnabled: true}}, width-16, height-9)
		m := a.data.Peek().words
		if err := tt.Click(m.Environment); err != nil {
			t.Fatal(err)
		}
		tt.Advance(300 * time.Millisecond)
		rect := func(label string) ui.Rect {
			t.Helper()
			r, ok := tt.Find(label)
			if !ok {
				t.Fatal(label, tt.Texts())
			}
			return r
		}
		if rect("PowerShell").Y != rect("Git").Y || rect(m.SFTP).Center().Y+32 > rect(m.Pause).Y {
			t.Fatal("wide", rect("PowerShell"), rect("Git"), rect(m.SFTP), rect(m.Pause))
		}
		tt.Resize(484, 411)
		tt.Frame()
		before := rect(m.Pause)
		tt.Scroll(ui.Point{X: 100, Y: 205}, 0, 1000)
		tt.Advance(400 * time.Millisecond)
		if rect("PowerShell").Y >= rect("Git").Y || rect(m.SFTP).Center().Y+24 > before.Y || before != rect(m.Pause) || rect(m.Language).Intersect(rect(m.Pause)).W > 0 {
			t.Fatal("narrow", rect("PowerShell"), rect("Git"), rect(m.SFTP), before, rect(m.Language), rect(m.Pause))
		}
	}
}

func TestScrollAndTabAtScale(t *testing.T) {
	for _, lang := range []string{"en", "ko"} {
		for _, scale := range []float32{1, 1.5} {
			for _, installed := range []bool{false, true} {
				f := &fake{State: State{Language: lang, Installed: installed, RDPEnabled: true}}
				for i := range 6 {
					f.Macs = append(f.Macs, Mac{ID: fmt.Sprintf("lab-%d", i), Name: strings.Repeat("mac", 30)})
				}
				a, tt := render(t, f, 484, 411)
				tt.SetScale(scale)
				d := a.data.Peek()
				m := d.words
				last, button := m.Preview, m.Install
				if installed {
					last, button = m.SFTP, d.toggle()
					if err := tt.Focus(m.Environment); err != nil {
						t.Fatal(err)
					}
					tt.Key(0, ui.KeySpace)
				}
				assertVisible := func(method string) {
					t.Helper()
					tt.Advance(400 * time.Millisecond)
					row, ok := tt.Find(last)
					footer, exists := tt.Find(button)
					if !ok || !exists || row.Y < 44 || row.Y+row.H+24 > footer.Y || footer.Y+footer.H > 411 {
						t.Fatal(lang, scale, method, last, row, footer)
					}
				}
				if installed {
					if err := tt.Focus(m.Refresh); err != nil {
						t.Fatal(err)
					}
					tt.Key(0, ui.KeyTab)
					assertVisible("Tab")
					if !tt.Focused(m.Language) {
						t.Fatal("Tab missed language")
					}
				}
				tt.Scroll(ui.Point{X: 100, Y: 205}, 0, -2000)
				tt.Advance(400 * time.Millisecond)
				tt.Scroll(ui.Point{X: 100, Y: 205}, 0, 2000)
				assertVisible("wheel")
			}
		}
	}
}

func TestCompletionAndDetails(t *testing.T) {
	for _, lang := range []string{"en", "ko"} {
		synctest.Test(t, func(t *testing.T) {
			f := &fake{State: State{Language: lang, PowerShell: true, Git: true, SSH: true, SFTP: true}}
			a, tt := render(t, f, width-16, setupHeight-9)
			m := a.data.Peek().words
			hidden := false
			a.hide = func() { hidden = true }
			for _, label := range []string{m.Environment, m.Refresh, m.Undetected, m.Detected, m.Desktop, m.RDP, m.SSH, m.SFTP, "PowerShell", "Git", "SSH", "방화벽", "firewall"} {
				if tt.HasText(label) {
					t.Fatalf("setup exposed %q", label)
				}
			}
			button, ok := tt.Find(m.Install)
			if !ok {
				t.Fatal(tt.Texts())
			}
			click(t, tt, m.Install)
			tt.ClickAt(button.Center())
			if !tt.HasText(m.Completed) || !tt.HasText(m.TrayHint) || tt.HasText(m.Preview) || tt.HasText(m.Detected) || hidden || f.Paused {
				t.Fatal(tt.Texts())
			}
			tt.Advance(550 * time.Millisecond)
			click(t, tt, m.Done)
			if !hidden {
				t.Fatal("Done should hide to tray")
			}
			click(t, tt, m.Settings)
			if err := tt.Focus(m.Environment); err != nil {
				t.Fatal(err)
			}
			for _, expanded := range []bool{true, false} {
				tt.Key(0, ui.KeyEnter)
				tt.Frame()
				info, ok := tt.AccessByRole(ui.RoleDisclosure, m.Environment)
				if !ok || info.Expanded != expanded || tt.HasText("Git") != expanded || tt.HasText(m.Refresh) != expanded || !tt.Focused(m.Environment) {
					t.Fatal(expanded, info, tt.Texts())
				}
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
		if tt.HasText(m.Completed) || !tt.HasText(m.InstallFailure) || tt.HasText("private") || tt.HasText(m.Environment) {
			t.Fatal(tt.Texts())
		}
		f.writeErr = nil
		f.Paused = true
		click(t, tt, m.Install)
		if !tt.HasText(m.Completed) || !tt.HasText(m.ResumeHint) || tt.HasText(m.Done) || tt.HasText(m.TrayHint) {
			t.Fatal(tt.Texts())
		}
		tt.Advance(550 * time.Millisecond)
		button, ok := tt.Find(m.Settings)
		if !ok {
			t.Fatal(tt.Texts())
		}
		click(t, tt, m.Settings)
		tt.ClickAt(button.Center())
		synctest.Wait()
		tt.Frame()
		if !f.Paused || !tt.HasText(m.Resume) {
			t.Fatal(tt.Texts())
		}
	})
}

func TestTrayPauseDuringWrite(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fake{State: State{Installed: true}}
		a, tt := render(t, f, width, height)
		wait := make(chan struct{})
		a.apply("Save failed", func() error { <-wait; return errors.New("private") })
		toggle := a.menu(a.data.Peek()).Items()[2]
		toggle.Click(toggle, nil)
		close(wait)
		for range 2 {
			synctest.Wait()
			tt.Frame()
		}
		if !tt.HasText("Save failed") {
			t.Fatal("lost earlier write failure", tt.Texts())
		}
		if !f.Paused || !tt.HasText("Resume access") {
			t.Fatal("tray pause dropped", tt.Texts())
		}
	})
}

type repairFake struct{ *fake }

func (f repairFake) Repair() error { f.Repairable = false; f.Installed = true; return nil }

func TestRepairOnly(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := repairFake{&fake{State: State{Repairable: true}}}
		_, tt := render(t, f, width, setupHeight)
		if !tt.HasText("Repair WinRei Host") || tt.HasText("Install WinRei Host") {
			t.Fatal(tt.Texts())
		}
		click(t, tt, "Repair")
		if !tt.HasText("Host settings") || f.installs != 0 {
			t.Fatal(tt.Texts())
		}
	})
}

func TestSmallSetupShowsScopeBeforeApproval(t *testing.T) {
	for _, lang := range []string{"ko", "en"} {
		a, tt := render(t, &fake{State: State{Language: lang}}, 484, 411)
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
		click(t, tt, "Open settings")
		if !slices.Equal(sizes, []int{420, height}) {
			t.Fatal(sizes)
		}
	})
}
