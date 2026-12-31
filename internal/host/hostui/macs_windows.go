package hostui

import (
	"cmp"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/design"
)

// macs lists who can use this PC. Connecting another one is the last row, like
// "Connect a PC" of the Mac app.
func (a *app) macs(d screen) {
	m := d.words
	if len(d.Macs) == 0 {
		ui.Column().Style(s.Width(s.Fill), s.MarginTop(28), s.Gap(8)).Children(func() {
			ui.Text(m.NoMacs).Style(s.FontWeight(s.Semibold))
			if d.offers() {
				ui.Text(m.ConnectHint).Style(s.TextColor(design.Muted), s.FontSize(13))
			}
		})
		return
	}
	ui.Row().Style(design.Row, design.Bottom, s.MarginTop(24), s.PaddingBottom(10)).Children(func() {
		ui.Text(m.Macs).Style(s.FontSize(13), s.FontWeight(s.Semibold))
	})
	for _, mac := range d.Macs {
		a.mac(d, mac)
	}
	if d.offers() && !d.urges() {
		ui.ButtonBase().Label(m.ConnectMac).Style(design.Row, design.Bottom, s.Width(s.Fill), s.Height(52), s.Justify(s.Start), s.Pressed(s.Background(design.Panel)), s.Focused(s.Background(design.Panel)), s.Disabled(s.Opacity(.62))).OnClick(a.connect).Disabled(a.busy).Children(func() {
			design.Icon("plus", 16)
			ui.Text(m.ConnectMac)
		})
	}
}

// urges tells whether connecting a Mac is the next step: there is none yet, or
// the last code ended without one.
func (d screen) urges() bool { return len(d.Macs) == 0 || d.ended() != "" }

func (m Mac) title() string { return cmp.Or(m.Alias, m.Label, m.Name) }

// both is a Mac's name together with the short one that never changes.
func (m Mac) both() string {
	if m.title() == m.Name {
		return m.Name
	}
	return m.title() + " · " + m.Name
}

// names shows both. Only the first can be long. It is also the Mac's own claim,
// so it never pushes the short one out of view.
func names(m Mac, look ...s.Attr) {
	line := s.Of(append(look, s.SingleLine(true))...)
	ui.Row().Style(design.Grow, s.Align(s.Center)).Tooltip(m.both()).Children(func() {
		if m.title() == m.Name {
			ui.Text(m.Name).Style(line)
			return
		}
		ui.Text(m.title()).Style(line, s.MinWidth(0), s.Ellipsis("…"))
		ui.Text("\u00a0· "+m.Name).Style(line, s.NoShrink(true))
	})
}

// fade brings in softly what takes the place of something else.
func fade() s.Attr {
	if ui.Untrack(ui.Current().Preferences).ReduceMotion {
		return s.Attr{}
	}
	return s.Of(s.Enter(s.Opacity(0)), ui.Animate(&ui.Transition{Opacity: true, Animation: ui.Animation{Duration: 120 * time.Millisecond}, ExitDuration: -1}))
}

