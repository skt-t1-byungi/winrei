package hostui

import (
	"embed"
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/host/locale"
)

//go:embed assets/*
var assets embed.FS

func asset(name string) []byte {
	b, err := assets.ReadFile("assets/" + name)
	if err != nil {
		panic(err)
	}
	return b
}

const face = "WinRei Display"

var (
	ink        = s.Hex("#1B1F24")
	paper      = s.Hex("#FFFFFF")
	footerTint = s.Hex("#F8FAFC")
	panel      = s.Hex("#F2F6F9")
	rule       = s.Hex("#E2E8ED")
	slate      = s.Hex("#626F7C")
	faint      = s.Hex("#8594A2")
	red        = s.Hex("#C8323C")
	row        = s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(10))
	grow       = s.Of(s.Width(0), s.Grow(1))
	bottom     = s.Of(s.BorderWidth(0, 0, 1, 0), s.BorderColor(rule))
	small      = s.Of(s.FontSize(12), s.TextColor(slate))
	secondary  = s.Of(s.MinHeight(36), s.MinWidth(96), s.PaddingX(16), s.Background(paper), s.BorderWidth(1), s.BorderColor(s.Hex("#CFD8E0")), s.Radius(4), s.Hover(s.Background(panel)), s.Pressed(s.Background(rule)), s.Focused(s.BorderColor(ink), s.BorderWidth(2)))
	icons      = map[string]*ui.SVG{}
	wordmark   *ui.Bitmap
)

func init() {
	files, _ := assets.ReadDir("assets")
	for _, f := range files {
		if name, ok := strings.CutSuffix(f.Name(), ".svg"); ok {
			icons[name] = ui.MustParseSVG(asset(f.Name()))
		}
	}
	var err error
	wordmark, err = ui.DecodeBitmap(asset("wordmark-inapp.png"))
	if err != nil {
		panic(err)
	}
}

func icon(id string) { ui.Image(icons[id]).Style(s.Size(16), s.NoShrink(true)) }

func (a *app) button(label string, primary bool, action func()) ui.Element {
	return a.guardedButton(label, primary, nil, action)
}

// Bind Disabled once. A second binding could overwrite a still-active guard
// when a settings write ends. Recheck the same predicate on activation.
func (a *app) guardedButton(label string, primary bool, blocked func() bool, action func()) ui.Element {
	disabled := func() bool { return a.busy.Get() || blocked != nil && blocked() }
	el := ui.ButtonBase().Label(label).OnClick(func() {
		if !disabled() {
			action()
		}
	}).Disabled(disabled).Style(secondary, s.Disabled(s.Opacity(.62)))
	fg := ink
	if primary {
		fg = paper
		el.Style(s.MinWidth(112), s.Background(ink), s.BorderWidth(0), s.Radius(2), s.Hover(s.Background(s.Hex("#354353"))), s.Pressed(s.Background(slate)), s.Focused(s.BorderWidth(2), s.BorderColor(faint))).DrawOver(func(p *ui.Painter, r ui.Rect) {
			var path ui.Path
			path.MoveTo(r.X+r.W-7, r.Y).LineTo(r.X+r.W, r.Y).LineTo(r.X+r.W, r.Y+7).Close()
			p.FillPath(&path, paper)
		})
	}
	return el.Children(func() { ui.Text(label).Style(s.TextColor(fg), s.SingleLine(true)) })
}

