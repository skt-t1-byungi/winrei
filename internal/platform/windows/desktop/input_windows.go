//go:build winrei_uia

package desktop

import (
	"errors"
	"image"
	"strconv"
	"time"
	"unicode/utf16"
	"unsafe"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
)

// ErrInputConflict stops the grant even if interference preceded admission.
var ErrInputConflict = errors.New("desktop input could not be isolated; stop control and inspect the app")

const (
	mouseMove  = 0x8000 | 0x4000 | 1 // ABSOLUTE | VIRTUALDESK | MOVE
	leftDown   = 2
	leftUp     = 4
	rightDown  = 8
	rightUp    = 16
	wheel      = 0x800
	keyInput   = 1
	extended   = 1
	keyUp      = 2
	unicodeKey = 4
)

// Win32 INPUT. The MOUSEINPUT member sets both size and alignment of the
// union. KEYBDINPUT has a different dwExtraInfo offset.
type packet struct {
	kind  uint32
	mouse mouseInput
}

type mouseInput struct {
	x, y, data    int32
	flags, millis uint32
	extra         uintptr
}

type keyInputData struct {
	code, scan    uint16
	flags, millis uint32
	extra         uintptr
}

func (p *packet) key() *keyInputData { return (*keyInputData)(unsafe.Pointer(&p.mouse)) }

func button(flags uint32) packet {
	return packet{mouse: mouseInput{flags: flags}}
}

func keystroke(key, scan uint16, flags uint32) packet {
	p := packet{kind: keyInput}
	*p.key() = keyInputData{code: key, scan: scan, flags: flags}
	return p
}

type inputDevice interface {
	hit(image.Point) bool
	ready(dragging bool, cursor *image.Point) error
	send([]packet) int
	confirm(total uint32, cursor *image.Point) (uint32, error)
}

type gesture struct {
	device        inputDevice
	swapped       bool
	screen        image.Rectangle
	check, before func() error
	verify        func() error
	cursor        *image.Point
	held          []packet
	total, tick   uint32
}

// Each batch is a balanced chord, character or click, except for the
// left button across a drag. Account for exactly the prefix SendInput took.
func (g *gesture) batch(move *image.Point, events ...packet) error {
	if err := g.device.ready(len(g.held) != 0, g.cursor); err != nil {
		return err
	}
	if move != nil && !g.device.hit(*move) {
		return errStale
	}
	// UIA may block. Recheck the actual hit after moving, before a
	// press or wheel event, but never wait for a provider while holding down.
	if len(g.held) == 0 && g.verify != nil {
		if err := g.verify(); err != nil {
			return err
		}
	}
	if err := g.check(); err != nil {
		return err
	}
	if g.total == 0 {
		if err := g.before(); err != nil {
			return err
		}
	}
	// Admission (especially UIA focus verification) can block. Narrow
	// the final race with a fresh foreground, geometry and hit check.
	if err := g.device.ready(len(g.held) != 0, g.cursor); err != nil {
		return err
	}
	if move != nil && !g.device.hit(*move) {
		return errStale
	}
	n := g.device.send(events)
	for _, e := range events[:n] {
		switch {
		case e.kind == keyInput && e.key().flags&keyUp == 0:
			e.key().flags |= keyUp
		case e.kind == 0 && (e.mouse.flags == leftDown || e.mouse.flags == rightDown):
			e.mouse.flags <<= 1
		case e.kind == keyInput || e.mouse.flags == leftUp || e.mouse.flags == rightUp:
			g.held = g.held[:len(g.held)-1]
			continue
		default:
			continue
		}
		g.held = append(g.held, e)
	}
	if n != len(events) {
		return ErrInputConflict
	}
	g.total += uint32(n)
	if move != nil {
		g.cursor = move
	}
	var err error
	g.tick, err = g.device.confirm(g.total, g.cursor)
	return err
}

