package tree

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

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
	sizes          map[string]int64
	ledger         []byte
	source         *Tree
	guard          *os.File
	live           bool
	changes        []string // only these managed paths were observed; never use as a full inventory
}

func describe(name string, d digest, size int64) ws.File {
	return ws.File{Path: name, SHA256: hex.EncodeToString(d[:]), Size: size}
}

// Observe requires the workspace lock or a writer reservation for a
// replacement. Only an exclusive owner may recover an interrupted move.
func (t *Tree) Observe(files []File, recoverPending bool) (*View, error) {
	return t.observe(files, recoverPending, false)
}

// ObserveLive requires a writer reservation for the running job. A retired
// journal already records the committed ownership. Its only remaining work
// is verified private backup cleanup, which may have hit a sharing violation.
func (t *Tree) ObserveLive(files []File) (*View, error) {
	return t.observe(files, false, true)
}

func (t *Tree) observe(files []File, recoverPending, live bool) (*View, error) {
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
		if !recoverPending && !(live && s.Phase == "retired") {
			return nil, errPending
		}
		// For retired records rollback only validates IDs and calls
		// finishCleanup. It never moves files in the execution copy.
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
	view := &View{source: t, owned: s.Owned, current: make(inventory, len(s.Owned)), live: live}
	if len(s.Owned) != 0 {
		view.Owned = make([]ws.File, 0, len(s.Owned))
	}
	for name, got := range scanFiles(root, names, live, true) {
		if got.err != nil {
			return nil, got.err
		}
		var current ws.File
		if got.Present {
			if view.Current == nil {
				view.Current = make([]ws.File, 0, len(names))
			}
			current = describe(name, got.Digest, got.size)
			view.Current = append(view.Current, current)
			view.current[name] = got.Digest
		}
		if d, ok := s.Owned[name]; ok {
			n, known := s.Sizes[name]
			if !known {
				if s.Owned.version(name) != got.version {
					return nil, errStale
				}
				n = got.size
			}
			if got.Present && d == got.Digest && n == got.size {
				view.Owned = append(view.Owned, current)
			} else {
				view.Owned = append(view.Owned, describe(name, d, n))
			}
		}
	}
	return view, nil
}

func (s state) matches(base []ws.File) bool {
	if len(s.Pending) != 0 || len(s.Owned) != len(base) || len(s.Sizes) != len(base) {
		return false
	}
	for _, f := range base {
		d, owned := s.Owned[f.Path]
		size, known := s.Sizes[f.Path]
		if !owned || !known || f.Size != size || f.SHA256 != hex.EncodeToString(d[:]) {
			return false
		}
	}
	return true
}

// Scoped updates already know the exact expected ownership state. Compare
// the entire file against the writer's deterministic JSON instead of
// decoding tens of thousands of byte arrays at every boundary. Only
// the expected bytes live for one lease. Always open a new validated
// handle. An older encoding or a pending record requires full inspection.
func (s state) encoded() []byte {
	var b bytes.Buffer
	if err := json.NewEncoder(&b).Encode(s); err != nil {
		return nil
	}
	return b.Bytes()
}

func sameLedger(root *os.File, expected []byte) bool {
	var size int64
	f, err := atSize(root, "ownership.json", read, false, &size)
	if err != nil {
		return false
	}
	defer f.Close()
	if len(expected) == 0 || size != int64(len(expected)) {
		return false
	}
	buf := scratch.Get().(*copyBuffer)
	defer buf.release()
	for len(expected) > 0 {
		n := min(len(expected), len(buf))
		if _, err := io.ReadFull(f, buf[:n]); err != nil || !bytes.Equal(buf[:n], expected[:n]) {
			return false
		}
		expected = expected[n:]
	}
	_, err = f.Read(buf[:1])
	return err == io.EOF
}

