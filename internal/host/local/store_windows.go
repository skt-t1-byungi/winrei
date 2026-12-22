// Package local stores Host-private state under the current Windows profile.
// Callers select the directory locally. Never accept storage paths from a peer.
package local

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Lock holds an exclusive byte range until Close (including process death).
func Lock(path string, wait bool) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	flags := uint32(windows.LOCKFILE_EXCLUSIVE_LOCK)
	if !wait {
		flags |= windows.LOCKFILE_FAIL_IMMEDIATELY
	}
	if err = windows.LockFileEx(windows.Handle(f.Fd()), flags, 0, 1, 0, &windows.Overlapped{}); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// ErrProtect is a DPAPI failure, not a file failure.
var ErrProtect = errors.New("record protection failed")

// Bind ciphertext to this account and record name. Arbitrary approved programs
// run as this account too. DPAPI is not a sandbox against them.
func protect(path string, data []byte, seal bool) ([]byte, error) {
	if len(data) == 0 || len(data) > 32<<20 {
		return nil, errors.New("invalid protected record")
	}
	tag := []byte(filepath.Clean(path))
	entropy := windows.DataBlob{Size: uint32(len(tag)), Data: &tag[0]}
	in := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
	var out windows.DataBlob
	var err error
	if seal {
		err = windows.CryptProtectData(&in, nil, &entropy, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	} else {
		err = windows.CryptUnprotectData(&in, nil, &entropy, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	}
	if err != nil {
		return nil, errors.Join(ErrProtect, err)
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	result := unsafe.Slice(out.Data, out.Size)
	defer clear(result)
	return append([]byte(nil), result...), nil
}

// Serialize readers and replacement across processes. MoveFileEx may
// reject replacement even with FILE_SHARE_DELETE on an open destination.
func Read(path string, v any) error {
	l, err := Lock(filepath.Join(filepath.Dir(path), "records.lock"), true)
	if err != nil {
		return err
	}
	defer l.Close()
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	plain, err := protect(path, b, false)
	if err != nil {
		return err
	}
	defer clear(plain)
	return json.Unmarshal(plain, v)
}

// Protected checks ownership of an open, pinned record. DPAPI binds the
// contents to the exact path, including its containing workspace.
func Protected(f *os.File) bool {
	info, err := f.Stat()
	if err != nil || info.Size() > 32<<20 {
		return false
	}
	b := make([]byte, info.Size())
	if _, err := io.ReadFull(f, b); err != nil {
		return false
	}
	plain, err := protect(f.Name(), b, false)
	clear(plain)
	return err == nil
}

// Create publishes a new record without replacing an existing entry.
func Create(path string, v any) error {
	return write(path, v, windows.MOVEFILE_WRITE_THROUGH)
}

func Write(path string, v any) error {
	return write(path, v, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}

func write(path string, v any, flags uint32) error {
	plain, err := json.Marshal(v)
	if err != nil {
		return err
	}
	defer clear(plain)
	b, err := protect(path, plain, true)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".pending-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	from, err := windows.UTF16PtrFromString(f.Name())
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	l, err := Lock(filepath.Join(filepath.Dir(path), "records.lock"), true)
	if err != nil {
		return err
	}
	defer l.Close()
	return windows.MoveFileEx(from, to, flags)
}
