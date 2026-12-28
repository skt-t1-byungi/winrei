package hostui

import (
	"fmt"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/design"
)

const trayWidth, trayHeight = 352, 484

var previewTray bool

// Let MyGo anchor the flyout to the clicked icon and constrain it to that
// display's work area. A focusable flyout dismisses on Escape or focus loss.
func (a *app) attachTray(tray *mygo.Tray) {
	var flyout *mygo.Window
	closePanel := func() {
		if flyout != nil {
			flyout.Close()
		}
	}
	toggle := func() {
		if flyout != nil {
			closePanel()
			return
		}
		d := a.data.Peek()
		if !d.Installed || a.complete.Peek() {
			a.show()
			return
		}
		a.poll()
		flyout = mygo.NewFlyout(mygo.FlyoutOptions{
			Tray: tray, Placement: mygo.PlacementBottom, Gap: 4, Shadow: true, Focusable: true,
			Width: trayWidth, Height: trayHeight,
			Content: ui.View(func() { a.trayPanel(closePanel) }),
		})
		flyout.OnClosed(func() { flyout = nil })
	}
	tray.OnClick(toggle)
	tray.OnRightClick(func() {
		closePanel()
		// A permanently attached menu intercepts left clicks as well.
		tray.SetMenu(a.menu(a.data.Peek()))
		defer tray.SetMenu(nil)
		tray.PopUpMenu()
	})
	if previewTray {
		a.post(toggle)
	}
}

// Only counts and local capability observations belong in the notification
// area. Codes and identities remain inside the main window.
func (a *app) trayPanel(dismiss func()) {
	ui.Shortcut(0, ui.KeyEscape, dismiss)
	design.Theme(13)
	ui.Dynamic(func() {
		d := a.data.Get()
		m := d.words
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(0), s.Grow(1)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(0, 16, 16)).Children(func() {
				ui.Row().Style(design.Row, s.Height(48)).Children(func() {
					design.Lockup(16, 61, 18)
					ui.Spacer()
					ui.Text("Windows").Style(design.Small, s.Font(design.Face))
				})
				design.Seam(design.Ink)
				if !d.Installed {
					_, title, detail := d.status()
					ui.Text(title).Style(s.MarginTop(16))
					ui.Text(detail).Style(design.Small, s.MarginTop(8))
					return
				}
				state := m.Unsupported
				switch {
				case d.pending() || len(d.Notices) > 0:
					_, state, _ = d.status()
				case d.Paused:
					state = m.PausedTitle
				case d.Pair != nil:
					state = m.Unverified
				}
				ui.Column().Style(s.Width(s.Fill), s.PaddingY(12), s.Gap(6)).Draw(cells(d.Paused)).Children(func() {
					ui.Row().Style(design.Row).Children(func() {
						ui.Text(m.ThisPC).Style(design.Small, design.Grow)
						archTag(d.Arch)
					})
					ui.Text("WinRei Host").Style(design.Display, s.FontSize(30))
					badge(state, false, d.Paused)
				})
				if d.Paused {
					section(1, m.Held)
					trayLine("terminal", m.NewCommands, "transfer", m.Transfer)
					trayLine("window", m.Capture, "", "")
					section(2, m.Continues)
					trayLine("power", m.RunningJobs, "mac", m.Registration)
					ui.Text(m.ResumeHint).Style(design.Small, s.MarginTop(12))
				} else {
					section(1, m.LocalStatus)
					item("display", m.Desktop, func() { badge(d.desktopStatus(), d.Desktop, !d.Desktop) })
					item("window", m.RDP, func() { badge(d.rdpStatus(), d.RDP, false) })
					section(2, m.Macs)
					label := m.NoMacs
					if len(d.Macs) > 0 {
						label = fmt.Sprintf(m.MacCount, len(d.Macs))
					}
					ui.Row().Style(design.Row, s.PaddingY(12)).Children(func() { design.Icon("mac", 16); ui.Text(label).Style(design.Grow) })
				}
			})
		})
		ui.Row().Style(design.Row, s.Padding(14, 16), s.Background(design.Rail), s.BorderWidth(1, 0, 0, 0), s.BorderColor(design.Line)).Children(func() {
			if d.Installed {
				a.button(d.toggle(), d.Paused, func() {
					dismiss()
					a.pause(!d.Paused)
				})
			}
			ui.Spacer()
			a.button(m.Settings, false, func() { dismiss(); a.show() })
		})
	})
}

func trayLine(pic, label, pic2, label2 string) {
	ui.Row().Style(design.Row, s.MinHeight(36), s.PaddingY(8)).Children(func() {
		design.Icon(pic, 16)
		ui.Text(label).Style(design.Grow)
		if pic2 != "" {
			design.Icon(pic2, 16)
			ui.Text(label2).Style(design.Grow)
		}
	})
}