func (a *app) view() {
	ui.Shortcut(ui.Ctrl, ui.KeyQ, a.quit)
	t := ui.LightTheme().WithAccent(ink)
	t.Background = paper
	t.Text = ink
	t.TextMuted = slate
	ui.Current().SetTheme(t)
	ui.Current().Root().Style(s.Background(paper), s.FontSize(14), s.TextColor(ink))
	// Avoid flashing a busy indicator on the usual short read.
	slow := ui.NewSignal(false)
	ui.Watch(a.busy.Get, func(busy, _ bool) {
		if busy {
			ui.OnCleanup(ui.Current().After(300*time.Millisecond, func() { slow.Set(true) }))
		} else {
			slow.Set(false)
		}
	})
	ui.Row().DragWindow().Style(row, bottom, s.Height(40), s.PaddingX(20)).Children(func() {
		ui.Image(icons["mark-color"]).Style(s.Size(16))
		ui.Image(wordmark).Label("win:rei").Style(s.Size(54, 16))
		ui.Text("Windows "+strings.TrimPrefix(a.title, "WinRei ")).Style(small, s.MarginLeft(4))
		ui.Show(slow, func() {
			ui.Text(func() string { return a.data.Get().words.Working }).Style(small)
		})
	})
	reviewed := ui.NewSignal("")
	ui.Dynamic(func() {
		d := a.data.Get()
		complete := d.Installed && a.complete.Get()
		body := ui.ScrollView().Style(s.Height(0), s.Grow(1), s.Width(s.Fill))
		body.Children(func() {
			if d.pending() && !complete {
				pairing(d, body, reviewed)
				return
			}
			ui.Column().Style(s.Width(s.Fill), s.Padding(24, 32, 0), s.When(compactSetup(d), s.PaddingTop(12))).Children(func() { header(d, complete) })
			ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(rule), s.NoShrink(true))
			ui.Column().Style(s.Width(s.Fill), s.PaddingX(32)).Children(func() {
				if d.failed {
					// Recovery must not share a double-click target with
					// Install or Resume when a fast retry succeeds.
					ui.Row().Style(row, s.MarginTop(24)).Children(func() {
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
						item("mac", d.words.PausedTitle, func() {})
						ui.Text(d.words.ResumeHint).Style(small, s.MarginTop(12))
					}
					if a.hide != nil {
						ui.Row().Style(row, s.MarginTop(24)).Children(func() {
							icon("window")
							ui.Text(d.words.TrayHint).Style(grow)
						})
					}
				default:
					readiness(d)
					a.macs(d)
					a.checks(d)
				}
			})
		})
	})
	guard := a.footerGuard()
	ui.Show(func() bool { return !a.data.Get().failed }, func() { a.footer(reviewed, guard) })
}

// The six-pixel red tip is the only red accent outside the app mark.
func seam() {
	ui.Row().Style(row, s.Gap(0)).Children(func() {
		ui.Box().Style(s.Size(30, 3), s.Background(ink))
		ui.Box().Style(s.Size(6, 3)).Draw(func(p *ui.Painter, r ui.Rect) {
			var path ui.Path
			path.MoveTo(r.X, r.Y).LineTo(r.X+6, r.Y).LineTo(r.X+3, r.Y+3).LineTo(r.X, r.Y+3).Close()
			p.FillPath(&path, red)
		})
		ui.Box().Style(grow, s.Height(1), s.Background(ink))
	})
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
		}
	}
	if complete {
		title, detail = d.words.Completed, d.words.Installed
	}
	seam()
	compact := compactSetup(d)
	titlePanel := ui.Column().Style(s.Width(s.Fill), s.Padding(16, 0, 28), s.Gap(6), s.When(compact, s.Padding(8, 0, 12)))
	switch {
	case d.Paused:
		titlePanel.Draw(cells(s.Hex("#3E5266")))
	case d.Installed:
		titlePanel.Draw(cells(s.Hex("#7F9AB3")))
	}
	titlePanel.Children(func() {
		ui.Show(func() bool { return !compact() }, func() {
			ui.Row().Style(row).Children(func() {
				ui.Text(d.words.ThisPC).Style(small, grow)
				if d.Installed {
					ui.Text(strings.ToUpper(d.Arch)).Style(s.Background(paper), s.PaddingX(3), small, s.Font("monospace"), s.FontSize(10), s.LetterSpacing(1.6))
				}
			})
		})
		ui.Row().Style(row).Children(func() {
			ui.Text(title).Style(grow, s.Font(face), s.FontSize(32), s.FontWeight(s.Black), s.ScaleX(.84), s.Origin(0, .5), s.LetterSpacing(-.45), s.MaxLines(2), s.Ellipsis("…"))
		})
		if detail != "" {
			ui.Column().Style(s.Width(s.Fill), s.Align(s.Start)).Children(func() { ui.Text(detail).Style(small, s.Background(paper), s.PaddingRight(4)) })
		}
	})
}

// Keep the Host title treatment in sync with the Mac device view.
func cells(tint s.Color) func(*ui.Painter, ui.Rect) {
	// Hold uses a more visible slate field. Fade it out before it reaches
	// the label, keeping the title legible even at the minimum width.
	alpha := float32(.30)
	if tint == s.Hex("#3E5266") {
		alpha = .55
	}
	return func(p *ui.Painter, r ui.Rect) {
		p.Clip(r, 0, func() {
			for i := range 24 {
				offset := float32(i+1) * 14
				opacity := alpha * min(1, max(0, (r.W*.54-offset)/(r.W*.39)))
				if opacity == 0 {
					break
				}
				x := r.X + r.W - offset
				var outline ui.Path
				for y := r.Y; y < r.Y+r.H; y += 24 {
					outline.MoveTo(x, y+4).LineTo(x+7, y).LineTo(x+14, y+4).LineTo(x+14, y+12).LineTo(x+7, y+16).LineTo(x, y+12)
					outline.MoveTo(x+7, y+16).LineTo(x+7, y+24)
				}
				p.StrokePath(&outline, .8, tint.Alpha(opacity))
			}
		})
	}
}

