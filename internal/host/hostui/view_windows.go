package hostui

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/design"
)

var secondary = s.Of(design.Outlined, s.MinHeight(36), s.MinWidth(96), s.PaddingX(16), s.When(compact, s.PaddingX(8)), s.Pressed(s.Background(design.Line)), s.Focused(s.BorderColor(design.Ink), s.BorderWidth(2)))

func (a *app) button(label string, primary bool, action func()) ui.Element {
	return a.guardedButton(label, primary, nil, action)
}

// Bind Disabled once. A second binding could overwrite a still-active guard
// when a settings write ends. Recheck the same predicate on activation.
func (a *app) guardedButton(label string, primary bool, blocked func() bool, action func()) ui.Element {
	disabled := func() bool { return a.busy.Get() || blocked != nil && blocked() }
	el := design.Button(label, primary, secondary).OnClick(func() {
		if !disabled() {
			action()
		}
	}).Disabled(disabled).Style(s.Disabled(s.Opacity(.62)))
	if primary {
		el.Style(s.MinWidth(112))
	}
	return el
}

func (a *app) view() {
	ui.Shortcut(ui.Ctrl, ui.KeyQ, a.quit)
	design.Theme(14)
	followTextSize(a.minimumPage)
	size := ui.Current().Size()
	// Avoid flashing a busy indicator on the usual short read.
	slow := ui.NewSignal(false)
	ui.Watch(a.busy.Get, func(busy, _ bool) {
		if busy {
			ui.OnCleanup(ui.Current().After(300*time.Millisecond, func() { slow.Set(true) }))
		} else {
			slow.Set(false)
		}
	})
	ui.Row().DragWindow().Style(design.Row, design.Bottom, s.Height(40), s.PaddingX(20)).Children(func() {
		design.Lockup(16, 54, 16)
		ui.Show(func() bool { return !compact() || !slow.Get() }, func() {
			ui.Text("Windows "+strings.TrimPrefix(a.title, "WinRei ")).Style(design.Small, s.MarginLeft(4))
		})
		ui.Show(slow, func() {
			ui.Text(a.words.Working).Style(design.Small)
		})
	})
	guard := a.footerGuard()
	// A new state or a name being edited, also one that a slow write closes.
	first := true
	ui.Watch(func() string { return a.data.Get().rows() + a.opened.Get() + strings.Join(a.failures.Get(), "\n") }, func(_, _ string) {
		if !first {
			a.moved = time.Now()
		}
		first = false
	})
	ui.Dynamic(func() {
		d := a.data.Get()
		complete := d.Installed && a.complete.Get()
		small := func() bool { return size.Get().Height < 480 }
		body := ui.ScrollView().Style(s.Height(0), s.Grow(1), s.Width(s.Fill)).ObserveInput(a.observe)
		body.Children(func() {
			if d.pending() && !complete {
				a.pairing(d, body)
				return
			}
			ui.Column().Style(s.Width(s.Fill), s.Padding(24, 32, 0), s.When(small, s.PaddingTop(12)), s.When(compact, s.PaddingX(16))).Children(func() { header(d, complete, small) })
			design.Hairline()
			ui.Column().Style(s.Width(s.Fill), s.PaddingX(32), s.When(compact, s.PaddingX(16))).Children(func() {
				if d.failed {
					// Recovery must not share a double-click target with
					// Install or Resume when a fast retry succeeds.
					ui.Row().Style(design.Row, s.MarginTop(24)).Children(func() {
						a.button(d.words.Retry, true, a.refresh)
						a.button(d.words.Quit, false, a.quit)
					})
					return
				}
				a.problems(d, body)
				switch {
				case d.Repairable:
					item("power", d.words.Login, func() { ui.Text(d.words.Startup) })
				case !d.Installed:
					changes(d)
				case complete:
					if d.Paused {
						item("mac", d.words.Paused, nil)
						ui.Text(d.words.ResumeHint).Style(design.Small, s.MarginTop(12))
					}
					if a.hide != nil {
						ui.Row().Style(design.Row, s.MarginTop(24)).Children(func() {
							design.Icon("window", 16)
							ui.Text(d.words.TrayHint).Style(design.Grow)
						})
					}
				default:
					a.notices(d)
					a.macs(d)
				}
				ui.Box().Style(s.Height(16))
			})
		})
	})
	// The page with a code has no room for more than a line.
	ui.Show(func() bool { d := a.data.Get(); return d.pending() && !a.complete.Get() && len(a.failures.Get()) > 0 }, func() {
		ui.Row().Style(design.Row, s.Padding(4, 32, 6)).Children(func() {
			design.Icon("stop", 16)
			ui.Text(func() string { return strings.Join(a.failures.Get(), " ") }).Style(design.Grow, s.FontSize(12), s.FontWeight(s.Semibold))
		})
	})
	ui.Show(func() bool {
		d := a.data.Get()
		return !d.failed && (!d.Installed || d.pending() || d.toggle() != "" || d.offers())
	}, func() { a.footer(guard) })
}

