package hostui

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/design"
)

// notices come before everything else on the page. Nobody on this PC approved
// these Macs, so each one stays until the owner has said that it is known.
func (a *app) notices(d screen, guard *ui.Signal[bool]) {
	for _, n := range d.Notices {
		a.notice(d, n, guard)
	}
}

func (a *app) notice(d screen, n Notice, guard *ui.Signal[bool]) {
	m, b := d.words, a.backend.(pairingBackend)
	// Two notices can carry the same names. The date tells them apart.
	label := func(action string) string {
		return fmt.Sprintf("%s · %s · %s", action, n.Mac.title(), stamp(n.Mac.Made))
	}
	ui.Column().Style(s.Width(s.Fill), s.Background(design.Panel), s.Padding(14, 14, 10), s.MarginTop(16), s.Gap(12)).Children(func() {
		ui.Row().Style(design.Row).Children(func() {
			design.Icon("mac", 16)
			ui.Column().Style(design.Grow, s.Gap(5)).Children(func() {
				ui.Text(n.Mac.title()).Style(s.FontWeight(s.Semibold), s.SingleLine(true), s.Ellipsis("…")).Tooltip(n.Mac.title())
				n.Mac.origin(m.Undated)
			})
			// Connected means that the Mac has signed in with its key. Its
			// grant alone is not a connection.
			switch {
			case !n.Live:
				badge(m.NoAccess, false, false)
			case n.Used:
				badge(m.Connected, true, false)
			default:
				ui.Text(connecting(d, n.Mac.Waiting)).Style(s.FontSize(12), s.TextColor(design.Muted))
			}
		})
		text := m.StrangerHint + " " + m.KeepsRunning
		switch {
		case !n.Live && n.Used:
			text = m.EndedDetail + " " + m.KeepsRunning
		case !n.Live:
			text = m.UnusedDetail
		}
		ui.Text(text).Style(s.FontSize(12))
		ui.Row().Style(design.Row, s.Justify(s.End)).Children(func() {
			// A notice can appear under the pointer.
			dismiss := ui.ButtonBase().Label(label(m.Dismiss)).Disabled(func() bool { return a.busy.Get() || guard.Get() }).OnClick(func() {
				if !a.busy.Peek() && !guard.Peek() {
					a.apply(m.DismissFailure, func() error { return b.Dismiss(n.Mac) })
				}
			}).Style(quiet, s.BorderColor(design.Panel), s.Hover(s.Background(design.Line)), s.Justify(s.Center), s.MinWidth(72), s.Disabled(s.Opacity(.62)))
			dismiss.Children(func() { ui.Text(m.Dismiss) })
			if n.Live {
				a.guardedButton(m.Disconnect, false, guard.Get, func() {
					a.apply(m.RevokeFailure, func() error { return a.backend.Revoke(n.Mac) })
				}).Label(label(m.Disconnect))
			}
		})
	})
}

// connecting counts down to the moment when an unused grant lapses.
func connecting(d screen, end time.Time) func() string {
	left := countdown(end)
	return func() string {
		n := left.Get()
		return fmt.Sprintf("%s · %d:%02d %s", d.words.Connecting, n/60, n%60, d.words.TimeLeft)
	}
}

// origin keeps the generated name visible under any other name. The date
// tells a new grant from an older one of the same Mac, so no name cuts it.
func (m Mac) origin(undated string) {
	date := undated
	if !m.Made.IsZero() {
		date = stamp(m.Made)
	}
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
		if m.title() != m.Name {
			ui.Text(m.Name).Style(design.Small, s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
		}
		ui.Text(date).Style(design.Small, s.NoShrink(true), s.SingleLine(true))
	})
}

func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Local().Format("2006-01-02 15:04")
}
