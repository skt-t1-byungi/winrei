// Package setup owns one per-user EXE and one sign-in entry. It never edits
// SSH, firewall, services, machine-wide settings, or project directories.
package setup

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/local"
	"github.com/skt-t1-byungi/winrei/internal/host/locale"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var ErrConflict = errors.New("installation-conflict")

const value = "WinRei Host"

type Setup struct {
	Dir    string
	runKey string
}

type record struct {
	Digest   [32]byte
	Language string
}

func Current() (Setup, error) {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	return Setup{filepath.Join(dir, "WinRei"), "Software\\Microsoft\\Windows\\CurrentVersion\\Run"}, err
}

func (s Setup) Policy() access.Policy { return access.Policy{Dir: filepath.Join(s.Dir, "state")} }

func (s Setup) exe() string { return filepath.Join(s.Dir, "WinRei-Host.exe") }

func (s Setup) receipt() string { return filepath.Join(s.Dir, "install.dat") }

func (s Setup) command() string { return "\"" + s.exe() + "\" --tray" }

// Require the complete, terminated REG_SZ. GetStringValue alone can hide
// additional data after the first NUL, which is not our registration.
func (s Setup) registration(key registry.Key) (bool, error) {
	want, err := windows.UTF16FromString(s.command())
	if err != nil || len(want) > 260 {
		return false, ErrConflict
	}
	data := make([]byte, 2*len(want))
	n, typ, err := key.GetValue(value, data)
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	if err != nil || typ != registry.SZ || n != len(data) {
		return false, ErrConflict
	}
	for i, u := range want {
		if binary.LittleEndian.Uint16(data[2*i:]) != u {
			return false, ErrConflict
		}
	}
	return true, nil
}

func digest(path string) ([32]byte, error) {
	var result [32]byte
	fi, err := os.Lstat(path)
	if err != nil {
		return result, err
	}
	if !fi.Mode().IsRegular() {
		return result, ErrConflict
	}
	f, err := os.Open(path)
	if err != nil {
		return result, err
	}
	defer f.Close()
	return fileDigest(f)
}

func fileDigest(f *os.File) ([32]byte, error) {
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return [32]byte{}, err
	}
	return [32]byte(h.Sum(nil)), nil
}

func (s Setup) inspect() (r record, present bool, err error) {
	if fi, e := os.Lstat(s.Dir); errors.Is(e, os.ErrNotExist) {
		return r, false, nil
	} else if e != nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		return r, false, ErrConflict
	}
	// A probe of an unrelated directory must not create a records lock.
	receipt, err := os.Lstat(s.receipt())
	if errors.Is(err, os.ErrNotExist) {
		if _, e := os.Lstat(s.exe()); !errors.Is(e, os.ErrNotExist) {
			return r, false, ErrConflict
		}
		return r, false, nil
	}
	if err != nil || !receipt.Mode().IsRegular() || local.Read(s.receipt(), &r) != nil {
		return r, false, ErrConflict
	}
	return r, true, nil
}

func (s Setup) Status() (bool, string, error) {
	r, ok, err := s.inspect()
	if !ok {
		return false, "", err
	}
	if hash, e := digest(s.exe()); e != nil || hash != r.Digest {
		return false, "", ErrConflict
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, s.runKey, registry.QUERY_VALUE)
	if err != nil {
		return false, "", ErrConflict
	}
	defer key.Close()
	if registered, e := s.registration(key); e != nil || !registered {
		return false, "", ErrConflict
	}
	return true, r.Language, nil
}

func (s Setup) change(fn func(*record, bool) error) error {
	if err := os.MkdirAll(s.Dir, 0700); err != nil {
		return err
	}
	if _, _, err := s.inspect(); err != nil {
		return err
	}
	lock, err := local.Lock(filepath.Join(s.Dir, "setup.lock"), true)
	if err != nil {
		return err
	}
	defer lock.Close()
	r, ok, err := s.inspect()
	if err != nil {
		return err
	}
	return fn(&r, ok)
}

func (s Setup) Language(lang string) error {
	if !locale.Valid(lang) {
		return ErrConflict
	}
	return s.change(func(r *record, ok bool) error {
		if !ok {
			return ErrConflict
		}
		r.Language = lang
		return local.Write(s.receipt(), r)
	})
}

// Re-running the identical installer can repair missing owned files. A new
// build requires a deliberate uninstall while the old Host is stopped.
func (s Setup) Install(source, lang string) error {
	if !locale.Valid(lang) {
		return ErrConflict
	}
	return s.install(source, lang, false)
}

