package process

import (
	"errors"
	"os"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Use a job for lifetime accounting and explicit cancellation. Closing a Host must never kill
// running builds. The worker starts suspended so even an immediate detached
// descendant remains in the job before the first instruction runs.
type family windows.Handle

func track(p *os.Process, release func()) (family, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	var assign error
	err = p.WithHandle(func(h uintptr) {
		assign = windows.AssignProcessToJobObject(job, windows.Handle(h))
	})
	if err == nil {
		err = assign
	}
	if err == nil {
		err = resumeChild(uint32(p.Pid), release)
	}
	if err != nil {
		windows.CloseHandle(job)
		return 0, err
	}
	return family(job), nil
}

// os/exec retains the process handle but closes the initial thread handle.
// Reopen only our new child's thread and recheck its owner before resuming.
func resumeChild(pid uint32, release func()) error {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(snap)
	var entry windows.ThreadEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Thread32First(snap, &entry); err == nil; err = windows.Thread32Next(snap, &entry) {
		if entry.OwnerProcessID != pid {
			continue
		}
		th, err := windows.OpenThread(windows.THREAD_QUERY_LIMITED_INFORMATION|windows.THREAD_SUSPEND_RESUME, false, entry.ThreadID)
		if err != nil {
			return err
		}
		defer windows.CloseHandle(th)
		owner, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetProcessIdOfThread").Call(uintptr(th))
		if uint32(owner) != pid {
			return errors.New("child thread changed")
		}
		if release != nil {
			release()
		}
		if n, e := windows.ResumeThread(th); e != nil || n != 1 {
			return errors.New("child startup unconfirmed")
		}
		return nil
	}
	return errors.New("missing child thread")
}

// WaitFamily follows Wait. It keeps the workspace leased while descendants
// are still running, even when they did not inherit either output pipe.
func (c *Child) WaitFamily() error { return c.WaitFamilyObserved(nil) }

// WaitFamilyObserved calls live once if descendants survive the direct exit.
func (c *Child) WaitFamilyObserved(live func()) error {
	if c.family == 0 {
		return nil
	}
	job := windows.Handle(c.family)
	defer func() { c.mu.Lock(); defer c.mu.Unlock(); windows.CloseHandle(job); c.family = 0 }()
	var stats struct {
		User, Kernel, PeriodUser, PeriodKernel int64
		PageFaults, Total, Active, Terminated  uint32
	}
	for {
		err := windows.QueryInformationJobObject(job, windows.JobObjectBasicAccountingInformation, uintptr(unsafe.Pointer(&stats)), uint32(unsafe.Sizeof(stats)), nil)
		if err != nil || stats.Active == 0 {
			return err
		}
		if live != nil {
			live()
			live = nil
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// StopFamily requires separate approval after graceful close was attempted.
// The original job object is the only termination target.
func (c *Child) StopFamily() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.family == 0 {
		return os.ErrProcessDone
	}
	return windows.TerminateJobObject(windows.Handle(c.family), 1)
}
