package desktop

import (
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	eventCreate     = 0x8000
	eventDestroy    = 0x8001
	wmSessionChange = 0x02b1
)

var (
	setHook           = user.NewProc("SetWinEventHook")
	unhook            = user.NewProc("UnhookWinEvent")
	waitMessages      = user.NewProc("MsgWaitForMultipleObjectsEx")
	peekMessage       = user.NewProc("PeekMessageW")
	dispatchMessage   = user.NewProc("DispatchMessageW")
	createWindow      = user.NewProc("CreateWindowExW")
	destroyWindow     = user.NewProc("DestroyWindow")
	defaultWindow     = user.NewProc("DefWindowProcW")
	wts               = windows.NewLazySystemDLL("wtsapi32.dll")
	registerSession   = wts.NewProc("WTSRegisterSessionNotification")
	unregisterSession = wts.NewProc("WTSUnRegisterSessionNotification")
	eventCallback     = windows.NewCallback(onObject)
	watchers          sync.Map // OS thread ID -> *Lifetime, only used by that thread's callbacks
)

// Lifetime is a local witness for one managed process. Use Watch before
// listing windows, Bind each fresh snapshot and Close when the job ends.
// A process or thread ID and HWND by themselves cannot establish continuity.
type Lifetime struct {
	pid     uint32
	mu      sync.Mutex
	wake    windows.Handle
	done    chan struct{}
	request chan stampRequest
	reply   chan *stamp
	// Only the pinned OS thread and its out-of-context callbacks use these.
	events   map[windows.HWND]*stamp
	receiver uintptr
}

type stampRequest struct {
	hwnd windows.HWND
	bind bool
}

type stamp struct{ owner *Lifetime }

func Watch(h windows.Handle) (*Lifetime, error) {
	pid, err := target(h)
	if err != nil {
		return nil, err
	}
	wake, err := windows.CreateEvent(nil, 0, 0, nil)
	if err != nil {
		return nil, errStale
	}
	var held windows.Handle
	self := windows.CurrentProcess()
	if windows.DuplicateHandle(self, h, self, &held, 0, false, windows.DUPLICATE_SAME_ACCESS) != nil {
		windows.CloseHandle(wake)
		return nil, errStale
	}
	l := &Lifetime{
		pid: pid, wake: wake, done: make(chan struct{}),
		request: make(chan stampRequest, 1), reply: make(chan *stamp),
		events: make(map[windows.HWND]*stamp),
	}
	ready := make(chan struct{})
	go l.run(held, ready)
	select {
	case <-ready:
		return l, nil
	case <-l.done:
		l.Close()
		return nil, errStale
	}
}

// Bind never upgrades an earlier snapshot. Its caller must pass an element
// returned by a fresh List on the watched process.
func (l *Lifetime) Bind(w Window) (Window, error) {
	if w.stamp != nil || w.pid != l.pid || w.Handle == 0 || w.Handle != w.original {
		return Window{}, errStale
	}
	w.stamp = l.lookup(w.Handle, true)
	var pid uint32
	tid, err := windows.GetWindowThreadProcessId(w.Handle, &pid)
	if err != nil || pid != l.pid || tid == 0 || tid != w.tid || w.stamp == nil || w.stamp != l.lookup(w.Handle, false) {
		return Window{}, errStale
	}
	return w, nil
}

func (w Window) SameLifetime(other Window) bool {
	return w.stamp != nil && w.stamp == other.stamp &&
		w.original == other.original && w.original == w.Handle && other.original == other.Handle &&
		w.tid == other.tid && w.pid == other.pid && w.stamp.owner.lookup(w.Handle, false) == w.stamp
}

func (l *Lifetime) Close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.wake == 0 {
		return
	}
	close(l.request)
	windows.SetEvent(l.wake)
	<-l.done
	windows.CloseHandle(l.wake)
	l.wake = 0
}

