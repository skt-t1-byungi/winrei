package hostui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/design"
	"github.com/skt-t1-byungi/winrei/internal/host/locale"
)

var (
	secondary = s.Of(design.Outlined, s.MinHeight(36), s.MinWidth(96), s.PaddingX(16), s.Pressed(s.Background(design.Line)), s.Focused(s.BorderColor(design.Ink), s.BorderWidth(2)))
	// quiet is for actions inside a row, so the row's name leads.
	quiet = s.Of(s.MinHeight(36), s.PaddingX(10), s.Gap(6), s.Align(s.Center), s.BorderWidth(1), s.BorderColor(design.Paper), s.Radius(4), s.Hover(s.Background(design.Panel)), s.Pressed(s.Background(design.Line)), s.Focused(s.BorderColor(design.Ink), s.BorderWidth(2)))
)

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
		ui.Text("Windows "+strings.TrimPrefix(a.title, "WinRei ")).Style(design.Small, s.MarginLeft(4))
		ui.Show(slow, func() {
			ui.Text(func() string { return a.data.Get().words.Working }).Style(design.Small)
		})
	})
	guard := a.footerGuard()
	// A new state or a detail panel, also one that a slow write closes.
	first := true
	ui.Watch(func() string { return a.data.Get().rows() + a.opened.Get() }, func(_, _ string) {
		if !first {
			a.moved = time.Now()
		}
		first = false
	})
	ui.Dynamic(func() {
		d := a.data.Get()
		complete := d.Installed && a.complete.Get()
		body := ui.ScrollView().Style(s.Height(0), s.Grow(1), s.Width(s.Fill)).ObserveInput(a.observe)
		body.Children(func() {
			if d.pending() && !complete {
				pairing(d, body)
				return
			}
			ui.Column().Style(s.Width(s.Fill), s.Padding(24, 32, 0), s.When(compactSetup(d), s.PaddingTop(12))).Children(func() { header(d, complete) })
			design.Hairline()
			ui.Column().Style(s.Width(s.Fill), s.PaddingX(32)).Children(func() {
				if d.failed {
					// Recovery must not share a double-click target with
					// Install or Resume when a fast retry succeeds.
					ui.Row().Style(design.Row, s.MarginTop(24)).Children(func() {
						a.button(d.words.Retry, true, a.refresh)
						a.button(d.words.Quit, false, a.quit)
					})
					return
				}
				switch {
				case d.Repairable:
					item("power", d.words.Login, func() { ui.Text(d.words.Startup) })
				case !d.Installed:
					changes(d)
				case complete:
					if d.Paused {
						item("mac", d.words.PausedTitle, nil)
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
					readiness(d)
					a.macs(d)
					a.checks(d)
				}
			})
		})
	})
	ui.Show(func() bool { return !a.data.Get().failed }, func() { a.footer(guard) })
}

func compactSetup(d screen) func() bool {
	size := ui.Current().Size()
	return func() bool { return size.Get().Height < 468 && !d.Installed && !d.failed && !d.Repairable }
}

func header(d screen, complete bool) {
	_, title, detail := d.status()
	if detail == "" && d.Pair != nil {
		switch {
		case d.Pair.Exhausted:
			detail = d.words.TooMany
		case d.Pair.Expired:
			detail = d.words.Expired
		case d.Pair.Failed:
			detail = d.words.NotAdded
		}
	}
	// A note about the page's main action, not about any row below.
	if detail == "" && d.Installed && !d.Paused && len(d.Macs) > 0 && len(d.Notices) == 0 {
		detail = d.words.PauseHint
	}
	if complete {
		title, detail = d.words.Completed, d.words.Installed
	}
	design.Seam(design.Ink)
	compact := compactSetup(d)
	titlePanel := ui.Column().Style(s.Width(s.Fill), s.Padding(16, 0, 20), s.Gap(6), s.When(compact, s.Padding(8, 0, 12)))
	if d.Paused || d.Installed {
		titlePanel.Draw(cells(d.Paused))
	}
	titlePanel.Children(func() {
		ui.Show(func() bool { return !compact() }, func() {
			ui.Row().Style(design.Row).Children(func() {
				ui.Text(d.words.ThisPC).Style(design.Small, design.Grow)
				if d.Installed {
					archTag(d.Arch)
				}
			})
		})
		ui.Row().Style(design.Row).Children(func() {
			ui.Text(title).Style(design.Grow, design.Title)
		})
		if detail != "" {
			ui.Column().Style(s.Width(s.Fill), s.Align(s.Start)).Children(func() { ui.Text(detail).Style(design.Small, s.Background(design.Paper), s.PaddingRight(4)) })
		}
	})
}

