package hostui

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestPauseGuardSurvivesLanguageWriteFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fake{Language: "en", Installed: true}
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
		settle(tt)
		if !f.Paused || !b.Disabled {
			t.Errorf("disabled=%v, resumed before 500ms=%v", b.Disabled, !f.Paused)
		}
	})
}
