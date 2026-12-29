package hostui

import (
	"time"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
)

// attachTray lets a click on the icon open the window, or hide it if it is
// already in front.
func (a *app) attachTray(tray *mygo.Tray, w *mygo.Window) {
	var last time.Time
	tray.OnClick(func() {
		// The second half of a double click must not undo the first.
		if time.Since(last) < settling {
			return
		}
		last = time.Now()
		if a.hide != nil && a.shown() && inFront(windows.HWND(w.NativeHandle())) {
			a.hide()
		} else {
			a.show()
		}
	})
	tray.OnRightClick(func() {
		// A permanently attached menu intercepts left clicks as well.
		tray.SetMenu(a.menu(a.data.Peek()))
		defer tray.SetMenu(nil)
		tray.PopUpMenu()
	})
}

var (
	user       = windows.NewLazySystemDLL("user32.dll")
	getWindow  = user.NewProc("GetWindow")
	windowLong = user.NewProc("GetWindowLongW")
	isIconic   = user.NewProc("IsIconic")
)

// inFront reports whether h is the topmost window of all programs. The focus
// can't tell, because the click on the notification area has just taken it.
// The taskbar and its flyouts are always on top and don't count.
func inFront(h windows.HWND) bool {
	const previous = 3 // GW_HWNDPREV, the next one above
	exStyle := int32(-20)
	for {
		above, _, _ := getWindow.Call(uintptr(h), previous)
		if above == 0 {
			return true
		}
		h = windows.HWND(above)
		style, _, _ := windowLong.Call(above, uintptr(exStyle))
		iconic, _, _ := isIconic.Call(above)
		if windows.IsWindowVisible(h) && iconic == 0 && style&(topmost|tool) == 0 && !cloaked(above) {
			return false
		}
	}
}

const topmost, tool = 0x8, 0x80 // WS_EX_TOPMOST, WS_EX_TOOLWINDOW
