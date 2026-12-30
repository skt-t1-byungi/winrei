package setup

import (
	"errors"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// Activity is a snapshot of the installed worker's workspace locks.
type Activity uint8

const (
	ActivityUnknown Activity = iota
	ActivityIdle
	ActivityBusy
)

func workerActivity(selected *windows.SID) Activity {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil || selected == nil || !selected.Equals(user.User.Sid) {
		// Another administrator may have approved elevation. Never infer
		// the worker's state from that administrator's profile.
		return ActivityUnknown
	}
	root, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, windows.KF_FLAG_DONT_VERIFY)
	if err != nil || !filepath.IsAbs(root) || len(filepath.VolumeName(root)) != 2 || filepath.Clean(root) != root {
		return ActivityUnknown
	}
	if windows.GetDriveType(windows.StringToUTF16Ptr(root[:3])) != windows.DRIVE_FIXED {
		return ActivityUnknown
	}
	return inUse(filepath.Join(root, "WinReiWorker"))
}

// A running command holds the first byte of workspace.lock. Read that byte
// without taking a lock that could refuse a simultaneous command. Setup is
// elevated, so refuse redirected paths even in the selected user's profile.
func inUse(dir string) Activity {
	open := func(path string, kind uint32) (*os.File, error) {
		const share = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE
		return openPinned(path, nil, windows.FILE_GENERIC_READ, share, windows.FILE_OPEN, kind)
	}
	path := filepath.Join(dir, "workspaces")
	root, err := open(path, windows.FILE_DIRECTORY_FILE)
	if err == windows.STATUS_OBJECT_NAME_NOT_FOUND {
		return ActivityIdle // no workspace yet
	}
	if err != nil {
		return ActivityUnknown
	}
	defer root.Close()
	entries, err := root.ReadDir(-1)
	if err != nil {
		return ActivityUnknown
	}
	for _, w := range entries {
		if !w.IsDir() || !filepath.IsLocal(w.Name()) {
			return ActivityUnknown
		}
		f, err := open(filepath.Join(path, w.Name(), "workspace.lock"), windows.FILE_NON_DIRECTORY_FILE)
		if err != nil {
			return ActivityUnknown
		}
		var info windows.ByHandleFileInformation
		if windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &info) != nil || info.NumberOfLinks != 1 {
			f.Close()
			return ActivityUnknown
		}
		_, err = f.Read(make([]byte, 1))
		f.Close()
		switch {
		case errors.Is(err, windows.ERROR_LOCK_VIOLATION):
			return ActivityBusy
		case err != nil && !errors.Is(err, io.EOF):
			return ActivityUnknown
		}
	}
	return ActivityIdle
}
