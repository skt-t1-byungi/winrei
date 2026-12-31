package workspace

import (
	"errors"
	"os"
	"path"
	"syscall"
)

var errNotRegular = errors.New("not a regular source file")

// WalkDir already observed this entry as a directory or regular file.
// A type change during a save invalidates the walk. Other failures stay fatal.
func sourceReadError(err error) error {
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) || errors.Is(err, errNotRegular) {
		return ErrSourceChanged
	}
	return err
}

// Each scan worker may retain one parent handle. Opening the same parent
// for every Lstat and Open dominates large projects on macOS. Still reopen,
// identify and hash every file. No data or handle survives this scan.
type scanDir struct {
	root *os.Root
	dir  *os.Root
	name string
}

func (s *scanDir) selectFile(name string) (*os.Root, string, error) {
	parent := path.Dir(name)
	if parent != s.name {
		if err := s.finish(); err != nil {
			return nil, "", err
		}
		if parent == "." {
			return s.root, name, nil
		}
		d, err := s.root.OpenRoot(parent)
		if err != nil {
			// OpenRoot can return an opaque error for a final component
			// that is no longer a directory. Confirm without parsing text.
			if info, statErr := s.root.Lstat(parent); statErr == nil && !info.IsDir() {
				return nil, "", ErrSourceChanged
			}
			return nil, "", err
		}
		s.dir, s.name = d, parent
	}
	return s.dir, path.Base(name), nil
}

// A detached directory handle can still return a valid file. Never accept
// its results if the visible path was replaced, removed or became a link.
func (s *scanDir) finish() error {
	if s.dir == nil {
		return nil
	}
	d, name := s.dir, s.name
	s.dir, s.name = nil, ""
	opened, err := d.Stat(".")
	current, lookup := s.root.Lstat(name)
	closeErr := d.Close()
	if err != nil || lookup != nil || !current.IsDir() || !os.SameFile(opened, current) {
		return errors.Join(ErrSourceChanged, closeErr)
	}
	return closeErr
}
