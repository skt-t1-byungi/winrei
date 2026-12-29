package hostui

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/design"
	"github.com/skt-t1-byungi/winrei/internal/host/locale"
)

// ShowProgress shows a small window while work waits for the elevated
// installer, and returns after work. The window has no way out: closing it
// could not stop the installer, whose result still has to be told. If the
// window can't open, work goes on without it.
func ShowProgress(update bool, work func()) {
	done := make(chan struct{})
	go func() { defer close(done); work() }()
	mygo.App.SetName("WinRei Setup")
	mygo.App.SetLanguages(locale.Tags()...)
	if design.RegisterFont() == nil {
		mygo.App.WhenReady(func() {
			m := locale.For(mygo.App.Locale())
			mygo.NewWindow(mygo.WindowOptions{
				Title: "WinRei Host", Width: 460, Height: 210, UseContentSize: true,
				DisableResize: true, DisableMaximize: true, DisableClose: true,
				Content: ui.View(func() { progressPage(m, update) }),
			})
			go func() { <-done; mygo.App.Quit() }()
		})
		mygo.App.Run()
	}
	<-done
}

func progressPage(m *locale.Text, update bool) {
	title := m.SettingUp
	if update {
		title = m.Updating
	}
	design.Theme(14)
	ui.Column().Style(s.Size(s.Fill, s.Fill), s.Padding(24, 28), s.Gap(14)).Children(func() {
		ui.Row().Style(design.Row).Children(func() { design.Lockup(16, 54, 16) })
		design.Seam(design.Ink)
		ui.Text(title).Style(design.Display, s.FontSize(22), s.MarginTop(6))
		ui.Text(m.SettingUpNote).Style(design.Small)
		ui.Spacer()
		ui.ProgressBar(-1.0).Label(title).Style(s.Width(s.Fill), s.Height(3), s.Background(design.Line))
	})
}
