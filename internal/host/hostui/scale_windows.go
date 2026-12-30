package hostui

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// Grow a new window with the requested text size when the desktop has room.
// Keep the existing inset for the frame and never force a user resize.
func windowExtent(normal, minimum, available int, scale float64) int {
	want := int(math.Ceil(float64(normal) * scale))
	if available > 0 {
		want = min(want, available-24)
	}
	return max(minimum, want)
}

const fullWidth = 484 // content of the 500 DIP window, excluding its frame

func compact() bool { return ui.Current().Size().Get().Width < fullWidth }

// MyGo already handles display DPI. Zoom scales the Host's explicit type
// sizes and their controls together, including keyboard and pointer targets.
// Keep a usable layout when the window is smaller than the preferred size.
func followTextSize(minimum func() (float32, float32)) {
	c := ui.Current()
	size := c.Size()
	ui.Watch(func() float32 {
		width, height := minimum()
		// Size is in zoomed units. Recover the window's DIPs before fitting
		// and round away floating point noise from the previous zoom.
		r := size.Get()
		fit := min(r.Width/width, r.Height/height) * c.Zoom()
		limit := float32(math.Floor(float64(fit)*100+.001)) / 100
		return max(1, min(c.Preferences().TextScale, limit))
	}, func(scale, _ float32) { c.SetZoom(scale) })
}

func (a *app) minimumPage() (float32, float32) {
	d := a.data.Get()
	if !d.Installed || d.pending() {
		// The authority, warnings and code must be visible together even
		// after a failed cancellation. Setup shows its scope before Install.
		return fullWidth, 411
	}
	// The settings list can scroll. Leave room for two actions and an editor.
	return 310, 220
}
