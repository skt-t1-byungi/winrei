//go:build unix

// Package localfs holds the few file operations of the Mac client that need a
// system call.
package localfs

import (
	"fmt"
	"os"
	"syscall"
)

// LockFile creates the file if necessary and holds an exclusive lock on it
// until Close. It never follows a link.
func LockFile(path string) (*os.File, error) {
	return lock(os.OpenFile(path, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600))
}

// LockDir holds an exclusive lock on an existing directory until Close.
func LockDir(path string) (*os.File, error) { return lock(os.Open(path)) }

func lock(f *os.File, err error) (*os.File, error) {
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// Identity tells a directory from a different one moved into the same
// pathname, so that grants and ownership are not carried over to it.
func Identity(info os.FileInfo) string {
	stat := info.Sys().(*syscall.Stat_t)
	return fmt.Sprintf("%d:%d", stat.Dev, stat.Ino)
}

// SingleLink reports whether no other name shares the file.
func SingleLink(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Nlink == 1
}
