//go:build winrei_uia

package desktop

import (
	"bytes"
	"crypto/sha256"
	"image"
	"image/png"
	"unsafe"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"golang.org/x/sys/windows"
)

// CaptureRegion binds offsets to the DWM-trimmed PNG in physical pixels.
// Capture is window-only; no pixels from a desktop or an occluder are read.
func CaptureRegion(h windows.Handle, w Window, region v1.Rect) ([]byte, v1.Rect, [32]byte, error) {
	var data []byte
	var b v1.Rect
	var digest [32]byte
	if DisplayOff() {
		return nil, b, digest, errDisplay
	}
	err := withPixels(func() error {
		if err := w.recheck(h); err != nil {
			return err
		}
		view := w.visible()
		var err error
		data, err = Capture(h, w)
		if err != nil {
			return err
		}
		if view != w.visible() || w.recheck(h) != nil {
			return errStale
		}
		digest = sha256.Sum256(data)
		origin := view.Min.Add(image.Pt(w.X, w.Y))
		full := image.Rectangle{Max: view.Size()}
		area := full
		if region != (v1.Rect{}) {
			if !(v1.Snapshot{Region: region}).ValidRegion() {
				return errFrame
			}
			area = image.Rect(int(region.X), int(region.Y), int(region.X+region.Width), int(region.Y+region.Height))
			if !area.In(full) {
				return errFrame
			}
			img, err := png.Decode(bytes.NewReader(data))
			if err != nil || img.Bounds() != full {
				return errFrame
			}
			var buf bytes.Buffer
			part, ok := img.(interface {
				SubImage(image.Rectangle) image.Image
			})
			if !ok || png.Encode(&buf, part.SubImage(area)) != nil {
				return errFrame
			}
			data = buf.Bytes()
		}
		at := origin.Add(area.Min)
		b = v1.Rect{X: int32(at.X), Y: int32(at.Y), Width: int32(area.Dx()), Height: int32(area.Dy())}
		return nil
	})
	return data, b, digest, err
}

// Only the owning COM worker dereferences elements. For a custom canvas
// a point may resolve to the window itself. Reject foreign roots, disabled
// nodes, password subtrees and focus on a different edit.
func (a *Automation) PhysicalTarget(h windows.Handle, w Window, q v1.Interaction, from, to image.Point) (image.Point, error) {
	if unsafe.Sizeof(uintptr(0)) != 8 || DisplayOff() {
		return from, errStale
	}
	if err := withPixels(func() error {
		d := nativeInput{h: h, w: w, screen: inputScreen(), needFocus: q.Kind == "press" || q.Kind == "type"}
		if err := d.target(false); err != nil {
			return err
		}
		if q.Input.CaptureID != "" && (!d.hit(from) || q.Kind == "drag" && !d.hit(to)) {
			return errStale
		}
		return nil
	}); err != nil {
		return from, err
	}
	if a.work == nil {
		a.work = make(chan func(*automationSession))
		go automationWorker(a.work)
	}
	done := make(chan struct{})
	var err error
	a.work <- func(s *automationSession) {
		defer close(done)
		if s.walker == nil {
			err = errAutomation
			return
		}
		s.clearHits()
		from, err = s.physicalTarget(w, q, from, to)
		if err != nil {
			s.clearHits()
		}
	}
	<-done
	return from, err
}

func (s *automationSession) physicalTarget(w Window, q v1.Interaction, pt, to image.Point) (image.Point, error) {
	var expected *automationObject
	if q.Element != "" {
		c, err := s.scan(w)
		if err != nil {
			return pt, err
		}
		defer c.release()
		e, err := s.resolve(c, w, q.Element)
		if err != nil {
			return pt, err
		}
		expected = e.node
		if q.Kind == "type" {
			if e.data.Role != "edit" || expected.integer(26) != 1 {
				return pt, errStale
			}
			p := expected.pattern(valuePattern)
			defer p.release()
			if p == nil || p.integer(5) != 0 {
				return pt, errStale
			}
		} else {
			var b windows.Rect
			if !expected.call(43, uintptr(unsafe.Pointer(&b))) || b.Right <= b.Left || b.Bottom <= b.Top {
				return pt, errStale
			}
			pt = image.Pt((int(b.Left)+int(b.Right))/2, (int(b.Top)+int(b.Bottom))/2)
		}
	}
	if !s.inputScope(w, pt, q.Kind == "type" || q.Kind == "press", expected, &s.hits[0]) || q.Kind == "drag" && !s.inputScope(w, to, false, nil, &s.hits[1]) {
		return pt, errStale
	}
	return pt, nil
}

