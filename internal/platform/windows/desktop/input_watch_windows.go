//go:build winrei_uia

package desktop

import (
	"crypto/rand"
	"encoding/binary"
	"runtime"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	installInputHook = user.NewProc("SetWindowsHookExW")
	removeInputHook  = user.NewProc("UnhookWindowsHookEx")
	nextInputHook    = user.NewProc("CallNextHookEx")
	inputWatcher     atomic.Pointer[inputWatch]
	mouseCallback    = windows.NewCallback(observeMouse)
	keyCallback      = windows.NewCallback(observeKey)
)

// One short-lived witness per gesture. The only state for all other input
// (including unmarked display wake events) is a latched conflict bit.
type inputWatch struct {
	marker     uintptr
	seen, tick atomic.Uint32
	conflict   atomic.Bool
	stop, done chan struct{}
}

func watchInput(limit time.Duration) *inputWatch {
	var id [4]byte
	rand.Read(id[:])
	w := &inputWatch{marker: uintptr(binary.LittleEndian.Uint32(id[:]) | 1), stop: make(chan struct{}), done: make(chan struct{})}
	if !inputWatcher.CompareAndSwap(nil, w) {
		return nil
	}
	ready := make(chan struct{})
	go w.listen(ready, limit)
	select {
	case <-ready:
		return w
	case <-w.done:
	case <-time.After(time.Second):
		close(w.stop)
	}
	return nil
}

func (w *inputWatch) finish() bool {
	close(w.stop)
	select {
	case <-w.done:
		return !w.conflict.Load()
	case <-time.After(time.Second):
		return false
	}
}

// Windows delivers both low-level callbacks on the installing thread.
// Keep its message loop independent of admission checks and target latency.
func (w *inputWatch) listen(ready chan struct{}, limit time.Duration) {
	runtime.LockOSThread()
	detached := true
	defer func() {
		// If Windows cannot confirm removal, retire this thread on return.
		if detached {
			runtime.UnlockOSThread()
		}
	}()
	defer close(w.done)
	defer inputWatcher.Store(nil)
	var module windows.Handle
	if windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &module) != nil {
		return
	}
	for i, cb := range []uintptr{keyCallback, mouseCallback} {
		// WH_KEYBOARD_LL, WH_MOUSE_LL. No target process injection.
		hook, _, _ := installInputHook.Call(uintptr(13+i), cb, uintptr(module), 0)
		if hook == 0 {
			return
		}
		defer func() {
			if ok, _, _ := removeInputHook.Call(hook); ok == 0 {
				detached = false
				w.conflict.Store(true)
			}
		}()
	}
	close(ready)
	for end := time.Now().Add(limit); time.Now().Before(end); {
		var message [8]uintptr
		peekMessage.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0, 1)
		select {
		case <-w.stop:
			return
		default:
		}
		// QS_ALLINPUT | MWMO_INPUTAVAILABLE. Bound time to detach at exit.
		r, _, _ := waitMessages.Call(0, 0, 8, 0x04ff, 4)
		if r != 0 && r != uintptr(windows.WAIT_TIMEOUT) {
			break
		}
	}
	w.conflict.Store(true)
}

// Deliberately leave key codes, scan codes, pointer position and wheel data
// unnamed. Forward every event without suppressing the user's input.
type keyMetadata struct {
	_           [2]uint32
	flags, tick uint32
	extra       uintptr
}

type mouseMetadata struct {
	_           [3]uint32
	flags, tick uint32
	extra       uintptr
}

func observeKey(code int32, event uintptr, meta *keyMetadata) uintptr {
	result, _, _ := nextInputHook.Call(0, uintptr(code), event, uintptr(unsafe.Pointer(meta)))
	if code == 0 && meta != nil {
		inputWatcher.Load().observe(meta.flags&0x10 != 0, meta.extra, meta.tick, result)
	}
	return result
}

func observeMouse(code int32, event uintptr, meta *mouseMetadata) uintptr {
	result, _, _ := nextInputHook.Call(0, uintptr(code), event, uintptr(unsafe.Pointer(meta)))
	if code == 0 && meta != nil {
		inputWatcher.Load().observe(meta.flags&1 != 0, meta.extra, meta.tick, result)
	}
	return result
}

func (w *inputWatch) observe(injected bool, extra uintptr, tick uint32, blocked uintptr) {
	if w == nil {
		return
	}
	if !injected || extra != w.marker || blocked != 0 {
		w.conflict.Store(true)
		return
	}
	w.tick.Store(tick)
	w.seen.Add(1)
}
