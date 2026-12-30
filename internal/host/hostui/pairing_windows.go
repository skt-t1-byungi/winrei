package hostui

import (
	"cmp"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/design"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/locale"
)

func (d screen) pending() bool { return d.Pair != nil && d.Pair.Ticket != "" }

// The code and what it grants belong together. Whoever enters the code gets
// that access without another question, so both must be in view at once, at the
// smallest window too. There the address moves below them.
func (a *app) pairing(d screen, body ui.Element) {
	p, m := *d.Pair, d.words
	size := ui.Current().Size()
	small := ui.NewMemo(func() bool {
		if len(a.failures.Get()) > 0 {
			return size.Get().Height < roomyCode+failureLine
		}
		return size.Get().Height < roomyCode
	})
	roomy := func() bool { return !small.Get() }
	scroll := ui.NewScrollState()
	body.TrackScroll(scroll)
	page := func(dir float32) func() {
		return func() { scroll.ScrollTo(0, scroll.Y()+dir*body.Bounds().H*.75) }
	}
	ui.Shortcut(0, ui.KeyPageDown, page(1))
	ui.Shortcut(0, ui.KeyPageUp, page(-1))
	address := func() {
		if d.Address != "" {
			ui.Text(fmt.Sprintf(m.FromAddress, d.Address)).Style(design.Small, s.MarginTop(4))
		}
	}
	ui.Column().Style(s.Width(s.Fill), s.Padding(20, 32, 10), s.When(small.Get, s.Padding(4, 32))).Children(func() {
		ui.Show(roomy, func() {
			ui.Text(m.ConnectMac).Style(design.Display, s.FontSize(24), s.ScaleX(.90), s.MarginBottom(8))
		})
		ui.Text(fmt.Sprintf(m.FromList, cmp.Or(d.Announced, d.Name)))
		ui.Show(roomy, address)
		ui.Box().Style(s.Height(12), s.When(small.Get, s.Height(4)))
		design.Seam(design.Ink)
		ui.Dynamic(func() { codePanel(p, m, small.Get()) })
		if d.Administrator || d.Public {
			warning(d, small.Get)
		}
		ui.Text(m.MacRights).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.MarginTop(14), s.MarginBottom(4), s.When(small.Get, s.MarginTop(6), s.MarginBottom(0)))
		for _, right := range []struct{ picture, name, scope string }{
			{"terminal", m.RunCommand, m.Authority},
			{"transfer", m.Transfer, m.FileScope},
			{"window", m.Capture, m.WindowScope},
		} {
			ui.Row().Style(design.Row, design.Bottom, s.MinHeight(34), s.When(small.Get, s.MinHeight(21))).Children(func() {
				design.Icon(right.picture, 16)
				ui.Text(right.name).Style(s.MinWidth(108))
				ui.Text(right.scope).Style(design.Small, design.Grow, s.TextAlign(s.End))
			})
		}
		ui.Show(small, address)
		if n := len(d.Notices); n > 0 {
			ui.Text(fmt.Sprintf(m.Unread, n)).Style(design.Small, s.MarginTop(8))
		}
	})
}

// warning stands apart from the rights below it. Access starts with the code,
// so this is the last moment to read it. The worse of two is the title.
func warning(d screen, small func() bool) {
	m := d.words
	title, detail := m.AdminTitle, m.AdminLimit
	switch {
	case !d.Administrator:
		title, detail = m.PublicTitle, m.PublicDetail
	case d.Public:
		detail += "\n" + m.PublicTitle + m.End + m.PublicDetail
	}
	ui.Row().Style(design.Row, s.Background(design.Panel), s.BorderWidth(0, 0, 0, 4), s.BorderColor(design.Ink), s.Padding(14, 14, 14, 12), s.Gap(12), s.MarginTop(16), s.When(small, s.Padding(5, 12), s.MarginTop(4))).Children(func() {
		attention(20)
		ui.Column().Style(design.Grow, s.Gap(5), s.When(small, s.Gap(1))).Children(func() {
			ui.Text(title).Style(s.FontSize(15), s.FontWeight(s.Bold))
			ui.Text(detail).Style(s.FontSize(12))
		})
	})
}

// roomyCode is the least view height that fits the page without scrolling, and
// failureLine what a line about a failure above the footer takes from it.
const roomyCode, failureLine = 602, 28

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
	before, after, _ := strings.Cut(m.TimeLeft, "%s")
	timer := func() {
		ui.Row().Style(design.Row, s.MarginTop(6), s.When(func() bool { return small }, design.Grow, s.MarginTop(0))).Children(func() {
			if before != "" {
				ui.Text(strings.TrimSpace(before)).Style(design.Small)
			}
			ui.Text(func() string {
				n := remaining.Get()
				return fmt.Sprintf("%d:%02d", n/60, n%60)
			}).Style(design.Display, s.FontSize(22), s.MinWidth(50))
			if after != "" {
				ui.Text(strings.TrimSpace(after)).Style(design.Small)
			}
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
				timer()
			})
			return
		}
		digits(64).Style(s.MarginTop(12))
		timer()
	})
}