// Ask the hook thread to drain queued WinEvents before checking a stamp.
// Serialize requests and shutdown. An unavailable observer fails closed.
func (l *Lifetime) lookup(hwnd windows.HWND, bind bool) *stamp {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.wake == 0 {
		return nil
	}
	select {
	case <-l.done:
		return nil
	case l.request <- stampRequest{hwnd, bind}:
	}
	if windows.SetEvent(l.wake) != nil {
		return nil
	}
	select {
	case <-l.done:
		return nil
	case s := <-l.reply:
		return s
	}
}

func (l *Lifetime) run(process windows.Handle, ready chan<- struct{}) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(l.done)
	defer windows.CloseHandle(process)
	thread := windows.GetCurrentThreadId()
	watchers.Store(thread, l)
	defer watchers.Delete(thread)
	class := receiverClass()
	if class == 0 {
		return
	}
	// HWND_MESSAGE keeps this private session-change receiver off the desktop.
	l.receiver, _, _ = createWindow.Call(0, class, 0, 0, 0, 0, 0, 0, ^uintptr(2), 0, 0, 0)
	if l.receiver == 0 {
		return
	}
	defer destroyWindow.Call(l.receiver)
	if ok, _, _ := registerSession.Call(l.receiver, 0); ok == 0 {
		return
	}
	defer unregisterSession.Call(l.receiver)
	// WINEVENT_OUTOFCONTEXT, restricted to the original process.
	hook, _, _ := setHook.Call(eventCreate, eventDestroy, 0, eventCallback, uintptr(l.pid), 0, 0)
	if hook == 0 {
		return
	}
	defer unhook.Call(hook)
	handles := [2]windows.Handle{process, l.wake}
	close(ready)
	const allInput, inputAvailable = 0x04ff, 4
	for {
		result, _, _ := waitMessages.Call(2, uintptr(unsafe.Pointer(&handles[0])), windows.INFINITE, allInput, inputAvailable)
		if result != 1 && result != 2 {
			return
		}
		var msg struct {
			hwnd    uintptr
			message uint32
			rest    [64]byte
		}
		for count := 0; ; count++ {
			if count >= 1024 {
				return
			} // A flooded queue cannot prove continuity.
			found, _, _ := peekMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 1)
			if found == 0 {
				break
			}
			if msg.message == 0x0012 { // WM_QUIT
				return
			}
			if msg.hwnd == l.receiver && msg.message == wmSessionChange {
				dispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
			}
		}
		if result == 1 {
			request, ok := <-l.request
			if !ok || !running(process) {
				return
			}
			s := l.events[request.hwnd]
			if s == nil && request.bind {
				s = &stamp{owner: l}
				l.events[request.hwnd] = s
			}
			l.reply <- s
		}
	}
}

// Hooks are out of context. The callback runs on the installing thread, never
// in the target application. Never query a destroyed window or mutate it.
func onObject(_ uintptr, event uint32, hwnd windows.HWND, object, child int32, _, _ uint32) uintptr {
	if (event == eventCreate || event == eventDestroy) && hwnd != 0 && object == 0 && child == 0 {
		if l, ok := watchers.Load(windows.GetCurrentThreadId()); ok {
			delete(l.(*Lifetime).events, hwnd)
		}
	}
	return 0
}

var receiverClass = sync.OnceValue(func() uintptr {
	type windowClass struct {
		style                               uint32
		proc                                uintptr
		classExtra, windowExtra             int32
		instance, icon, cursor, brush, menu uintptr
		name                                *uint16
	}
	name, _ := windows.UTF16PtrFromString("WinRei.Host.SessionObserver")
	class := windowClass{name: name, proc: windows.NewCallback(func(hwnd uintptr, message uint32, w, l uintptr) uintptr {
		if message == 0x0010 {
			return 0
		} // WM_CLOSE. The observer owns destruction.
		if message == wmSessionChange {
			if watcher, ok := watchers.Load(windows.GetCurrentThreadId()); ok {
				clear(watcher.(*Lifetime).events)
			}
			return 0
		}
		result, _, _ := defaultWindow.Call(hwnd, uintptr(message), w, l)
		return result
	})}
	atom, _, _ := user.NewProc("RegisterClassW").Call(uintptr(unsafe.Pointer(&class)))
	return atom
})
