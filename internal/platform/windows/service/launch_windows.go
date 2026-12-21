package service

import (
	"context"
	"crypto/sha256"
	"errors"
	"path/filepath"
	"strconv"
	"unsafe"

	"github.com/skt-t1-byungi/winrei/internal/host/prereq"
	"golang.org/x/sys/windows"
)

// Worker retains the exact process returned by the selected user's launcher.
// Its lifetime is independent of the UI. Close releases the observation handle
// only. No exit, even a successful one, proves the result of an admitted job.
type Worker struct{ Peer PinnedPeer }

func (w *Worker) Close() error {
	if w == nil || w.Peer == nil {
		return nil
	}
	return w.Peer.Close()
}

// Wait can be retried after observer cancellation. Never reopen by PID.
func (w *Worker) Wait(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if w == nil || !validPeer(w.Peer) {
		return ErrHelper
	}
	event, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return ErrHelper
	}
	defer windows.CloseHandle(event)
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { windows.SetEvent(event); close(done) })
	defer func() {
		if !stop() {
			<-done
		}
	}()
	result := ErrHelper
	err = w.Peer.WithHandle(func(raw uintptr) {
		h := windows.Handle(raw)
		state, e := windows.WaitForMultipleObjects([]windows.Handle{event, h}, false, windows.INFINITE)
		if e != nil {
			return
		}
		if state == windows.WAIT_OBJECT_0 {
			result = ctx.Err()
			return
		}
		var code uint32
		if state == windows.WAIT_OBJECT_0+1 && windows.GetExitCodeProcess(h, &code) == nil && code == 0 {
			result = nil
		}
	})
	if err != nil {
		return ErrHelper
	}
	return result
}

// LaunchWorker runs in the explicitly selected interactive login. It cannot
// change user, start a session, or elevate. The local launcher must already
// hold the authenticated broker handle and trusted install digest. Success
// means that the thread resumed, never that its pipe is authenticated.
func LaunchWorker(ctx context.Context, account *windows.SID, session uint32, digest [sha256.Size]byte, bootstrap string, broker Peer) (*Worker, error) {
	return launchHelper(ctx, account, session, digest, bootstrap, broker, "--worker")
}

// LaunchPanel starts a separate interactive process. Never give the
// command worker a handle to the consent channel.
func LaunchPanel(ctx context.Context, account *windows.SID, session uint32, digest [sha256.Size]byte, bootstrap string, broker Peer) (*Worker, error) {
	return launchHelper(ctx, account, session, digest, bootstrap, broker, "--service-panel")
}

func launchHelper(ctx context.Context, account *windows.SID, session uint32, digest [sha256.Size]byte, bootstrap string, broker Peer, mode string) (*Worker, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !validPipeName(bootstrap) || !validPeer(broker) || digest == [sha256.Size]byte{} || session == 0 || session == ^uint32(0) || !prereq.StandardWorker(account) {
		return nil, ErrHelper
	}
	owner, err := account.Copy()
	if err != nil {
		return nil, ErrHelper
	}
	self, err := pinProcess(windows.CurrentProcess())
	if err != nil {
		return nil, ErrHelper
	}
	defer self.Close()
	if !matchesProcess(self, 0, session, owner) {
		return nil, ErrHelper
	}
	sid, _, _, err := windows.LookupSID("", "NT SERVICE\\"+serviceName)
	if err != nil || !matchesProcess(broker, 0, 0, sid) {
		return nil, ErrHelper
	}
	path, release, err := pinImage(digest)
	if err != nil {
		return nil, err
	}
	defer release()
	return startWorker(ctx, path, []string{mode, bootstrap}, broker, func(p PinnedPeer) bool {
		return matchesProcess(p, 0, session, owner) && matchesProcess(broker, 0, 0, sid)
	})
}