// mac is one row. It keeps its height while it asks or is edited, so nothing
// below it moves under the pointer.
func (a *app) mac(d screen, mac Mac) {
	m := d.words
	// The ID keeps two entries with equal names distinct for assistive tools.
	label := func(name string) string { return fmt.Sprintf("%s · %s · %s", name, mac.title(), mac.ID) }
	var toggle ui.Element
	confirm := ui.NewSignal(false)
	size := ui.Current().Size()
	narrow := func() bool { return size.Get().Width < 560 }
	// Reserve the first line for the name and details. Neither edit nor
	// confirmation moves the actions below them.
	info := s.Of(design.Grow, s.Gap(4), s.When(compact, s.MinWidth(s.Percent(85)), s.Height(84)))
	still := true // nothing fades while the page itself appears
	soft := func() s.Attr {
		if still {
			return s.Attr{}
		}
		return fade()
	}
	ui.Row().Style(design.Row, design.Bottom, s.Height(68), s.When(narrow, s.Height(96)), s.When(compact, s.Height(144), s.Wrap(true), s.Justify(s.End))).OnKey(func(e ui.KeyEvent) bool {
		switch {
		case e.Key != ui.KeyEscape:
			return false
		case a.opened.Peek() == mac.ID:
			a.closeRename()
		case confirm.Peek():
			confirm.Set(false)
			toggle.Focus()
		default:
			return false
		}
		return true
	}).Children(func() {
		design.Icon("mac", 16)
		ui.DynamicOn(func() bool { return a.opened.Get() == mac.ID }, func(open bool) {
			if open {
				a.rename(d, mac, label, narrow, info, soft())
				return
			}
			ui.Column().Style(info).Children(func() {
				ui.Row().Style(s.Width(s.Fill)).Children(func() { names(mac) })
				ui.DynamicOn(confirm.Get, func(asks bool) {
					detail := func() string { return d.made(mac) }
					switch {
					case asks && d.Administrator:
						detail = func() string { return m.DisconnectAdmin }
					case asks:
						detail = func() string { return m.DisconnectAsk }
					case !mac.Waiting.IsZero():
						left := remaining(d, mac.Waiting)
						detail = func() string { return m.Connecting + " · " + left() }
					}
					ui.Text(detail).Style(design.Small, soft())
				})
			})
			// The place that was clicked becomes Cancel. The answer takes the
			// place of Rename, outside the target of a double click.
			ui.DynamicOn(confirm.Get, func(asks bool) {
				if asks {
					a.button(m.Disconnect, true, func() {
						a.apply(m.DisconnectFailure, func() error { return a.backend.Revoke(mac) })
						confirm.Set(false)
					}).Label(label(m.Disconnect)).Style(soft())
				} else if _, ok := a.backend.(namingBackend); ok {
					edit := a.button(m.Rename, false, func() { a.draft.Set(mac.Alias); a.opened.Set(mac.ID) }).Label(label(m.Rename)).Style(soft())
					if a.refocus == mac.ID {
						a.refocus = ""
						edit.AutoFocus()
					}
				}
			})
			action := func() string {
				if confirm.Get() {
					return m.Cancel
				}
				return m.Disconnect + "…"
			}
			toggle = ui.ButtonBase().Label(func() string { return label(action()) }).OnClick(func() { confirm.Set(!confirm.Peek()) }).Disabled(a.busy).
				Style(secondary, s.MinWidth(120), s.Disabled(s.Opacity(.62))).Children(func() { ui.Text(action) })
		})
	})
	still = false
}

func (a *app) closeRename() {
	a.refocus = a.opened.Peek()
	a.opened.Set("")
}

// rename edits the name where it stands. The line below it tells who sees the
// name, or why it can't be used.
func (a *app) rename(d screen, mac Mac, label func(string) string, narrow func() bool, info, soft s.Attr) {
	m, b := d.words, a.backend.(namingBackend)
	name := func() string { return strings.TrimSpace(a.draft.Get()) }
	wrong := func() bool { return name() != "" && !v1.ValidName(name()) }
	useless := func() bool { return wrong() || name() == mac.Alias }
	save := func() {
		if !useless() {
			alias := name()
			a.perform(or(m.RenameFailure, func() error { return b.Rename(mac, alias) }), func(screen) { a.closeRename() })
		}
	}
	ui.Column().Style(info, soft).Children(func() {
		ui.TextInputBase(a.draft).Placeholder(cmp.Or(mac.Label, mac.Name)).MaxLength(64).OnSubmit(save).Label(m.Alias).AutoFocus().
			Style(s.Width(s.Fill), s.Height(32), s.PaddingX(5), s.MarginLeft(-6), s.Background(design.Paper), s.BorderWidth(1), s.BorderColor(design.Faint), s.Radius(2), s.Focused(s.BorderColor(design.Ink), s.BorderWidth(2)))
		ui.Text(func() string {
			if wrong() {
				return m.BadName
			}
			return fmt.Sprintf(m.OnlyHere, cmp.Or(mac.Label, mac.Name))
		}).Style(design.Small, s.MaxLines(1), s.Ellipsis("…"), s.When(narrow, s.MaxLines(3)), s.When(wrong, s.TextColor(design.Ink), s.FontWeight(s.Semibold)))
	})
	a.button(m.Cancel, false, a.closeRename).Label(label(m.Cancel)).Style(soft)
	a.guardedButton(m.Save, true, useless, save).Label(label(m.Save)).Style(soft)
}

// countdown follows a deadline in whole seconds and stops at zero.
func countdown(end time.Time) *ui.Signal[int] {
	view := ui.Current()
	seconds := func() int { return max(0, int((time.Until(end)+time.Second-1)/time.Second)) }
	remaining := ui.NewSignal(seconds())
	var stop func()
	var tick func()
	tick = func() {
		remaining.Set(seconds())
		if remaining.Peek() > 0 {
			stop = view.After(time.Second, tick)
		}
	}
	if remaining.Peek() > 0 {
		stop = view.After(time.Second, tick)
	}
	ui.OnCleanup(func() {
		if stop != nil {
			stop()
		}
	})
	return remaining
}
