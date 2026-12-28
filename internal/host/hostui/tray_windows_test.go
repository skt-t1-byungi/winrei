package hostui

import (
	"testing"
	"testing/synctest"

	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
)

func TestTrayPanel(t *testing.T) {
	for _, lang := range []string{"en", "ko"} {
		t.Run(lang, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := &pairTest{fake: &fake{Installed: true, Arch: "x64", Desktop: true, Macs: []Mac{{ID: "private-id", Name: "private-name"}}, Notices: []Notice{{Mac: Mac{Name: "private-notice"}, Live: true}}, Pair: &access.PairView{Ticket: "private-ticket", Code: "000000"}}}
				a := newApp(f, lang)
				m := a.data.Peek().words
				shown, dismissed := false, 0
				a.show = func() { shown = true }
				a.updateTray = func() {}
				tt := ui.NewTester(func() {
					a.post = ui.Current().Post
					a.trayPanel(func() { dismissed++ })
				}, trayWidth, trayHeight)
				defer tt.Close()
				if !tt.HasText(m.PairMac) || !tt.HasText(m.Desktop) || tt.HasText("private") || tt.HasText("000000") {
					t.Fatal(tt.Texts())
				}
				click(t, tt, m.Pause)
				if !f.Paused || !tt.HasText(m.NewMac) || !tt.HasText(m.Held) || !tt.HasText(m.Continues) || !tt.HasText(m.RunningJobs) || !tt.HasText(m.ResumeHint) || dismissed != 1 {
					t.Fatal(tt.Texts())
				}
				click(t, tt, m.Resume)
				if f.Paused || dismissed != 2 || shown {
					t.Fatal(tt.Texts())
				}
				click(t, tt, m.Settings)
				if !shown || dismissed != 3 {
					t.Fatal("settings missing")
				}
				tt.Key(0, ui.KeyEscape)
				if dismissed != 4 {
					t.Fatal("Escape failed")
				}
				if len(tt.Untracked())+len(tt.StaticEffects()) != 0 {
					t.Fatalf("invalid tray bindings %v %v", tt.Untracked(), tt.StaticEffects())
				}
			})
		})
	}
}