func (g *gesture) run(q v1.Interaction, from, to image.Point) (err error) {
	defer func() {
		// Cancellation never permits more movement, clicks or keystrokes.
		// Only release what this sequence actually pressed, in reverse.
		for i := len(g.held) - 1; i >= 0; i-- {
			if g.device.send(g.held[i:i+1]) != 1 {
				err = ErrInputConflict
			}
		}
	}()
	switch q.Kind {
	case "press":
		return g.press(q.Value)
	case "type":
		for _, r := range q.Value {
			var pair []packet
			for _, u := range utf16.Encode([]rune{r}) {
				pair = append(pair, keystroke(0, u, unicodeKey), keystroke(0, u, unicodeKey|keyUp))
			}
			if err := g.batch(nil, pair...); err != nil {
				return err
			}
		}
		return nil
	}
	if !from.In(g.screen) || g.screen.Dx() > 65536 || g.screen.Dy() > 65536 {
		return errStale
	}
	var path []image.Point
	if q.Kind == "drag" {
		if !to.In(g.screen) || to == from {
			return errStale
		}
		// Preflight every point we will send, before even moving the cursor.
		d := to.Sub(from)
		steps := min(16, max(d.X, -d.X, d.Y, -d.Y))
		for i := 1; i <= steps; i++ {
			p := from.Add(d.Mul(i).Div(steps))
			if !g.device.hit(p) {
				return errStale
			}
			path = append(path, p)
		}
	}
	if err := g.move(from); err != nil {
		return err
	}
	// SendInput takes physical button flags. Keep the requested primary
	// and secondary semantics, including the exact release on interruption.
	down, up := uint32(leftDown), uint32(leftUp)
	if (q.Kind == "click" && q.Value == "right") != g.swapped {
		down, up = rightDown, rightUp
	}
	switch q.Kind {
	case "hover":
		return nil
	case "scroll":
		n, _ := strconv.Atoi(q.Value)
		return g.batch(nil, packet{mouse: mouseInput{flags: wheel, data: int32(n * 120)}})
	case "click":
		if q.Value == "double" {
			// A control may briefly capture the mouse on the first click.
			// Enqueue the two balanced pairs together as one gesture.
			return g.batch(nil, button(down), button(up), button(down), button(up))
		}
		return g.batch(nil, button(down), button(up))
	case "drag":
		if err := g.batch(nil, button(down)); err != nil {
			return err
		}
		for _, p := range path {
			time.Sleep(8 * time.Millisecond)
			if err := g.move(p); err != nil {
				return err
			}
		}
		return g.batch(nil, button(up))
	}
	return errStale
}

func (g *gesture) move(p image.Point) error {
	// Aim at pixel centers, including on monitors left or above the primary.
	offset := p.Sub(g.screen.Min)
	center := func(x, size int) int32 {
		return int32((int64(x)*65536 + 32768 + int64(size-1)/2) / int64(size))
	}
	return g.batch(&p, packet{mouse: mouseInput{flags: mouseMove, x: center(offset.X, g.screen.Dx()), y: center(offset.Y, g.screen.Dy())}})
}

func (g *gesture) press(name string) error {
	keys := map[string]uint16{
		"Ctrl+A": 'A', "Ctrl+S": 'S', "Enter": 0x0d, "Escape": 0x1b, "Tab": 9,
		"Left": 0x25, "Up": 0x26, "Right": 0x27, "Down": 0x28, "Backspace": 8, "Space": 0x20,
	}
	code, ok := keys[name]
	if !ok {
		return errStale
	}
	var flags uint32
	if code >= 0x25 && code <= 0x28 {
		flags = extended
	}
	down, up := keystroke(code, 0, flags), keystroke(code, 0, flags|keyUp)
	if code == 'S' || code == 'A' {
		const ctrl = 0x11
		return g.batch(nil, keystroke(ctrl, 0, 0), down, up, keystroke(ctrl, 0, keyUp))
	}
	return g.batch(nil, down, up)
}

// InputAllowance bounds extra time spent checking focus for every rune.
// All input, including the short-lived witness, remains time limited.
func InputAllowance(q v1.Interaction) time.Duration {
	if q.Kind != "type" {
		return 0
	}
	return time.Duration(len(q.Value)) * 60 * time.Millisecond
}
