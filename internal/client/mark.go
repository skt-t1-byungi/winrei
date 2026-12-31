package client

import (
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"os"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
)

// Mark previews a point on a private local copy. It needs no connection,
// confers no grant and leaves the center pixel of the target visible.
func Mark(source, dest string, at image.Point) error {
	if !v1.ControlEnabled {
		return ErrNoInput
	}
	f, err := os.Open(source)
	if err != nil {
		return err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() || info.Size() > 160<<20 {
		return errors.New("choose a window PNG")
	}
	cfg, err := png.DecodeConfig(f)
	if err != nil || int64(cfg.Width)*int64(cfg.Height) > 36000000 || !at.In(image.Rect(0, 0, cfg.Width, cfg.Height)) {
		return errors.New("choose a pixel inside the original PNG")
	}
	if cfg.Width < 7 || cfg.Height < 7 {
		return errors.New("choose an image at least 7 by 7 pixels for a visible marker")
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	src, err := png.Decode(f)
	if err != nil {
		return err
	}
	img := image.NewRGBA(src.Bounds())
	draw.Draw(img, img.Bounds(), src, image.Point{}, draw.Src)
	for y := -14; y <= 14; y++ {
		for x := -14; x <= 14; x++ {
			radius := x*x + y*y
			if radius < 9 {
				continue
			}
			if radius >= 49 && radius <= 121 || x >= -1 && x <= 1 || y >= -1 && y <= 1 {
				var ink color.Color = color.White
				if radius >= 64 && radius <= 100 || x == 0 || y == 0 {
					ink = color.RGBA{211, 16, 89, 255}
				}
				img.Set(at.X+x, at.Y+y, ink)
			}
		}
	}
	return saveNew(dest, func(w io.Writer) error { return png.Encode(w, img) })
}
