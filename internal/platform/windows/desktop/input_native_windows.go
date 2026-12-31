//go:build winrei_uia

package desktop

import (
	"image"
	"time"
	"unsafe"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"golang.org/x/sys/windows"
)

var (
	flashTaskbar = user.NewProc("FlashWindowEx")
	inputMetrics = user.NewProc("GetSystemMetrics")
	inputMonitor = user.NewProc("MonitorFromPoint")
	inputWindow  = user.NewProc("WindowFromPoint")
	inputCursor  = user.NewProc("GetCursorPos")
	inputState   = user.NewProc("GetAsyncKeyState")
	inputThread  = user.NewProc("GetGUIThreadInfo")
	inputLast    = user.NewProc("GetLastInputInfo")
)

type nativeInput struct {
	h         windows.Handle
	w         Window
	screen    image.Rectangle
	swapped   bool
	needFocus bool
	focus     windows.HWND
	watch     *inputWatch
}

// Dispatch accepts only a freshly resolved target on the current interactive
// desktop. The caller binds UIA identity (including password and focus checks)
// or validates the captured pixels. No activation, focus change or retry.
func (a *Automation) Dispatch(h windows.Handle, w Window, q v1.Interaction, from, to image.Point, check, before func() error) (uint32, error) {
	if DisplayOff() {
		return 0, errDisplay
	}
	if !q.Physical() || !q.Valid() || check == nil || before == nil || w.stamp == nil || unsafe.Sizeof(uintptr(0)) != 8 {
		return 0, errStale
	}
	var tick uint32
	err := withPixels(func() error {
		if err := check(); err != nil {
			return err
		}
		d := &nativeInput{h: h, w: w, screen: inputScreen(), needFocus: q.Kind == "press" || q.Kind == "type" || q.Kind == "scroll"}
		if err := d.target(false); err != nil {
			return err
		}
		// A taskbar cue is best effort. It neither grants focus nor
		// changes the image of the window that authorized the gesture.
		cue := struct {
			size                   uint32
			target                 windows.HWND
			flags, count, interval uint32
		}{target: w.Handle, flags: 2, count: 2, interval: 250} // FLASHW_TRAY
		cue.size = uint32(unsafe.Sizeof(cue))
		flashTaskbar.Call(uintptr(unsafe.Pointer(&cue)))
		d.swapped = swappedButtons()
		d.watch = watchInput(3*time.Second + InputAllowance(q))
		if d.watch == nil {
			return ErrInputConflict
		}
		g := gesture{device: d, swapped: d.swapped, screen: d.screen, check: check, before: before, verify: func() error { return a.verifyTarget(w, q, from, to) }}
		err := g.run(q, from, to)
		if !d.watch.finish() || err == nil && d.watch.seen.Load() != g.total {
			return ErrInputConflict
		}
		if err == nil {
			tick = g.tick
		}
		return err
	})
	return tick, err
}

func inputScreen() image.Rectangle {
	metric := func(i uintptr) int {
		n, _, _ := inputMetrics.Call(i)
		return int(int32(n))
	}
	origin := image.Pt(metric(76), metric(77)) // SM_XVIRTUALSCREEN, SM_YVIRTUALSCREEN
	return image.Rectangle{Min: origin, Max: origin.Add(image.Pt(metric(78), metric(79)))}
}

func (d *nativeInput) owns(hwnd windows.HWND) bool {
	var pid uint32
	thread, err := windows.GetWindowThreadProcessId(hwnd, &pid)
	if hwnd == 0 || err != nil || pid != d.w.pid || thread != d.w.tid {
		return false
	}
	root, _, _ := ancestor.Call(uintptr(hwnd), 2) // GA_ROOT excludes owned dialogs
	enabled, _, _ := enabledWindow.Call(uintptr(hwnd))
	shown, _, _ := visible.Call(uintptr(hwnd))
	return root == uintptr(d.w.Handle) && enabled != 0 && shown != 0
}

func (d *nativeInput) target(dragging bool) error {
	w, err := d.w.capturable(d.h)
	if err != nil {
		return err
	}
	if w.X != d.w.X || w.Y != d.w.Y || w.Width != d.w.Width || w.Height != d.w.Height || !d.owns(w.Handle) || inputScreen() != d.screen {
		return errStale
	}
	var gui struct {
		size, flags                                 uint32
		active, focus, capture, menu, moving, caret windows.HWND
		rect                                        windows.Rect
	}
	gui.size = uint32(unsafe.Sizeof(gui))
	ok, _, _ := inputThread.Call(0, uintptr(unsafe.Pointer(&gui))) // foreground queue
	// Only GUI_CARETBLINKING is harmless. Reject menus and move/size loops.
	if ok == 0 || gui.active != w.Handle || gui.flags&^1 != 0 || gui.menu != 0 || gui.moving != 0 ||
		gui.capture != 0 && (!dragging || !d.owns(gui.capture)) {
		return errStale
	}
	if d.needFocus {
		if !d.owns(gui.focus) || d.focus != 0 && gui.focus != d.focus {
			return errStale
		}
		d.focus = gui.focus
	}
	if windows.GetForegroundWindow() != w.Handle {
		return errStale
	}
	return nil
}

