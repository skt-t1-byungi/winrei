package hostui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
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
// area. Approval details and identities remain inside the main window.
func (a *app) trayPanel(dismiss func()) {
	ui.Shortcut(0, ui.KeyEscape, dismiss)
	t := ui.LightTheme().WithAccent(ink)
	t.Background, t.Text, t.TextMuted = paper, ink, slate
	ui.Current().SetTheme(t)
	ui.Current().Root().Style(s.Background(paper), s.TextColor(ink), s.FontSize(13))
	ui.Dynamic(func() {
		d := a.data.Get()
		m := d.words
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(0), s.Grow(1)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(0, 16, 16)).Children(func() {
				ui.Row().Style(row, s.Height(48)).Children(func() {
					icon("mark-color")
					ui.Image(wordmark).Label("win:rei").Style(s.Size(61, 18))
					ui.Spacer()
					ui.Text("Windows").Style(small, s.Font(face))
				})
				seam()
				if !d.Installed {
					_, title, detail := d.status()
					ui.Text(title).Style(s.MarginTop(16))
					ui.Text(detail).Style(small, s.MarginTop(8))
					return
				}
				tint := s.Hex("#7F9AB3")
				state := m.Unsupported
				if d.Paused {
					tint = s.Hex("#3E5266")
					state = m.PausedTitle
				} else if d.Pair != nil {
					state = m.Unverified
					if d.Pair.Ticket != "" {
						_, state, _ = d.status()
					}
				}
				ui.Column().Style(s.Width(s.Fill), s.PaddingY(12), s.Gap(6)).Draw(cells(tint)).Children(func() {
					ui.Row().Style(row).Children(func() {
						ui.Text(m.ThisPC).Style(small, grow)
						ui.Text(strings.ToUpper(d.Arch)).Style(s.Background(paper), s.PaddingX(3), small, s.Font("monospace"), s.FontSize(10), s.LetterSpacing(1.6))
					})
					ui.Text("WinRei Host").Style(s.Font(face), s.FontWeight(s.Black), s.FontSize(30), s.ScaleX(.84), s.Origin(0, .5))
					badge(state, false, d.Paused)
				})
				if d.Paused {
					section("01", m.Held)
					trayLine("terminal", m.NewCommands, "transfer", m.Transfer)
					trayLine("window", m.Capture, "", "")
					section("02", m.Continues)
					trayLine("power", m.RunningJobs, "mac", m.Registration)
					ui.Text(m.ResumeHint).Style(small, s.MarginTop(12))
				} else {
					section("01", m.LocalStatus)
					item("display", m.Desktop, func() { badge(d.desktopStatus(), d.Desktop, !d.Desktop) })
					item("window", m.RDP, func() { badge(d.rdpStatus(), d.RDP, false) })
					section("02", m.Macs)
					label := m.NoMacs
					if len(d.Macs) > 0 {
						label = fmt.Sprintf(m.MacCount, len(d.Macs))
					}
					ui.Row().Style(row, s.PaddingY(12)).Children(func() { icon("mac"); ui.Text(label).Style(grow) })
				}
			})
		})
		ui.Row().Style(row, s.Padding(14, 16), s.Background(footerTint), s.BorderWidth(1, 0, 0, 0), s.BorderColor(rule)).Children(func() {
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
	ui.Row().Style(row, s.MinHeight(36), s.PaddingY(8)).Children(func() {
		icon(pic)
		ui.Text(label).Style(grow)
		if pic2 != "" {
			icon(pic2)
			ui.Text(label2).Style(grow)
		}
	})
}
