package hostui

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/host/locale"
)

func TestWindowExtent(t *testing.T) {
	for _, tc := range []struct {
		available int
		scale     float64
		want      int
	}{
		{0, 1, height}, {1400, 1.5, 960}, {900, 2.25, 876}, {420, 2, 420},
	} {
		if got := windowExtent(height, 420, tc.available, tc.scale); got != tc.want {
			t.Errorf("height at %v on %d = %d, want %d", tc.scale, tc.available, got, tc.want)
		}
	}
}

// Use the actual text bounds: a change in DPI alone must not grow the text
// in window coordinates, and a live preference change must grow it just once.
func TestTextSizeFollowsWindows(t *testing.T) {
	for _, tag := range locale.Tags() {
		a, tt := renderIn(t, tag, code(), 1200, 1500)
		text := a.words.Authority
		base, ok := tt.Find(text)
		if !ok || base.H <= 0 {
			t.Fatal(text, base)
		}
		tt.SetScale(1.5)
		for _, scale := range []float32{1, 1.5, 2.25, 1} {
			tt.SetPreferences(ui.Preferences{TextScale: scale})
			r, ok := tt.Find(text)
			if !ok || math.Abs(float64(r.H/base.H-scale)) > .15 {
				t.Fatal(tag, scale, base, r)
			}
		}
	}
}

func TestLargeTextMacActions(t *testing.T) {
	for _, lang := range locale.Tags() {
		f := code()
		f.Pair.Ticket = ""
		f.Administrator = true
		f.Macs = []Mac{registered("one", "Mac AAAA", "Studio")}
		a, tt := renderIn(t, lang, f, 484, 1024)
		m := a.words
		before, _ := tt.Find(m.ThisPC)
		tt.SetPreferences(ui.Preferences{TextScale: 2.25})
		after, _ := tt.Find(m.ThisPC)
		name, ok := part(tt, "· Mac AAAA")
		button := func(label string) ui.Rect {
			t.Helper()
			r, found := tt.Find(label + " · Studio · one")
			if !found || !inside(r, 484) || r.Y+r.H > 1024 {
				t.Fatal(lang, label, r)
			}
			return r
		}
		edit, disconnect := button(m.Rename), button(m.Disconnect+"…")
		if after.H <= before.H || !ok || !inside(name, 484) || name.Y+name.H > edit.Y || edit.X+edit.W > disconnect.X {
			t.Fatal(lang, before, after, name, edit, disconnect)
		}
		tt.ClickAt(disconnect.Center())
		tt.Frame()
		question, ok := tt.Find(m.DisconnectAdmin)
		cancel := button(m.Cancel)
		if !ok || question.Y+question.H > cancel.Y || !cancel.Contains(disconnect.Center()) {
			t.Fatal(lang, question, disconnect, cancel)
		}
		tt.ClickAt(cancel.Center())
		tt.Frame()
		tt.ClickAt(edit.Center())
		tt.Frame()
		if !tt.Focused(m.Alias) {
			t.Fatal(lang, "cannot edit the name")
		}
		tt.SetPreferences(ui.Preferences{TextScale: 1})
		if !tt.Focused(m.Alias) {
			t.Fatal(lang, "text size change lost focus")
		}
	}
}
