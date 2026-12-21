package tree

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// A pending journal prevents use of a mixed tree after an interruption.
// Only a complete ownership record commits the update. Rollback never
// overwrites a file and never removes an unrecognized version.
type state struct {
	Owned   inventory
	Pending []change
}

type change struct {
	Name, Token   string
	Before, After version
	StagedID      uint64
}

func (c change) incoming() string { return c.Token + ".new" }
func (c change) backup() string   { return c.Token + ".old" }

func load(root *os.File) (state, error) {
	f, err := at(root, "ownership.json", read, false)
	if errors.Is(err, fs.ErrNotExist) {
		return state{Owned: inventory{}}, nil
	}
	if err != nil {
		return state{}, err
	}
	defer f.Close()
	var s state
	decoder := json.NewDecoder(f)
	decoder.DisallowUnknownFields()
	if decoder.Decode(&s) != nil || decoder.Decode(new(any)) != io.EOF || s.Owned == nil {
		return state{}, errPending
	}
	for _, c := range s.Pending {
		if !valid(c.Name) || len(c.Token) < 26 || strings.Trim(c.Token, "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567") != "" {
			return state{}, errPending
		}
	}
	return s, nil
}

func (t *Tree) save(s state) error {
	f, err := os.CreateTemp(t.base, ".ownership-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(s)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(t.base, "ownership.json"))
}

func fileID(f *os.File) (uint64, error) {
	var info windows.ByHandleFileInformation
	err := windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &info)
	runtime.KeepAlive(f)
	return uint64(info.FileIndexHigh)<<32 | uint64(info.FileIndexLow), err
}

// Flush incoming files outside the execution copy. A torn payload cannot
// affect even the first source in a multi-file change.
func (t *Tree) prepare(changes []change, payload map[string][]byte) (err error) {
	defer func() {
		if err != nil {
			t.cleanup(changes)
		}
	}()
	for i := range changes {
		c := &changes[i]
		c.Token = rand.Text()
		if !c.After.Present {
			continue
		}
		f, err := os.OpenFile(filepath.Join(t.base, c.incoming()), os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
		if err != nil {
			c.Token = ""
			return err
		}
		_, err = f.Write(payload[c.Name])
		if err == nil {
			_, err = f.Seek(0, io.SeekStart)
		}
		if err == nil {
			var sum digest
			sum, err = hash(f)
			if err == nil && sum != c.After.Digest {
				err = errIncomplete
			}
		}
		if err == nil {
			c.StagedID, err = fileID(f)
			if err == nil && c.StagedID == 0 {
				err = errPath
			}
		}
		if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
			return err
		}
	}
	return nil
}

func (t *Tree) cleanup(changes []change) {
	for _, c := range changes {
		if c.Token != "" {
			os.Remove(filepath.Join(t.base, c.incoming()))
			os.Remove(filepath.Join(t.base, c.backup()))
		}
	}
}

func apply(root *os.File, changes []change) error {
	for _, c := range changes {
		name := workPath(c.Name)
		if c.Before.Present {
			if err := relocate(root, name, c.backup(), c.Before.Digest, 0); err != nil {
				return err
			}
		}
		if c.After.Present {
			if err := relocate(root, c.incoming(), name, c.After.Digest, c.StagedID); err != nil {
				return err
			}
		}
	}
	return nil
}

func (t *Tree) rollback(root *os.File, s state) error {
	for _, c := range s.Pending {
		name := workPath(c.Name)
		if c.After.Present {
			_, err := os.Lstat(filepath.Join(t.base, c.incoming()))
			if errors.Is(err, fs.ErrNotExist) {
				if err := relocate(root, name, c.incoming(), c.After.Digest, c.StagedID); err != nil {
					return err
				}
			} else if err != nil {
				return err
			}
		}
		if c.Before.Present {
			_, err := os.Lstat(filepath.Join(t.base, c.backup()))
			if err == nil {
				if err := relocate(root, c.backup(), name, c.Before.Digest, 0); err != nil {
					return err
				}
			} else if !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
	}
	if err := t.save(state{Owned: s.Owned}); err != nil {
		return err
	}
	t.cleanup(s.Pending)
	return nil
}

// Move the checked handle, with ReplaceIfExists disabled. A competing
// Windows write or newly created destination must stop the update.
func relocate(root *os.File, src, dst string, want digest, id uint64) error {
	f, err := at(root, src, move, false)
	if err != nil {
		return err
	}
	defer f.Close()
	if id != 0 {
		got, err := fileID(f)
		if err != nil || got != id {
			return errStale
		}
	}
	got, err := hash(f)
	if err != nil {
		return err
	}
	if got != want {
		return errStale
	}
	parent := root
	if dir := path.Dir(dst); dir != "." {
		for p := range strings.SplitSeq(dir, "/") {
			next, err := at(parent, p, directory, true)
			if err != nil {
				return err
			}
			defer next.Close()
			parent = next
		}
	}
	name, err := windows.UTF16FromString(path.Base(dst))
	if err != nil || len(name) > 256 {
		return errPath
	}
	// FILE_RENAME_INFORMATION contains a byte count and a UTF-16 leaf.
	var info struct {
		Flags  uint32
		Parent windows.Handle
		Length uint32
		Name   [256]uint16
	}
	info.Parent = windows.Handle(parent.Fd())
	info.Length = uint32(2 * (len(name) - 1))
	copy(info.Name[:], name)
	err = windows.NtSetInformationFile(windows.Handle(f.Fd()), &windows.IO_STATUS_BLOCK{}, (*byte)(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)), windows.FileRenameInformation)
	runtime.KeepAlive(parent)
	return err
}
