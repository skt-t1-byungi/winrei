package hostui

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/design"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
)

func (d screen) pending() bool { return d.Pair != nil && d.Pair.Ticket != "" }

// Keep the code or verified peer as the focal point, separate from the
// settings header. Never shorten the check value to fit the window.
func pairing(d screen, body ui.Element, reviewed *ui.Signal[string]) {
	p, m := *d.Pair, d.words
	size := ui.Current().Size()
	compact := func() bool { return size.Get().Height < 520 && p.Check != "" }
	scroll := ui.NewScrollState()
	body.TrackScroll(scroll)
	page := func(dir float32) func() {
		return func() { scroll.ScrollTo(0, scroll.Y()+dir*body.Bounds().H*.75) }
	}
	ui.Shortcut(0, ui.KeyPageDown, page(1))
	ui.Shortcut(0, ui.KeyPageUp, page(-1))
	ui.Column().Style(s.Width(s.Fill), s.Padding(28, 32, 24), s.When(compact, s.Padding(12, 32))).Children(func() {
		_, title, _ := d.status()
		ui.Text(title).Style(design.Display, s.FontSize(24), s.ScaleX(.90))
		if p.Check == "" {
			ui.Text(m.EnterCode).Style(s.MarginTop(8), s.MarginBottom(24))
			design.Seam(design.Ink)
			ui.Text(m.OneTimeCode).Style(design.Small, s.MarginTop(16))
			codePanel(p, m.TimeLeft, m.Expired)
			if d.Address != "" {
				ui.Text(m.ManualAddress+" "+d.Address).Style(design.Small, s.MarginBottom(8))
			}
			section(1, m.Macs)
			if len(d.Macs) == 0 {
				item("mac", m.NoMacs, nil)
			}
			for _, mac := range d.Macs {
				item("mac", mac.title(), func() { ui.Text(mac.Name).Style(design.Small, s.MaxLines(1), s.Ellipsis("…")) })
			}
			return
		}
		ui.Row().Style(design.Row, s.MarginTop(12), s.MarginBottom(20), s.When(compact, s.MarginTop(4), s.MarginBottom(8))).Children(func() {
			design.Icon("mac", 16)
			ui.Text(p.Name).Style(design.Grow, s.FontWeight(s.Semibold), s.SingleLine(true), s.Ellipsis("…")).Tooltip(p.Name)
		})
		design.Seam(design.Ink)
		ui.Text(m.Compare).Style(s.MarginTop(16), s.MarginBottom(10), s.When(compact, s.MarginTop(8), s.MarginBottom(6)))

		// Never offer approval until the complete check value and each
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
		ui.Column().Style(s.Width(s.Fill), s.Background(design.Panel), s.Padding(16, 12), s.Align(s.Center), s.When(compact, s.PaddingY(6))).Children(func() {
			require(ui.Text(p.Check).Style(s.Width(s.Fill), s.TextAlign(s.Center), s.Font("monospace"), s.FontSize(28), s.FontWeight(s.Semibold), s.When(compact, s.FontSize(18))))
		})
		section(1, m.MacRights).Style(s.When(compact, s.MarginTop(12), s.PaddingBottom(6)))
		authority := m.Authority
		if d.Administrator {
			authority = m.FullControl
		}
		for _, permission := range []struct{ picture, name, scope string }{
			{"terminal", m.RunCommand, authority},
			{"transfer", m.Transfer, m.FileScope},
			{"window", m.Capture, m.WindowScope},
		} {
			require(ui.Row().Style(design.Row, design.Bottom, s.MinHeight(48), s.PaddingY(12), s.When(compact, s.MinHeight(32), s.PaddingY(6))).Children(func() {
				design.Icon(permission.picture, 16)
				ui.Text(permission.name).Style(s.MinWidth(108))
				ui.Text(permission.scope).Style(design.Small, design.Grow, s.TextAlign(s.End))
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
		if allow && (p.Check == "" || reviewed.Peek() != p.Ticket) {
			return
		}
		a.apply(m.PairFailure, func() error { return a.backend.(pairingBackend).DecidePairing(p.Ticket, allow) })
	}
	if p.Check == "" {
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
	remaining := countdown(p.Expires)
	ui.DynamicOn(func() bool { return remaining.Get() > 0 }, func(valid bool) {
		if !valid || len(p.Code) != 6 {
			ui.Text(expired).Style(s.MarginTop(16))
			return
		}
		ui.Text(p.Code[:3]+" "+p.Code[3:]).Style(design.Display, s.FontSize(64), s.LetterSpacing(1.2), s.MarginTop(8))
		ui.Row().Style(design.Row, s.MarginTop(6), s.MarginBottom(16)).Children(func() {
			ui.Text(func() string {
				n := remaining.Get()
				return fmt.Sprintf("%d:%02d", n/60, n%60)
			}).Style(design.Display, s.FontSize(22), s.MinWidth(50))
			ui.Text(left).Style(design.Small)
			ruler := ui.Box().Style(design.Grow, s.Height(10)).Draw(func(p *ui.Painter, r ui.Rect) {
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
				p.StrokePath(&base, 1, design.Line)
				fraction := min(1, float32(remaining.Peek())/float32(access.EnrollmentLifetime.Seconds()))
				fill.MoveTo(r.X, y).LineTo(r.X+r.W*fraction, y)
				p.StrokePath(&fill, 1, design.Ink)
			})
			ui.Watch(remaining.Get, func(_, _ int) { ruler.Repaint() })
		})
	})
}