// header names this PC, as the list on a Mac does, and tells in one line
// whether Macs can use it.
func header(d screen, complete bool, small func() bool) {
	m := d.words
	design.Seam(design.Ink)
	panel := ui.Column().Style(s.Width(s.Fill), s.Padding(16, 0, 20), s.Gap(8), s.When(small, s.Padding(8, 0, 12), s.Gap(4)))
	if d.Installed {
		panel.Draw(cells(d.Paused))
	}
	panel.Children(func() {
		_, state := d.status()
		title, detail := state, ""
		switch {
		case complete:
			title, detail = m.Completed, m.Installed
		case d.failed:
			detail = m.ReadHint
		case d.Repairable:
			detail = m.RepairDetail
		case !d.Installed:
			detail = m.SetupDetail
		default:
			ui.Text(m.ThisPC).Style(design.Small)
			ui.Text(d.Name).Style(design.Title)
			ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
				d.badge(state)
				if detail := d.aside(); detail != "" {
					ui.Text(detail).Style(design.Small, s.Background(design.Paper), s.PaddingRight(4), s.MinWidth(0))
				}
			})
			return
		}
		ui.Text(title).Style(design.Title)
		ui.Text(detail).Style(design.Small)
	})
}

// badge is the state with its mark: filled, striped or hollow.
func (d screen) badge(state string) {
	ui.Row().Style(s.Gap(7), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		mark := ui.Box().Style(s.Size(8), s.NoShrink(true), s.BorderColor(design.Ink), s.BorderWidth(1))
		text := ui.Text(state).Style(s.FontSize(12))
		switch {
		case d.unreachable():
			mark.Style(s.BorderWidth(1.5))
			text.Style(s.FontWeight(s.Semibold))
		case d.Paused:
			mark.Draw(design.Stripes(design.Ink, 3))
		default:
			mark.Style(s.Background(design.Ink))
		}
	})
}

// aside says what the state means for the Macs. Trouble gets a panel of its
// own instead.
func (d screen) aside() string {
	switch {
	case !d.pairs:
		return d.words.Preview
	case d.unreachable():
		return ""
	case d.Paused && len(d.Macs) == 0:
		return d.words.OpensHere
	case d.Paused:
		return d.words.PausedDetail
	case len(d.Macs) > 0:
		return d.words.CanUse
	}
	return ""
}

// problems come first on the page: what is wrong, and the step that helps.
func (a *app) problems(d screen, body ui.Element) {
	m := d.words
	ui.Dynamic(func() {
		failures := a.failures.Get()
		for _, failure := range failures {
			detail, retry := "", (func())(nil)
			if failure == m.PauseFailure {
				if len(d.Macs) > 0 {
					detail = m.StillOpen
				}
				retry = func() { a.button(m.Retry, true, func() { a.pause(true) }) }
			}
			problem("stop", failure, detail, retry)
		}
		if len(failures) > 0 {
			body.ScrollTo(0, 0)
		}
	})
	if !d.Installed || a.complete.Peek() {
		return
	}
	if title, detail := d.trouble(); d.unreachable() && title != "" {
		icon := "refresh" // it mends itself
		if d.Route == "port-conflict" {
			icon = ""
		}
		problem(icon, title, detail, nil)
	}
	if ended := d.ended(); ended != "" && d.offers() {
		problem("", ended, m.NewCode, nil)
	}
}

// ended says why the last code closed without a Mac.
func (d screen) ended() string {
	switch {
	case d.Pair == nil:
		return ""
	case d.Pair.Exhausted:
		return d.words.TooMany
	case d.Pair.Expired:
		return d.words.Expired
	case d.Pair.Failed:
		return d.words.NotAdded
	}
	return ""
}

func problem(icon, title, detail string, action func()) {
	ui.Row().Style(design.Row, s.Background(design.Panel), s.Padding(14), s.MarginTop(16), s.Gap(12)).Children(func() {
		if icon != "" {
			design.Icon(icon, 20)
		} else {
			attention(20)
		}
		ui.Column().Style(design.Grow, s.Gap(5)).Children(func() {
			ui.Text(title).Style(s.FontWeight(s.Semibold))
			if detail != "" {
				ui.Text(detail).Style(s.FontSize(12))
			}
		})
		if action != nil {
			action()
		}
	})
}

