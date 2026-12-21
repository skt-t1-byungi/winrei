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
	ink       = s.Hex("#1B1F24")
	paper     = s.Hex("#FFFFFF")
	panel     = s.Hex("#F2F6F9")
	rule      = s.Hex("#E2E8ED")
	slate     = s.Hex("#586878")
	red       = s.Hex("#C8323C")
	row       = s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(8))
	grow      = s.Of(s.Width(0), s.Grow(1))
	bottom    = s.Of(s.BorderWidth(0, 0, 1, 0), s.BorderColor(rule))
	small     = s.Of(s.FontSize(12), s.TextColor(slate))
	secondary = s.Of(s.MinHeight(36), s.MinWidth(96), s.PaddingX(16), s.Background(paper), s.BorderWidth(1), s.BorderColor(s.Hex("#CFD8E0")), s.Radius(4), s.Hover(s.Background(panel)), s.Pressed(s.Background(rule)), s.Focused(s.BorderColor(ink), s.BorderWidth(2)))
	icons     = map[string]*ui.SVG{}
	wordmark  *ui.Bitmap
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
	el := ui.ButtonBase().Label(label).OnClick(action).Disabled(a.busy).Style(secondary, s.Disabled(s.Opacity(.62)))
	fg := ink
	if primary {
		fg = paper
		el.Style(s.MinWidth(112), s.Background(ink), s.BorderWidth(0), s.Hover(s.Background(slate)), s.Pressed(s.Background(s.Hex("#384859"))), s.Focused(s.BorderWidth(2), s.BorderColor(slate))).DrawOver(func(p *ui.Painter, r ui.Rect) {
			var path ui.Path
			path.MoveTo(r.X+r.W-8, r.Y).LineTo(r.X+r.W, r.Y).LineTo(r.X+r.W, r.Y+8).Close()
			p.FillPath(&path, panel)
		})
	}
	return el.Children(func() { ui.Text(label).Style(s.TextColor(fg), s.SingleLine(true)) })
}

func (a *app) view() {
	ui.Shortcut(ui.Ctrl, ui.KeyQ, a.quit)
	t := ui.LightTheme().WithAccent(ink)
	t.Background = paper
	t.Text = ink
	ui.Current().SetTheme(t)
	ui.Current().Root().Style(s.Background(paper), s.FontSize(13), s.TextColor(ink))
	// Avoid flashing a busy indicator on the usual short read.
	slow := ui.NewSignal(false)
	ui.Watch(a.busy.Get, func(busy, _ bool) {
		if busy {
			ui.OnCleanup(ui.Current().After(300*time.Millisecond, func() { slow.Set(true) }))
		} else {
			slow.Set(false)
		}
	})
	guard := ui.NewSignal(false)
	ui.Row().DragWindow().Style(row, bottom, s.Height(44), s.PaddingX(32)).Children(func() {
		icon("mark-color")
		ui.Image(wordmark).Label("win:rei").Style(s.Size(58, 18))
		ui.Text("Windows "+strings.TrimPrefix(a.title, "WinRei ")).Style(small, s.MarginLeft(4))
		ui.Show(slow, func() {
			ui.Text(func() string { return a.data.Get().words.Working }).Style(small)
		})
	})
	ui.Dynamic(func() {
		d := a.data.Get()
		ui.ScrollView().Style(s.Height(0), s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(24, 32, 20)).Children(func() {
				header(d)
				if d.failed {
					// Recovery must not share a double-click target with
					// Install or Resume when a fast retry succeeds.
					ui.Row().Style(row, s.MarginTop(24)).Children(func() {
						a.button(d.words.Retry, true, a.refresh)
						a.button(d.words.Quit, false, a.quit)
					})
					return
				}
				if d.Installed {
					a.macs(d)
				} else {
					changes(d)
				}
				a.checks(d)
			})
		})
	})
	ui.Show(func() bool { return !a.data.Get().failed }, func() { a.footer(guard) })
}