func section(number, title string) ui.Element {
	return ui.Row().Style(row, bottom, s.MarginTop(20), s.PaddingBottom(10)).Children(func() {
		if number != "" {
			ui.Text(number).Style(s.Font(face), s.FontSize(12), s.TextColor(faint))
		}
		ui.Text(title).Style(grow, s.FontSize(13), s.FontWeight(s.Semibold))
	})
}

func item(iconID, label string, content func()) {
	ui.Row().Style(row, bottom, s.MinHeight(48), s.PaddingY(12)).Children(func() {
		icon(iconID)
		ui.Text(label).Style(grow)
		content()
	})
}

func status(value string, yes bool) {
	badge(value, yes, false)
}

func badge(value string, yes, hold bool) {
	ui.Row().Style(s.Gap(7), s.Align(s.Center)).Children(func() {
		marker := ui.Box().Style(s.Size(8), s.NoShrink(true), s.BorderColor(faint), s.BorderWidth(1))
		color := slate
		if hold {
			marker.Style(s.BorderColor(ink)).Draw(stripes(ink, 3))
			color = ink
		} else if yes {
			marker.Style(s.Background(ink), s.BorderColor(ink))
			color = ink
		}
		ui.Text(value).Style(s.TextColor(color), s.FontSize(12))
	})
}

