package hostui

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/host/locale"
)

func TestProgress(t *testing.T) {
	for _, tag := range locale.Tags() {
		m := locale.For(tag)
		for _, update := range []bool{false, true} {
			title := m.SettingUp
			if update {
				title = m.Updating
			}
			t.Run(tag+"/"+title, func(t *testing.T) {
				tt := ui.NewTester(func() { progressPage(m, update) }, 460, 210)
				defer tt.Close()
				for _, text := range []string{title, m.SettingUpNote} {
					if !tt.HasText(text) {
						t.Fatalf("%q missing in %v", text, tt.Texts())
					}
				}
				if len(tt.Untracked())+len(tt.StaticEffects()) != 0 {
					t.Fatal("invalid binding")
				}
			})
		}
	}
}
