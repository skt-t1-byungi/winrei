package host

import (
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
// command, changes the old receipt or infers an exit. A Host crash can leave
// descendants running even after all named job handles are gone. Require both
// a later Windows boot and a reset uptime counter. Otherwise use a separate
// workspace for independent work and keep this one fenced.
func (h *Host) ReconcileAfterRestart(who access.Principal, k contract.Key, id string) error {
	return h.withFence(who, k, func(path string, f executionFence) error {
		now := windows.DurationSinceBoot()
		if f.RunID != id || f.Boot == 0 || bootSequence() <= f.Boot || now <= 0 || now >= f.Uptime {
			return ErrBusy
		}
		return os.Remove(path)
	})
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
		path := filepath.Join(base, "active")
		var f executionFence
		if local.Read(path, &f) != nil || f.Key != k || f.RunID == "" || f.InputID == "" {
			return ErrBusy
		}
		var saved pendingReceipt
		if local.Read(receipt(base, k), &saved) != nil || saved.Key != k || saved.VerifiedInputID != f.InputID {
			return ErrBusy
		}
		// Pre-reservation builds persisted the ID only in the fence before
		// launch and on failure. Never replace a contradictory recorded ID.
		if saved.RunID == "" {
			if f.Reserved && saved.Reservation != f.RunID || !f.Reserved && saved.Reservation != "" {
				return ErrBusy
			}
		} else if saved.RunID != f.RunID || saved.Reservation != "" {
			return ErrBusy
		}
		switch saved.State {
		case contract.Unknown, contract.LaunchFailed:
			if saved.Exit != nil || saved.Reason == "" || saved.State == contract.LaunchFailed && saved.RunID != "" {
				return ErrBusy
			}
		case contract.Exited:
			// Keep the observed exit even if descendants held the lease.
			if saved.RunID == "" || saved.Exit == nil || saved.Exit.Elapsed < 0 {
				return ErrBusy
			}
		default:
			return ErrBusy
		}
		return fn(path, f)
	})
}
