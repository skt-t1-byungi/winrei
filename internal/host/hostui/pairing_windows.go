package hostui

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
)

func (d screen) pending() bool { return d.Pair != nil && d.Pair.Ticket != "" }

// Keep the code or verified peer as the focal point, separate from the
// settings header. Never shorten a fingerprint to fit the window.
func pairing(d screen) {
	p, m := *d.Pair, d.words
	ui.Column().Style(s.Width(s.Fill), s.Padding(28, 32, 24)).Children(func() {
		_, title, _ := d.status()
		ui.Text(title).Style(s.Font(face), s.FontWeight(s.Black), s.FontSize(24), s.ScaleX(.90), s.Origin(0, .5))
		if p.Fingerprint == "" {
			ui.Text(m.EnterCode).Style(s.MarginTop(8), s.MarginBottom(24))
			seam()
			ui.Text(m.OneTimeCode).Style(small, s.MarginTop(16))
			codePanel(p, m.TimeLeft, m.Expired)
			section("01", m.Macs)
			if len(d.Macs) == 0 {
				item("mac", m.NoMacs, func() {})
			}
			for _, mac := range d.Macs {
				item("mac", mac.Name, func() { ui.Text(mac.ID).Style(small, s.MaxLines(1), s.Ellipsis("…")) })
			}
			return
		}
		ui.Row().Style(row, s.MarginTop(12), s.MarginBottom(20)).Children(func() {
			icon("mac")
			ui.Text(p.Name).Style(grow, s.FontWeight(s.Semibold))
		})
		seam()
		ui.Text(m.Compare).Style(s.MarginTop(16), s.MarginBottom(10))
		ui.Column().Style(s.Width(s.Fill), s.Background(panel), s.Padding(16, 12), s.Align(s.Center)).Children(func() {
			ui.Text(p.Fingerprint).Style(s.Font("monospace"), s.FontSize(13), s.FontWeight(s.Semibold))
		})
		section("01", m.MacRights)
		for _, permission := range []struct{ picture, name, scope string }{
			{"terminal", m.RunCommand, m.Authority},
			{"transfer", m.Transfer, m.FileScope},
			{"window", m.Capture, m.WindowScope},
		} {
			ui.Row().Style(row, bottom, s.MinHeight(48), s.PaddingY(12)).Children(func() {
				icon(permission.picture)
				ui.Text(permission.name).Style(s.MinWidth(108))
				ui.Text(permission.scope).Style(small, grow, s.TextAlign(s.End))
			})
		}
	})
}

// Denial is the safe initial keyboard target. Guard both the incoming
// approval and the settings action that will replace the decision buttons.
func (a *app) pairActions(d screen, guardNext func()) {
	p, m := *d.Pair, d.words
	decide := func(allow bool) {
		guardNext()
		a.apply(m.PairFailure, func() error { return a.backend.(pairingBackend).DecidePairing(p.Ticket, allow) })
	}
	if p.Fingerprint == "" {
		a.button(m.Cancel, false, func() { decide(false) })
		return
	}
	guard := ui.NewSignal(true)
	ui.OnCleanup(ui.Current().After(600*time.Millisecond, func() { guard.Set(false) }))
	a.button(m.Approve, true, func() { decide(true) }).Disabled(func() bool { return guard.Get() || a.busy.Get() })
	// Decline occupies the previous Cancel target even after the guard ends.
	a.button(m.Decline, false, func() { decide(false) }).AutoFocus()
}

// Format the six ASCII digits for reading only. The exchange owns the value.
func codePanel(p access.PairView, left, expired string) {
	view := ui.Current()
	remaining := ui.NewSignal(0)
	var stop func()
	var tick func()
	tick = func() {
		seconds := max(0, int((time.Until(p.Expires)+time.Second-1)/time.Second))
		remaining.Set(seconds)
		if seconds > 0 {
			stop = view.After(time.Second, tick)
		}
	}
	tick()
	ui.OnCleanup(func() {
		if stop != nil {
			stop()
		}
	})
	ui.DynamicOn(func() bool { return remaining.Get() > 0 }, func(valid bool) {
		if !valid || len(p.Code) != 6 {
			ui.Text(expired).Style(s.MarginTop(16))
			return
		}
		ui.Text(p.Code[:3]+" "+p.Code[3:]).Style(s.Font(face), s.FontSize(64), s.FontWeight(s.Black), s.ScaleX(.84), s.Origin(0, .5), s.LetterSpacing(1.2), s.MarginTop(8))
		ui.Row().Style(row, s.MarginTop(6), s.MarginBottom(16)).Children(func() {
			ui.Text(func() string {
				n := remaining.Get()
				return fmt.Sprintf("%d:%02d", n/60, n%60)
			}).Style(s.Font(face), s.FontSize(22), s.FontWeight(s.Black), s.ScaleX(.84), s.Origin(0, .5), s.MinWidth(50))
			ui.Text(left).Style(small)
			ruler := ui.Box().Style(grow, s.Height(10)).Draw(func(p *ui.Painter, r ui.Rect) {
				var ticks, base, fill ui.Path
				y := r.Y + r.H - 1
				for i := 0; float32(i*8) < r.W; i++ {
					x := r.X + float32(i*8)
					h := float32(4)
					if i%5 == 0 {
						h = 9
					}
					ticks.MoveTo(x, y-h).LineTo(x, y)
				}
				p.StrokePath(&ticks, 1, s.Hex("#C8D2DB"))
				base.MoveTo(r.X, y).LineTo(r.X+r.W, y)
				p.StrokePath(&base, 1, rule)
				fraction := min(1, float32(remaining.Peek())/float32(access.EnrollmentLifetime.Seconds()))
				fill.MoveTo(r.X, y).LineTo(r.X+r.W*fraction, y)
				p.StrokePath(&fill, 1, ink)
			})
			ui.Watch(remaining.Get, func(_, _ int) { ruler.Repaint() })
		})
	})
}
