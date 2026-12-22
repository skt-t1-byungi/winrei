package setup

import (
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
	ErrAbsent   = errors.New("no WinRei Host installation to update")
	ErrCurrent  = errors.New("this version is already installed")
	ErrRestored = errors.New("the update failed and the previous version is back")
	ErrHalfway  = errors.New("the update stopped halfway")
	ErrKept     = errors.New("the update did not begin and the installed version still runs")
	ErrIdle     = errors.New("this version is installed but its service does not run")
)

// An update leaves these next to the files they replace until it is done.
const (
	incoming = ".new"
	previous = ".old"
)

// aside holds programs that gave way while still in use. Two failed attempts
// can each leave one.
var aside = [2]string{".failed", ".failed2"}

// Update replaces only the program and the receipt that names its digest.
// The service registration, firewall rules, identity, approved Macs, pause
// state and workspaces stay. approve must show both digests.
func Update(ctx context.Context, approve func(old, next service.Installation) bool) error {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return access.ErrDenied
	}
	root, err := machineRoot()
	if err != nil {
		return err
	}
	if _, err = os.Lstat(filepath.Dir(root)); errors.Is(err, os.ErrNotExist) {
		return ErrAbsent
	}
	m, err := loadMachine(root)
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	old := service.Installation{Path: filepath.Join(filepath.Dir(root), "WinReiHost.exe"), Digest: m.Digest}
	next := old
	if next.Digest, err = digest(exe); err != nil {
		return err
	}
	if approve == nil || !approve(old, next) {
		return ErrDeclined
	}
	return machineInstaller().update(ctx, old, next, exe)
}

// update can be repeated after any interruption or failure. The receipt
// always names a program that is still on disk, installed or as the copy.
// Until the new version runs, a failure brings the previous one back.
func (in installer) update(ctx context.Context, old, next service.Installation, source string) (err error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	machine := filepath.Join(filepath.Dir(old.Path), "Machine")
	receipt := filepath.Join(machine, stageReceipt)
	sid, err := in.identity()
	if err != nil {
		return err
	}
	control := in.control(old)
	present, err := digest(old.Path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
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
		return errors.Join(ErrChanged, err)
	}
	for _, name := range leftovers {
		if err = discard(ctx, name); err != nil {
			return err
		}
	}
	// Prepare both files completely before anything stops.
	err = deploy(source, service.Installation{Path: old.Path + incoming, Digest: next.Digest}, imageFileACL(in.owner))
	if err == nil {
		err = writeRecord(machine, stageReceipt+incoming, next.Digest[:], recordACL(in.owner, sid))
	}
	if err != nil {
		clean := context.WithoutCancel(ctx)
		return errors.Join(err, discard(clean, old.Path+incoming), discard(clean, receipt+incoming))
	}
	if err = control.Stop(ctx); err != nil {
		if running, e := control.Running(); e == nil && running && intact {
			clean := context.WithoutCancel(ctx)
			return errors.Join(err, ErrKept, discard(clean, old.Path+incoming), discard(clean, receipt+incoming))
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
		if err == nil {
			err = control.Start(ctx)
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
		return err
	}
	if !running {
		if err = control.Start(ctx); err != nil {
			kept, e := digest(now.Path + previous)
			if e != nil || kept == now.Digest {
				return errors.Join(err, ErrIdle)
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
	machine := filepath.Join(filepath.Dir(old.Path), "Machine")
	receipt := filepath.Join(machine, stageReceipt)
	// The receipt goes first. From here on it names the copy, and the same
	// command can continue if any later step fails.
	if inspectReceipt(machine, old.Digest) != nil {
		if err := discard(ctx, receipt+incoming); err != nil {
			return err
		}
		if err := writeRecord(machine, stageReceipt+incoming, old.Digest[:], recordACL(in.owner, sid)); err != nil {
			return err
		}
		if err := replace(ctx, receipt+incoming, receipt); err != nil {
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
	receipt := filepath.Join(filepath.Dir(path), "Machine", stageReceipt)
	discard(ctx, receipt+incoming)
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