func header(d screen) {
	_, title, detail := d.status()
	color := ink
	if d.failed {
		color = red
	}
	ui.Row().Style(row, s.Gap(0)).Children(func() {
		ui.Box().Style(s.Size(28, 3), s.Background(color))
		ui.Box().Style(s.Size(6, 3), s.Background(red))
		ui.Box().Style(grow, s.Height(1), s.Background(color))
	})
	titlePanel := ui.Column().Style(s.Width(s.Fill), s.PaddingTop(16), s.Gap(8))
	if d.Installed {
		titlePanel.Draw(cells(d.Paused))
	}
	titlePanel.Children(func() {
		ui.Row().Style(row).Children(func() {
			ui.Text(d.words.ThisPC).Style(small, grow)
			ui.Text(strings.ToUpper(d.Arch)).Style(small, s.FontSize(11), s.LetterSpacing(1.5))
		})
		ui.Text(title).Style(s.Font(face), s.FontSize(32), s.FontWeight(s.Black), s.ScaleX(.84), s.Origin(0, .5), s.LetterSpacing(-.45))
		ui.Text(detail).Style(s.TextColor(slate))
	})
}

// Keep the cell field behind the right edge of the Host title, away from
// the descriptive text. Match the slate state of the paused tray glyph.
func cells(paused bool) func(*ui.Painter, ui.Rect) {
	tint := s.Hex("#91ABBF")
	if paused {
		tint = slate
	}
	return func(p *ui.Painter, r ui.Rect) {
		r.H = 72
		p.Clip(r, 0, func() {
			for i := range 14 {
				x := r.X + r.W - float32(i+1)*14
				var outline ui.Path
				for y := r.Y; y < r.Y+r.H; y += 24 {
					outline.MoveTo(x, y+4).LineTo(x+7, y).LineTo(x+14, y+4).LineTo(x+14, y+12).LineTo(x+7, y+16).LineTo(x, y+12)
					outline.MoveTo(x+7, y+16).LineTo(x+7, y+24)
				}
				p.StrokePath(&outline, .8, tint.Alpha(.22*float32(14-i)/14))
			}
		})
	}
}

func section(number, title string, action func()) {
	ui.Row().Style(row, bottom, s.MarginTop(28), s.MinHeight(36), s.Gap(12)).Children(func() {
		ui.Text(number).Style(s.Font(face), s.FontSize(14), s.TextColor(s.Hex("#7A8A99")))
		ui.Text(title).Style(grow, s.FontSize(14))
		if action != nil {
			action()
		}
	})
}

func item(iconID, label string, content func()) {
	ui.Row().Style(row, bottom, s.MinHeight(44), s.PaddingY(8), s.Gap(12)).Children(func() {
		icon(iconID)
		ui.Text(label).Style(grow)
		content()
	})
}

func status(value string, yes bool) {
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		marker := ui.Box().Style(s.Size(8), s.Radius(4), s.BorderColor(slate), s.BorderWidth(1))
		color := slate
		if yes {
			marker.Style(s.Background(ink), s.BorderColor(ink))
			color = ink
		}
		ui.Text(value).Style(s.TextColor(color), s.FontSize(12))
	})
}

func (a *app) checks(d screen) {
	m := d.words
	section("02", m.Environment, func() {
		refresh := ui.ButtonBase().Label(m.Refresh).Disabled(a.busy)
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
	if !d.Installed {
		ui.Text(m.InstallHint).Style(small, s.Margin(12, 0, 4))
	}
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
			ui.Row().Style(row, bottom, s.MinHeight(44), s.Gap(24), s.PaddingY(8)).Children(func() {
				for j, t := range pair {
					if j != 0 {
						ui.Box().Style(s.Width(1), s.Height(20), s.Background(rule))
					}
					ui.Row().Style(grow, s.Align(s.Center), s.Gap(12)).Children(func() {
						icon(t.pic)
						ui.Text(t.name).Style(grow)
						report(t)
					})
				}
			})
		}
	})
	item("window", m.Desktop, func() {
		value := m.Unlock
		if d.Desktop {
			value = m.Available
		}
		status(value, d.Desktop)
	})
	item("display", m.RDP, func() {
		value := m.Unverified
		if d.RDPEnabled {
			value = m.Enabled
		}
		if d.RDP {
			value = m.Verified
		}
		status(value, d.RDP)
	})
}