// archTag stays legible on top of the cells.
func archTag(arch string) {
	ui.Text(strings.ToUpper(arch)).Style(design.Tag, s.Background(design.Paper), s.PaddingX(3))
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

// Sections stand 28 DIP apart, as on the Mac. No gap inside one comes close.
func section(number int, title string) ui.Element { return design.Section(number, title, 28) }

func item(iconID, label string, content func()) {
	ui.Row().Style(design.Row, design.Bottom, s.MinHeight(48), s.PaddingY(12)).Children(func() {
		design.Icon(iconID, 16)
		ui.Text(label).Style(design.Grow)
		if content != nil {
			content()
		}
	})
}

func badge(value string, yes, hold bool) {
	ui.Row().Style(s.Gap(7), s.Align(s.Center)).Children(func() {
		marker := ui.Box().Style(s.Size(8), s.NoShrink(true), s.BorderColor(design.Faint), s.BorderWidth(1))
		color := design.Muted
		if hold {
			marker.Style(s.BorderColor(design.Ink)).Draw(design.Stripes(design.Ink, 3))
			color = design.Ink
		} else if yes {
			marker.Style(s.Background(design.Ink), s.BorderColor(design.Ink))
			color = design.Ink
		}
		ui.Text(value).Style(s.TextColor(color), s.FontSize(12))
	})
}

func (a *app) checks(d screen) {
	m := d.words
	var details *ui.CollapsibleParts
	var end ui.Element
	ui.Row().Style(design.Row, design.Bottom, s.MarginTop(18)).Children(func() {
		details = ui.CollapsibleBase(a.expanded)
		details.Trigger.Label(m.Environment).Style(design.Grow, s.MinHeight(36), s.Gap(10), s.Align(s.Center), s.Radius(4), s.Hover(s.Background(design.Panel)), s.Focused(s.BorderWidth(1), s.BorderColor(design.Ink))).Children(func() {
			design.SectionTitle(2, m.Environment)
			arrow := ui.Box().Style(s.Size(16)).Draw(func(p *ui.Painter, r ui.Rect) {
				var path ui.Path
				if a.expanded.Peek() {
					path.MoveTo(r.X+4, r.Y+6).LineTo(r.X+8, r.Y+10).LineTo(r.X+12, r.Y+6)
				} else {
					path.MoveTo(r.X+6, r.Y+4).LineTo(r.X+10, r.Y+8).LineTo(r.X+6, r.Y+12)
				}
				p.StrokePath(&path, 1.5, design.Muted)
			})
			ui.Watch(a.expanded.Get, func(_, _ bool) { arrow.Repaint() })
		})
		ui.Show(a.expanded, func() {
			refresh := ui.ButtonBase().Label(m.Refresh).Disabled(a.busy)
			refresh.OnKey(func(e ui.KeyEvent) bool {
				// Reveal the last read-only row as Tab moves to the fixed footer.
				if e.Key == ui.KeyTab && e.Mods == 0 {
					end.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.End})
				}
				return false
			})
			refresh.OnClick(func() {
				a.restoreRefresh = refresh.Focused()
				a.refresh()
			}).Style(
				s.MinHeight(32), s.MinWidth(96), s.PaddingX(8), s.MarginRight(-8), s.Align(s.Center), s.Justify(s.End), s.Radius(4),
				s.Hover(s.Background(design.Panel)), s.Pressed(s.Background(design.Line)), s.Focused(s.BorderColor(design.Ink), s.BorderWidth(1))).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					design.Icon("refresh", 16)
					ui.Text(func() string {
						if a.refreshed.Get() {
							return m.Refreshed
						}
						return m.Refresh
					}).Style(design.Small)
				})
			})
			// A changed snapshot mounts a new button. Restore keyboard focus
			// on the current instance after it becomes enabled.
			ui.Effect(func() {
				if !a.busy.Get() && a.restoreRefresh {
					a.restoreRefresh = false
					refresh.AutoFocus()
				}
			})
		})
	})
	details.Panel(func(body ui.Element) {
		body.Style(s.Width(s.Fill))
		tools(d)
		end = ui.Box().Style(s.Height(16))
		body.ScrollIntoView(ui.ScrollIntoViewOptions{})
	})
}

