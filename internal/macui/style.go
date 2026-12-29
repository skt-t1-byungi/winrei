package macui

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/design"
)

var (
	selected   = s.Hex("#E9EFF4")
	scroll     = s.Of(s.Height(0), s.Grow(1), s.Width(s.Fill))
	mono       = s.Of(s.Font("monospace"), s.FontSize(12))
	secondary  = s.Of(design.Outlined, s.Height(30), s.MinWidth(76), s.PaddingX(14), s.Pressed(s.Background(selected)), s.Focused(s.BorderColor(design.Ink)))
	selectable = s.Of(design.Row, s.Justify(s.Start), s.Padding(8), s.Radius(4), s.Hover(s.Background(design.Panel)), s.Focused(s.Background(selected)), s.Pressed(s.Background(design.Border)))
	chosen     = s.Of(s.Background(selected), s.BorderWidth(0, 0, 0, 2), s.BorderColor(design.Ink), s.PaddingLeft(6))
	// Keep the overlay scrollbar and its hit area in the outer inset.
	listScroll = s.Of(s.Height(0), s.Grow(1), s.AlignSelf(s.Stretch), s.MarginRight(-14), s.PaddingRight(14))
)

// fade is for what takes the place of something else in a row that keeps its
// size. MyGo still fades under Reduce motion, and there nothing should.
func fade() s.Attr {
	if ui.Untrack(ui.Current().Preferences).ReduceMotion {
		return s.Of()
	}
	return s.Of(ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.Linear}, Opacity: true}), s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)))
}

// small tells a window near its least height, where everything that has to be
// read together needs the room between the lines.
func small() bool { return ui.Current().Size().Get().Height < 640 }

func brand() { design.Lockup(20, 61, 18) }

func mutedText(v string) { ui.Text(v).Style(design.Small) }

func section(i int, title string) {
	var gap float32 = 28
	if i == 1 {
		gap = 20
	}
	design.Section(i, title, gap)
}

func detail(ic, title, subtitle string) {
	design.Icon(ic, 16)
	ui.Column().Style(design.Grow, s.Gap(5)).Children(func() {
		ui.Text(title).Style(s.FontSize(13))
		if subtitle != "" {
			mutedText(subtitle)
		}
	})
}

func item(ic, title, subtitle string, action func()) {
	ui.Row().Style(design.Row, design.Bottom, s.PaddingY(12), s.MinHeight(48)).Children(func() {
		detail(ic, title, subtitle)
		if action != nil {
			action()
		}
	})
}

func button(label string, primary bool, run func()) ui.Element {
	return design.Button(label, primary, secondary).OnClick(run)
}

func link(ic, label, hint string, run func()) ui.Element {
	return ui.ButtonBase().Label(label).OnClick(run).Style(selectable, s.PaddingY(7)).Children(func() {
		design.Icon(ic, 16)
		ui.Text(label).Style(design.Grow, s.FontSize(13))
		if hint != "" {
			ui.Text(hint).Style(mono, s.TextColor(design.Muted))
		}
	})
}

// mark tells an outcome by its shape, not only by its word.
func mark(kind string) {
	ui.Box().Style(s.Size(14), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		var path ui.Path
		x, y := r.X, r.Y
		switch kind {
		case "failed":
			p.Fill(r, design.Ink, 7)
			path.MoveTo(x+4.5, y+4.5).LineTo(x+9.5, y+9.5).MoveTo(x+9.5, y+4.5).LineTo(x+4.5, y+9.5)
			p.StrokePath(&path, 1.5, design.Paper)
		case "interrupted":
			path.Circle(x+7, y+7, 6.4).MoveTo(x+4, y+7).LineTo(x+10, y+7)
			p.StrokePath(&path, 1.2, design.Ink)
		case "unknown":
			path.Circle(x+7, y+7, 6.4).MoveTo(x+5, y+5.6).CubeTo(x+5, y+3, x+9, y+3, x+9, y+5.6).CubeTo(x+9, y+7, x+7, y+6.8, x+7, y+8.4).MoveTo(x+7, y+10.2).LineTo(x+7, y+10.4)
			p.StrokePath(&path, 1.2, design.Ink)
		default: // succeeded
			path.MoveTo(x+2, y+7.5).LineTo(x+5.5, y+11).LineTo(x+12, y+3.5)
			p.StrokePath(&path, 1.6, design.Ink)
		}
	})
}

func badge(kind, label string) {
	ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
		switch kind {
		case "succeeded", "failed", "interrupted", "unknown-outcome":
			mark(strings.TrimSuffix(kind, "-outcome"))
			if label != "" {
				ui.Text(label).Style(s.FontSize(12))
			}
			return
		}
		box := ui.Box().Style(s.Size(8), s.NoShrink(true))
		switch kind {
		case "ready", "exited":
			box.Style(s.Background(design.Ink))
		case "identity-changed", "conflict":
			box.Style(s.Size(14)).Children(func() { design.Icon("stop", 14) })
		case "running":
			box.Style(s.Radius(4), s.BorderWidth(1.5), s.BorderColor(design.Ink))
		case "paused", "locked":
			box.Style(s.BorderWidth(1), s.BorderColor(design.Ink)).Draw(design.Stripes(design.Ink, 3))
		default:
			box.Style(s.BorderWidth(1), s.BorderColor(design.Faint))
		}
		if label != "" {
			ui.Text(label).Style(s.FontSize(12))
		}
	})
}

// The header and body share a text inset, but their separator spans the pane.
func inset(content func()) {
	ui.Column().Style(s.Width(s.Fill), s.PaddingX(32)).Children(content)
}

func plate(label, title, sub, id, kind string) {
	inset(func() {
		titlePanel(kind, s.Of(s.Padding(16, 0, 28), s.Gap(6), s.When(small, s.Padding(12, 0, 14), s.Gap(4))), func() {
			ui.Row().Style(design.Row).Children(func() {
				ui.Text(label).Style(design.Small, design.Grow)
				ui.Text(id).Style(design.Tag)
			})
			ui.Row().Style(design.Row).Children(func() {
				if kind == "stop" {
					design.Icon("stop", 28)
				}
				ui.Text(title).Role(ui.RoleHeading).Level(1).Style(design.Grow, design.Title)
			})
			if sub != "" {
				mutedText(sub)
			}
		})
	})
	design.Hairline()
}

// titlePanel opens a result. One cell field, with density fading toward the
// title, tells an available device from a held or stopped one.
func titlePanel(kind string, spacing s.Attr, content func()) {
	seam, tint := design.Ink, design.Mist
	switch kind {
	case "stop":
		seam, tint = design.Red, design.Red
	case "hold":
		tint = design.Slate
	}
	design.Seam(seam)
	panel := ui.Column().Style(s.Width(s.Fill), spacing)
	if kind != "" {
		panel.Draw(design.Cells(16, tint, func(column int, _ float32) float32 { return .25 * float32(16-column) / 16 }))
	}
	panel.Children(content)
}