// Repairable requires both an existing receipt and the matching build. Never
// offer to overwrite modified files or sign-in entries as a repair.
func (s Setup) Repairable(source string) (string, bool) {
	r, owned, err := s.inspect()
	if err != nil || !owned {
		return "", false
	}
	if hash, e := digest(source); e != nil || hash != r.Digest {
		return "", false
	}
	hash, e := digest(s.exe())
	missing := errors.Is(e, os.ErrNotExist)
	if !missing && (e != nil || hash != r.Digest) {
		return "", false
	}
	if _, e = s.Policy().Snapshot(); e != nil {
		return "", false
	}
	k, e := registry.OpenKey(registry.CURRENT_USER, s.runKey, registry.QUERY_VALUE)
	if errors.Is(e, registry.ErrNotExist) {
		return r.Language, true
	}
	if e != nil {
		return "", false
	}
	defer k.Close()
	registered, e := s.registration(k)
	return r.Language, e == nil && (missing || !registered)
}

func (s Setup) Repair(source string) error { return s.install(source, "", true) }

func (s Setup) install(source, lang string, repair bool) error {
	return s.change(func(r *record, owned bool) error {
		if repair && !owned {
			return ErrConflict
		}
		hash, err := digest(source)
		if err != nil {
			return err
		}
		if owned && r.Digest != hash {
			return ErrConflict
		}
		key, _, err := registry.CreateKey(registry.CURRENT_USER, s.runKey, registry.QUERY_VALUE|registry.SET_VALUE)
		if err != nil {
			return err
		}
		defer key.Close()
		if registered, e := s.registration(key); e != nil || registered && !owned {
			return ErrConflict
		}
		if _, err = s.Policy().Snapshot(); err != nil {
			if owned {
				return ErrConflict
			}
			if err = s.Policy().Initialize(); err != nil {
				return err
			}
		}
		if !owned {
			r.Digest, r.Language = hash, lang
			if err = local.Write(s.receipt(), r); err != nil {
				return err
			}
		}
		if before, e := digest(s.exe()); errors.Is(e, os.ErrNotExist) {
			if err = copyNew(source, s.exe(), hash); err != nil {
				return err
			}
		} else if e != nil || before != hash {
			return ErrConflict
		}
		// Copy and policy initialization can take time. Recheck ownership
		// before writing so a new, unrelated entry is never treated as ours.
		if registered, e := s.registration(key); e != nil || registered && !owned {
			return ErrConflict
		} else if registered {
			return nil
		}
		return key.SetStringValue(value, s.command())
	})
}

func copyNew(src, dst string, want [32]byte) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	f, err := os.CreateTemp(filepath.Dir(dst), ".setup-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = io.Copy(f, in)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	if got, err := digest(f.Name()); err != nil || got != want {
		return ErrConflict
	}
	return os.Link(f.Name(), dst)
}

// Pin the verified image through deletion. A path-based Remove could delete a
// different file after verification or silently clear a read-only attribute.
func (s Setup) removableImage(want [32]byte) (*os.File, error) {
	path, err := windows.UTF16PtrFromString(s.exe())
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(path, windows.GENERIC_READ|windows.DELETE, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(h), s.exe())
	var info windows.ByHandleFileInformation
	if windows.GetFileInformationByHandle(h, &info) != nil || info.NumberOfLinks != 1 ||
		info.FileAttributes&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_READONLY) != 0 {
		f.Close()
		return nil, ErrConflict
	}
	if hash, e := fileDigest(f); e != nil || hash != want {
		f.Close()
		return nil, ErrConflict
	}
	return f, nil
}

// Remove only unchanged owned entries. Leave the policy paused, preserving
// revocations, workspaces, receipts and user edits for review.
func (s Setup) Uninstall() error {
	if _, ok, err := s.inspect(); !ok {
		return err
	}
	return s.change(func(r *record, owned bool) error {
		if !owned {
			return nil
		}
		image, err := s.removableImage(r.Digest)
		if err != nil {
			return err
		}
		if image != nil {
			defer image.Close()
		}
		registered := false
		key, err := registry.OpenKey(registry.CURRENT_USER, s.runKey, registry.QUERY_VALUE|registry.SET_VALUE)
		if err == nil {
			defer key.Close()
			registered, err = s.registration(key)
			if err != nil {
				return err
			}
		} else if !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		// Do not strand a running policy if removal is interrupted. Keep the
		// receipt until cleanup succeeds, so an interrupted removal can retry.
		if err = s.Policy().Pause(true); err != nil {
			return err
		}
		if registered {
			if present, e := s.registration(key); e != nil || !present {
				return ErrConflict
			}
			if err = key.DeleteValue(value); err != nil {
				return err
			}
		}
		if image != nil {
			remove := byte(1)
			if err = windows.SetFileInformationByHandle(windows.Handle(image.Fd()), windows.FileDispositionInfo, &remove, 1); err != nil {
				return err
			}
		}
		return os.Remove(s.receipt())
	})
}

func (s Setup) Executable() string { return s.exe() }

func (s Setup) IsInstalledCopy(path string) bool { return strings.EqualFold(path, s.exe()) }
