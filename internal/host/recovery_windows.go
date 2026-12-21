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

// executionFence belongs to one enrollment and workspace via its protected
// record path. Older fences without boot evidence must stay in place.
type executionFence struct {
	Key            contract.Key
	RunID, InputID string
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

// ReconcileAfterRestart is an explicit local operation. It never launches a
// command, changes the old receipt or infers an exit. A Host crash can leave
// descendants running even after all named job handles are gone. Require both
// a later Windows boot and a reset uptime counter. Otherwise use a separate
// workspace for independent work and keep this one fenced.
func (h *Host) ReconcileAfterRestart(who access.Principal, k contract.Key, id string) error {
	return h.check(who, k, func() error {
		base := h.base(who, k)
		lease, err := local.Lock(filepath.Join(base, "workspace.lock"), false)
		if err != nil {
			return ErrBusy
		}
		defer lease.Close()
		path := filepath.Join(base, "active")
		var f executionFence
		if local.Read(path, &f) != nil || f.Key != k || id == "" || f.RunID != id {
			return ErrBusy
		}
		var saved contract.Result
		if local.Read(receipt(base, k), &saved) != nil || saved.Key != k || saved.RunID != id ||
			saved.VerifiedInputID == "" || saved.VerifiedInputID != f.InputID {
			return ErrBusy
		}
		// A Host can also disappear after recording the direct exit, while
		// descendants still own the workspace. Preserve that confirmed result.
		switch saved.State {
		case contract.Unknown:
			if saved.Exit != nil || saved.Reason == "" {
				return ErrBusy
			}
		case contract.Exited:
			if saved.Exit == nil || saved.Exit.Elapsed < 0 {
				return ErrBusy
			}
		default:
			return ErrBusy
		}
		now := windows.DurationSinceBoot()
		if f.Boot == 0 || bootSequence() <= f.Boot || now <= 0 || now >= f.Uptime {
			return ErrBusy
		}
		return os.Remove(path)
	})
}
