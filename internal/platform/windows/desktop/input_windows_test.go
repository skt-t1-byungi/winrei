//go:build winrei_uia

package desktop

import (
	"errors"
	"image"
	"slices"
	"testing"
	"unsafe"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
)

// No hooks, real windows, or SendInput calls in these tests.
type fakeInput struct {
	blocked          *image.Point
	refuseAt, loseAt int
	short            int
	sent             []packet
	batches          []int
	admissions       int
}

func (f *fakeInput) hit(p image.Point) bool { return f.blocked == nil || *f.blocked != p }

func (f *fakeInput) ready(dragging bool, cursor *image.Point) error {
	if f.refuseAt == len(f.sent) || cursor != nil && !f.hit(*cursor) {
		return errStale
	}
	return nil
}

func (f *fakeInput) send(events []packet) int {
	n := len(events)
	if f.short >= 0 {
		n = min(n, f.short)
		f.short = -1
	}
	f.sent = append(f.sent, events[:n]...)
	f.batches = append(f.batches, n)
	return n
}

func (f *fakeInput) confirm(total uint32, cursor *image.Point) (uint32, error) {
	if int(total) != len(f.sent) || f.loseAt == len(f.sent) {
		return 0, ErrInputConflict
	}
	return total + 100, nil
}

func simulateInput() (*gesture, *fakeInput) {
	f := &fakeInput{refuseAt: -1, short: -1}
	g := &gesture{
		device: f, screen: image.Rect(-1920, -1080, 2560, 1440),
		check:  func() error { return nil },
		before: func() error { f.admissions++; return nil },
	}
	return g, f
}

func TestInputAdmission(t *testing.T) {
	from, to := image.Pt(5, 10), image.Pt(165, 90)
	for _, test := range []string{"start", "middle", "end", "focus", "paused", "last input"} {
		g, f := simulateInput()
		switch test {
		case "start":
			f.blocked = &from
		case "middle":
			p := image.Pt(85, 50)
			f.blocked = &p
		case "end":
			f.blocked = &to
		case "focus":
			f.refuseAt = 0
		case "paused":
			g.check = func() error { return errStale }
		case "last input":
			g.before = func() error { return ErrInputConflict }
		}
		if err := g.run(v1.Interaction{Kind: "drag"}, from, to); err == nil || f.admissions != 0 || len(f.sent) != 0 {
			t.Fatal(test, err, f)
		}
	}
}

func TestInputPointer(t *testing.T) {
	for _, tc := range []struct {
		kind, value string
		want        []uint32
	}{
		{"hover", "", []uint32{mouseMove}},
		{"click", "left", []uint32{mouseMove, leftDown, leftUp}},
		{"click", "double", []uint32{mouseMove, leftDown, leftUp, leftDown, leftUp}},
		{"click", "right", []uint32{mouseMove, rightDown, rightUp}},
		{"scroll", "-2", []uint32{mouseMove, wheel}},
		{"drag", "", []uint32{mouseMove, leftDown, mouseMove, mouseMove, leftUp}},
	} {
		g, f := simulateInput()
		from := image.Pt(-1123, -659)
		err := g.run(v1.Interaction{Kind: tc.kind, Value: tc.value}, from, from.Add(image.Pt(2, 1)))
		if err != nil || len(f.sent) != len(tc.want) || g.tick != uint32(len(tc.want)+100) || f.admissions != 1 {
			t.Fatal(tc, err, f)
		}
		for i, e := range f.sent {
			if e.kind != 0 || e.mouse.flags != tc.want[i] || e.mouse.flags == wheel && e.mouse.data != -240 {
				t.Fatal(tc, e)
			}
		}
	}
}

func TestInputPixelCenters(t *testing.T) {
	for _, size := range []int{1, 1920, 3840, 4480, 7680, 65535, 65536} {
		for _, x := range []int{0, size / 7, size / 2, size - 1} {
			g, f := simulateInput()
			g.screen = image.Rect(-size, 0, 0, size)
			if err := g.move(image.Pt(x-size, x)); err != nil {
				t.Fatal(err)
			}
			p := f.sent[0].mouse
			if int64(p.x)*int64(size)/65536 != int64(x) || p.x != p.y {
				t.Fatal(size, x, p)
			}
		}
	}
}

func TestInputInterruptedDrag(t *testing.T) {
	for _, failure := range []string{"paused", "foreground", "lost receipt"} {
		g, f := simulateInput()
		switch failure {
		case "paused":
			g.check = func() error {
				if len(f.sent) >= 2 {
					return errors.New("paused")
				}
				return nil
			}
		case "foreground":
			f.refuseAt = 2
		case "lost receipt":
			f.loseAt = 2
		}
		if err := g.run(v1.Interaction{Kind: "drag"}, image.Pt(10, 10), image.Pt(40, 60)); err == nil || f.admissions != 1 ||
			len(f.sent) != 3 || !slices.Equal(f.sent[1:], []packet{button(leftDown), button(leftUp)}) {
			t.Fatal(failure, err, f)
		}
	}
}

func TestInputChangedAfterMoving(t *testing.T) {
	g, f := simulateInput()
	f.refuseAt = 1
	if err := g.run(v1.Interaction{Kind: "click", Value: "double"}, image.Pt(5, 5), image.Point{}); err == nil ||
		len(f.sent) != 1 || f.sent[0].mouse.flags != mouseMove {
		t.Fatal("clicked after losing the target", err, f)
	}
}

