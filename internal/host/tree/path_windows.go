// Package tree manages the Windows execution copy. Callers must hold the
// workspace lease and authorize each operation. It is not a process sandbox.
package tree

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf16"
	"unsafe"

	"github.com/skt-t1-byungi/winrei/internal/host/local"
	"golang.org/x/sys/windows"
)

type Tree struct{ base string }

var errPath = errors.New("unsafe or ambiguous Windows workspace path")

// Open takes an absolute Host-selected private directory. Only its work
// subdirectory is visible to file transfer. Metadata stays in the trusted base.
func Open(base string) (*Tree, error) {
	if !filepath.IsAbs(base) {
		return nil, errPath
	}
	if err := os.MkdirAll(base, 0700); err != nil {
		return nil, err
	}
	t := &Tree{filepath.Clean(base)}
	root, err := t.root()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	work, err := at(root, "work", directory, true)
	if err != nil {
		return nil, err
	}
	return t, work.Close()
}

func (t *Tree) root() (*os.File, error) {
	info, err := os.Lstat(t.base)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode()&fs.ModeSymlink != 0 {
		return nil, errPath
	}
	return os.Open(t.base)
}

// Names use forward slashes like the source manifest. Apply the same checks
// to reads and working directories, including NTFS streams and DOS aliases.
func valid(name string) bool {
	if _, err := filepath.Localize(name); err != nil || name == "." {
		return false
	}
	for part := range strings.SplitSeq(name, "/") {
		stem, _, _ := strings.Cut(part, ".")
		if !filepath.IsLocal(strings.TrimRight(stem, " ")) && stem != "" ||
			strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") ||
			strings.ContainsAny(part, `<>"|?*`) ||
			strings.IndexFunc(part, func(r rune) bool { return r < 32 }) >= 0 ||
			len(utf16.Encode([]rune(part))) > 255 {
			return false
		}
	}
	return true
}

type mode int

const (
	directory mode = iota
	read
	primaryStream // Legacy local diagnostic Read never moves or transfers metadata.
	move
	privateStage
	outputIdentity // metadata-only query, never transfer or replace this file
)

// Open relative to a pinned directory with reparsing disabled for every
// component. A movable file denies concurrent writers and renames, so the
// handle we hash is exactly the one we later move. Never follow hard links.
func at(root *os.File, name string, kind mode, create bool) (*os.File, error) {
	return atSize(root, name, kind, create, nil)
}

// Report the size already obtained from the validated handle, never by path.
func atSize(root *os.File, name string, kind mode, create bool, size *int64) (*os.File, error) {
	name = filepath.FromSlash(name)
	object, err := windows.NewNTUnicodeString(name)
	if err != nil {
		return nil, err
	}
	a := windows.OBJECT_ATTRIBUTES{RootDirectory: windows.Handle(root.Fd()), ObjectName: object, Attributes: windows.OBJ_CASE_INSENSITIVE | windows.OBJ_DONT_REPARSE}
	a.Length = uint32(unsafe.Sizeof(a))
	access, share, options := uint32(windows.FILE_GENERIC_READ), uint32(windows.FILE_SHARE_READ), uint32(windows.FILE_NON_DIRECTORY_FILE)
	disposition := uint32(windows.FILE_OPEN)
	switch kind {
	case directory:
		share |= windows.FILE_SHARE_WRITE
		options = windows.FILE_DIRECTORY_FILE
		if create {
			disposition = windows.FILE_OPEN_IF
		}
	case outputIdentity:
		access = windows.FILE_READ_ATTRIBUTES | windows.SYNCHRONIZE
		share |= windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE
		options = 0 // file or directory
	case privateStage:
		access |= windows.FILE_GENERIC_WRITE | windows.DELETE
		share = 0
		disposition = windows.FILE_CREATE
	case move:
		access |= windows.DELETE
	}
	var h windows.Handle
	err = windows.NtCreateFile(&h, access, &a, &windows.IO_STATUS_BLOCK{}, nil, 0, share, disposition, options|windows.FILE_SYNCHRONOUS_IO_NONALERT, 0, 0)
	runtime.KeepAlive(root)
	if err != nil {
		if err == windows.STATUS_OBJECT_NAME_NOT_FOUND || err == windows.STATUS_OBJECT_PATH_NOT_FOUND {
			return nil, fs.ErrNotExist
		}
		return nil, err
	}
	f := os.NewFile(uintptr(h), name)
	var info windows.ByHandleFileInformation
	if err = windows.GetFileInformationByHandle(h, &info); err != nil ||
		info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 ||
		kind != directory && kind != outputIdentity && (info.NumberOfLinks != 1 || kind != primaryStream && !local.SingleStream(h)) ||
		kind == outputIdentity && info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 && info.NumberOfLinks != 1 ||
		kind == move && info.FileAttributes&windows.FILE_ATTRIBUTE_READONLY != 0 ||
		!exactName(h, name) {
		f.Close()
		return nil, errPath
	}
	if size != nil {
		*size = int64(info.FileSizeHigh)<<32 | int64(info.FileSizeLow)
	}
	return f, nil
}

// Opening a path successfully does not rule out 8.3 aliases or case drift.
func exactName(h windows.Handle, name string) bool {
	buf := make([]uint16, windows.MAX_PATH)
	n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
	if n >= uint32(len(buf)) {
		buf = make([]uint16, n+1)
		n, err = windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
	}
	return err == nil && n < uint32(len(buf)) && strings.HasSuffix(windows.UTF16ToString(buf[:n]), `\`+name)
}

func workPath(name string) string {
	if name == "." {
		return "work"
	}
	return "work/" + name
}

func (t *Tree) Dir(name string) (string, error) {
	dir, release, err := t.PinDir(name)
	if err == nil {
		release()
	}
	return dir, err
}

// PinDir keeps the verified working directory in place until CreateProcess.
func (t *Tree) PinDir(name string) (string, func(), error) {
	if name != "." && !valid(name) {
		return "", nil, errPath
	}
	root, err := t.root()
	if err != nil {
		return "", nil, err
	}
	defer root.Close()
	s, err := load(root)
	if err != nil || len(s.Pending) != 0 {
		return "", nil, errPending
	}
	d, err := at(root, workPath(name), directory, false)
	if err != nil {
		return "", nil, err
	}

	return filepath.Join(t.base, workPath(name)), func() { d.Close() }, nil
}

// Read retrieves a selected artifact, never a whole tree.
func (t *Tree) Read(name string) ([]byte, error) {
	if !valid(name) {
		return nil, errPath
	}
	root, err := t.root()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := at(root, workPath(name), primaryStream, false)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	const maxSize = 64 << 20
	data, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxSize {
		return nil, errors.New("artifact exceeds 64 MiB")
	}
	return data, nil
}
