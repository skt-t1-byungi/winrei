package hostui

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/design"
	"github.com/skt-t1-byungi/winrei/internal/host/locale"
)

// ReviewSetup has no tray or Host backend. The selected action only opens
// the existing administrator review. Closing the window selects nothing.
func ReviewSetup(update bool) (review bool, err error) {
	mygo.App.SetName("WinRei Setup")
	mygo.App.SetLanguages(locale.Tags()...)
	if !mygo.App.RequestSingleInstanceLock() {
		return false, nil
	}
	if err := design.RegisterFont(); err != nil {
		return false, err
	}
	mygo.App.WhenReady(func() {
		m := locale.For(mygo.App.Locale())
		w := mygo.NewWindow(mygo.WindowOptions{
			Title: "WinRei Host", Width: 540, Height: 360, MinWidth: 480, MinHeight: 320,
			Content: ui.View(func() {
				setupPage(m, update, mygo.App.Quit, func() {
					review = true
					mygo.App.Quit()
				})
			}),
		})
		mygo.App.OnSecondInstance(func([]string, string) {
			if w.IsMinimized() {
				w.Restore()
			}
			w.Show()
			w.Focus()
		})
	})
	err = mygo.App.Run()
	return review, err
}

func setupPage(m *locale.Text, update bool, cancel, review func()) {
	title, detail := m.SetupTitle, m.MachineInstall
	if update {
		title, detail = m.UpdateTitle, m.MachineUpdate
	}
	design.Theme(14)
	ui.Shortcut(0, ui.KeyEscape, cancel)
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(0), s.Grow(1)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(24, 28), s.Gap(14)).Children(func() {
			ui.Row().Style(design.Row).Children(func() { design.Lockup(16, 54, 16) })
			design.Seam(design.Ink)
			ui.Text(title).Style(design.Title)
			ui.Text(detail).Style(s.Width(s.Fill))
			ui.Text(m.AdminReview).Style(s.Width(s.Fill))
			ui.Text(m.SetupDetail).Style(s.Width(s.Fill), design.Small)
		})
	})
	design.Hairline()
	ui.Row().Style(design.Row, s.Padding(16, 28), s.Justify(s.End)).Children(func() {
		design.Button(m.Cancel, false, secondary).OnClick(cancel)
		design.Button(m.ReviewSetup, true, secondary).OnClick(review)
	})
}
