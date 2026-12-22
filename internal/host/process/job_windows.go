package process

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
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

// Windows ends the console host of a command shortly after the command.
const consoleLimit = 2 * time.Second

// WaitFamilyObserved calls live once if descendants survive the direct exit.
// The command's own console host is not one of them, so wait for it first.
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
	for start := time.Now(); ; {
		err := windows.QueryInformationJobObject(job, windows.JobObjectBasicAccountingInformation, uintptr(unsafe.Pointer(&stats)), uint32(unsafe.Sizeof(stats)), nil)
		if err != nil || stats.Active == 0 {
			return err
		}
		if live != nil {
			if time.Since(start) < consoleLimit && onlyConsole(job) {
				time.Sleep(2 * time.Millisecond)
				continue
			}
			live()
			live = nil
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// onlyConsole reports whether nothing but console hosts is left in the job.
// A process that is ending does not count. The caller checks again.
func onlyConsole(job windows.Handle) bool {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return false
	}
	var list struct {
		Assigned, Listed uint32
		IDs              [8]uintptr
	}
	if windows.QueryInformationJobObject(job, windows.JobObjectBasicProcessIdList, uintptr(unsafe.Pointer(&list)), uint32(unsafe.Sizeof(list)), nil) != nil || list.Assigned != list.Listed {
		return false
	}
	for _, id := range list.IDs[:list.Listed] {
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(id))
		if err == windows.ERROR_INVALID_PARAMETER {
			continue // already gone
		}
		if err != nil {
			return false
		}
		var buf [windows.MAX_PATH]uint16
		n := uint32(len(buf))
		err = windows.QueryFullProcessImageName(h, 0, &buf[0], &n)
		windows.CloseHandle(h)
		if err != nil {
			continue // Windows no longer names a process that is ending
		}
		if !strings.EqualFold(windows.UTF16ToString(buf[:n]), filepath.Join(system, "conhost.exe")) {
			return false
		}
	}
	return true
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