func TestInputChord(t *testing.T) {
	for n := 0; n <= 4; n++ {
		g, f := simulateInput()
		f.short = n
		err := g.run(v1.Interaction{Kind: "press", Value: "Ctrl+S"}, image.Point{}, image.Point{})
		want := []packet{keystroke(0x11, 0, 0), keystroke('S', 0, 0), keystroke('S', 0, keyUp), keystroke(0x11, 0, keyUp)}
		if n == 0 {
			want = nil
		}
		if n == 1 {
			want = []packet{want[0], want[3]}
		}
		if (err == nil) != (n == 4) || !slices.Equal(f.sent, want) || f.batches[0] != n || f.admissions != 1 {
			t.Fatal(n, err, f)
		}
	}
}

func TestInputUnicode(t *testing.T) {
	for _, loss := range []int{-1, 2} {
		g, f := simulateInput()
		f.refuseAt = loss
		err := g.run(v1.Interaction{Kind: "type", Value: "봄😀"}, image.Point{}, image.Point{})
		if loss == 2 {
			if err == nil || len(f.sent) != 2 {
				t.Fatal("continued after focus changed", err, f)
			}
			continue
		}
		if err != nil || !slices.Equal(f.batches, []int{2, 4}) || f.admissions != 1 {
			t.Fatal(err, f)
		}
		for i, u := range []uint16{'봄', 0xd83d, 0xde00} {
			if f.sent[2*i] != keystroke(0, u, unicodeKey) || f.sent[2*i+1] != keystroke(0, u, unicodeKey|keyUp) {
				t.Fatal(i, f.sent)
			}
		}
	}
}

func TestInputReceipt(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) == 8 && (unsafe.Sizeof(packet{}) != 40 || unsafe.Offsetof(packet{}.mouse) != 8 ||
		unsafe.Offsetof(keyInputData{}.extra) != 16 || unsafe.Offsetof(mouseInput{}.extra) != 24 ||
		unsafe.Offsetof(keyMetadata{}.extra) != 16 || unsafe.Offsetof(mouseMetadata{}.extra) != 24) {
		t.Fatal("incorrect Win64 input layout")
	}
	for _, tc := range []struct {
		injected        bool
		marker, blocked uintptr
	}{
		{false, 17, 0}, {true, 0, 0}, {true, 18, 0}, {true, 17, 1},
	} {
		w := inputWatch{marker: 17}
		w.observe(true, 17, 42, 0)
		if w.conflict.Load() || w.seen.Load() != 1 || w.tick.Load() != 42 {
			t.Fatal("missing own event")
		}
		w.observe(tc.injected, tc.marker, 43, tc.blocked)
		if !w.conflict.Load() || w.seen.Load() != 1 || w.tick.Load() != 42 {
			t.Fatal("accepted unverified event", tc)
		}
	}
}

func TestInputMovedDuringAdmission(t *testing.T) {
	g, f := simulateInput()
	g.before = func() error { p := image.Pt(10, 20); f.blocked = &p; return nil }
	if g.run(v1.Interaction{Kind: "click", Value: "left"}, image.Pt(10, 20), image.Point{}) == nil || len(f.sent) != 0 {
		t.Fatal("moved during admission")
	}
}

func TestInputPrimaryAndDouble(t *testing.T) {
	for _, tc := range []struct {
		kind, value string
		want        []uint32
	}{
		{"click", "left", []uint32{mouseMove, rightDown, rightUp}},
		{"click", "right", []uint32{mouseMove, leftDown, leftUp}},
		{"click", "double", []uint32{mouseMove, rightDown, rightUp, rightDown, rightUp}},
		{"drag", "", []uint32{mouseMove, rightDown, mouseMove, rightUp}},
	} {
		g, f := simulateInput()
		g.swapped = true
		if err := g.run(v1.Interaction{Kind: tc.kind, Value: tc.value}, image.Pt(40, 40), image.Pt(41, 40)); err != nil {
			t.Fatal(err)
		}
		var flags []uint32
		for _, event := range f.sent {
			flags = append(flags, event.mouse.flags)
		}
		if !slices.Equal(flags, tc.want) || tc.value == "double" && !slices.Equal(f.batches, []int{1, 4}) {
			t.Fatal(flags, f.batches)
		}
	}
	g, f := simulateInput()
	g.swapped = true
	f.refuseAt = 2
	if g.run(v1.Interaction{Kind: "drag"}, image.Pt(50, 40), image.Pt(50, 60)) == nil || !slices.Equal(f.sent[1:], []packet{button(rightDown), button(rightUp)}) {
		t.Fatal("wrong cleanup on swapped desktop")
	}
}

func TestInputElementChangedOnHover(t *testing.T) {
	for _, kind := range []string{"click", "scroll"} {
		g, f := simulateInput()
		g.verify = func() error {
			if len(f.sent) > 0 {
				return errStale
			}
			return nil
		}
		if g.run(v1.Interaction{Kind: kind, Element: "save"}, image.Pt(4, 5), image.Point{}) == nil || len(f.sent) != 1 || f.sent[0].mouse.flags != mouseMove {
			t.Fatal("sent to replacement", kind)
		}
	}
}

func TestInputHitChecksStopBeforeHold(t *testing.T) {
	g, f := simulateInput()
	var checked []int
	g.verify = func() error {
		checked = append(checked, len(f.sent))
		return nil
	}
	if err := g.run(v1.Interaction{Kind: "drag"}, image.Pt(90, 90), image.Pt(94, 90)); err != nil || !slices.Equal(checked, []int{0, 1}) {
		t.Fatal("provider lookup while dragging", checked, err)
	}
}
