package hostui

import (
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestReviewSurvivesLanguageWriteFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := request("en")
		f.Pair.Fingerprint = strings.Repeat("M", 256)
		a, tt := render(t, f, 484, 411)
		m := a.data.Peek().words
		tt.Advance(time.Second)
		if b, ok := tt.AccessByRole(ui.RoleButton, m.Approve); !ok || !b.Disabled {
			t.Fatal("approval should be disabled before scroll")
		}
		f.writeErr = errors.New("failure")
		click(t, tt, m.Language)
		click(t, tt, "한국어")
		f.writeErr = nil
		tt.Advance(time.Second)
		r, ok := tt.Find(m.WindowScope)
		if !ok || r.Y < 342 || !tt.HasText(m.LanguageFailure) {
			t.Fatal("fixture expected a hidden permission and a failed language write", r)
		}
		b, _ := tt.AccessByRole(ui.RoleButton, m.Approve)
		button, ok := tt.Find(m.Approve)
		if !ok {
			t.Fatal("approval missing")
		}
		tt.ClickAt(button.Center())
		synctest.Wait()
		tt.Frame()
		for range 5 {
			tt.Key(0, ui.KeyTab)
			if tt.Focused(m.Approve) {
				t.Fatal("hidden permission became keyboard-approvable")
			}
		}
		if f.allow || !b.Disabled {
			t.Errorf("hidden permission at %v, disabled=%v, allowed without scroll=%v", r, b.Disabled, f.allow)
		}
	})
}

func TestPauseGuardSurvivesLanguageWriteFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fake{State: State{Language: "en", Installed: true}}
		a, tt := render(t, f, 484, 411)
		m := a.data.Peek().words
		tt.Advance(time.Second)
		click(t, tt, m.Pause)
		if b, ok := tt.AccessByRole(ui.RoleButton, m.Resume); !f.Paused || !ok || !b.Disabled {
			t.Fatal("expected guarded resume")
		}
		f.writeErr = errors.New("failure")
		click(t, tt, m.Language)
		click(t, tt, "한국어")
		f.writeErr = nil
		if !tt.HasText(m.LanguageFailure) {
			t.Fatal("expected language failure")
		}
		b, _ := tt.AccessByRole(ui.RoleButton, m.Resume)
		button, ok := tt.Find(m.Resume)
		if !ok {
			t.Fatal("resume missing")
		}
		tt.ClickAt(button.Center())
		synctest.Wait()
		tt.Frame()
		if !f.Paused || !b.Disabled {
			t.Errorf("disabled=%v, resumed before 500ms=%v", b.Disabled, !f.Paused)
		}
	})
}
