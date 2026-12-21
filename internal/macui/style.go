package macui

import (
	"embed"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"
)

//go:embed assets/*
var assets embed.FS

func asset(path string) []byte {
	b, err := assets.ReadFile("assets/" + path)
	if err != nil {
		panic(err)
	}
	return b
}

var (
	ink        = s.Hex("#1B1F24")
	red        = s.Hex("#C8323C")
	muted      = s.Hex("#626F7C")
	faint      = s.Hex("#8594A2")
	line       = s.Hex("#E2E8ED")
	panel      = s.Hex("#F2F6F9")
	paper      = s.Hex("#FFFFFF")
	rail       = s.Hex("#F8FAFC")
	selected   = s.Hex("#E9EFF4")
	border     = s.Hex("#CFD8E0")
	small      = s.Of(s.FontSize(12), s.TextColor(muted))
	row        = s.Of(s.Align(s.Center), s.Gap(10), s.Width(s.Fill))
	grow       = s.Of(s.Width(0), s.Grow(1))
	scroll     = s.Of(s.Height(0), s.Grow(1), s.Width(s.Fill))
	mono       = s.Of(s.Font("monospace"), s.FontSize(12))
	bottom     = s.Of(s.BorderWidth(0, 0, 1, 0), s.BorderColor(line))
	selectable = s.Of(row, s.Justify(s.Start), s.Padding(8), s.Radius(4), s.Hover(s.Background(panel)), s.Focused(s.Background(selected)), s.Pressed(s.Background(border)))
	chosen     = s.Of(s.Background(selected), s.BorderWidth(0, 0, 0, 2), s.BorderColor(ink), s.PaddingLeft(6))
	art        = map[string]*ui.SVG{}
	wordmark   *ui.Bitmap
)

// Keep the overlay scrollbar and its hit area in the outer inset.
var listScroll = s.Of(s.Height(0), s.Grow(1), s.AlignSelf(s.Stretch), s.MarginRight(-14), s.PaddingRight(14))

const face = "WinRei Display"

func init() {
	files, err := assets.ReadDir("assets")
	if err != nil {
		panic(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f.Name(), ".svg") {
			art[strings.TrimSuffix(f.Name(), ".svg")] = ui.MustParseSVG(asset(f.Name()))
		}
	}
	wordmark, err = ui.DecodeBitmap(asset("wordmark-inapp.png"))
	if err != nil {
		panic(err)
	}
}

func theme() {
	t := ui.LightTheme().WithAccent(ink)
	t.Text = ink
	t.TextMuted = muted
	t.Background = paper
	ui.Current().SetTheme(t)
	ui.Current().Root().Style(s.Background(paper), s.FontSize(13), s.TextColor(ink))
}

func icon(id string, size float32) {
	ui.Image(art[id]).Style(s.Size(size), s.NoShrink(true))
}

func brand() {
	icon("mark-color", 20)
	ui.Image(wordmark).Label("win:rei").Style(s.Size(61, 18))
}

func hairline() { ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(line), s.NoShrink(true)) }

func mutedText(v string) { ui.Text(v).Style(small) }

func section(i int, title string) {
	var gap float32 = 28
	if i == 1 {
		gap = 20
	}
	sectionHeader(i, title, gap)
}
func sectionHeader(i int, title string, gap float32) {
	ui.Row().Style(row, bottom, s.MarginTop(gap), s.PaddingBottom(10)).Children(func() {
		ui.Text(fmt.Sprintf("%02d", i)).Style(s.Font(face), s.FontSize(12), s.TextColor(faint))
		ui.Text(title).Style(grow, s.FontWeight(s.Semibold), s.FontSize(13))
	})
}

func detail(ic, title, subtitle string) {
	if ic != "" {
		icon(ic, 16)
	}
	ui.Column().Style(grow, s.Gap(5)).Children(func() {
		ui.Text(title).Style(s.FontSize(13))
		if subtitle != "" {
			mutedText(subtitle)
		}
	})
}

func item(ic, title, subtitle string, action func()) {
	ui.Row().Style(row, bottom, s.PaddingY(12), s.MinHeight(48)).Children(func() {
		detail(ic, title, subtitle)
		if action != nil {
			action()
		}
	})
}

func cut(bg s.Color) func(*ui.Painter, ui.Rect) {
	return func(p *ui.Painter, r ui.Rect) {
		var path ui.Path
		path.MoveTo(r.X+r.W-7, r.Y).LineTo(r.X+r.W, r.Y).LineTo(r.X+r.W, r.Y+7).Close()
		p.FillPath(&path, bg)
	}
}

var secondary = s.Of(s.Height(30), s.MinWidth(76), s.PaddingX(14), s.Radius(4), s.BorderWidth(1), s.BorderColor(border), s.Background(paper), s.Hover(s.Background(panel)), s.Pressed(s.Background(selected)), s.Focused(s.BorderColor(ink)))