// Restrict inheritance to one query/synchronize-only copy. A handle value
// locates the inherited entry but confers no trust by itself.
func startWorker(ctx context.Context, path string, args []string, broker Peer, verify func(PinnedPeer) bool) (*Worker, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var info windows.ProcessInformation
	var startErr error
	err := broker.WithHandle(func(h uintptr) {
		info, startErr = createSuspended(path, args, windows.Handle(h))
	})
	if err != nil || startErr != nil {
		return nil, ErrHelper
	}
	defer windows.CloseHandle(info.Process)
	defer windows.CloseHandle(info.Thread)
	worker, err := PinPeer(info.Process)
	if err == nil && sameImage(info.Process, path) && verify(worker) && ctx.Err() == nil {
		previous, e := windows.ResumeThread(info.Thread)
		if e == nil && previous == 1 {
			return &Worker{Peer: worker}, nil
		}
	}
	if worker != nil {
		worker.Close()
	}
	// Only the just-created, unadmitted bootstrap is eligible for rollback.
	// Neither an older worker nor its already admitted jobs are touched.
	if windows.TerminateProcess(info.Process, 1) != nil {
		return nil, ErrHelper
	}
	state, err := windows.WaitForSingleObject(info.Process, 3000)
	if err != nil || state != windows.WAIT_OBJECT_0 {
		return nil, ErrHelper
	}
	return nil, errors.Join(ErrHelper, ctx.Err())
}

func sameImage(h windows.Handle, path string) bool {
	n := uint32(len(path) + 1)
	buf := make([]uint16, n)
	return windows.QueryFullProcessImageName(h, 0, &buf[0], &n) == nil && windows.UTF16ToString(buf[:n]) == path
}

func createSuspended(path string, args []string, broker windows.Handle) (windows.ProcessInformation, error) {
	var pi windows.ProcessInformation
	var inherited windows.Handle
	self := windows.CurrentProcess()
	if windows.DuplicateHandle(self, broker, self, &inherited, peerRights, true, 0) != nil {
		return pi, ErrHelper
	}
	defer windows.CloseHandle(inherited)
	attrs, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return pi, ErrHelper
	}
	defer attrs.Delete()
	if attrs.Update(windows.PROC_THREAD_ATTRIBUTE_HANDLE_LIST, unsafe.Pointer(&inherited), unsafe.Sizeof(inherited)) != nil {
		return pi, ErrHelper
	}
	argv := append([]string{path}, args...)
	argv = append(argv, strconv.FormatUint(uint64(inherited), 10))
	app, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return pi, ErrHelper
	}
	cmd, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(argv))
	if err != nil {
		return pi, ErrHelper
	}
	dir, err := windows.UTF16PtrFromString(filepath.Dir(path))
	if err != nil {
		return pi, ErrHelper
	}
	var si windows.StartupInfoEx
	si.Cb = uint32(unsafe.Sizeof(si))
	si.ProcThreadAttributeList = attrs.List()
	const flags = windows.CREATE_SUSPENDED | windows.EXTENDED_STARTUPINFO_PRESENT | windows.CREATE_DEFAULT_ERROR_MODE
	err = windows.CreateProcess(app, cmd, nil, nil, true, flags, nil, dir, &si.StartupInfo, &pi)
	return pi, err
}

var handleInfo = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetHandleInformation")

// InheritedBroker runs before any worker subprocess. Verify the service
// identity and session again. DialService must still authenticate the pipe.
func InheritedBroker(raw string) (PinnedPeer, error) {
	sid, _, _, err := windows.LookupSID("", "NT SERVICE\\"+serviceName)
	if err != nil {
		return nil, ErrHelper
	}
	return inheritedBroker(raw, sid, 0)
}

func inheritedBroker(raw string, sid *windows.SID, session uint32) (PinnedPeer, error) {
	n, err := strconv.ParseUint(raw, 10, strconv.IntSize)
	if err != nil || n == 0 || strconv.FormatUint(n, 10) != raw {
		return nil, ErrHelper
	}
	h := windows.Handle(n)
	var flags uint32
	ok, _, _ := handleInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&flags)))
	if ok == 0 || flags&windows.HANDLE_FLAG_INHERIT == 0 {
		return nil, ErrHelper
	}
	if windows.SetHandleInformation(h, windows.HANDLE_FLAG_INHERIT, 0) != nil {
		return nil, ErrHelper
	}
	defer windows.CloseHandle(h)
	p, err := PinPeer(h)
	if err != nil {
		return nil, ErrHelper
	}
	if !matchesProcess(p, 0, session, sid) {
		p.Close()
		return nil, ErrHelper
	}
	return p, nil
}
