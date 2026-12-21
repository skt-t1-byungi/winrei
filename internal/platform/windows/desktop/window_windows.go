package desktop

import (
	"errors"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	visible         = user.NewProc("IsWindowVisible")
	iconic          = user.NewProc("IsIconic")
	getTitle        = user.NewProc("GetWindowTextW")
	getRect         = user.NewProc("GetWindowRect")
	setPos          = user.NewProc("SetWindowPos")
	monitorFromRect = user.NewProc("MonitorFromRect")
	post            = user.NewProc("PostMessageW")
	enumCallback    = windows.NewCallback(collect)
	errMinimized    = errors.New("window minimized; restore it and list windows again")
)

// Window describes one visible top-level window, including owned dialogs.
// Pass the original snapshot back. Handles alone do not identify a run.
type Window struct {
	Handle              windows.HWND
	Title               string
	X, Y, Width, Height int
	Minimized           bool
	original            windows.HWND
	pid, tid            uint32
	stamp               *stamp
}

type enumeration struct {
	pid   uint32
	found []Window
}

// List excludes hidden, cloaked and unrelated windows.
func List(h windows.Handle) ([]Window, error) {
	var e enumeration
	err := withPixels(func() error {
		pid, err := target(h)
		if err != nil {
			return err
		}
		e.pid = pid
		if windows.EnumWindows(enumCallback, unsafe.Pointer(&e)) != nil || !running(h) {
			return errStale
		}
		return Ready()
	})
	if err != nil {
		return nil, err
	}
	return e.found, nil
}

func collect(hwnd windows.HWND, e *enumeration) uintptr {
	if w, ok := inspect(hwnd, e.pid); ok {
		e.found = append(e.found, w)
	}
	return 1
}

func inspect(hwnd windows.HWND, pid uint32) (Window, bool) {
	var owner uint32
	tid, err := windows.GetWindowThreadProcessId(hwnd, &owner)
	if err != nil || tid == 0 || owner != pid {
		return Window{}, false
	}
	handle := uintptr(hwnd)
	shown, _, _ := visible.Call(handle)
	var cloaked uint32
	if shown == 0 || windows.DwmGetWindowAttribute(hwnd, windows.DWMWA_CLOAKED, unsafe.Pointer(&cloaked), 4) != nil || cloaked != 0 {
		return Window{}, false
	}
	var r windows.Rect
	ok, _, _ := getRect.Call(handle, uintptr(unsafe.Pointer(&r)))
	if ok == 0 || r.Right <= r.Left || r.Bottom <= r.Top {
		return Window{}, false
	}
	var title [512]uint16
	getTitle.Call(handle, uintptr(unsafe.Pointer(&title[0])), uintptr(len(title)))
	mini, _, _ := iconic.Call(handle)
	again, err := windows.GetWindowThreadProcessId(hwnd, &owner)
	if err != nil || again != tid || owner != pid {
		return Window{}, false
	}
	return Window{
		Handle: hwnd, original: hwnd, pid: pid, tid: tid,
		Title: windows.UTF16ToString(title[:]), Minimized: mini != 0,
		X: int(r.Left), Y: int(r.Top), Width: int(r.Right) - int(r.Left), Height: int(r.Bottom) - int(r.Top),
	}, true
}

func (w Window) current(h windows.Handle) (Window, error) {
	pid, err := target(h)
	if err != nil {
		return Window{}, err
	}
	if w.pid != pid || w.original != w.Handle {
		return Window{}, errStale
	}
	now, ok := inspect(w.Handle, pid)
	if !ok || now.tid != w.tid || !running(h) {
		return Window{}, errStale
	}
	if w.stamp != nil {
		if w.stamp.owner.lookup(w.Handle, false) != w.stamp {
			return Window{}, errStale
		}
		now.stamp = w.stamp
	}
	return now, nil
}

func validSize(width, height int) bool {
	return width > 0 && height > 0 && width <= 8192 && height <= 8192 && width*height <= 16<<20
}

// Move requests physical bounds without activating or raising the window.
// Return success only after observing the requested geometry.
func Move(h windows.Handle, w Window, x, y, width, height int) error {
	return withPixels(func() error {
		if !validSize(width, height) || x < -1<<30 || x > 1<<30 || y < -1<<30 || y > 1<<30 {
			return errors.New("invalid window bounds; choose smaller dimensions on an active display")
		}
		r := windows.Rect{Left: int32(x), Top: int32(y), Right: int32(x + width), Bottom: int32(y + height)}
		monitor, _, _ := monitorFromRect.Call(uintptr(unsafe.Pointer(&r)), 0)
		if monitor == 0 {
			return errors.New("window would be off screen; choose bounds on an active display")
		}
		now, err := w.current(h)
		if err != nil {
			return err
		}
		if now.Minimized {
			return errMinimized
		}
		const flags = 0x0004 | 0x0010 | 0x4000 // NOZORDER | NOACTIVATE | ASYNCWINDOWPOS
		ok, _, _ := setPos.Call(uintptr(now.Handle), 0, uintptr(x), uintptr(y), uintptr(width), uintptr(height), flags)
		deadline := time.Now().Add(time.Second)
		for ok != 0 && time.Now().Before(deadline) {
			now, err = w.current(h)
			if err != nil {
				return err
			}
			if !now.Minimized && now.X == x && now.Y == y && now.Width == width && now.Height == height {
				return nil
			}
			time.Sleep(20 * time.Millisecond)
		}
		return errors.New("requested bounds not confirmed; list windows to check current position")
	})
}

// Close requests a graceful exit on a single unambiguous window. The caller
// must still wait on the managed process handle to determine the outcome.
func Close(h windows.Handle) error {
	list, err := List(h)
	if err != nil {
		return err
	}
	if len(list) != 1 {
		return errors.New("expected one managed window; check for open dialogs or close the app manually")
	}
	w, err := list[0].current(h)
	if err != nil {
		return err
	}
	const wmClose = 0x0010
	ok, _, _ := post.Call(uintptr(w.Handle), wmClose, 0, 0)
	if ok == 0 {
		return errors.New("window refused close request; check the app manually")
	}
	return nil
}
