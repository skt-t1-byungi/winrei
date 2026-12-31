package setup

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"golang.org/x/sys/windows"
)

var (
	ErrApps     = errors.New("the installed service is running but Installed apps registration is incomplete")
	ErrAbsent   = errors.New("no WinRei Host installation to update")
	ErrCurrent  = errors.New("this version is already installed")
	ErrRestored = errors.New("the update failed and the previous version is back")
	ErrHalfway  = errors.New("the update stopped halfway")
	ErrKept     = errors.New("the update did not begin and the installed version still runs")
	ErrIdle     = errors.New("this version is installed but its service does not run")
	ErrUpdating = errors.New("another WinRei update is in progress")
)

// An update leaves these next to the files they replace until it is done.
const (
	incoming = ".new"
	previous = ".old"
)

// aside holds programs that gave way while still in use. Two failed attempts
// can each leave one.
var aside = [2]string{".failed", ".failed2"}

// Hold an exclusive byte beyond the immutable selection record for the
// entire update, including approval and recovery. Reads by the service
// stay possible and Windows releases the lock even if setup crashes.
func lockUpdate(root string) (*os.File, error) {
	f, err := machineFile(filepath.Join(root, selectionFile), "", false)
	if err != nil {
		return nil, at(service.StepRecords, err)
	}
	const flags = windows.LOCKFILE_EXCLUSIVE_LOCK | windows.LOCKFILE_FAIL_IMMEDIATELY
	if err = windows.LockFileEx(windows.Handle(f.Fd()), flags, 0, 1, 0, &windows.Overlapped{Offset: 1 << 20}); err != nil {
		f.Close()
		if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
			return nil, at(service.StepUpdating, ErrUpdating)
		}
		return nil, at(service.StepRecords, err)
	}
	return f, nil
}

// Update preserves firewall rules, identity, approved Macs, pause state
// and workspaces. Check activity under the update lock, after elevation,
// against the account chosen at installation.
func Update(ctx context.Context, approve func(old, next service.Installation, activity Activity) bool) error {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return at(service.StepElevate, access.ErrDenied)
	}
	root, err := machineRoot()
	if err != nil {
		return at(service.StepPlan, err)
	}
	if _, err = os.Lstat(filepath.Dir(root)); errors.Is(err, os.ErrNotExist) {
		return at(service.StepAbsent, ErrAbsent)
	}
	lock, err := lockUpdate(root)
	if err != nil {
		return err
	}
	defer lock.Close()
	m, err := loadMachine(root)
	if err != nil {
		return at(service.StepRecords, err)
	}
	exe, err := os.Executable()
	if err != nil {
		return at(service.StepPlan, err)
	}
	old := service.Installation{Path: filepath.Join(filepath.Dir(root), "WinReiHost.exe"), Digest: m.Digest}
	next := old
	if next.Digest, err = digest(exe); err != nil {
		return at(service.StepPlan, err)
	}
	if approve == nil || !approve(old, next, workerActivity(m.SID)) {
		return ErrDeclined
	}
	in := machineInstaller()
	return in.upgrade(ctx, old, next, exe, m.Account)
}

// Do not change startup until the new service is known to run. In
// particular a failed update to a legacy installation stays manual.
func (in installer) upgrade(ctx context.Context, old, next service.Installation, exe, account string) error {
	if err := in.checkEntries(next.Path, account); err != nil {
		return err
	}
	err := in.update(ctx, old, next, exe)
	if err != nil && !errors.Is(err, ErrCurrent) {
		return err
	}
	if e := in.enableLogin(next, account); e != nil {
		return errors.Join(ErrLogin, e)
	}
	if e := in.apps.register(next, in.owner); e != nil {
		return errors.Join(ErrApps, e)
	}
	return err
}

// update can be repeated after any interruption or failure. The receipt
// always names a program that is still on disk, installed or as the copy.
// Until the new version runs, a failure brings the previous one back.
func (in installer) update(ctx context.Context, old, next service.Installation, source string) (err error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	machine, receipt := machinePaths(old.Path)
	sid, err := in.identity()
	if err != nil {
		return at(service.StepService, err)
	}
	control := in.control(old)
	present, err := digest(old.Path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return at(service.StepFiles, err)
	}
	intact := err == nil && present == old.Digest
	if intact && old.Digest == next.Digest {
		return in.resume(ctx, control, old, sid)
	}
	// An interrupted update keeps the recorded program only in the copy.
	leftovers := []string{old.Path + incoming, receipt + incoming}
	if intact {
		leftovers = append(leftovers, old.Path+previous)
	} else if kept, err := digest(old.Path + previous); err != nil || kept != old.Digest {
		return at(service.StepRecords, errors.Join(ErrChanged, err))
	} else if _, e := os.Lstat(receipt + incoming); !errors.Is(e, os.ErrNotExist) {
		// A retry must not discard the only proof of the placed image
		// when preparing its replacement, even if deployment fails.
		pending, err := readRecord(machine, stageReceipt+incoming)
		if err != nil {
			return at(service.StepRecords, err)
		}
		if bytes.Equal(pending, present[:]) {
			if err := replace(ctx, receipt+incoming, receipt+previous); err != nil {
				return at(service.StepRecords, err)
			}
		}
	}
	for _, name := range leftovers {
		if err = discard(ctx, name); err != nil {
			return at(service.StepFiles, err)
		}
	}
	unprepare := func() error {
		clean := context.WithoutCancel(ctx)
		return errors.Join(discard(clean, old.Path+incoming), discard(clean, receipt+incoming))
	}
	// Prepare both files completely before anything stops.
	err = deploy(source, service.Installation{Path: old.Path + incoming, Digest: next.Digest}, imageFileACL(in.owner))
	if err == nil {
		err = writeRecord(machine, stageReceipt+incoming, next.Digest[:], recordACL(in.owner, sid))
	}
	if err != nil {
		return errors.Join(at(service.StepFiles, err), unprepare())
	}
	if err = at(service.StepService, control.Stop(ctx)); err != nil {
		if running, e := control.Running(); e == nil && running && intact {
			return errors.Join(err, ErrKept, unprepare())
		}
	} else {
		if intact {
			err = replace(ctx, old.Path, old.Path+previous)
		} else {
			err = setAside(ctx, old.Path)
		}
		if err == nil {
			err = replace(ctx, old.Path+incoming, old.Path)
		}
		if err == nil {
			err = replace(ctx, receipt+incoming, receipt)
		}
		if err = at(service.StepFiles, err); err == nil {
			err = at(service.StepService, control.Start(ctx))
		}
	}
	if err != nil {
		return in.back(ctx, control, old, sid, err)
	}
	cleanUp(ctx, old.Path)
	return nil
}

