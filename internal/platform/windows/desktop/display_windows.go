package desktop

import (
	"errors"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wakeLimit  = 3 * time.Second
	redrawTime = 500 * time.Millisecond // WPF needed about 25 ms
)

var (
	power         = windows.NewLazySystemDLL("powrprof.dll")
	watchPower    = power.NewProc("PowerSettingRegisterNotification")
	unwatchPower  = power.NewProc("PowerSettingUnregisterNotification")
	sendInput     = user.NewProc("SendInput")
	powerCallback = windows.NewCallback(onPower)
	powerAnswer   = make(chan uint32, 1)
	powerQuery    sync.Mutex

	// GUID_SESSION_DISPLAY_STATUS also covers the display of Remote Desktop.
	sessionDisplay = windows.GUID{Data1: 0x2b84c20e, Data2: 0xad23, Data3: 0x4ddf, Data4: [8]byte{0x93, 0xdb, 0x05, 0xff, 0xbd, 0x7e, 0xfc, 0xa5}}

	errDisplay = errors.New("display turned off; turn it on before checking the window")
)

// POWERBROADCAST_SETTING for a setting with one number.
type powerSetting struct {
	id          windows.GUID
	size, value uint32
}

func onPower(_, _ uintptr, setting *powerSetting) uintptr {
	select {
	case powerAnswer <- setting.value:
	default:
	}
	return 0
}

// DisplayOff reports whether Windows has turned off the display of this
// session, usually because nobody uses the PC. That does not lock it. An
// unknown state counts as on.
func DisplayOff() bool {
	powerQuery.Lock()
	defer powerQuery.Unlock()
	select {
	case <-powerAnswer: // a late answer to an earlier query
	default:
	}
	// Windows answers every new subscriber with the current state.
	const deviceNotifyCallback = 2
	subscriber := struct{ callback, context uintptr }{powerCallback, 0}
	var registration uintptr
	failed, _, _ := watchPower.Call(uintptr(unsafe.Pointer(&sessionDisplay)), deviceNotifyCallback, uintptr(unsafe.Pointer(&subscriber)), uintptr(unsafe.Pointer(&registration)))
	if failed != 0 {
		return false
	}
	defer runtime.KeepAlive(&subscriber)
	defer unwatchPower.Call(registration)
	select {
	case state := <-powerAnswer:
		return state == 0
	case <-time.After(time.Second):
		return false
	}
}

// WakeDisplay turns on the display of an unlocked session and gives apps time
// to draw again. A power request keeps a display on but does not turn it on.
// Input does, so send a mouse move over no distance.
func WakeDisplay() error {
	if err := Ready(); err != nil {
		return err
	}
	const move = 1 // MOUSEEVENTF_MOVE
	input := struct {
		kind, _             uint32 // INPUT_MOUSE, then a union with a pointer
		dx, dy              int32
		data, flags, millis uint32
		extra               uintptr
	}{flags: move}
	sendInput.Call(1, uintptr(unsafe.Pointer(&input)), unsafe.Sizeof(input))
	for end := time.Now().Add(wakeLimit); DisplayOff(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			return errDisplay
		}
	}
	time.Sleep(redrawTime)
	return nil
}
