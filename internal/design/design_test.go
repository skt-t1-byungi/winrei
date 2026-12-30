package design

import (
	"bytes"
	"image/color"
	"image/png"
	"testing"
)

func TestEmbeddedArtwork(t *testing.T) {
	if err := RegisterFont("en"); err != nil {
		t.Fatal(err)
	}
	seen := map[string]string{}
	for _, state := range []string{"normal", "running", "attention", "needs-you", "paused", "offline"} {
		if missing := icons["glyph-16-"+state].Unsupported(); len(missing) > 0 {
			t.Fatal(state, missing)
		}
		for dark, pane := range map[bool]color.NRGBA{false: {0x6E, 0x8A, 0xA4, 0xFF}, true: {0xBA, 0xCA, 0xD8, 0xFF}} {
			for _, pixels := range []int{16, 20, 24, 32} {
				b := Glyph(state, pixels, dark)
				img, err := png.Decode(bytes.NewReader(b))
				if err != nil || img.Bounds().Dx() != pixels || img.Bounds().Dy() != pixels {
					t.Fatal(state, pixels, err)
				}
				at := func(x, y int) color.NRGBA {
					return color.NRGBAModel.Convert(img.At(x*pixels/16, y*pixels/16)).(color.NRGBA)
				}
				if ring := at(3, 14); at(3, 3) != pane || at(11, 3) != pane || ring.R < 0xC0 || ring.R < 2*ring.B || ring.A < 0xC0 {
					t.Fatal(state, pixels, dark, at(3, 3), at(11, 3), ring)
				}
				if other, ok := seen[string(b)]; ok {
					t.Fatal(state, "looks like", other)
				}
				seen[string(b)] = state
			}
		}
	}
}