// resume handles a version that is installed already. If it does not run, an
// earlier update may have ended there, so start it or go back to the copy.
func (in installer) resume(ctx context.Context, control controls, now service.Installation, sid *windows.SID) error {
	running, err := control.Running()
	if err != nil {
		return at(service.StepService, err)
	}
	if !running {
		if err = at(service.StepService, control.Start(ctx)); err != nil {
			kept, e := digest(now.Path + previous)
			if e != nil || kept == now.Digest {
				return errors.Join(err, ErrIdle)
			}
			// Once this exact program ran and was published, a remaining
			// .old is stale. A later start failure must not roll it back to
			// a different version behind the registered removal command.
			confirmed, e := in.apps.confirmed(now)
			if e != nil || confirmed {
				return errors.Join(err, ErrIdle, e)
			}
			return in.back(ctx, control, service.Installation{Path: now.Path, Digest: kept}, sid, err)
		}
	}
	cleanUp(ctx, now.Path)
	return ErrCurrent
}

func (in installer) back(ctx context.Context, control controls, old service.Installation, sid *windows.SID, cause error) error {
	ctx = context.WithoutCancel(ctx)
	if err := in.restore(ctx, control, old, sid); err != nil {
		return errors.Join(cause, ErrHalfway, err)
	}
	cleanUp(ctx, old.Path)
	return errors.Join(cause, ErrRestored)
}

func (in installer) restore(ctx context.Context, control controls, old service.Installation, sid *windows.SID) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if err := control.Stop(ctx); err != nil {
		return err
	}
	machine, receipt := machinePaths(old.Path)
	// The receipt goes first. From here on it names the copy, and the same
	// command can continue if any later step fails.
	if inspectReceipt(machine, old.Digest) != nil {
		// Keep proof of the newer EXE until setAside succeeds. If it is
		// locked, removal still needs to recognize both programs.
		current, err := readRecord(machine, stageReceipt)
		if err != nil || len(current) != len(old.Digest) {
			return errors.Join(service.ErrPreserved, err)
		}
		if err := errors.Join(discard(ctx, receipt+incoming), discard(ctx, receipt+previous)); err != nil {
			return err
		}
		acl := recordACL(in.owner, sid)
		if err := writeRecord(machine, stageReceipt+incoming, current, acl); err != nil {
			return err
		}
		if err := writeRecord(machine, stageReceipt+previous, old.Digest[:], acl); err != nil {
			return err
		}
		if err := replace(ctx, receipt+previous, receipt); err != nil {
			return err
		}
	}
	if have, err := digest(old.Path); err != nil || have != old.Digest {
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if kept, err := digest(old.Path + previous); err != nil || kept != old.Digest {
			return errors.Join(ErrChanged, err)
		}
		if err := setAside(ctx, old.Path); err != nil {
			return err
		}
		if err := replace(ctx, old.Path+previous, old.Path); err != nil {
			return err
		}
	}
	return control.Start(ctx)
}

// setAside frees path. The service manager reports a stop before the process
// is gone, and Windows lets a program in use be renamed but not replaced.
func setAside(ctx context.Context, path string) error {
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	var err error
	for _, suffix := range aside {
		if err = discard(ctx, path+suffix); err == nil {
			return replace(ctx, path, path+suffix)
		}
	}
	return err
}

// cleanUp is best effort. A program that is still closing keeps its file,
// and the next update or removal deletes it.
func cleanUp(ctx context.Context, path string) {
	_, receipt := machinePaths(path)
	discard(ctx, receipt+incoming)
	discard(ctx, receipt+previous)
	for _, name := range updateCopies(path) {
		discard(ctx, name)
	}
}

func updateCopies(path string) []string {
	return []string{path + incoming, path + previous, path + aside[0], path + aside[1]}
}

// replace waits a moment for a scanner that holds a new file.
func replace(ctx context.Context, from, to string) error {
	for try := 0; ; try++ {
		err := move(from, to)
		if err == nil || try == 20 || ctx.Err() != nil || !errors.Is(err, windows.ERROR_ACCESS_DENIED) && !errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
			return err
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func move(from, to string) error {
	a, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	b, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(a, b, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}
