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
func pairing(d screen, body ui.Element, reviewed *ui.Signal[string]) {
	p, m := *d.Pair, d.words
	size := ui.Current().Size()
	compact := func() bool { return size.Get().Height < 520 && p.Fingerprint != "" }
	scroll := ui.NewScrollState()
	body.TrackScroll(scroll)
	page := func(dir float32) func() {
		return func() { scroll.ScrollTo(0, scroll.Y()+dir*body.Bounds().H*.75) }
	}
	ui.Shortcut(0, ui.KeyPageDown, page(1))
	ui.Shortcut(0, ui.KeyPageUp, page(-1))
	ui.Column().Style(s.Width(s.Fill), s.Padding(28, 32, 24), s.When(compact, s.Padding(12, 32))).Children(func() {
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
		ui.Row().Style(row, s.MarginTop(12), s.MarginBottom(20), s.When(compact, s.MarginTop(4), s.MarginBottom(8))).Children(func() {
			icon("mac")
			ui.Text(p.Name).Style(grow, s.FontWeight(s.Semibold), s.SingleLine(true), s.Ellipsis("…")).Tooltip(p.Name)
		})
		seam()
		ui.Text(m.Compare).Style(s.MarginTop(16), s.MarginBottom(10), s.When(compact, s.MarginTop(8), s.MarginBottom(6)))

		// Never offer approval until the complete fingerprint and each
		// permission have come into view, including for unusual text lengths.
		remaining := 0
		ui.OnCleanup(func() { reviewed.Set("") })
		require := func(el ui.Element) {
			remaining++
			seen := false
			visible := el.InView(ui.InViewOptions{Amount: 1})
			ui.Watch(visible.Get, func(shown, _ bool) {
				if shown && !seen {
					seen = true
					remaining--
					if remaining == 0 {
						reviewed.Set(p.Ticket)
					}
				}
			})
		}
		ui.Column().Style(s.Width(s.Fill), s.Background(panel), s.Padding(16, 12), s.Align(s.Center), s.When(compact, s.PaddingY(10))).Children(func() {
			require(ui.Text(p.Fingerprint).Style(s.Width(s.Fill), s.TextAlign(s.Center), s.Font("monospace"), s.FontSize(13), s.FontWeight(s.Semibold)))
		})
		section("01", m.MacRights).Style(s.When(compact, s.MarginTop(12), s.PaddingBottom(6)))
		for _, permission := range []struct{ picture, name, scope string }{
			{"terminal", m.RunCommand, m.Authority},
			{"transfer", m.Transfer, m.FileScope},
			{"window", m.Capture, m.WindowScope},
		} {
			require(ui.Row().Style(row, bottom, s.MinHeight(48), s.PaddingY(12), s.When(compact, s.MinHeight(32), s.PaddingY(6))).Children(func() {
				icon(permission.picture)
				ui.Text(permission.name).Style(s.MinWidth(108))
				ui.Text(permission.scope).Style(small, grow, s.TextAlign(s.End))
			}))
		}
	})
}

// Denial is the safe initial keyboard target. Delay approval while the
// user may still be acting on the preceding code screen.
func (a *app) pairActions(d screen, reviewed *ui.Signal[string], transition *ui.Signal[bool]) {
	p, m := *d.Pair, d.words
	decide := func(allow bool) {
		// Keep keyboard focus on Decline even during ticket replacement.
		current := a.data.Peek()
		if a.busy.Peek() || transition.Peek() || !current.pending() || *current.Pair != p || a.complete.Peek() || (!p.Expires.IsZero() && !time.Now().Before(p.Expires)) {
			return
		}
		if allow && (p.Fingerprint == "" || reviewed.Peek() != p.Ticket) {
			return
		}
		a.apply(m.PairFailure, func() error { return a.backend.(pairingBackend).DecidePairing(p.Ticket, allow) })
	}
	if p.Fingerprint == "" {
		a.button(m.Cancel, false, func() { decide(false) })
		return
	}
	guard := ui.NewSignal(true)
	ui.OnCleanup(ui.Current().After(600*time.Millisecond, func() { guard.Set(false) }))
	a.guardedButton(m.Approve, true, func() bool { return guard.Get() || transition.Get() || reviewed.Get() != p.Ticket }, func() { decide(true) })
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