func (a *app) checks(d screen) {
	m := d.words
	var details *ui.CollapsibleParts
	var end ui.Element
	ui.Row().Style(row, bottom, s.MarginTop(20), s.PaddingBottom(4)).Children(func() {
		details = ui.CollapsibleBase(a.expanded)
		details.Trigger.Label(m.Environment).Style(grow, s.MinHeight(36), s.Gap(10), s.Align(s.Center), s.Radius(4), s.Hover(s.Background(panel)), s.Focused(s.BorderWidth(1), s.BorderColor(ink))).Children(func() {
			ui.Text("02").Style(s.Font(face), s.FontSize(12), s.TextColor(faint))
			ui.Text(m.Environment).Style(s.FontSize(13), s.FontWeight(s.Semibold))
			arrow := ui.Box().Style(s.Size(16)).Draw(func(p *ui.Painter, r ui.Rect) {
				var path ui.Path
				if a.expanded.Peek() {
					path.MoveTo(r.X+4, r.Y+6).LineTo(r.X+8, r.Y+10).LineTo(r.X+12, r.Y+6)
				} else {
					path.MoveTo(r.X+6, r.Y+4).LineTo(r.X+10, r.Y+8).LineTo(r.X+6, r.Y+12)
				}
				p.StrokePath(&path, 1.5, slate)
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
				s.Hover(s.Background(panel)), s.Pressed(s.Background(rule)), s.Focused(s.BorderColor(ink), s.BorderWidth(1))).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					icon("refresh")
					ui.Text(func() string {
						if a.refreshed.Get() {
							return m.Refreshed
						}
						return m.Refresh
					}).Style(small)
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
		value := m.Undetected
		if t.found {
			value = m.Detected
		}
		if t.pic == "key" {
			switch d.SSHService {
			case "running":
				status(m.Running, true)
				return
			case "stopped", "paused":
				status(m.Stopped, false)
				return
			}
		}
		status(value, t.found)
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
			ui.Row().Style(row, bottom, s.MinHeight(48), s.Gap(24), s.PaddingY(12)).Children(func() {
				for j, t := range pair {
					if j != 0 {
						ui.Box().Style(s.Width(1), s.Height(20), s.Background(rule))
					}
					ui.Row().Style(grow, s.Align(s.Center), s.Gap(10)).Children(func() {
						icon(t.pic)
						ui.Text(t.name).Style(grow)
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
		ui.Row().Style(s.Width(s.Fill), s.MarginTop(16), s.BorderWidth(1, 0), s.BorderColor(rule), s.Align(s.Stretch)).Children(func() {
			for i, c := range checks {
				cell := ui.Column().Style(grow, s.Gap(7), s.Padding(14, 12))
				if i > 0 {
					cell.Style(s.BorderWidth(0, 0, 0, 1), s.BorderColor(rule))
				}
				if c.hold {
					cell.Draw(stripes(rule, 8))
				}
				cell.Children(func() {
					ui.Row().Style(row, s.Gap(6)).Children(func() {
						ui.Image(icons[c.pic]).Style(s.Size(14), s.NoShrink(true))
						ui.Text(c.title).Style(small, grow)
					})
					badge(c.value, c.ready, c.hold)
				})
			}
		})
	})
}

func stripes(color s.Color, step float32) func(*ui.Painter, ui.Rect) {
	return func(p *ui.Painter, r ui.Rect) {
		p.Clip(r, 0, func() {
			var path ui.Path
			for x := r.X - r.H; x < r.X+r.W; x += step {
				path.MoveTo(x, r.Y+r.H).LineTo(x+r.H, r.Y)
			}
			p.StrokePath(&path, .8, color)
		})
	}
}

func changes(d screen) {
	m := d.words
	section("01", m.Changes)
	item("folder", m.Scope, func() { ui.Text(m.User) })
	item("power", m.Login, func() { ui.Text(m.Startup) })
	ui.Text(m.Preview).Style(small, s.MarginTop(16))
	ui.Box().Style(s.Height(16))
}

func (a *app) macs(d screen) {
	m := d.words
	section("01", m.Macs)
	if d.Pair != nil {
		label := m.NoMacs
		if len(d.Macs) > 0 {
			label = m.NewMac
		}
		item("mac", label, func() {
			a.button(m.PairMac, false, func() { a.apply(m.PairFailure, a.backend.(pairingBackend).StartPairing) })
		})
	} else if len(d.Macs) == 0 {
		item("mac", m.NoMacs, func() {})
	}
	for _, mac := range d.Macs {
		var toggle ui.Element
		confirm := ui.NewSignal(false)
		ui.Row().Style(row, bottom, s.PaddingY(12)).OnKey(func(e ui.KeyEvent) bool {
			if e.Key != ui.KeyEscape || !confirm.Peek() {
				return false
			}
			confirm.Set(false)
			toggle.Focus()
			return true
		}).Children(func() {
			icon("mac")
			ui.Column().Style(grow, s.Gap(5)).Children(func() {
				ui.Text(mac.Name).Style(s.SingleLine(true), s.Ellipsis("…"))
				// The Mac shows the same fingerprint. Wrap it, never shorten it.
				if key := mac.Enrollment.Fingerprint; key != "" {
					ui.Text(key).Style(small, s.Font("monospace"))
				} else {
					ui.Text(mac.ID).Style(small, s.SingleLine(true), s.Ellipsis("…"))
				}
			})

			// Keep the original action under the pointer as Cancel. Confirm is
			// inserted to its left, outside the double-click target.
			action := func() string {
				if confirm.Get() {
					return m.Cancel
				}
				return m.Review
			}
			label := func(name string) string { return fmt.Sprintf("%s · %s · %s", name, mac.Name, mac.ID) }
			ui.Show(confirm, func() {
				a.button(m.Revoke, true, func() {
					a.apply(m.RevokeFailure, func() error { return a.backend.Revoke(mac) })
					confirm.Set(false)
				}).Label(label(m.Revoke))
			})
			toggle = ui.ButtonBase().Label(func() string { return label(action()) }).OnClick(func() { confirm.Set(!confirm.Peek()) }).Disabled(a.busy).Style(secondary, s.MinWidth(108)).Children(func() { ui.Text(action) })
		})
	}
	if d.Paused {
		ui.Text(m.ResumeHint).Style(small, s.MarginTop(12))
	} else if len(d.Macs) > 0 {
		ui.Text(m.PauseHint).Style(small, s.MarginTop(12))
	}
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
		s.MinWidth(144), s.MinHeight(36), s.PaddingX(8), s.Gap(12), s.Radius(4), s.BorderWidth(1), s.BorderColor(footerTint),
		s.Background(footerTint), s.Hover(s.Background(rule)), s.Focused(s.BorderWidth(1), s.BorderColor(ink)))
	ui.Watch(a.busy.Get, func(busy, _ bool) {
		if !busy && restore {
			restore = false
			trigger.Focus()
		}
	})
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
		guard.Set(true)
		ui.OnCleanup(ui.Current().After(500*time.Millisecond, func() { guard.Set(false) }))
	})
	return guard
}

func (a *app) footer(reviewed *ui.Signal[string], guard *ui.Signal[bool]) {
	button := func(label string, primary bool, action func()) { a.guardedButton(label, primary, guard.Get, action) }
	ui.Show(func() bool { return a.failure.Get() != "" }, func() {
		ui.Text(a.failure).Style(small, s.Padding(8, 32))
	})
	size := ui.Current().Size()
	ui.Row().Style(row, s.Background(footerTint), s.BorderWidth(1, 0, 0, 0), s.BorderColor(rule), s.Padding(16, 32), s.When(func() bool { return size.Get().Width < 540 }, s.PaddingX(16), s.Gap(8))).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() { icon("language"); a.language() })
		ui.Spacer()
		ui.Dynamic(func() {
			d := a.data.Get()
			m := d.words
			if d.pending() && !a.complete.Get() {
				a.pairActions(d, reviewed, guard)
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
