// Package desktop operates only in the signed-in user's interactive session.
// Callers authorize each operation and retain the original managed process
// handle (query limited information + synchronize) throughout the call.
// Window titles and PNGs may contain private data.
package desktop

import (
	"errors"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user          = windows.NewLazySystemDLL("user32.dll")
	querySession  = windows.NewLazySystemDLL("wtsapi32.dll").NewProc("WTSQuerySessionInformationW")
	inputDesktop  = user.NewProc("OpenInputDesktop")
	closeDesktop  = user.NewProc("CloseDesktop")
	windowStation = user.NewProc("GetProcessWindowStation")
	threadDesktop = user.NewProc("GetThreadDesktop")
	objectInfo    = user.NewProc("GetUserObjectInformationW")
	setDPI        = user.NewProc("SetThreadDpiAwarenessContext")

	errSession = errors.New("interactive desktop unavailable; sign in or reconnect to this Windows session")
	errLocked  = errors.New("desktop locked or secure; unlock Windows or finish the prompt before checking the window")
	// ErrSettings differs from a locked desktop, which the user can unlock.
	ErrSettings = errors.New("Windows did not open its settings")
	errStale    = errors.New("managed window unavailable or changed; list this run's windows again")
)

// Prefix of WTSINFOEXW including the 8-byte-aligned level 1 union.
type sessionInfo struct {
	Level, Padding, Session, State, Flags uint32
}

func (s sessionInfo) check(id uint32) error {
	if id == 0 || s.Level != 1 || s.Session != id || s.State != windows.WTSActive {
		return errSession
	}
	if s.Flags != 1 { // WTS_SESSIONSTATE_UNLOCK on Windows 11
		return errLocked
	}
	return nil
}

// Status reports only the helper's local desktop, without disclosing session IDs.
func Status() string {
	switch Ready() {
	case nil:
		return "available"
	case errLocked:
		return "locked-or-secure"
	default:
		return "unavailable"
	}
}

// Ready checks this helper's own session and input desktop, independent of
// command, transfer or Remote Desktop (RDP host) availability.
func Ready() error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var session uint32
	if windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &session) != nil {
		return errSession
	}
	if err := sessionReady(session); err != nil {
		return err
	}
	station, _, _ := windowStation.Call()
	thread, _, _ := threadDesktop.Call(uintptr(windows.GetCurrentThreadId()))
	if !named(station, "WinSta0") || !named(thread, "Default") {
		return errSession
	}
	input, _, _ := inputDesktop.Call(0, 0, 1) // DESKTOP_READOBJECTS
	if input == 0 {
		return errLocked
	}
	defer closeDesktop.Call(input)
	if !named(input, "Default") {
		return errLocked
	}
	return nil
}

// OpenSignInOptions shows the page of Windows Settings where the user makes or
// changes the password. It changes nothing itself. Ask Ready first.
func OpenSignInOptions() error {
	if windows.ShellExecute(0, nil, windows.StringToUTF16Ptr("ms-settings:signinoptions"), nil, nil, windows.SW_SHOWNORMAL) != nil {
		return ErrSettings
	}
	return nil
}

// sessionReady checks only WTS state. The restricted service account may not
// ask this, so only a process in the session itself can.
func sessionReady(session uint32) error {
	if session == 0 {
		return errSession
	}
	var size uint32
	var info *sessionInfo
	const sessionInfoEx = 25
	ok, _, _ := querySession.Call(0, uintptr(session), sessionInfoEx, uintptr(unsafe.Pointer(&info)), uintptr(unsafe.Pointer(&size)))
	if ok == 0 || info == nil {
		return errSession
	}
	defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(info)))
	if size < uint32(unsafe.Sizeof(*info)) {
		return errSession
	}
	return info.check(session)
}

func named(handle uintptr, want string) bool {
	var buf [64]uint16
	var n uint32
	const uoiName = 2
	ok, _, _ := objectInfo.Call(handle, uoiName, uintptr(unsafe.Pointer(&buf[0])), unsafe.Sizeof(buf), uintptr(unsafe.Pointer(&n)))
	return ok != 0 && strings.EqualFold(windows.UTF16ToString(buf[:]), want)
}

// Pin the calling thread so enumeration, rendering and placement all use
// physical pixels, restoring the previous context even on error.
func withPixels(fn func() error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	previous, _, _ := setDPI.Call(^uintptr(3)) // PER_MONITOR_AWARE_V2
	if previous == 0 {
		return errSession
	}
	defer setDPI.Call(previous)
	return fn()
}

func target(h windows.Handle) (uint32, error) {
	if err := Ready(); err != nil {
		return 0, err
	}
	pid, err := windows.GetProcessId(h)
	if err != nil || pid == 0 || pid == windows.GetCurrentProcessId() || !running(h) {
		return 0, errStale
	}
	var local, remote uint32
	if windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &local) != nil ||
		windows.ProcessIdToSessionId(pid, &remote) != nil || local != remote {
		return 0, errSession
	}
	var token windows.Token
	if windows.OpenProcessToken(h, windows.TOKEN_QUERY, &token) != nil {
		return 0, errSession
	}
	defer token.Close()
	owner, err := token.GetTokenUser()
	me, meErr := windows.GetCurrentProcessToken().GetTokenUser()
	var elevated, size uint32
	checkErr := windows.GetTokenInformation(token, windows.TokenElevation, (*byte)(unsafe.Pointer(&elevated)), 4, &size)
	if err != nil || meErr != nil || !owner.User.Sid.Equals(me.User.Sid) ||
		checkErr != nil || size != 4 || elevated != 0 {
		return 0, errSession
	}
	return pid, nil
}

func running(h windows.Handle) bool {
	event, err := windows.WaitForSingleObject(h, 0)
	return err == nil && event == uint32(windows.WAIT_TIMEOUT)
}
