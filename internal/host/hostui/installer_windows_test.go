package hostui

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/host/locale"
)

func TestSetupReview(t *testing.T) {
	for _, tag := range locale.Tags() {
		m := locale.For(tag)
		for _, update := range []bool{false, true} {
			title, detail := m.SetupTitle, m.MachineInstall
			if update {
				title, detail = m.UpdateTitle, m.MachineUpdate
			}
			for _, choice := range []string{m.Cancel, m.ReviewSetup} {
				t.Run(tag+"/"+title+"/"+choice, func(t *testing.T) {
					cancel, review := 0, 0
					tt := ui.NewTester(func() {
						setupPage(m, update, func() { cancel++ }, func() { review++ })
					}, 480, 320)
					defer tt.Close()
					for _, text := range []string{title, detail, m.AdminReview, m.SetupDetail} {
						if !tt.HasText(text) {
							t.Fatalf("%q missing in %v", text, tt.Texts())
						}
					}
					if cancel+review != 0 {
						t.Fatal("action on open")
					}
					if err := tt.Click(choice); err != nil {
						t.Fatal(err)
					}
					if cancel+review != 1 || (review == 1) != (choice == m.ReviewSetup) {
						t.Fatalf("cancel=%d review=%d", cancel, review)
					}
					if len(tt.Untracked())+len(tt.StaticEffects()) != 0 {
						t.Fatal("invalid binding")
					}
				})
			}
		}
	}
}