func (d *nativeInput) hit(p image.Point) bool {
	// POINT is passed by value in one register on 64-bit Windows.
	arg := uintptr(uint32(p.X)) | uintptr(uint32(p.Y))<<32
	monitor, _, _ := inputMonitor.Call(arg, 0)
	hit, _, _ := inputWindow.Call(arg)
	if monitor == 0 || !d.owns(windows.HWND(hit)) {
		return false
	}
	for _, hwnd := range []uintptr{uintptr(d.w.Handle), hit} {
		var rect windows.Rect
		var origin [2]int32
		ok, _, _ := clientRect.Call(hwnd, uintptr(unsafe.Pointer(&rect)))
		mapped, _, _ := clientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&origin)))
		x, y := p.X-int(origin[0]), p.Y-int(origin[1])
		if ok == 0 || mapped == 0 || x < 0 || y < 0 || x >= int(rect.Right) || y >= int(rect.Bottom) {
			return false
		}
	}
	return true
}

func cursorAt(p image.Point) bool {
	var pos [2]int32
	ok, _, _ := inputCursor.Call(uintptr(unsafe.Pointer(&pos)))
	return ok != 0 && pos == [2]int32{int32(p.X), int32(p.Y)}
}

func swappedButtons() bool {
	swapped, _, _ := inputMetrics.Call(23) // SM_SWAPBUTTON
	return swapped != 0
}

func (d *nativeInput) ready(dragging bool, cursor *image.Point) error {
	if swappedButtons() != d.swapped {
		return ErrInputConflict
	}
	if err := d.target(dragging); err != nil {
		return err
	}
	if cursor != nil && (!cursorAt(*cursor) || !d.hit(*cursor)) {
		return errStale
	}
	// Test for any held input once, with both hooks already attached.
	// During a drag verify only our physical primary button. Ignore key history.
	if d.watch.seen.Load() == 0 {
		for vk := uintptr(1); vk < 255; vk++ {
			if state, _, _ := inputState.Call(vk); state&0x8000 != 0 {
				return ErrInputConflict
			}
		}
	} else if dragging {
		primary := uintptr(1)
		if d.swapped {
			primary = 2
		}
		if state, _, _ := inputState.Call(primary); state&0x8000 == 0 {
			return ErrInputConflict
		}
	}
	if d.watch.conflict.Load() {
		return ErrInputConflict
	}
	return nil
}

func (d *nativeInput) send(events []packet) int {
	// A conflict may have arrived during host admission. Always allow an
	// isolated release of an input for which we already own the down event.
	if d.watch.conflict.Load() || windows.GetForegroundWindow() != d.w.Handle {
		e := events[0]
		if len(events) != 1 || !(e.kind == keyInput && e.key().flags&keyUp != 0 ||
			e.kind == 0 && (e.mouse.flags == leftUp || e.mouse.flags == rightUp)) {
			return 0
		}
	}
	for i := range events {
		p := &events[i]
		if p.kind == keyInput {
			p.key().extra = d.watch.marker
		} else {
			p.mouse.extra = d.watch.marker
		}
	}
	n, _, _ := sendInput.Call(uintptr(len(events)), uintptr(unsafe.Pointer(&events[0])), unsafe.Sizeof(packet{}))
	return int(n)
}

func (d *nativeInput) confirm(total uint32, cursor *image.Point) (uint32, error) {
	// Hooks precede the async state update. Wait briefly for the matching
	// session tick and exact pixel. Never accept an arbitrary newer tick.
	end := time.Now().Add(100 * time.Millisecond)
	for time.Now().Before(end) && !d.watch.conflict.Load() {
		n := d.watch.seen.Load()
		if n > total {
			break
		}
		if n == total {
			info := struct{ size, tick uint32 }{size: 8}
			ok, _, _ := inputLast.Call(uintptr(unsafe.Pointer(&info)))
			if ok != 0 && info.tick == d.watch.tick.Load() && (cursor == nil || cursorAt(*cursor)) {
				return info.tick, nil
			}
		}
		time.Sleep(time.Millisecond)
	}
	return 0, ErrInputConflict
}