// ObserveChanges checks the entire ownership record against the accepted
// input and reads just the replacement preimages. A discrepancy asks the
// caller for a full scan so an ordinary conflict can be reported.
func (t *Tree) ObserveChanges(base, updates []ws.File) *View {
	root, err := t.root()
	if err != nil {
		return nil
	}
	defer root.Close()
	if len(updates) == 0 {
		return nil
	}
	s := state{Owned: make(inventory, len(base)), Sizes: make(map[string]int64, len(base))}
	for _, f := range base {
		var d digest
		if len(f.SHA256) != 64 || f.Size < 0 {
			return nil
		}
		if _, err := hex.Decode(d[:], []byte(f.SHA256)); err != nil || hex.EncodeToString(d[:]) != f.SHA256 {
			return nil
		}
		s.Owned[f.Path] = d
		s.Sizes[f.Path] = f.Size
	}
	ledger := s.encoded()
	if len(s.Owned) != len(base) || !sameLedger(root, ledger) {
		return nil
	}
	v := &View{source: t, live: true, owned: s.Owned, sizes: s.Sizes, ledger: ledger, current: make(inventory, len(updates)), changes: make([]string, 0, len(updates))}
	for _, f := range updates {
		if !unambiguous(f.Path) || !s.Owned.version(f.Path).Present {
			return nil
		}
		v.changes = append(v.changes, f.Path)
	}
	for name, got := range scanFiles(root, v.changes, true, true) {
		if got.err != nil || got.version != s.Owned.version(name) || got.size != s.Sizes[name] {
			return nil
		}
		v.current[name] = got.Digest
		v.Current = append(v.Current, describe(name, got.Digest, got.size))
	}
	return v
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

// Has checks the exact fingerprint in the path-sorted inventory.
func (v *View) Has(file ws.File) bool {
	i, ok := slices.BinarySearchFunc(v.Current, file.Path, func(f ws.File, path string) int { return strings.Compare(f.Path, path) })
	return ok && v.Current[i] == file
}

// ReleaseReads drops only the metadata pin. The lease serializes all view
// operations and must release them before a mutation or handoff.
func (v *View) ReleaseReads() error {
	if v == nil || v.guard == nil {
		return nil
	}
	err := v.guard.Close()
	v.guard = nil
	return err
}

// OpenRead hands the caller the same non-writable, non-renamable handle
// used to determine the fingerprint. The slot owner must close it.
// For reviewed paths, validate the journal once and pin its identity and
// contents with FILE_SHARE_READ across the readback pass. An absent journal
// cannot be pinned, so recheck absence each time. Standalone pulls always
// check the current journal. File bytes are never cached.
func (t *Tree) OpenRead(name string, view *View) (io.ReadCloser, ws.File, error) {
	if !valid(name) {
		return nil, ws.File{}, errPath
	}
	if view != nil && (view.source != t || !view.current.version(name).Present) {
		return nil, ws.File{}, errStale
	}
	root, err := t.root()
	if err != nil {
		return nil, ws.File{}, err
	}
	defer root.Close()
	if err := view.checkRead(root); err != nil {
		return nil, ws.File{}, err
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

func (v *View) checkRead(root *os.File) error {
	// Open by the trusted root every time. A pin must not hide a replaced
	// ancestor, link, stream, path alias, or a previously absent journal.
	f, err := at(root, "ownership.json", read, false)
	if errors.Is(err, os.ErrNotExist) {
		if v != nil && (v.guard != nil || len(v.owned) != 0) {
			return errStale
		}
		return nil
	}
	if err != nil {
		return err
	}
	defer func() {
		if f != nil {
			f.Close()
		}
	}()
	if v != nil && v.guard != nil {
		original, e := v.guard.Stat()
		current, err := f.Stat()
		if e != nil || err != nil || !os.SameFile(original, current) {
			return errStale
		}
		return nil
	}
	s, err := loadJournal(f)
	if err != nil || len(s.Pending) != 0 {
		return errPending
	}
	if v != nil {
		if !maps.Equal(v.owned, s.Owned) {
			return errStale
		}
		v.guard = f
		f = nil
	}
	return nil
}

// Match binds a staged transaction to a reviewed view. Verify that every
// approval corresponds to one exact conflict before checking the live tree.
// Only with adopt can an approval also cover a file that was never sent here.
func (tr *Transfer) Match(view *View, useMac []string, adopt bool) ([]Conflict, error) {
	desired, _, paths, err := manifest(tr.files, view.owned)
	if err != nil {
		return nil, err
	}
	if view.changes != nil {
		// A partial observation cannot authorize adoption, removal, extra
		// paths or any conflict resolution. Only reviewed names may differ.
		if len(useMac) != 0 || len(desired) != len(view.owned) || len(desired) != len(paths) || len(tr.staged) != len(view.changes) {
			return nil, errStale
		}
		for name, d := range desired {
			_, observed := view.current[name]
			_, staged := tr.staged[name]
			if observed != staged || observed != (d != view.owned[name]) {
				return nil, errStale
			}
		}
		tr.before = view
		return nil, nil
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
			if !owned.Present && !adopt || !choices[name] {
				return nil, &c
			}
			approved = append(approved, c)
		}
	}
	if len(approved) != len(choices) {
		return nil, errStale
	}
	tr.before, tr.adopt = view, adopt
	return approved, nil
}
