// Package design holds what the Mac app and the Windows Host draw alike: the
// palette, the artwork, the title face and the shapes made from them. Sizes
// that suit one platform stay with its app. docs/design has the design
// baseline and the sources of the artwork.
package design

import (
	"bytes"
	"embed"
	"image/png"
	"math"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/locales/ja" // the words of its own controls
	_ "github.com/egoist/mygo/locales/zh-Hans"
	_ "github.com/egoist/mygo/locales/zh-Hant"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed assets
var assets embed.FS

var (
	Ink    = s.Hex("#1B1F24")
	Paper  = s.Hex("#FFFFFF")
	Rail   = s.Hex("#F8FAFC")
	Panel  = s.Hex("#F2F6F9")
	Line   = s.Hex("#E2E8ED")
	Border = s.Hex("#CFD8E0")
	Muted  = s.Hex("#626F7C")
	Faint  = s.Hex("#8594A2")
	Red    = s.Hex("#C8323C") // the mark, a seam's tip and safety stops only

	// The tints of the cells behind a title, at work and on hold.
	Mist  = s.Hex("#7F9AB3")
	Slate = s.Hex("#3E5266")
)

// Face is the family of titles and numerals. Call RegisterFont first.
const Face = "WinRei Display"

var (
	Row    = s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(10))
	Grow   = s.Of(s.Width(0), s.Grow(1))
	Bottom = s.Of(s.BorderWidth(0, 0, 1, 0), s.BorderColor(Line))

	Small   = s.Of(s.FontSize(12), s.TextColor(Muted))
	Tag     = s.Of(s.Font("monospace"), s.FontSize(10), s.TextColor(Muted), s.LetterSpacing(1.6))
	Display = s.Of(s.Font(Face), s.FontWeight(s.Black), s.ScaleX(.84), s.Origin(0, .5))
	Title   = s.Of(Display, s.FontSize(32), s.LetterSpacing(-.45), s.MaxLines(2), s.Ellipsis("…"))

	// Outlined is a button's look before its platform's size and focus.
	Outlined = s.Of(s.Background(Paper), s.BorderWidth(1), s.BorderColor(Border), s.Radius(4), s.Hover(s.Background(Panel)))
	filled   = s.Of(s.Background(Ink), s.BorderWidth(0), s.Radius(2), s.Hover(s.Background(s.Hex("#354353"))), s.Pressed(s.Background(Muted)), s.Focused(s.BorderWidth(2), s.BorderColor(Faint)))
)

var (
	icons    = map[string]*ui.SVG{}
	wordmark *ui.Bitmap
)

func init() {
	files, err := assets.ReadDir("assets")
	if err != nil {
		panic(err)
	}
	for _, f := range files {
		if name, ok := strings.CutSuffix(f.Name(), ".svg"); ok {
			icons[name] = ui.MustParseSVG(asset(f.Name()))
		}
	}
	if wordmark, err = ui.DecodeBitmap(asset("wordmark-inapp.png")); err != nil {
		panic(err)
	}
}

func asset(name string) []byte {
	b, err := assets.ReadFile("assets/" + name)
	if err != nil {
		panic(err)
	}
	return b
}

// RegisterFont loads the face for the texts of a language. The same character
// has other forms in Japan, China, Taiwan and Korea.
func RegisterFont(lang string) error {
	name := "display.ttf"
	if lang == "ja" || strings.HasPrefix(lang, "zh-") {
		name = "display-" + lang + ".ttf"
	}
	return ui.RegisterFont(asset(name), Face)
}

// Glyph draws the mark with a state in its last pane as a PNG for a menu bar
// or taskbar. To stay visible, its panes are darker on a light bar and its ring
// is lighter on a dark one.
func Glyph(state string, pixels int, dark bool) []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, icons["glyph-16-"+state].WithDark(dark).Image(pixels, pixels, nil)); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// Glyphs returns what shows a state on the icon, in the colors of its bar and
// the pixels of its display. Show a state again to follow a change of scale.
func Glyphs(tray *mygo.Tray) (show func(state string)) {
	type look struct {
		state  string
		pixels int
		dark   bool
	}
	var shown look
	show = func(state string) {
		next := look{state, 32, tray.Dark()}
		if runtime.GOOS == "windows" { // a Mac scales one image for all of its displays
			next.pixels = int(math.Round(16 * mygo.Screen.PrimaryDisplay().ScaleFactor))
		}
		if next != shown && tray.SetIconSize(Glyph(next.state, next.pixels, next.dark), false, 16, 16) == nil {
			shown = next
		}
	}
	tray.OnAppearanceChange(func() {
		if shown.state != "" {
			show(shown.state)
		}
	})
	return show
}

