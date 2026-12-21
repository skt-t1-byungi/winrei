// Package setup owns one per-user EXE and one sign-in entry. It never edits
// SSH, firewall, services, machine-wide settings, or project directories.
package setup

import (
	"crypto/sha256"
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
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return result, err
	}
	return [32]byte(h.Sum(nil)), nil
}

func (s Setup) inspect() (r record, present bool, err error) {
	if fi, e := os.Lstat(s.Dir); errors.Is(e, os.ErrNotExist) {
		return r, false, nil
	} else if e != nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		return r, false, ErrConflict
	}
	err = local.Read(s.receipt(), &r)
	if errors.Is(err, os.ErrNotExist) {
		if _, e := os.Lstat(s.exe()); !errors.Is(e, os.ErrNotExist) {
			return r, false, ErrConflict
		}
		return r, false, nil
	}
	if err != nil {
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
	got, typ, err := key.GetStringValue(value)
	if err != nil || typ != registry.SZ || got != s.command() {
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
	return s.change(func(r *record, owned bool) error {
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
		got, typ, err := key.GetStringValue(value)
		if !errors.Is(err, registry.ErrNotExist) && (err != nil || !owned || got != s.command() || typ != registry.SZ) {
			return ErrConflict
		}
		if len([]rune(s.command())) >= 260 {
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
		hash, err := digest(s.exe())
		missing := errors.Is(err, os.ErrNotExist)
		if !missing && (err != nil || hash != r.Digest) {
			return ErrConflict
		}
		registered := false
		key, err := registry.OpenKey(registry.CURRENT_USER, s.runKey, registry.QUERY_VALUE|registry.SET_VALUE)
		if err == nil {
			defer key.Close()
			got, typ, e := key.GetStringValue(value)
			if !errors.Is(e, registry.ErrNotExist) {
				if e != nil || typ != registry.SZ || got != s.command() {
					return ErrConflict
				}
				registered = true
			}
		} else if !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		if !missing {
			if err = os.Remove(s.exe()); err != nil {
				return err
			}
		}
		if registered {
			if err = key.DeleteValue(value); err != nil {
				return err
			}
		}
		if err = s.Policy().Pause(true); err != nil {
			return err
		}
		return os.Remove(s.receipt())
	})
}

func (s Setup) Executable() string { return s.exe() }

func (s Setup) IsInstalledCopy(path string) bool { return strings.EqualFold(path, s.exe()) }