func tools(d screen) {
	m := d.words
	type tool struct {
		pic, name string
		found     bool
	}
	tools := []tool{
		{"terminal", "PowerShell", d.PowerShell}, {"folder", "Git", d.Git},
		{"key", m.SSH, d.SSH}, {"transfer", m.SFTP, d.SFTP},
	}
	report := func(t tool) {
		value, good := m.Undetected, t.found
		if t.found {
			value = m.Detected
		}
		if t.pic == "key" {
			switch d.SSHService {
			case "running":
				value, good = m.Running, true
			case "stopped", "paused":
				value, good = m.Stopped, false
			}
		}
		badge(value, good, false)
	}
	size := ui.Current().Size()
	narrow := ui.NewMemo(func() bool { return size.Get().Width < 580 })
	ui.Dynamic(func() {
		if narrow.Get() {
			for _, t := range tools {
				item(t.pic, t.name, func() { report(t) })
			}
			return
		}
		for pair := range slices.Chunk(tools, 2) {
			ui.Row().Style(design.Row, design.Bottom, s.MinHeight(48), s.Gap(24), s.PaddingY(12)).Children(func() {
				for j, t := range pair {
					if j != 0 {
						ui.Box().Style(s.Width(1), s.Height(20), s.Background(design.Line))
					}
					ui.Row().Style(design.Grow, s.Align(s.Center), s.Gap(10)).Children(func() {
						design.Icon(t.pic, 16)
						ui.Text(t.name).Style(design.Grow)
						report(t)
					})
				}
			})
		}
	})
}

func (d screen) desktopStatus() string {
	if d.Desktop {
		return d.words.Available
	}
	if d.DesktopState == "unavailable" {
		return d.words.SignIn
	}
	return d.words.Unlock
}

func (d screen) rdpStatus() string {
	switch {
	case d.RDP:
		return d.words.Verified
	case d.RDPEnabled:
		return d.words.Enabled
	case d.RDPKnown:
		return d.words.Off
	default:
		return d.words.Unverified
	}
}

// Binary discovery cannot establish command access. Show each capability
// separately, as in the Mac device pane, even while the Host is paused.
func readiness(d screen) {
	m := d.words
	command := m.Unsupported
	if d.Pair != nil {
		command = m.Unverified
	}
	if d.Paused {
		command = m.PausedTitle
	}
	checks := []struct {
		pic, title, value string
		ready, hold       bool
	}{
		{"terminal", m.Commands, command, false, d.Paused},
		{"display", m.Desktop, d.desktopStatus(), d.Desktop, !d.Desktop},
		{"window", m.RDP, d.rdpStatus(), d.RDP, false},
	}
	size := ui.Current().Size()
	narrow := ui.NewMemo(func() bool { return size.Get().Width < 580 })
	ui.Dynamic(func() {
		if narrow.Get() {
			for _, c := range checks {
				item(c.pic, c.title, func() { badge(c.value, c.ready, c.hold) })
			}
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.MarginTop(16), s.BorderWidth(1, 0), s.BorderColor(design.Line), s.Align(s.Stretch)).Children(func() {
			for i, c := range checks {
				cell := ui.Column().Style(design.Grow, s.Gap(7), s.Padding(14, 12))
				if i > 0 {
					cell.Style(s.BorderWidth(0, 0, 0, 1), s.BorderColor(design.Line))
				}
				if c.hold {
					cell.Draw(design.Stripes(design.Line, 8))
				}
				cell.Children(func() {
					ui.Row().Style(design.Row, s.Gap(6)).Children(func() {
						design.Icon(c.pic, 14)
						ui.Text(c.title).Style(design.Small, design.Grow)
					})
					badge(c.value, c.ready, c.hold)
				})
			}
		})
	})
}