// Theme styles the current window. Both apps are light only.
func Theme(fontSize float32) {
	t := ui.LightTheme().WithAccent(Ink)
	t.Background, t.Text, t.TextMuted = Paper, Ink, Muted
	c := ui.Current()
	c.SetTheme(t)
	c.Root().Style(s.Background(Paper), s.FontSize(fontSize), s.TextColor(Ink))
}

func Icon(id string, size float32) {
	ui.Image(icons[id]).Style(s.Size(size), s.NoShrink(true))
}

// Lockup is the mark followed by the wordmark, in the proportions of the
// website. The panes reach from the dots of the i to the baseline, one pane away
// from the letters. The shift makes up for the uneven space in the picture.
func Lockup(mark float32) {
	width := mark * 107 / 28
	ui.Row().Style(s.Align(s.Center), s.Gap(mark/4)).Children(func() {
		Icon("mark-color", mark)
		ui.Image(wordmark).Label("win:rei").Style(s.Width(width), s.Height(width*150/507), s.Translate(0, mark/28))
	})
}

func Hairline() {
	ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(Line), s.NoShrink(true))
}

// Seam opens a result. Its six-pixel red tip is the only red accent outside
// the mark, unless a safety stop draws the whole seam red.
func Seam(c s.Color) {
	ui.Row().Style(Row, s.Gap(0)).Children(func() {
		ui.Box().Style(s.Size(30, 3), s.Background(c))
		ui.Box().Style(s.Size(6, 3)).Draw(func(p *ui.Painter, r ui.Rect) {
			var path ui.Path
			path.MoveTo(r.X, r.Y).LineTo(r.X+6, r.Y).LineTo(r.X+3, r.Y+3).LineTo(r.X, r.Y+3).Close()
			p.FillPath(&path, Red)
		})
		ui.Box().Style(Grow, s.Height(1), s.Background(c))
	})
}

// Section starts a numbered group, gap below the one before it.
func Section(number int, title string, gap float32) ui.Element {
	return ui.Row().Style(Row, Bottom, s.MarginTop(gap), s.PaddingBottom(10)).Children(func() {
		SectionTitle(number, title).Style(Grow)
	})
}

// SectionTitle goes into a row of its caller's.
func SectionTitle(number int, title string) ui.Element {
	ui.Textf("%02d", number).Style(s.Font(Face), s.FontSize(12), s.TextColor(Faint))
	return ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Semibold))
}

// Button is outlined in base, which includes Outlined. A primary one is
// filled and has a cut corner.
func Button(label string, primary bool, base s.Attr) ui.Element {
	el := ui.ButtonBase().Label(label).Style(base)
	fg := Ink
	if primary {
		fg = Paper
		el.Style(filled).DrawOver(CutCorner(Paper))
	}
	return el.Children(func() { ui.Text(label).Style(s.TextColor(fg), s.SingleLine(true)) })
}

// CutCorner covers the top right corner with the color behind the element.
func CutCorner(behind s.Color) func(*ui.Painter, ui.Rect) {
	return func(p *ui.Painter, r ui.Rect) {
		var path ui.Path
		// Extend the cover one point past fractional bounds. Keeping the
		// diagonal on the same line avoids a hairline at the outer edge.
		x, y := r.X+r.W, r.Y
		path.MoveTo(x-8, y-1).LineTo(x+1, y-1).LineTo(x+1, y+8).Close()
		p.FillPath(&path, behind)
	}
}

// Stripes hatch what is held.
func Stripes(c s.Color, step float32) func(*ui.Painter, ui.Rect) {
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

// Cells fill a title's panel with columns of hexagons, counted from its right
// edge. Each app fades them its own way, and a column without opacity is the
// last.
func Cells(columns int, tint s.Color, opacity func(column int, width float32) float32) func(*ui.Painter, ui.Rect) {
	return func(p *ui.Painter, r ui.Rect) {
		p.Clip(r, 0, func() {
			for i := range columns {
				alpha := opacity(i, r.W)
				if alpha == 0 {
					break
				}
				x := r.X + r.W - CellWidth*float32(i+1)
				var path ui.Path
				for y := r.Y; y < r.Y+r.H; y += 24 {
					path.MoveTo(x, y+4).LineTo(x+7, y).LineTo(x+14, y+4).LineTo(x+14, y+12).LineTo(x+7, y+16).LineTo(x, y+12)
					path.MoveTo(x+7, y+16).LineTo(x+7, y+24)
				}
				p.StrokePath(&path, .8, tint.Alpha(alpha))
			}
		})
	}
}

const CellWidth = 14
