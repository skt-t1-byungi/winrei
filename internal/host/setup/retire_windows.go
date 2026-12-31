package setup

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"

	"github.com/skt-t1-byungi/winrei/internal/host/local"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"golang.org/x/sys/windows"
)

func checkInstalledImage(image service.Installation) error {
	_, err := removalBackup(image, false)
	return err
}

// removalBackup returns a destination only for an external legacy recovery
// where the original program is verified but the replacement cannot be.
func removalBackup(image service.Installation, external bool) (string, error) {
	got, err := installedDigest(image.Path)
	if err != nil {
		return "", at(service.StepRecords, errors.Join(service.ErrPreserved, err))
	}
	if got == image.Digest {
		return "", nil
	}
	// An update may have placed the new EXE but not committed its receipt.
	// Only recognize this state if BOTH programs match their own records.
	old, err := installedDigest(image.Path + previous)
	if err != nil || old != image.Digest {
		return "", at(service.StepRecords, errors.Join(service.ErrPreserved, err))
	}
	root, receipt := machinePaths(image.Path)
	// A blocked retry may have staged a third version. Its receipt is
	// valid but proves nothing about the file we would have to preserve.
	validRecords := true
	for _, suffix := range []string{incoming, previous} {
		if _, e := os.Lstat(receipt + suffix); errors.Is(e, os.ErrNotExist) {
			continue
		}
		next, err := readRecord(root, stageReceipt+suffix)
		if err != nil || len(next) != len(got) {
			validRecords = false
			continue
		}
		if bytes.Equal(next, got[:]) {
			return "", nil
		}
	}
	// Legacy rollback could consume the pending receipt before moving the
	// failed image aside. Preserve the old external repair path only when
	// the backup is verified and no Installed apps receipt exists.
	if external && validRecords {
		for _, path := range []string{filepath.Join(root, appsReceipt), filepath.Join(root, appsReceipt+incoming)} {
			if _, e := os.Lstat(path); !errors.Is(e, os.ErrNotExist) {
				return "", at(service.StepRecords, service.ErrPreserved)
			}
		}
		// The backup proves the installation, not the contents at the
		// normal path. Keep that file for review outside the directory.
		parent := filepath.Dir(filepath.Dir(image.Path))
		return filepath.Join(parent, "WinReiHost-"+rand.Text()+".bak"), nil
	}
	return "", at(service.StepRecords, service.ErrPreserved)
}

func installedDigest(path string) ([32]byte, error) {
	f, err := machineFile(path, "", false)
	if err != nil {
		return [32]byte{}, err
	}
	defer f.Close()
	h := windows.Handle(f.Fd())
	var info windows.ByHandleFileInformation
	if windows.GetFileInformationByHandle(h, &info) != nil || info.NumberOfLinks != 1 || !local.SingleStream(h) || info.FileAttributes&windows.FILE_ATTRIBUTE_READONLY != 0 {
		return [32]byte{}, service.ErrPreserved
	}
	return fileDigest(f)
}

// A running image can be renamed but cannot be deleted. Retire it only after
// the service and grants are gone. Never queue the installation path for
// deletion: it could belong to a fresh install by the next restart.
func (in installer) removeProgram(ctx context.Context, image service.Installation) error {
	if in.retire == nil {
		if err := in.apps.remove(image.Path); err != nil {
			return err
		}
		if in.keepImage != "" {
			// Do not overwrite another file, even after confirmation.
			return windows.MoveFileEx(windows.StringToUTF16Ptr(image.Path), windows.StringToUTF16Ptr(in.keepImage), windows.MOVEFILE_WRITE_THROUGH)
		}
		return discard(ctx, image.Path)
	}
	if err := checkInstalledImage(image); err != nil {
		return err
	}
	dir := filepath.Dir(filepath.Dir(image.Path)) // protected Program Files, same volume
	tmp := filepath.Join(dir, "WinRei-"+rand.Text()+".tmp")
	// Reserve the name and queue cleanup *before* moving our running image.
	// A power loss cannot strand an executable outside the installation.
	placeholder, err := machineFile(tmp, imageFileACL(in.owner), false)
	if err != nil {
		return err
	}
	if err = placeholder.Close(); err == nil {
		err = in.retire(tmp)
	}
	if err != nil {
		return errors.Join(err, os.Remove(tmp))
	}
	if err = in.apps.remove(image.Path); err != nil {
		return err
	}
	if err = replace(ctx, image.Path, tmp); err != nil {
		// Keep the command usable on a sharing violation.
		return errors.Join(err, in.apps.register(image, in.owner))
	}
	return nil
}

func deleteOnRestart(path string) error {
	return windows.MoveFileEx(windows.StringToUTF16Ptr(path), nil, windows.MOVEFILE_DELAY_UNTIL_REBOOT)
}
