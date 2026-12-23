package hostui

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/design"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/locale"
)

func (d screen) pending() bool { return d.Pair != nil && d.Pair.Ticket != "" }

// The code and what it grants belong together. Whoever enters the code gets
// that access without another question, so both must be in view at once, at the
// smallest window too. Everything else on this page comes below them.
func pairing(d screen, body ui.Element) {
	p, m := *d.Pair, d.words
	size := ui.Current().Size()
	small := ui.NewMemo(func() bool { return size.Get().Height < roomyCode })
	scroll := ui.NewScrollState()
	body.TrackScroll(scroll)
	page := func(dir float32) func() {
		return func() { scroll.ScrollTo(0, scroll.Y()+dir*body.Bounds().H*.75) }
	}
	ui.Shortcut(0, ui.KeyPageDown, page(1))
	ui.Shortcut(0, ui.KeyPageUp, page(-1))
	ui.Column().Style(s.Width(s.Fill), s.Padding(28, 32, 16), s.When(small.Get, s.Padding(10, 32, 12))).Children(func() {
		ui.Text(m.PairMac).Style(design.Display, s.FontSize(24), s.ScaleX(.90), s.When(small.Get, s.FontSize(20)))
		ui.Text(m.EnterCode).Style(s.MarginTop(8), s.MarginBottom(24), s.When(small.Get, s.MarginTop(2), s.MarginBottom(8)))
		design.Seam(design.Ink)
		ui.Dynamic(func() { codePanel(p, m, small.Get()) })
		section(1, m.MacRights).Style(s.When(small.Get, s.MarginTop(8), s.PaddingBottom(4)))
		authority := m.Authority
		if d.Administrator {
			authority = m.FullControl
		}
		for _, right := range []struct{ picture, name, scope string }{
			{"terminal", m.RunCommand, authority},
			{"transfer", m.Transfer, m.FileScope},
			{"window", m.Capture, m.WindowScope},
		} {
			ui.Row().Style(design.Row, design.Bottom, s.MinHeight(48), s.PaddingY(12), s.When(small.Get, s.MinHeight(28), s.PaddingY(4))).Children(func() {
				design.Icon(right.picture, 16)
				ui.Text(right.name).Style(s.MinWidth(108))
				ui.Text(right.scope).Style(design.Small, design.Grow, s.TextAlign(s.End))
			})
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.MarginTop(10)).Children(func() {
			ui.Show(small, func() { ui.Text(m.HideHint).Style(design.Small) })
			if d.Address != "" {
				ui.Text(m.ManualAddress + " " + d.Address).Style(design.Small)
			}
			if n := len(d.Notices); n > 0 {
				ui.Text(fmt.Sprintf(m.Unread, n)).Style(design.Small)
			}
		})
	})
}

// roomyCode is the least view height that fits the page without scrolling.
const roomyCode = 624

// Ignore a click that was meant for the page before.
func (a *app) pairActions(d screen, transition *ui.Signal[bool]) {
	p := *d.Pair
	a.button(d.words.Cancel, false, func() {
		current := a.data.Peek()
		if transition.Peek() || a.complete.Peek() || !current.pending() || current.Pair.Ticket != p.Ticket {
			return
		}
		a.cancelPairing(p.Ticket)
	})
}

// Format the six ASCII digits for reading only. The exchange owns the value.
// A small window has the timer beside the digits.
func codePanel(p access.PairView, m *locale.Text, small bool) {
	remaining := countdown(p.Expires)
	digits := func(size float32) ui.Element {
		return ui.Text(p.Code[:3]+" "+p.Code[3:]).Style(design.Display, s.FontSize(size), s.LetterSpacing(1.2), s.SingleLine(true))
	}
	timer := func(end float32) {
		ui.Row().Style(design.Row, s.MarginTop(6), s.MarginBottom(end), s.When(func() bool { return small }, design.Grow, s.MarginTop(0))).Children(func() {
			ui.Text(func() string {
				n := remaining.Get()
				return fmt.Sprintf("%d:%02d", n/60, n%60)
			}).Style(design.Display, s.FontSize(22), s.MinWidth(50))
			ui.Text(m.TimeLeft).Style(design.Small)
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
	}
	ui.DynamicOn(func() bool { return remaining.Get() > 0 }, func(valid bool) {
		if !valid || len(p.Code) != 6 {
			ui.Text(m.Expired).Style(s.MarginTop(16))
			return
		}
		if small {
			ui.Row().Style(design.Row, s.Gap(20), s.MarginTop(4)).Children(func() {
				digits(44).Style(s.NoShrink(true))
				timer(0)
			})
			return
		}
		ui.Text(m.OneTimeCode+" · "+m.HideHint).Style(design.Small, s.MarginTop(16))
		digits(64).Style(s.MarginTop(8))
		timer(0)
	})
}
