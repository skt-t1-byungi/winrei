package host

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unsafe"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/local"
	"golang.org/x/sys/windows"
)

// pendingReceipt reserves a durable identity before process creation. Its
// embedded foreground result still has no RunID until launch is confirmed.
// LaunchFailed must never claim a run, even if fence cleanup is interrupted.
type pendingReceipt struct {
	contract.Result
	Reservation string
}

// executionFence belongs to one enrollment and workspace via its protected
// record path. Older fences without boot evidence must stay in place.
type executionFence struct {
	Key            contract.Key
	RunID, InputID string
	Reserved       bool // new pending receipts must carry the matching reservation
	Boot           uint32
	Uptime         time.Duration
}

// Read the OS loader's boot sequence for this process. Only retain BootId
// from PROCESS_TELEMETRY_ID_INFORMATION. The variable tail can include the
// command line. Reject unsupported layouts and leave normal launches usable.
var bootSequence = sync.OnceValue(func() uint32 {
	var info struct {
		HeaderSize, ProcessID uint32
		_                     [6]uint64
		SessionID, BootID     uint32
		_                     [8]uint32
		Tail                  [128 << 10]byte
	}
	var n uint32
	err := windows.NtQueryInformationProcess(windows.CurrentProcess(), windows.ProcessTelemetryIdInformation,
		unsafe.Pointer(&info), uint32(unsafe.Sizeof(info)), &n)
	clear(info.Tail[:])
	if err != nil || info.HeaderSize != uint32(unsafe.Offsetof(info.Tail)) || n < info.HeaderSize || info.ProcessID != uint32(os.Getpid()) {
		return 0
	}
	return info.BootID
})

// PendingRecoveryID identifies an orphaned local fence. Only the recovery
// path uses this value. It is neither launch evidence nor a live job handle.
func (h *Host) PendingRecoveryID(who access.Principal, k contract.Key) (string, error) {
	var id string
	err := h.withFence(who, k, func(_ string, f executionFence) error {
		id = f.RunID
		return nil
	})
	return id, err
}

// ReconcileAfterRestart is an explicit local operation. It never launches a
// command, changes the old receipt or infers an exit.
func (h *Host) ReconcileAfterRestart(who access.Principal, k contract.Key, id string) error {
	return h.withFence(who, k, func(path string, f executionFence) error {
		if f.RunID != id || !f.restarted(path) {
			return ErrBusy
		}
		return os.Remove(path)
	})
}

// restarted reports whether Windows has started again since the command did.
// A Host crash can leave descendants running even after all named job handles
// are gone, and only a restart proves that they ended. Require a later boot
// number and one sign that this boot is younger than the fence: a lower uptime,
// or a start after the fence was written. The uptime alone would miss a restart
// once the PC has run for longer than it had when the command started.
func (f executionFence) restarted(path string) bool {
	up := windows.DurationSinceBoot()
	if f.Boot == 0 || bootSequence() <= f.Boot || up <= 0 {
		return false
	}
	if up < f.Uptime {
		return true
	}
	written, err := os.Lstat(path)
	return err == nil && time.Now().Add(-up).After(written.ModTime())
}

// takeWorkspace locks a workspace for its next user. It refuses while a command
// may still run there, and clears what a command left behind that a restart of
// Windows has ended. The caller has checked the current policy.
func (h *Host) takeWorkspace(who access.Principal, base string) (*os.File, error) {
	lock, err := local.Lock(filepath.Join(base, "workspace.lock"), false)
	if err != nil {
		return nil, ErrBusy
	}
	path := filepath.Join(base, "active")
	if _, err = os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		return lock, nil
	}
	f, err := readFence(base)
	if err != nil || h.base(who, f.Key) != base || !f.restarted(path) || os.Remove(path) != nil {
		lock.Close()
		return nil, ErrBusy
	}
	return lock, nil
}

func (h *Host) withFence(who access.Principal, k contract.Key, fn func(string, executionFence) error) error {
	return h.check(who, k, func() error {
		base := h.base(who, k)
		writer, err := local.Lock(filepath.Join(base, "writer.lock"), false)
		if err != nil {
			return ErrBusy
		}
		defer writer.Close()
		lease, err := local.Lock(filepath.Join(base, "workspace.lock"), false)
		if err != nil {
			return ErrBusy
		}
		defer lease.Close()
		f, err := readFence(base)
		if err != nil || f.Key != k {
			return ErrBusy
		}
		return fn(filepath.Join(base, "active"), f)
	})
}

// readFence returns the fence of a workspace only if the receipt of the same
// command agrees with it. The caller holds the workspace lock.
func readFence(base string) (executionFence, error) {
	var f executionFence
	if local.Read(filepath.Join(base, "active"), &f) != nil || f.RunID == "" || f.InputID == "" {
		return f, ErrBusy
	}
	var saved pendingReceipt
	if local.Read(receipt(base, f.Key), &saved) != nil || saved.Key != f.Key || saved.VerifiedInputID != f.InputID {
		return f, ErrBusy
	}
	// Pre-reservation builds persisted the ID only in the fence before
	// launch and on failure. Never replace a contradictory recorded ID.
	if saved.RunID == "" {
		if f.Reserved && saved.Reservation != f.RunID || !f.Reserved && saved.Reservation != "" {
			return f, ErrBusy
		}
	} else if saved.RunID != f.RunID || saved.Reservation != "" {
		return f, ErrBusy
	}
	switch saved.State {
	case contract.Unknown, contract.LaunchFailed:
		if saved.Exit != nil || saved.Reason == "" || saved.State == contract.LaunchFailed && saved.RunID != "" {
			return f, ErrBusy
		}
	case contract.Exited:
		// Keep the observed exit even if descendants held the lease.
		if saved.RunID == "" || saved.Exit == nil || saved.Exit.Elapsed < 0 {
			return f, ErrBusy
		}
	default:
		return f, ErrBusy
	}
	return f, nil
}
