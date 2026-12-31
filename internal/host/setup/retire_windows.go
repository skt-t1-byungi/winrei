package setup

import (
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
	f, err := machineFile(image.Path, "", false)
	if err != nil {
		return at(service.StepRecords, errors.Join(service.ErrPreserved, err))
	}
	defer f.Close()
	h := windows.Handle(f.Fd())
	var info windows.ByHandleFileInformation
	if windows.GetFileInformationByHandle(h, &info) != nil || info.NumberOfLinks != 1 || !local.SingleStream(h) || info.FileAttributes&windows.FILE_ATTRIBUTE_READONLY != 0 {
		return at(service.StepRecords, service.ErrPreserved)
	}
	got, err := fileDigest(f)
	if err != nil || got != image.Digest {
		return at(service.StepRecords, errors.Join(service.ErrPreserved, err))
	}
	return nil
}

// A running image can be renamed but cannot be deleted. Retire it only after
// the service and grants are gone. Never queue the installation path for
// deletion: it could belong to a fresh install by the next restart.
func (in installer) removeProgram(ctx context.Context, image service.Installation) error {
	if in.retire == nil {
		if err := in.apps.remove(image.Path); err != nil {
			return err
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
		return errors.Join(err, in.apps.register(image.Path, in.owner))
	}
	return nil
}

func deleteOnRestart(path string) error {
	return windows.MoveFileEx(windows.StringToUTF16Ptr(path), nil, windows.MOVEFILE_DELAY_UNTIL_REBOOT)
}