func (s *automationSession) inputScope(w Window, pt image.Point, focus bool, expected *automationObject, pin **automationObject) bool {
	var node *automationObject

	if focus {
		if !s.client.call(8, uintptr(unsafe.Pointer(&node))) {
			return false
		} // GetFocusedElement
	} else {
		point := uintptr(uint32(pt.X)) | uintptr(uint32(pt.Y))<<32
		if !s.client.call(7, point, uintptr(unsafe.Pointer(&node))) {
			return false
		} // ElementFromPoint
	}
	// Pin the actual leaf, even if the caller identified only pixels.
	// Checking just the root HWND misses popovers and replaced WPF controls.
	if node == nil {
		return false
	}
	if *pin == nil {
		node.call(1) // AddRef until this gesture ends
		*pin = node
	} else if !s.client.same(*pin, node) {
		node.release()
		return false
	}
	matched := expected == nil
	for depth := 0; node != nil && depth < 64; depth++ {
		if !node.visibleIn(w) || node.integer(28) != 1 {
			node.release()
			return false
		}
		matched = matched || s.client.same(node, expected)
		var hwnd windows.HWND
		if !node.call(36, uintptr(unsafe.Pointer(&hwnd))) {
			node.release()
			return false
		}
		if hwnd == w.Handle {
			node.release()
			return matched
		}
		var parent *automationObject
		ok := s.walker.call(3, uintptr(unsafe.Pointer(node)), uintptr(unsafe.Pointer(&parent)))
		node.release()
		if !ok {
			return false
		}
		node = parent
	}
	node.release()
	return false
}

// Controls sharing one HWND can exchange focus or move under a stationary
// cursor, including in response to the gesture's own initial pointer move.
func (a *Automation) verifyTarget(w Window, q v1.Interaction, pt, to image.Point) error {
	done := make(chan struct{})
	ok := false
	a.work <- func(s *automationSession) {
		defer close(done)
		var expected *automationObject
		if q.Element != "" {
			e, found := s.refs[q.Element]
			if !found || s.window != w.stamp || q.Kind == "type" && e.role != "edit" {
				return
			}
			expected = e.node
		}
		focus := q.Kind == "type" || q.Kind == "press"
		ok = s.hits[0] != nil && s.inputScope(w, pt, focus, expected, &s.hits[0]) &&
			(q.Kind != "drag" || s.hits[1] != nil && s.inputScope(w, to, false, nil, &s.hits[1]))
	}
	<-done
	if !ok {
		return errStale
	}
	return nil
}

var (
	monitorForWindow = user.NewProc("MonitorFromWindow")
	monitorScale     = windows.NewLazySystemDLL("shcore.dll").NewProc("GetScaleFactorForMonitor")
)

// MonitorScale reports the scale of the monitor with the largest window
// intersection. Input is always in image pixels. Never multiply by scale.
func MonitorScale(w Window) uint32 {
	m, _, _ := monitorForWindow.Call(uintptr(w.Handle), 0)
	var percent uint32
	if m == 0 {
		return 0
	}
	hr, _, _ := monitorScale.Call(m, uintptr(unsafe.Pointer(&percent)))
	if hr != 0 {
		return 0
	}
	return percent
}

func (s *automationSession) clearHits() {
	for i, node := range s.hits {
		node.release()
		s.hits[i] = nil
	}
}

// EndGesture runs after the final native release, including on interruption.
func (a *Automation) EndGesture() {
	done := make(chan struct{})
	a.work <- func(s *automationSession) { s.clearHits(); close(done) }
	<-done
}
