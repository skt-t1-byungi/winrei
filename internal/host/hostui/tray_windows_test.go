package hostui

import (
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The click on the icon has taken the focus, so only the order of the windows
// tells whether this one is in front.
func TestInFront(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	create, destroy, place := user.NewProc("CreateWindowExW"), user.NewProc("DestroyWindow"), user.NewProc("SetWindowPos")
	const (
		popup      = 0x80000000
		minimized  = 0x20000000
		visible    = 0x10000000
		noActivate = 0x08000000
		keep       = 0x13 // no size, no move, no activation
	)
	window := func(style, extended uintptr) windows.HWND {
		t.Helper()
		// Far outside every screen.
		away := int32(-30000)
		h, _, err := create.Call(extended|noActivate, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("STATIC"))), 0, popup|style, uintptr(away), uintptr(away), 10, 10, 0, 0, 0, 0)
		if h == 0 {
			t.Fatal(err)
		}
		t.Cleanup(func() { destroy.Call(h) })
		return windows.HWND(h)
	}
	raise := func(h windows.HWND) {
		for _, layer := range []uintptr{^uintptr(0), ^uintptr(1)} { // topmost, then no longer
			place.Call(uintptr(h), layer, 0, 0, 0, 0, keep)
		}
	}
	own := window(visible, 0)
	other := window(visible, 0)
	raise(other)
	raise(own)
	if !inFront(own) || inFront(other) {
		t.Fatal("raised window is not in front")
	}
	raise(other)
	if inFront(own) || !inFront(other) {
		t.Fatal("covered window is in front")
	}
	raise(own)
	for name, h := range map[string]windows.HWND{
		"invisible": window(0, 0), "minimized": window(visible|minimized, 0), "taskbar": window(visible, topmost), "flyout": window(visible, tool),
	} {
		if name != "taskbar" {
			raise(h)
		}
		if !inFront(own) {
			t.Error(name, "counts as a window in front")
		}
	}
}
