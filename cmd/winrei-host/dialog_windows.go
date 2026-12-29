package main

import (
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The icons that every Windows version has for a task dialog.
const (
	iconWarning = 0xFFFF - iota
	iconError
	iconInfo
)

// Windows packs these two without padding. Pointers as halves keep Go from
// adding any.
type (
	halves       [2]uint32
	dialogButton struct {
		id   int32
		text halves
	}
	dialogConfig struct {
		size             uint32
		window, instance halves
		flags, common    uint32
		title            halves
		icon             halves
		heading, text    halves
		count            uint32
		buttons          halves
		preselected      int32
		_                [21]uint32 // no radio buttons, checkbox, footer or callback
	}
)

var taskDialog = windows.NewLazySystemDLL("comctl32.dll").NewProc("TaskDialogIndirect")

// dialog returns the index of the button that was pressed, or -1 if the
// dialog was closed. The last button is preselected. Windows draws it, so it
// works without MyGo and also in the elevated process.
func dialog(icon uint32, heading, text string, buttons ...string) int {
	const (
		cancellable, fitText = 0x8, 0x01000000
		first                = 100 // above the IDs of the standard buttons
	)
	var pin runtime.Pinner
	defer pin.Unpin()
	at := func(p unsafe.Pointer) halves {
		pin.Pin(p)
		return halves{uint32(uintptr(p)), uint32(uint64(uintptr(p)) >> 32)}
	}
	str := func(s string) halves { return at(unsafe.Pointer(utf16(s))) }
	list := make([]dialogButton, len(buttons))
	for i, b := range buttons {
		list[i] = dialogButton{int32(first + i), str(b)}
	}
	c := &dialogConfig{flags: cancellable | fitText, title: str("WinRei Host"), icon: halves{icon}, heading: str(heading), text: str(text),
		count: uint32(len(list)), buttons: at(unsafe.Pointer(&list[0])), preselected: int32(first + len(list) - 1)}
	c.size = uint32(unsafe.Sizeof(*c))
	var pressed int32
	if taskDialog.Find() == nil {
		if failed, _, _ := taskDialog.Call(uintptr(unsafe.Pointer(c)), uintptr(unsafe.Pointer(&pressed)), 0, 0); failed == 0 {
			return max(int(pressed)-first, -1)
		}
	}
	// Without the manifest Windows has no task dialogs.
	const ok = 1
	flags := uint32(windows.MB_ICONWARNING)
	if len(buttons) > 1 {
		flags |= windows.MB_OKCANCEL | windows.MB_DEFBUTTON2
	}
	if box(heading+"\r\n\r\n"+text, flags) == ok {
		return 0
	}
	return -1
}

// utf16 also takes names from Windows, where a NUL would cause a panic.
func utf16(s string) *uint16 { return windows.StringToUTF16Ptr(strings.ReplaceAll(s, "\x00", "")) }

func box(text string, flags uint32) int32 {
	n, _ := windows.MessageBox(0, utf16(text), windows.StringToUTF16Ptr("WinRei Host"), flags|windows.MB_SETFOREGROUND)
	return n
}
