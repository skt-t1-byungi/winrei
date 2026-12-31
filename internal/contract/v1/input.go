package v1

import (
	"strconv"
	"strings"
	"time"
	"unicode"
)

const InputCapability = "input-v1"
const CaptureLifetime = time.Minute

// Snapshot uses physical pixels, relative to the visible window PNG.
// Only the Host translates a point to the desktop. Bounds reports the
// actual image origin (possibly negative), never a caller-supplied offset.
type Snapshot struct {
	Selection Selection
	Region    Rect
}
type Shot struct {
	Selection    Selection
	PNG          Slot
	CaptureID    string
	Bounds       Rect
	ScalePercent uint32
}

func (s Snapshot) Valid() bool {
	return (Interaction{Selection: s.Selection, Kind: "elements"}).Valid() && s.ValidRegion()
}

func (s Snapshot) ValidRegion() bool {
	b := s.Region
	return (b == (Rect{}) || b.X >= 0 && b.Y >= 0 && b.Width > 0 && b.Height > 0 &&
		int64(b.X)+int64(b.Width) <= 32768 && int64(b.Y)+int64(b.Height) <= 32768)
}

func (s Snapshot) Accepts(r *Shot) bool {
	b := r.Bounds
	return r.Selection == s.Selection && r.ScalePercent >= 100 && r.ScalePercent <= 500 && r.PNG.valid() && r.PNG.Size > 0 && ValidRun(r.CaptureID) &&
		b.Width > 0 && b.Height > 0 && b.Width <= 32768 && b.Height <= 32768 &&
		(s.Region == (Rect{}) || s.Region.Width == b.Width && s.Region.Height == b.Height)
}

// Coordinates in an Input are offsets into the exact returned PNG, not
// the uncropped window, a scaled preview or the desktop.
type Input struct {
	CaptureID      string
	X, Y, ToX, ToY int32
}

func (q Interaction) Physical() bool {
	switch q.Kind {
	case "click", "hover", "scroll", "drag", "type", "press":
		return true
	}
	return false
}

// ValidInput checks only the gesture, before selection and action allocation.
func (q Interaction) ValidInput() bool {
	i := q.Input
	if q.AutomationID != "" || q.WaitMS != 0 || q.Watch != "" {
		return false
	}
	element := ValidRun(q.Element) && i == (Input{})
	point := q.Element == "" && ValidRun(i.CaptureID) && min(i.X, i.Y, i.ToX, i.ToY) >= 0 && max(i.X, i.Y, i.ToX, i.ToY) <= 32767
	switch q.Kind {
	case "press":
		switch q.Value {
		case "Ctrl+S", "Ctrl+A", "Enter", "Escape", "Tab", "Left", "Right", "Up", "Down", "Backspace", "Space":
			return q.Element == "" && i == (Input{})
		}
		return false
	case "type":
		return element && q.Value != "" && field(q.Value, 256) && strings.IndexFunc(q.Value, unicode.IsControl) < 0
	case "drag":
		return point && (i.X != i.ToX || i.Y != i.ToY) && q.Value == ""
	}
	if !element && !(point && i.ToX == 0 && i.ToY == 0) {
		return false
	}
	switch q.Kind {
	case "click":
		return q.Value == "left" || q.Value == "right" || q.Value == "double"
	case "hover":
		return q.Value == ""
	case "scroll":
		n, err := strconv.Atoi(q.Value)
		return err == nil && n != 0 && n >= -10 && n <= 10 && strconv.Itoa(n) == q.Value
	}
	return false
}
