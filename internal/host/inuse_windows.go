package host

import (
	"errors"
	"os"
	"path/filepath"
	"slices"

	"golang.org/x/sys/windows"
)

// InUse reports whether the installed worker of this account is still busy
// with a command or a program that one started. Such a worker outlives the
// service, and no other can take its place until it ends.
func InUse() bool {
	root, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	return err == nil && inUse(filepath.Join(root, "WinReiWorker"))
}

// A running command holds the lock of its workspace. Reading the locked byte
// fails, but unlike an attempt to take the lock it can't refuse a command
// that starts at the same moment.
func inUse(dir string) bool {
	dir = filepath.Join(dir, "workspaces")
	workspaces, _ := os.ReadDir(dir)
	return slices.ContainsFunc(workspaces, func(w os.DirEntry) bool {
		f, err := os.Open(filepath.Join(dir, w.Name(), "workspace.lock"))
		if err != nil {
			return false
		}
		defer f.Close()
		_, err = f.Read(make([]byte, 1))
		return errors.Is(err, windows.ERROR_LOCK_VIOLATION)
	})
}
