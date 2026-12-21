package hostui

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A pending request gets a separate review surface. Delay enabling approval
// so a second click on Pair or Cancel cannot silently grant access.
func (a *app) pairing(d screen) {
	p, m := *d.Pair, d.words
	decide := func(allow bool) {
		a.apply(m.PairFailure, func() error { return a.backend.(pairingBackend).DecidePairing(p.Ticket, allow) })
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(20), s.PaddingY(28)).Children(func() {
		if p.Fingerprint == "" {
			ui.Text(m.EnterCode)
			ui.Row().Style(row, s.Gap(24)).Children(func() {
				ui.Text(p.Code).Style(s.Font("monospace"), s.FontSize(32), s.LetterSpacing(6), s.FontWeight(s.Bold))
				if !p.Expires.IsZero() {
					countdown(p.Expires)
				}
			})
			ui.Row().Style(row).Children(func() { a.button(m.Cancel, false, func() { decide(false) }) })
			return
		}
		ui.Row().Style(row).Children(func() {
			icon("mac")
			ui.Text(p.Name).Style(grow, s.FontWeight(s.Bold), s.FontSize(18))
		})
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Text(m.Compare).Style(small)
			ui.Text(p.Fingerprint).Style(s.Width(s.Fill), s.Font("monospace"), s.Padding(12), s.Background(panel))
		})
		ui.Text(m.Authority)
		guard := ui.NewSignal(true)
		ui.OnCleanup(ui.Current().After(600*time.Millisecond, func() { guard.Set(false) }))
		ui.Row().Style(row).Children(func() {
			a.button(m.Decline, false, func() { decide(false) })
			ui.Spacer()
			a.button(m.Approve, true, func() { decide(true) }).Disabled(func() bool { return guard.Get() || a.busy.Get() })
		})
	})
}

func countdown(expires time.Time) {
	remaining := ui.NewSignal("")
	view := ui.Current()
	var stop func()
	var tick func()
	tick = func() {
		seconds := max(0, int((time.Until(expires)+time.Second-1)/time.Second))
		remaining.Set(fmt.Sprintf("%d:%02d", seconds/60, seconds%60))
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
	ui.Text(remaining).Style(small, s.Font("monospace"))
}
