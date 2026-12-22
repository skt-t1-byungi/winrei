package hostui

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/design"
)

// The registered Macs come first. Adding one is a separate action below
// them, never a row that looks like a registered Mac.
func (a *app) macs(d screen) {
	m := d.words
	section(1, m.Macs)
	if len(d.Macs) == 0 {
		item("mac", m.NoMacs, nil)
	}
	for _, mac := range d.Macs {
		a.mac(d, mac)
	}
	ui.Dynamic(func() {
		if name := a.lapsed.Get(); name != "" {
			ui.Text(fmt.Sprintf(m.Lapsed, name)).Style(s.MarginTop(12))
		}
	})
	if d.Pair != nil && d.waiting() == nil {
		a.addMac(m.AddMac, func() { a.apply(m.PairFailure, a.backend.(pairingBackend).StartPairing) })
	}
	if d.Paused {
		ui.Text(m.ResumeHint).Style(design.Small, s.MarginTop(8))
	}
}

// addMac continues the list in its own columns, without a box of its own.
func (a *app) addMac(label string, action func()) {
	ui.ButtonBase().Label(label).OnClick(action).Disabled(a.busy).
		Style(design.Row, quiet, s.PaddingX(0), s.Gap(10), s.MinHeight(44), s.Disabled(s.Opacity(.62))).
		Children(func() {
			design.Icon("plus", 16)
			ui.Text(label).Style(design.Grow, s.FontSize(13), s.TextColor(design.Muted), s.SingleLine(true))
		})
}

func (a *app) mac(d screen, mac Mac) {
	m := d.words
	// The generated name stays visible, so equal names remain distinct.
	label := func(name string) string { return fmt.Sprintf("%s · %s · %s", name, mac.title(), mac.ID) }
	var toggle ui.Element
	confirm := ui.NewSignal(false)
	open := func() bool { return a.opened.Get() == mac.ID }
	ui.Column().Style(s.Width(s.Fill), design.Bottom).Children(func() {
		ui.Row().Style(design.Row, s.PaddingY(12)).OnKey(func(e ui.KeyEvent) bool {
			if e.Key != ui.KeyEscape || !confirm.Peek() {
				return false
			}
			confirm.Set(false)
			toggle.Focus()
			return true
		}).Children(func() {
			design.Icon("mac", 16)
			ui.Column().Style(design.Grow, s.Gap(5)).Children(func() {
				ui.Text(mac.title()).Style(s.SingleLine(true), s.Ellipsis("…")).Tooltip(mac.title())
				if !mac.Waiting.IsZero() {
					left := countdown(mac.Waiting)
					ui.Text(func() string {
						n := left.Get()
						return fmt.Sprintf("%s · %d:%02d %s", m.Waiting, n/60, n%60, m.TimeLeft)
					}).Style(design.Small)
				} else if mac.title() != mac.Name {
					ui.Text(mac.Name).Style(design.Small, s.SingleLine(true), s.Ellipsis("…"))
				}
			})
			ui.Show(func() bool { return !confirm.Get() }, func() {
				text := func() string {
					if open() {
						return m.Close
					}
					return m.Details
				}
				ui.ButtonBase().Label(func() string { return label(text()) }).OnClick(func() {
					a.draft.Set(mac.Alias)
					if a.opened.Peek() == mac.ID {
						a.opened.Set("")
					} else {
						a.opened.Set(mac.ID)
					}
				}).Style(quiet).Children(func() {
					ui.Text(text).Style(design.Small)
					arrow := ui.Box().Style(s.Size(10), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
						from, to := r.Y+3.5, r.Y+7
						if a.opened.Peek() == mac.ID {
							from, to = to, from
						}
						var path ui.Path
						path.MoveTo(r.X+1.5, from).LineTo(r.X+5, to).LineTo(r.X+8.5, from)
						p.StrokePath(&path, 1.25, design.Muted)
					})
					ui.Watch(a.opened.Get, func(_, _ string) { arrow.Repaint() })
				})
			})
			// Keep the original action under the pointer as Cancel. Confirm is
			// inserted to its left, outside the double-click target.
			action := func() string {
				if confirm.Get() {
					return m.Cancel
				}
				return m.Review
			}
			ui.Show(confirm, func() {
				a.button(m.Revoke, true, func() {
					a.apply(m.RevokeFailure, func() error { return a.backend.Revoke(mac) })
					confirm.Set(false)
				}).Label(label(m.Revoke))
			})
			toggle = ui.ButtonBase().Label(func() string { return label(action()) }).OnClick(func() { confirm.Set(!confirm.Peek()) }).Disabled(a.busy).Style(secondary, s.MinWidth(108)).Children(func() { ui.Text(action) })
		})
		ui.Show(open, func() { a.macDetails(d, mac) })
	})
}

func (a *app) macDetails(d screen, mac Mac) {
	m := d.words
	ui.Column().Style(s.Width(s.Fill), s.Background(design.Panel), s.Padding(14, 14, 16), s.MarginBottom(12), s.Gap(14)).Children(func() {
		if b, ok := a.backend.(namingBackend); ok {
			wrong := func() bool { name := strings.TrimSpace(a.draft.Get()); return name != "" && !v1.ValidName(name) }
			save := func() {
				name := strings.TrimSpace(a.draft.Peek())
				if name == mac.Alias || name != "" && !v1.ValidName(name) {
					return
				}
				a.perform(m.RenameFailure, func() error { return b.Rename(mac, name) }, func(screen) { a.opened.Set("") })
			}
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				ui.Text(m.Alias).Style(design.Small)
				ui.Row().Style(design.Row).Children(func() {
					ui.TextInputBase(a.draft).Placeholder(fallback(mac)).MaxLength(64).OnSubmit(save).Label(m.Alias).
						Style(design.Grow, s.MinHeight(36), s.PaddingX(10), s.Background(design.Paper), s.BorderWidth(1), s.BorderColor(design.Faint), s.Radius(2), s.Focused(s.BorderColor(design.Ink), s.BorderWidth(2)))
					a.guardedButton(m.Save, false, func() bool { return wrong() || strings.TrimSpace(a.draft.Get()) == mac.Alias }, save)
				})
				ui.Show(wrong, func() { ui.Text(m.BadName).Style(s.FontSize(12)) })
			})
		}
		detail := func(name, value string) {
			ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
				ui.Text(name).Style(design.Small)
				ui.Text(value).Style(s.FontSize(12), s.Font("monospace"))
			})
		}
		if mac.Label != "" && mac.Alias != "" {
			detail(m.OwnName, mac.Label)
		}
		detail(m.Registered, mac.Name)
		// The Mac shows the same fingerprint. Wrap it, never shorten it.
		if key := mac.Enrollment.Fingerprint; key != "" {
			detail(m.Key, key)
		} else {
			detail(m.Key, mac.ID)
		}
	})
}

// fallback is what the list shows while the owner gives no name.
func fallback(mac Mac) string { mac.Alias = ""; return mac.title() }

// countdown follows a deadline in whole seconds and stops at zero.
func countdown(end time.Time) *ui.Signal[int] {
	view := ui.Current()
	remaining := ui.NewSignal(0)
	var stop func()
	var tick func()
	tick = func() {
		seconds := max(0, int((time.Until(end)+time.Second-1)/time.Second))
		remaining.Set(seconds)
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
	return remaining
}