// attention marks what the owner should read. It is no safety stop.
func attention(size float32) {
	ui.Box().Style(s.Size(size), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, design.Ink, r.W/2)
		x := r.X + r.W/2 - 1
		p.Fill(ui.Rect{X: x, Y: r.Y + r.H*.24, W: 2, H: r.H * .32}, design.Paper, 1)
		p.Fill(ui.Rect{X: x, Y: r.Y + r.H*.68, W: 2, H: 2}, design.Paper, 1)
	})
}

// cells fade out before they reach the label, keeping the title legible even
// at the minimum width. Hold uses a more visible slate field.
func cells(hold bool) func(*ui.Painter, ui.Rect) {
	tint, strongest := design.Mist, float32(.30)
	if hold {
		tint, strongest = design.Slate, .55
	}
	return design.Cells(24, tint, func(column int, width float32) float32 {
		offset := design.CellWidth * float32(column+1)
		return strongest * min(1, max(0, (width*.54-offset)/(width*.39)))
	})
}

func item(iconID, label string, content func()) {
	ui.Row().Style(design.Row, design.Bottom, s.MinHeight(48), s.PaddingY(12)).Children(func() {
		design.Icon(iconID, 16)
		ui.Text(label).Style(design.Grow)
		if content != nil {
			content()
		}
	})
}

func changes(d screen) {
	m := d.words
	design.Section(1, m.Changes, 28)
	item("folder", m.Scope, func() { ui.Text(m.User) })
	item("power", m.Login, func() { ui.Text(m.Startup) })
	ui.Text(m.Preview).Style(design.Small, s.MarginTop(16))
}

// rows changes whenever a new state moves the buttons of the page or gives
// them another meaning: a Mac came or went, connected or lost its access, or a
// problem appeared above them.
func (d screen) rows() string {
	var b strings.Builder
	fmt.Fprintln(&b, d.Route, d.ended())
	for _, n := range d.Notices {
		fmt.Fprintln(&b, "notice", n.Mac.Enrollment, n.Live)
	}
	for _, m := range d.Macs {
		fmt.Fprintln(&b, "mac", m.ID, m.Enrollment, m.Waiting.IsZero())
	}
	return b.String()
}

func (a *app) footerGuard() *ui.Signal[bool] {
	// Start the guard when the replacement actions appear, even after slow
	// writes or spontaneous updates. A new transition cancels the old timer.
	type actions struct {
		setup, repair, complete, paused, failed bool
		ticket                                  string
	}
	guard := ui.NewSignal(false)
	first := true
	ui.Watch(func() actions {
		d := a.data.Get()
		state := actions{setup: !d.Installed, repair: d.Repairable, complete: a.complete.Get(), paused: d.Paused, failed: d.failed}
		if d.pending() {
			state.ticket = d.Pair.Ticket
		}
		return state
	}, func(_, _ actions) {
		if first {
			first = false
			return
		}
		a.moved = time.Now()
		guard.Set(true)
		ui.OnCleanup(ui.Current().After(settling, func() { guard.Set(false) }))
	})
	return guard
}

func (a *app) footer(guard *ui.Signal[bool]) {
	button := func(label string, primary bool, action func()) { a.guardedButton(label, primary, guard.Get, action) }
	ui.Row().Style(design.Row, s.Background(design.Rail), s.BorderWidth(1, 0, 0, 0), s.BorderColor(design.Line), s.Padding(16, 32), s.When(compact, s.Padding(8, 16))).Children(func() {
		ui.Dynamic(func() {
			hint := ""
			if d := a.data.Get(); d.pending() && !a.complete.Get() {
				hint = d.words.HideHint // beside the way out, in every window size
			}
			ui.Text(hint).Style(design.Small, design.Grow)
		})
		ui.Dynamic(func() {
			d := a.data.Get()
			m := d.words
			if d.pending() && !a.complete.Get() {
				a.pairActions(d, guard)
			} else if d.Repairable {
				button(m.Quit, false, a.quit)
				button(m.Repair, true, func() {
					a.perform(or(m.RepairFailed, a.backend.(repairBackend).Repair), func(after screen) {
						if after.Installed {
							a.openSettings()
						} else {
							a.failures.Set([]string{m.RepairFailed})
						}
					})
				})
			} else if !d.Installed {
				button(m.Cancel, false, a.quit)
				button(m.Install, true, a.install)
			} else if a.complete.Get() {
				button(m.Open, a.hide == nil, a.openSettings)
				if a.hide != nil {
					button(m.Done, true, a.hide)
				}
			} else {
				// The strong button is the next step, and pausing is none.
				if label := d.toggle(); label != "" {
					button(label, d.Paused, func() { a.pause(!d.Paused) })
				}
				// Otherwise the list has a row for it.
				if d.offers() && d.urges() {
					button(m.ConnectMac, true, a.connect)
				}
			}
		})
	})
}
