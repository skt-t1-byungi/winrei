package service

import (
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The restricted service account may not ask Windows about the user's
// session. Take that right from this thread and bind like the service does.
func TestBindWithoutSessionQuery(t *testing.T) {
	owner, session := syntheticSession(t)
	self, err := pinProcess(windows.CurrentProcess())
	if err != nil {
		t.Fatal(err)
	}
	defer self.Close()
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_DUPLICATE|windows.TOKEN_ASSIGN_PRIMARY|windows.TOKEN_IMPERSONATE|windows.TOKEN_QUERY, &token); err != nil {
		t.Fatal(err)
	}
	defer token.Close()
	// The installed program lets the service identify it. Do the same here.
	var open windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.READ_CONTROL|windows.WRITE_DAC, &open); err != nil {
		t.Fatal(err)
	}
	defer open.Close()
	before, err := windows.GetSecurityInfo(windows.Handle(open), windows.SE_KERNEL_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	acl, _, err := before.DACL()
	if err != nil {
		t.Fatal(err)
	}
	users, err := windows.CreateWellKnownSid(windows.WinBuiltinUsersSid)
	if err != nil {
		t.Fatal(err)
	}
	if err := permit(windows.Handle(open), users, windows.TOKEN_QUERY); err != nil {
		t.Fatal(err)
	}
	defer windows.SetSecurityInfo(windows.Handle(open), windows.SE_KERNEL_OBJECT, windows.DACL_SECURITY_INFORMATION, nil, nil, acl, nil)

	off := []windows.SIDAndAttributes{{Sid: owner}}
	for _, kind := range []windows.WELL_KNOWN_SID_TYPE{windows.WinInteractiveSid, windows.WinBuiltinAdministratorsSid, windows.WinBuiltinRemoteDesktopUsersSid} {
		sid, err := windows.CreateWellKnownSid(kind)
		if err != nil {
			t.Fatal(err)
		}
		off = append(off, windows.SIDAndAttributes{Sid: sid})
	}
	api := windows.NewLazySystemDLL("advapi32.dll")
	var limited windows.Token
	if ok, _, err := api.NewProc("CreateRestrictedToken").Call(uintptr(token), 0, uintptr(len(off)), uintptr(unsafe.Pointer(&off[0])), 0, 0, 0, 0, uintptr(unsafe.Pointer(&limited))); ok == 0 {
		t.Fatal(err)
	}
	defer limited.Close()

	runtime.LockOSThread()
	if ok, _, err := api.NewProc("ImpersonateLoggedOnUser").Call(uintptr(limited)); ok == 0 {
		runtime.UnlockOSThread()
		t.Fatal(err)
	}
	defer func() {
		// On failure keep the thread locked, so that Go discards it.
		if windows.RevertToSelf() == nil {
			runtime.UnlockOSThread()
		}
	}()
	var n uint32
	var info *uint32
	const connectState = 8
	if ok, _, _ := windows.NewLazySystemDLL("wtsapi32.dll").NewProc("WTSQuerySessionInformationW").Call(0, uintptr(session), connectState, uintptr(unsafe.Pointer(&info)), uintptr(unsafe.Pointer(&n))); ok != 0 {
		windows.WTSFreeMemory(uintptr(unsafe.Pointer(info)))
		t.Fatal("this thread can still ask")
	}
	if !matchesProcess(self, 0, session, owner) {
		t.Fatal("the reduced thread can't identify the helper")
	}
	binding, err := new(Bridge).Bind(self, session, owner)
	if err != nil {
		t.Fatal(err)
	}
	defer binding.Close()
	if err := binding.check(); err != nil {
		t.Fatal(err)
	}
}
