package tree

import (
	"maps"
	"os"
)

// Pin verifies the exact committed source set without applying edits or
// recovering an interrupted sync. Keep all read handles until CreateProcess
// returns to exclude changes between verification and launch.
func (t *Tree) Pin(files []File, sizes map[string]int64) (release func(), err error) {
	return t.pin(files, sizes, nil)
}

// PinChanges checks the complete committed ledger, then holds and hashes
// just the updated paths. It cannot be used to authorize a launch.
func (t *Tree) PinChanges(v *View, files []File, sizes map[string]int64) (func(), error) {
	if v == nil || v.source != t || len(v.changes) == 0 {
		return nil, errStale
	}
	return t.pin(files, sizes, v.changes)
}

func (t *Tree) pin(files []File, sizes map[string]int64, changed []string) (release func(), err error) {
	root, err := t.root()
	if err != nil {
		return nil, err
	}
	held := []*os.File{root}
	closeAll := func() {
		for _, f := range held {
			f.Close()
		}
	}
	defer func() {
		if err != nil {
			closeAll()
		}
	}()
	var s state
	if changed == nil {
		s, err = load(root)
		if err != nil {
			return nil, err
		}
		if len(s.Pending) > 0 {
			return nil, errPending
		}
	}
	desired, _, names, err := manifest(files, s.Owned)
	if err != nil {
		return nil, err
	}
	if changed != nil {
		expected := state{Owned: desired, Sizes: sizes}
		if !sameLedger(root, expected.encoded()) {
			return nil, errStale
		}
		names = changed
	} else if !maps.Equal(desired, s.Owned) {
		return nil, errStale
	}
	for _, name := range names {
		f, err := at(root, workPath(name), read, false)
		if err != nil {
			return nil, err
		}
		held = append(held, f)
		got, n, err := hash(f)
		if err != nil || got != desired[name] {
			return nil, errStale
		}
		if size, ok := sizes[name]; !ok || n != size {
			return nil, errIncomplete
		}
	}
	return closeAll, nil
}
