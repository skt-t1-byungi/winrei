package service

import (
	"context"
	"errors"
	"strings"
	"sync"
	"unsafe"

	"github.com/skt-t1-byungi/winrei/internal/host/prereq"
	"golang.org/x/sys/windows"
)

var ErrHelper = errors.New("interactive helper unavailable or changed")

// Bridge tracks one explicitly selected local helper. Session or helper
// changes cancel visual work only. Background jobs belong to the worker.
type Bridge struct {
	mu         sync.Mutex
	generation uint64
	active     *Binding
	stopped    bool
}

type Binding struct {
	lifetime context.Context
	cancel   context.CancelFunc
	check    func() error
}

// Bind associates an already authenticated helper channel with the original
// local process. Session and account must come from trusted local selection,
// never a remote request. Keep the process until the binding is closed.
// A successful check alone cannot authenticate a helper or authorize work.
//
// Bind can't ask whether the session is locked: Windows refuses a restricted
// service account that question. A session change ends the binding instead,
// and the helper checks its own desktop before each request.
func (b *Bridge) Bind(helper Peer, session uint32, account *windows.SID) (*Binding, error) {
	if !validPeer(helper) || session == 0 || session == ^uint32(0) || account == nil || !account.IsValid() {
		return nil, ErrHelper
	}
	owner, err := account.Copy()
	if err != nil {
		return nil, ErrHelper
	}
	event, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return nil, ErrHelper
	}
	binding, err := b.bind(func() error {
		if !matchesProcess(helper, 0, session, owner) {
			return ErrHelper
		}
		return nil
	})
	if err != nil {
		windows.CloseHandle(event)
		return nil, err
	}
	go watchProcess(binding.lifetime, binding.cancel, helper, event)
	return binding, nil
}

// Cancel waiting operations on helper death without polling or owning Wait.
// Keep the wake handle until any concurrent cancellation has finished.
func watchProcess(ctx context.Context, cancel context.CancelFunc, helper Peer, event windows.Handle) {
	defer windows.CloseHandle(event)
	defer cancel()
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { windows.SetEvent(event); close(done) })
	_ = helper.WithHandle(func(h uintptr) {
		// Any signal or wait failure invalidates this binding.
		windows.WaitForMultipleObjects([]windows.Handle{windows.Handle(h), event}, false, windows.INFINITE)
	})
	if !stop() {
		<-done
	}
}

func (b *Bridge) bind(check func() error) (*Binding, error) {
	b.mu.Lock()
	version, stopped := b.generation, b.stopped
	b.mu.Unlock()
	if stopped {
		return nil, ErrHelper
	}
	if err := check(); err != nil {
		return nil, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.stopped || version != b.generation {
		return nil, ErrHelper
	}
	b.invalidate()
	ctx, cancel := context.WithCancel(context.Background())
	b.active = &Binding{lifetime: ctx, cancel: cancel, check: check}
	return b.active, nil
}

func (b *Bridge) reset(stop bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.stopped = b.stopped || stop
	b.invalidate()
}

func (b *Bridge) invalidate() {
	b.generation++
	if b.active != nil {
		b.active.cancel()
		b.active = nil
	}
}

// Context ends when the helper exits or the selected session changes.
// Local consent must be discarded even if no new UI request arrives.
func (b *Binding) Context() context.Context { return b.lifetime }

// Close invalidates only this binding. Call on channel loss or helper exit.
func (b *Binding) Close() { b.cancel() }

// Observe rejects late evidence even if cancellation races the reply. The
// caller must recheck authorization, and the helper must call desktop.Ready
// in its own session. The operation must honor cancellation and use only
// the channel attached to this binding. Never replay on another helper.
func Observe[T any](ctx context.Context, b *Binding, call func(context.Context) (T, error)) (T, error) {
	var zero T
	if b == nil || b.lifetime == nil || b.lifetime.Err() != nil {
		return zero, ErrHelper
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if err := b.check(); err != nil {
		b.Close()
		return zero, err
	}
	task, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(b.lifetime, cancel)
	defer stop()
	if b.lifetime.Err() != nil {
		return zero, ErrHelper
	}
	if err := task.Err(); err != nil {
		return zero, err
	}
	result, err := call(task)
	if err != nil {
		return zero, err
	}
	if err := b.check(); err != nil {
		b.Close()
		return zero, err
	}
	if b.lifetime.Err() != nil {
		return zero, ErrHelper
	}
	if err := task.Err(); err != nil {
		return zero, err
	}
	return result, nil
}

// Never reopen a peer from a numeric PID (see Peer for the one exception).
// The caller keeps the original
// process handle from a trusted launch until its channel is closed.
func matchesProcess(helper Peer, pid, session uint32, owner *windows.SID) bool {
	if !validPeer(helper) || owner == nil {
		return false
	}
	matched := false
	err := helper.WithHandle(func(h uintptr) {
		process := windows.Handle(h)
		if pid != 0 {
			id, err := windows.GetProcessId(process)
			if err != nil || id != pid {
				return
			}
		}
		var token windows.Token
		if windows.OpenProcessToken(process, windows.TOKEN_QUERY, &token) != nil {
			return
		}
		defer token.Close()
		user, err := token.GetTokenUser()
		if err != nil || !user.User.Sid.Equals(owner) {
			return
		}
		var id, n uint32
		if windows.GetTokenInformation(token, windows.TokenSessionId, (*byte)(unsafe.Pointer(&id)), 4, &n) != nil || n != 4 || id != session {
			return
		}
		// Elevation separates two tokens of one interactive account. A service
		// account has a single token, which Windows may report either way.
		if !strings.HasPrefix(owner.String(), "S-1-5-80-") && !prereq.Ordinary(token) {
			return
		}
		state, err := windows.WaitForSingleObject(process, 0)
		matched = err == nil && state == uint32(windows.WAIT_TIMEOUT)
	})

	return err == nil && matched
}
