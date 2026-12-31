//go:build winrei_uia

package desktop

import (
	"errors"
	"slices"
	"syscall"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows"
)

// A small subset of the Windows SDK's UIAutomationClient.h. Slot numbers
// include the three IUnknown methods. No provider-supplied pointers or HWNDs
// ever come from the wire. Calls and Release stay on one MTA thread.
type automationObject struct{ table *[64]uintptr }

var (
	errAutomation = errors.New("UI Automation unavailable or ambiguous; inspect the window again")
	createCOM     = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")
	ole           = windows.NewLazySystemDLL("oleaut32.dll")
	allocString   = ole.NewProc("SysAllocString")
	freeString    = ole.NewProc("SysFreeString")
	stringLength  = ole.NewProc("SysStringLen")
)

//go:uintptrescapes
func (o *automationObject) call(slot int, args ...uintptr) bool {
	r, _, _ := syscall.SyscallN(o.table[slot], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return int32(r) == 0
}

func (o *automationObject) release() {
	if o != nil {
		o.call(2)
	}
}

func (o *automationObject) integer(slot int) int32 {
	var n int32
	if !o.call(slot, uintptr(unsafe.Pointer(&n))) {
		return -1
	}
	return n
}

func (o *automationObject) text(slot, limit int, omitted *bool) (string, error) {
	var s *uint16
	if !o.call(slot, uintptr(unsafe.Pointer(&s))) {
		return "", errAutomation
	}
	if s == nil {
		return "", nil
	}
	defer freeString.Call(uintptr(unsafe.Pointer(s)))
	n, _, _ := stringLength.Call(uintptr(unsafe.Pointer(s)))
	if n > uintptr(limit) {
		*omitted = true // bound the slice before using a provider length
		return "", nil
	}
	return automationField(unsafe.Slice(s, n), limit, omitted), nil
}

// Omit the whole field, never a prefix that might target a different control.
func automationField(units []uint16, limit int, omitted *bool) string {
	if !slices.Contains(units, 0) {
		v := windows.UTF16ToString(units)
		if len(v) <= limit && utf8.ValidString(v) {
			return v
		}
	}
	*omitted = true
	return ""
}

func iid(s string) windows.GUID {
	id, err := windows.GUIDFromString("{" + s + "}")
	if err != nil {
		panic(err)
	}
	return id
}

func newAutomation() *automationObject {
	clsid := iid("e22ad333-b25f-460c-83d0-0581107395c9") // CUIAutomation8
	id := iid("34723aff-0c9d-49d0-9896-7ab52df8cd8a")    // IUIAutomation2
	var obj *automationObject
	r, _, _ := createCOM.Call(uintptr(unsafe.Pointer(&clsid)), 0, 1, uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&obj)))
	if int32(r) != 0 || obj == nil {
		return nil
	}
	// put_AutoSetFocus(FALSE), put_ConnectionTimeout, put_TransactionTimeout.
	if !obj.call(59, 0) || !obj.call(61, 1500) || !obj.call(63, 2000) {
		obj.release()
		return nil
	}
	return obj
}

type controlPattern struct {
	id  uintptr
	iid windows.GUID
}

var (
	invokePattern = controlPattern{10000, iid("fb377fbe-8ea6-46d5-9c73-6499642d3059")}
	valuePattern  = controlPattern{10002, iid("a94cd8b1-0844-4cd6-9d2d-640537ab39e9")}
	togglePattern = controlPattern{10015, iid("94cf8058-9b8d-4ab9-8bfd-4cd0a33c8c70")}
)

// GetCurrentPatternAs returns the typed interface, not an IUnknown.
func (o *automationObject) pattern(p controlPattern) *automationObject {
	var obj *automationObject
	if !o.call(14, p.id, uintptr(unsafe.Pointer(&p.iid)), uintptr(unsafe.Pointer(&obj))) {
		return nil
	}
	return obj
}

func (u *automationObject) same(a, b *automationObject) bool {
	var same int32
	return a != nil && b != nil && u.call(3, uintptr(unsafe.Pointer(a)), uintptr(unsafe.Pointer(b)), uintptr(unsafe.Pointer(&same))) && same == 1
}
