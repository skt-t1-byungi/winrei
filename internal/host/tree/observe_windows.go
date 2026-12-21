package tree

import (
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/host/local"
	ws "github.com/skt-t1-byungi/winrei/internal/workspace"
)

var ErrLimit = errors.New("workspace exceeds v1 limits")

// View records the versions reviewed by one lease, including absences.
// The exported lists are only for reporting. Approval uses private copies.
type View struct {
	Owned, Current []ws.File
	owned, current inventory
}

func describe(name string, d digest, size int64) ws.File {
	return ws.File{Path: name, SHA256: hex.EncodeToString(d[:]), Size: size}
}

// Observe must run under the workspace lock, or a writer reservation for
// replacement. A reservation must never repair or modify a live workspace.
func (t *Tree) Observe(files []File, recoverPending bool) (*View, error) {
	root, err := t.root()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	s, err := load(root)
	if err != nil {
		return nil, err
	}
	if len(s.Pending) > 0 {
		if !recoverPending {
			return nil, errPending
		}
		if err := t.rollback(root, s); err != nil {
			return nil, err
		}
	}
	_, _, names, err := manifest(files, s.Owned)
	if err != nil {
		return nil, err
	}
	if len(names) > v1.MaxFiles {
		return nil, ErrLimit
	}
	// Legacy ownership files stored only digests. Recover a missing size
	// from the last accepted manifest only for the exact same version.
	if s.Sizes == nil && len(s.Owned) > 0 {
		var accepted []ws.File
		if local.Read(filepath.Join(t.base, "accepted.dat"), &accepted) == nil {
			s.Sizes = make(map[string]int64, len(accepted))
			for _, f := range accepted {
				if d, ok := s.Owned[f.Path]; ok && f.SHA256 == hex.EncodeToString(d[:]) {
					s.Sizes[f.Path] = f.Size
				}
			}
		}
	}
	view := &View{owned: s.Owned, current: inventory{}}
	var total int64
	for _, name := range names {
		f, err := at(root, workPath(name), read, false)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		var size int64
		if f != nil {
			d, n, err := fingerprint(f, v1.MaxInputSize-total)
			f.Close()
			if err != nil {
				return nil, err
			}
			view.Current = append(view.Current, describe(name, d, n))
			size = n
			total += n
			view.current[name] = d
		}
		if d, ok := s.Owned[name]; ok {
			n, known := s.Sizes[name]
			if !known {
				if s.Owned.version(name) != view.current.version(name) {
					return nil, errStale
				}
				n = size
			}
			view.Owned = append(view.Owned, describe(name, d, n))
		}
	}
	return view, nil
}

func fingerprint(f *os.File, remaining int64) (digest, int64, error) {
	info, err := f.Stat()
	if err != nil {
		return digest{}, 0, err
	}
	if info.Size() > v1.MaxFileSize || info.Size() > remaining {
		return digest{}, 0, ErrLimit
	}
	return hash(f)
}

// OpenRead hands the caller the same non-writable, non-renamable handle
// used to determine the fingerprint. The slot owner must close it.
func (t *Tree) OpenRead(name string) (io.ReadCloser, ws.File, error) {
	if !valid(name) {
		return nil, ws.File{}, errPath
	}
	root, err := t.root()
	if err != nil {
		return nil, ws.File{}, err
	}
	defer root.Close()
	s, err := load(root)
	if err != nil || len(s.Pending) != 0 {
		return nil, ws.File{}, errPending
	}
	f, err := at(root, workPath(name), read, false)
	if err != nil {
		return nil, ws.File{}, err
	}
	d, n, err := fingerprint(f, v1.MaxFileSize)
	if err == nil {
		_, err = f.Seek(0, io.SeekStart)
	}
	if err != nil {
		f.Close()
		return nil, ws.File{}, err
	}
	return f, describe(name, d, n), nil
}

// Match binds a staged transaction to a reviewed view. Verify that every
// approval corresponds to one exact conflict before checking the live tree.
func (tr *Transfer) Match(view *View, useMac []string) ([]Conflict, error) {
	desired, _, paths, err := manifest(tr.files, view.owned)
	if err != nil {
		return nil, err
	}
	choices := map[string]bool{}
	for _, name := range useMac {
		choices[name] = true
	}
	if len(choices) != len(useMac) {
		return nil, errStale
	}
	var approved []Conflict
	for _, name := range paths {
		owned, current, want := view.owned.version(name), view.current.version(name), desired.version(name)
		if owned != current && (want.Present || current.Present) {
			c := Conflict{name, tr.tree.base, name, owned, current, want}
			if !owned.Present || !choices[name] {
				return nil, &c
			}
			approved = append(approved, c)
		}
	}
	if len(approved) != len(choices) {
		return nil, errStale
	}
	tr.before = view
	return approved, nil
}
