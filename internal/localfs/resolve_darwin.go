package localfs

import (
	"bytes"
	"os"
	"syscall"
	"unsafe"
)

// Resolve maps every alias of a directory to its on-disk spelling, so that
// device routing and workspace identity agree. It asks the open descriptor,
// since EvalSymlinks alone preserves the caller's casing and Unicode
// composition on case-insensitive APFS.
func Resolve(path string) (string, error) {
	f, e := os.OpenFile(path, os.O_RDONLY|syscall.O_DIRECTORY, 0)
	if e != nil {
		return "", e
	}
	defer f.Close()
	var buf [1024]byte // MAXPATHLEN, required by F_GETPATH
	_, _, errno := syscall.Syscall(syscall.SYS_FCNTL, f.Fd(), syscall.F_GETPATH, uintptr(unsafe.Pointer(&buf[0])))
	if errno != 0 {
		return "", errno
	}
	n := bytes.IndexByte(buf[:], 0)
	if n <= 0 {
		return "", os.ErrInvalid
	}
	return string(buf[:n]), nil
}