func changes(d screen) {
	m := d.words
	section(1, m.Changes)
	item("folder", m.Scope, func() { ui.Text(m.User) })
	item("power", m.Login, func() { ui.Text(m.Startup) })
	ui.Text(m.Preview).Style(design.Small, s.MarginTop(16))
	ui.Box().Style(s.Height(16))
}

func (a *app) language() {
	// Keep the selector mounted while localized content changes, so keyboard
	// focus and the current selection survive a language change.
	var restore bool
	ui.Watch(a.choice.Get, func(tag, _ string) {
		d := a.data.Peek()
		if tag != d.Language {
			restore = true
			a.apply(d.words.LanguageFailure, func() error { return a.backend.SetLanguage(tag) })
		}
	})
	trigger := ui.SelectNamed(a.choice, append([]string{""}, locale.Tags()...), func(tag string) string {
		if tag == "" {
			return a.data.Get().words.System + " · " + locale.For(a.defaultLanguage).Name
		}
		return locale.For(tag).Name
	}).Label(func() string { return a.data.Get().words.Language }).Disabled(a.busy).Style(
		s.MinWidth(144), s.MinHeight(36), s.PaddingX(8), s.Gap(12), s.Radius(4), s.BorderWidth(1), s.BorderColor(design.Rail),
		s.Background(design.Rail), s.Hover(s.Background(design.Line)), s.Focused(s.BorderWidth(1), s.BorderColor(design.Ink)))
	ui.Watch(a.busy.Get, func(busy, _ bool) {
		if !busy && restore {
			restore = false
			trigger.Focus()
		}
	})
}

// rows changes whenever a new state moves the buttons of the page or gives
// them another meaning: a Mac came or went, connected or lost its access.
func (d screen) rows() string {
	var b strings.Builder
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
	ui.Show(func() bool { return a.failure.Get() != "" }, func() {
		ui.Text(a.failure).Style(design.Small, s.Padding(8, 32))
	})
	size := ui.Current().Size()
	ui.Row().Style(design.Row, s.Background(design.Rail), s.BorderWidth(1, 0, 0, 0), s.BorderColor(design.Line), s.Padding(16, 32), s.When(func() bool { return size.Get().Width < 540 }, s.PaddingX(16), s.Gap(8))).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() { design.Icon("language", 16); a.language() })
		ui.Spacer()
		ui.Dynamic(func() {
			d := a.data.Get()
			m := d.words
			if d.pending() && !a.complete.Get() {
				a.pairActions(d, guard)
			} else if d.Repairable {
				button(m.Quit, false, a.quit)
				button(m.Repair, true, func() {
					a.perform(m.RepairFailed, a.backend.(repairBackend).Repair, func(after screen) {
						if after.Installed {
							a.openSettings()
						} else {
							a.failure.Set(m.RepairFailed)
						}
					})
				})
			} else if !d.Installed {
				button(m.Cancel, false, a.quit)
				button(m.Install, true, a.install)
			} else if a.complete.Get() {
				button(m.Settings, a.hide == nil, a.openSettings)
				if a.hide != nil {
					button(m.Done, true, a.hide)
				}
			} else {
				button(d.toggle(), true, func() {
					a.pause(!d.Paused)
				})
			}
		})
	})
}