func changes(d screen) {
	m := d.words
	section("01", m.Changes, nil)
	item("folder", m.Scope, func() { ui.Text(m.User) })
	item("power", m.Login, func() { ui.Text(m.Startup) })
	ui.Text(m.Preserved).Style(small, s.MarginTop(16))
}

func (a *app) macs(d screen) {
	m := d.words
	section("01", m.Macs, nil)
	if len(d.Macs) == 0 {
		item("mac", m.NoMacs, func() {})
	}
	for _, mac := range d.Macs {
		var toggle ui.Element
		confirm := ui.NewSignal(false)
		ui.Row().Style(row, bottom, s.PaddingY(8), s.Gap(12)).OnKey(func(e ui.KeyEvent) bool {
			if e.Key != ui.KeyEscape || !confirm.Peek() {
				return false
			}
			confirm.Set(false)
			toggle.Focus()
			return true
		}).Children(func() {
			icon("mac")
			ui.Column().Style(grow, s.Gap(4)).Children(func() {
				ui.Text(mac.Name).Style(s.SingleLine(true), s.Ellipsis("…"))
				ui.Text(mac.ID).Style(small, s.SingleLine(true), s.Ellipsis("…"))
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
				a.button(m.Revoke, false, func() {
					a.apply(m.RevokeFailure, func() error { return a.backend.Revoke(mac.ID) })
					confirm.Set(false)
				}).Label(label(m.Revoke))
			})
			toggle = ui.ButtonBase().Label(func() string { return label(action()) }).OnClick(func() { confirm.Set(!confirm.Peek()) }).Disabled(a.busy).Style(secondary, s.MinWidth(108)).Children(func() { ui.Text(action) })
		})
	}
	hint := m.PauseHint
	if d.Paused {
		hint = m.ResumeHint
	}
	ui.Text(hint).Style(small, s.MarginTop(12))
	if d.Paused {
		ui.Text(m.Preview).Style(small, s.MarginTop(4))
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
		s.MinWidth(144), s.MinHeight(36), s.PaddingX(8), s.Gap(12), s.Radius(4), s.BorderWidth(1), s.BorderColor(panel),
		s.Background(panel), s.Hover(s.Background(rule)), s.Focused(s.BorderWidth(1), s.BorderColor(ink)))
	ui.Watch(a.busy.Get, func(busy, _ bool) {
		if !busy && restore {
			restore = false
			trigger.Focus()
		}
	})
}

func (a *app) footer(guard *ui.Signal[bool]) {
	ui.Show(func() bool { return a.failure.Get() != "" }, func() {
		ui.Text(a.failure).Style(small, s.Padding(8, 32))
	})
	ui.Row().Style(row, s.Gap(8), s.Background(panel), s.Padding(16, 32), s.BorderColor(rule), s.BorderWidth(1, 0, 0, 0)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() { icon("language"); a.language() })
		ui.Spacer()
		ui.Dynamic(func() {
			d := a.data.Get()
			m := d.words
			if !d.Installed {
				a.button(m.Cancel, false, a.quit)
				a.button(m.Install, true, func() { a.apply(m.InstallFailure, a.backend.Install) })
			} else {
				a.button(d.toggle(), true, func() {
					if !d.Paused {
						guard.Set(true)
						ui.Current().After(500*time.Millisecond, func() { guard.Set(false) })
					}
					a.pause(!d.Paused)
				}).Disabled(func() bool { return a.busy.Get() || guard.Get() })
			}
		})
	})
}