func button(label string, primary bool, run func()) ui.Element {
	el := ui.ButtonBase().Label(label).OnClick(run).Style(secondary)
	color := ink
	if primary {
		color = paper
		el.Style(s.Background(ink), s.BorderWidth(0), s.Radius(2), s.Hover(s.Background(s.Hex("#354353"))), s.Pressed(s.Background(muted)), s.Focused(s.BorderWidth(2), s.BorderColor(faint))).DrawOver(cut(paper))
	}
	el.Children(func() { ui.Text(label).Style(s.FontSize(13), s.TextColor(color), s.SingleLine(true)) })
	return el
}

func link(ic, label, hint string, run func()) ui.Element {
	return ui.ButtonBase().Label(label).OnClick(run).Style(selectable, s.PaddingY(7)).Children(func() {
		icon(ic, 16)
		ui.Text(label).Style(grow, s.FontSize(13))
		if hint != "" {
			ui.Text(hint).Style(mono, s.TextColor(muted))
		}
	})
}

func badge(kind, label string) {
	ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
		box := ui.Box().Style(s.Size(8), s.NoShrink(true))
		switch kind {
		case "ready", "exited":
			box.Style(s.Background(ink))
		case "identity-changed", "conflict":
			box.Style(s.Size(14)).Children(func() { icon("stop", 14) })
		case "running":
			box.Style(s.Radius(4), s.BorderWidth(1.5), s.BorderColor(ink))
		case "paused", "locked":
			box.Style(s.BorderWidth(1), s.BorderColor(ink)).Draw(stripe(ink, 3))
		case "revocation-pending":
			box.Draw(func(p *ui.Painter, r ui.Rect) {
				for _, x := range []float32{0, 5} {
					for _, y := range []float32{0, 5} {
						p.Fill(ui.Rect{X: r.X + x, Y: r.Y + y, W: 3, H: 3}, muted, 0)
					}
				}
			})
		default:
			box.Style(s.BorderWidth(1), s.BorderColor(faint))
		}
		if label != "" {
			ui.Text(label).Style(s.FontSize(12))
		}
	})
}

func stripe(c s.Color, step float32) func(*ui.Painter, ui.Rect) {
	return func(p *ui.Painter, r ui.Rect) {
		p.Clip(r, 0, func() {
			var path ui.Path
			for x := r.X - r.H; x < r.X+r.W; x += step {
				path.MoveTo(x, r.Y+r.H).LineTo(x+r.H, r.Y)
			}
			p.StrokePath(&path, .8, c)
		})
	}
}

// One cell field, with density fading toward the title.
func platePattern(kind string) func(*ui.Painter, ui.Rect) {
	return func(p *ui.Painter, r ui.Rect) {
		col := s.Hex("#7F9AB3")
		if kind == "stop" {
			col = red
		} else if kind == "hold" {
			col = s.Hex("#3E5266")
		}

		p.Clip(r, 0, func() {
			for i := 0; i < 16; i++ {
				x := r.X + r.W - 14*float32(i+1)
				shade := col.Alpha(.25 * float32(16-i) / 16)
				var path ui.Path
				for y := r.Y; y < r.Y+r.H; y += 24 {
					path.MoveTo(x, y+4).LineTo(x+7, y).LineTo(x+14, y+4).LineTo(x+14, y+12).LineTo(x+7, y+16).LineTo(x, y+12)
					path.MoveTo(x+7, y+16).LineTo(x+7, y+24)
				}
				p.StrokePath(&path, .8, shade)
			}
		})
	}
}

// The header and body share a text inset, but their separator spans the pane.
func inset(content func()) {
	ui.Column().Style(s.Width(s.Fill), s.PaddingX(32)).Children(content)
}
func plate(label, title, sub, id, kind string) {
	inset(func() { plateContent(label, title, sub, id, kind) })
	hairline()
}
func plateRule(kind string) {
	color := ink
	if kind == "stop" {
		color = red
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		ui.Box().Style(s.Size(30, 3), s.Background(color))
		ui.Box().Style(s.Size(6, 3)).Draw(func(p *ui.Painter, r ui.Rect) {
			var path ui.Path
			path.MoveTo(r.X, r.Y).LineTo(r.X+6, r.Y).LineTo(r.X+3, r.Y+3).LineTo(r.X, r.Y+3).Close()
			p.FillPath(&path, red)
		})
		ui.Box().Style(grow, s.Height(1), s.Background(color))
	})
}

func plateContent(label, title, sub, id, kind string) {
	plateRule(kind)
	b := ui.Column().Style(s.Width(s.Fill), s.Padding(16, 0, 28), s.Gap(6))
	if kind != "" {
		b.Draw(platePattern(kind))
	}
	b.Children(func() {
		ui.Row().Style(row).Children(func() {
			ui.Text(label).Style(small, grow)
			ui.Text(id).Style(mono, s.FontSize(10), s.TextColor(muted), s.LetterSpacing(1.6))
		})
		ui.Row().Style(row).Children(func() {
			if kind == "stop" {
				icon("stop", 28)
			}
			ui.Text(title).Style(grow, s.Font(face), s.FontWeight(s.Black), s.FontSize(32), s.ScaleX(.84), s.Origin(0, .5), s.LetterSpacing(-.45), s.MaxLines(2), s.Ellipsis("…"))
		})
		if sub != "" {
			mutedText(sub)
		}
	})
}
