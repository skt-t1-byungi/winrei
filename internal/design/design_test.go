package design

import (
	"bytes"
	"image/png"
	"testing"
)

func TestEmbeddedArtwork(t *testing.T) {
	if err := RegisterFont(); err != nil {
		t.Fatal(err)
	}
	for _, state := range []string{"normal", "running", "attention", "needs-you", "paused", "unpair-pending", "offline"} {
		if c, err := png.DecodeConfig(bytes.NewReader(Glyph(state))); err != nil || c.Width != 48 || c.Height != 48 {
			t.Fatal(state, c, err)
		}
	}
}
