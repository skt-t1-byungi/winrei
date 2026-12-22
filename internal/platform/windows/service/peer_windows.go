package service

import (
	"io"
	"os"
	"sync"

	"golang.org/x/sys/windows"
)

// Peer is either an original *os.Process from a trusted launch or an
// independently supplied process handle pinned with PinPeer. The callback
// only borrows the handle. Never obtain a peer from a pipe name or PID,
// except through pinID, whose callers name the authority and the held handle
// that keep the ID valid while it is resolved.
type Peer interface {
	WithHandle(func(uintptr)) error
}

type PinnedPeer interface {
	Peer
	io.Closer
}

type pinnedPeer struct {
	mu     sync.Mutex
	handle windows.Handle
}

const peerRights = windows.PROCESS_QUERY_LIMITED_INFORMATION | windows.SYNCHRONIZE

// PinPeer duplicates a live process handle already in this process's handle
// table. The bootstrap owns and must close the original. Pinning does not
// grant token-query rights across accounts or authenticate a channel.
func PinPeer(trusted windows.Handle) (PinnedPeer, error) {
	if trusted == 0 || trusted == windows.InvalidHandle {
		return nil, ErrHelper
	}
	return pinProcess(trusted)
}

func pinProcess(original windows.Handle) (PinnedPeer, error) {
	self := windows.CurrentProcess()
	var h windows.Handle
	if windows.DuplicateHandle(self, original, self, &h, peerRights, false, 0) != nil {
		return nil, ErrHelper
	}
	p := &pinnedPeer{handle: h}
	if !LivePeer(p) {
		p.Close()
		return nil, ErrHelper
	}
	return p, nil
}

// LivePeer only checks lifetime. The pipe must also match the connected
// process, token, SID and session before any operation can be admitted.
func LivePeer(p Peer) bool {
	if !validPeer(p) {
		return false
	}
	live := false
	err := p.WithHandle(func(raw uintptr) {
		h := windows.Handle(raw)
		if id, err := windows.GetProcessId(h); err != nil || id == 0 {
			return
		}
		status, err := windows.WaitForSingleObject(h, 0)
		live = err == nil && status == uint32(windows.WAIT_TIMEOUT)
	})
	return err == nil && live
}

func validPeer(p Peer) bool {
	switch v := p.(type) {
	case *os.Process:
		return v != nil
	case *pinnedPeer:
		return v != nil
	default:
		return false
	}
}

// Use a per-callback duplicate so Close never waits on a blocked native
// process wait or allows handle reuse during an in-flight operation.
func (p *pinnedPeer) WithHandle(fn func(uintptr)) error {
	p.mu.Lock()
	if p.handle == 0 || fn == nil {
		p.mu.Unlock()
		return ErrHelper
	}
	self := windows.CurrentProcess()
	var held windows.Handle
	err := windows.DuplicateHandle(self, p.handle, self, &held, 0, false, windows.DUPLICATE_SAME_ACCESS)
	p.mu.Unlock()
	if err != nil {
		return ErrHelper
	}
	defer windows.CloseHandle(held)
	fn(uintptr(held))
	return nil
}

func (p *pinnedPeer) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.handle == 0 {
		return nil
	}
	h := p.handle
	p.handle = 0
	return windows.CloseHandle(h)
}
