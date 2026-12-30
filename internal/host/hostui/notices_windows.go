package hostui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/design"
)

// notices come before the Macs. Nobody on this PC approved these, so each one
// stays until the owner has answered it.
func (a *app) notices(d screen) {
	for _, n := range d.Notices {
		a.notice(d, n)
	}
}

func (a *app) notice(d screen, n Notice) {
	m, b := d.words, a.backend.(pairingBackend)
	title, text := m.NewMacIn, m.IsMine
	switch {
	case !n.Live && n.Used:
		title, text = m.NewMacGone, m.EndedDetail
	case !n.Live:
		title, text = m.NewMacUnused, m.UnusedDetail
	case !n.Used:
		title, text = m.NewMacComing, m.StrangerHint
	}
	if d.Administrator && n.Live {
		text = strings.TrimRight(text, ".。") + m.End + m.AdminLimit
	}
	size := ui.Current().Size()
	small := func() bool { return size.Get().Height < 480 }
	ui.Column().Style(s.Width(s.Fill), s.Background(design.Panel), s.Padding(16, 16, 14), s.MarginTop(16), s.Gap(12), s.When(small, s.Padding(10, 14), s.MarginTop(8), s.Gap(8))).Children(func() {
		ui.Row().Style(design.Row).Children(func() {
			ui.Text(title).Style(design.Small, design.Grow)
			if n.Live && !n.Used {
				ui.Text(remaining(d, n.Mac.Waiting)).Style(design.Small)
			}
		})
		ui.Row().Style(design.Row).Children(func() {
			design.Icon("mac", 20)
			names(n.Mac, s.FontSize(17), s.FontWeight(s.Semibold))
		})
		ui.Text(text).Style(s.FontSize(12))
		// Neither answer is stronger, so the page doesn't suggest one.
		answer := func(label, failure string, step func() error) {
			a.button(label, false, func() {
				if !a.early() { // a notice can appear under the pointer
					a.apply(failure, step)
				}
			}).Label(fmt.Sprintf("%s · %s · %s", label, n.Mac.both(), d.made(n.Mac)))
		}
		ui.Row().Style(design.Row, s.Justify(s.End)).Children(func() {
			if n.Live {
				answer(m.Disconnect, m.DisconnectFailure, func() error { return a.backend.Revoke(n.Mac) })
			}
			answer(m.Close, m.DismissFailure, func() error { return b.Dismiss(n.Mac) })
		})
	})
}

// remaining counts down to the moment when an unused grant lapses.
func remaining(d screen, end time.Time) func() string {
	left := countdown(end)
	return func() string {
		n := left.Get()
		return fmt.Sprintf(d.words.TimeLeft, fmt.Sprintf("%d:%02d", n/60, n%60))
	}
}

// made is the date of a grant. It has a time only if another one with the same
// names would otherwise read the same, as after connecting a Mac twice.
func (d screen) made(m Mac) (at string) {
	if m.Made.IsZero() {
		return d.words.Undated
	}
	for _, layout := range []string{time.DateOnly, "2006-01-02 15:04", time.DateTime} {
		at = m.Made.Local().Format(layout)
		same := func(o Mac) bool {
			return o.Enrollment != m.Enrollment && o.both() == m.both() && !o.Made.IsZero() && o.Made.Local().Format(layout) == at
		}
		if !slices.ContainsFunc(d.Macs, same) && !slices.ContainsFunc(d.Notices, func(n Notice) bool { return same(n.Mac) }) {
			break
		}
	}
	return fmt.Sprintf(d.words.Since, at)
}
