package tree

import (
	"crypto/sha256"
	"errors"
	"io"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"sync"

	"golang.org/x/text/unicode/norm"
)

// File is one entry of the complete, selected local input. Data == nil asks
// to reuse matching managed bytes. An empty payload must be non-nil.
type File struct {
	Name   string
	Digest [32]byte
	Data   []byte
}

type digest = [32]byte
type inventory map[string]digest

type version struct {
	Digest  digest
	Present bool
}

func (m inventory) version(name string) version {
	d, ok := m[name]
	return version{d, ok}
}

var (
	errIncomplete = errors.New("incomplete workspace input")
	errStale      = errors.New("workspace changed since review")
	errPending    = errors.New("incomplete workspace update; reconcile before launching")
)

// Conflict identifies versions a user may compare or recover via Read.
// Use the exact conflict when explicitly choosing the version in the request.
// It may be the one that is already here. A file that was never sent here
// also needs Match with adopt, even if its bytes are the same.
type Conflict struct {
	Name                      string
	base, reviewedPath        string
	owned, current, requested version
}

// Converged means a managed path already has the proposed content. A
// live update can record that agreement without replacing a PC edit.
func (c Conflict) Converged() bool {
	return c.owned.Present && c.current == c.requested
}

func (c *Conflict) Error() string {
	if !c.owned.Present {
		return "Windows-only file in the way; move it before syncing"
	}
	return "Windows source changed; review or recover the Windows version"
}

// Reuse one bounded scratch buffer across staging and each independent
// verification pass. Never return project bytes to the pool.
type copyBuffer [64 << 10]byte

var scratch = sync.Pool{New: func() any { return new(copyBuffer) }}

func (buf *copyBuffer) release() {
	clear(buf[:])
	scratch.Put(buf)
}

func copyBytes(dst io.Writer, src io.Reader) (int64, error) {
	buf := scratch.Get().(*copyBuffer)
	defer buf.release()
	return io.CopyBuffer(dst, src, buf[:])
}

func hash(f *os.File) (digest, int64, error) {
	h := sha256.New()
	// Hide File.WriteTo to keep it from bypassing the shared buffer.
	n, err := copyBytes(h, struct{ io.Reader }{f})
	return digest(h.Sum(nil)), n, err
}

// Include previously owned names to catch case-only renames and transitions
// between files and directories. Check all prefixes before moving anything.
func manifest(files []File, owned inventory) (inventory, map[string][]byte, []string, error) {
	desired, payload := make(inventory, len(files)), map[string][]byte{}
	for _, f := range files {
		if _, ok := desired[f.Name]; ok {
			return nil, nil, nil, errPath
		}
		if f.Data != nil {
			if sha256.Sum256(f.Data) != f.Digest {
				return nil, nil, nil, errIncomplete
			}
			payload[f.Name] = f.Data
		}
		desired[f.Name] = f.Digest
	}
	names := desired
	if len(owned) != 0 {
		names = maps.Clone(owned)
		maps.Copy(names, desired)
	}
	seen := make(map[string]string, len(names))
	for name := range names {
		if !valid(name) {
			return nil, nil, nil, errPath
		}
		for p := name; p != "."; p = path.Dir(p) {
			key := strings.ToUpper(norm.NFC.String(p))
			if prev, ok := seen[key]; ok && prev != p {
				return nil, nil, nil, errPath
			}
			if _, file := names[p]; p != name && file {
				return nil, nil, nil, errPath
			}
			seen[key] = p
		}
	}
	return desired, payload, slices.Sorted(maps.Keys(names)), nil
}

// CheckManifest validates Windows names, collisions and supplied bytes before
// any side effects. Reused files still require a workspace check at admission.
func CheckManifest(files []File) error {
	_, _, _, err := manifest(files, inventory{})
	return err
}

// Resolve rechecks ownership and applies only complete, reviewed changes. It
// refuses stale choices and accepts no input until the final contents have been
// read back. The caller keeps the lease through process launch and completion.
func (tr *Transfer) Resolve(approved ...Conflict) error {
	return tr.resolve(false, func(op func() error) error { return op() }, approved...)
}

// ResolveAdmitted keeps the workspace lease and recovery journal across
// batches. Recheck the same grant before each set of moves and before
// publishing ownership. Private cleanup and rollback need no new access.
func (tr *Transfer) ResolveAdmitted(admit func(func() error) error, approved ...Conflict) error {
	if admit == nil {
		return errIncomplete
	}
	return tr.resolve(false, admit, approved...)
}

// PinReplacement tests a proposed replacement against the live workspace
// without recovery or writes. It keeps every verified staged file protected
// against writers and renames through the graceful close request. Release these
// handles before Resolve or Close. Always repeat verification under the new
// launch lease.
func (tr *Transfer) PinReplacement(approved ...Conflict) (func(), error) {
	if err := tr.resolve(true, nil, approved...); err != nil {
		return nil, err
	}
	root, err := tr.tree.root()
	if err != nil {
		return nil, err
	}
	held := []*os.File{root}
	release := func() {
		for _, f := range held {
			f.Close()
		}
	}
	for _, c := range tr.staged {
		if c.pin != nil {
			if _, err = c.pin.Seek(0, io.SeekStart); err == nil {
				err = verifySource(c.pin, c.After.Digest, c.StagedID)
			}
			if err != nil {
				release()
				return nil, err
			}
			continue
		}
		f, err := at(root, c.incoming(), move, false)
		if err != nil {
			release()
			return nil, err
		}
		held = append(held, f)
		if err = verifySource(f, c.After.Digest, c.StagedID); err != nil {
			release()
			return nil, err
		}
	}
	return release, nil
}

func (tr *Transfer) resolve(check bool, admit func(func() error) error, approved ...Conflict) error {
	t := tr.tree
	if t == nil {
		return errIncomplete
	}
	root, err := t.root()
	if err != nil {
		return err
	}
	defer root.Close()
	var s state
	if v := tr.before; v != nil && v.changes != nil {
		if v.source != t || !sameLedger(root, v.ledger) {
			return errStale
		}
		s = state{Owned: v.owned, Sizes: v.sizes}
	} else if s, err = load(root); err != nil {
		return err
	}
	if len(s.Pending) > 0 {
		if check || tr.before != nil {
			return errPending
		}
		if err := t.rollback(root, s); err != nil {
			return errors.Join(errPending, err)
		}
		s.Pending = nil
		s.Phase = ""
	}
	desired, payload, paths, err := manifest(tr.files, s.Owned)
	if err != nil {
		return err
	}
	if tr.before != nil && !maps.Equal(tr.before.owned, s.Owned) {
		return errStale
	}
	if tr.before != nil && tr.before.changes != nil {
		// Match proved that every other desired version equals ownership.
		paths = tr.before.changes
	}
	approvals := map[Conflict]bool{}
	for _, c := range approved {
		approvals[c] = true
	}
	changes := []change{}
	consumed := 0
	live := tr.before != nil && tr.before.live
	for name, got := range scanFiles(root, paths, live, live) {
		if got.err != nil {
			return got.err
		}
		current, size := got.version, got.size
		if tr.before != nil && tr.before.current.version(name) != current {
			return errStale
		}
		owned, want := s.Owned.version(name), desired.version(name)
		if owned != current && (want.Present || current.Present) {
			c := Conflict{name, t.base, name, owned, current, want}
			if !owned.Present && !tr.adopt || !approvals[c] {
				return &c
			}
			consumed++
		}
		// A false size on a reused file must fail before any sibling is moved.
		if current == want && want.Present && tr.sizes != nil && size != tr.sizes[name] {
			return errIncomplete
		}
		if current != want {
			if check && current.Present {
				// Test the same NTFS permissions and stream constraints as relocation
				// while the old job is still running. The later commit checks again.
				f, err := at(root, workPath(name), move, false)
				if err != nil {
					return err
				}
				if err = f.Close(); err != nil {
					return err
				}
			}
			if want.Present && payload[name] == nil && tr.staged[name].Token == "" {
				return errIncomplete
			}
			changes = append(changes, change{Name: name, Before: current, After: want})
		}
	}
	if consumed != len(approved) {
		return errStale
	}
	if check || (len(changes) == 0 && maps.Equal(s.Owned, desired)) {
		return nil
	}
	if err = t.prepare(changes, payload, tr.staged); err != nil {
		return err
	}
	s.Pending = changes
	if tr.before != nil && len(changes) != 0 {
		s.Phase = "apply"
	}
	if slices.ContainsFunc(changes, func(c change) bool { return c.pin != nil }) {
		s.Phase = "incoming"
	}
	if err = t.save(s); err != nil {
		return errors.Join(err, t.cleanupStaged(changes))
	}
	if s.Phase == "incoming" {
		if err = publishStages(changes); err != nil {
			return errors.Join(err, t.rollback(root, s))
		}
		s.Phase = "apply"
		if err = t.save(s); err != nil {
			s.Phase = "incoming"
			return errors.Join(err, t.rollback(root, s))
		}
	}
	// Never hold the service ledger for the entire upload or for the
	// subsequent full readback. A rejected batch rolls back prior moves.
	for batch := range slices.Chunk(changes, 32) {
		if err = applyBatch(root, batch, admit); err != nil {
			return errors.Join(err, t.rollback(root, s))
		}
	}
	committed := state{Owned: desired, Sizes: tr.sizes}
	if tr.before != nil && slices.ContainsFunc(changes, func(c change) bool { return c.Before.Present }) {
		committed.Pending, committed.Phase = changes, "retired"
	}
	// Leave can fail after the save succeeded. Never roll back a durable
	// commit just because the service acknowledgement was lost.
	saved := false
	err = verifyPublication(root, paths, changes, desired, live, func() error {
		return admit(func() error {
			saveErr := t.saveChecked(committed, func() error {
				// Absence cannot be pinned. Recheck deleted paths after
				// waiting for authorization and before retiring ownership.
				for _, c := range changes {
					if c.After.Present {
						continue
					}
					f, e := at(root, workPath(c.Name), read, false)
					if e == nil {
						f.Close()
						return errStale
					}
					if !errors.Is(e, os.ErrNotExist) {
						return e
					}
				}
				return nil
			})
			saved = saveErr == nil
			return saveErr
		})
	})
	if !saved {
		return errors.Join(err, t.rollback(root, s))
	}
	if committed.Phase != "" {
		return errors.Join(err, t.finishCleanup(root, committed))
	}
	return errors.Join(err, t.cleanupRetired(changes))
}

// Hold the installed files without write or delete sharing through
// ownership publication. Keep the readback outside service admission
// and release all pins before any rollback attempts to move the files.
func verifyPublication(root *os.File, paths []string, changes []change, desired inventory, live bool, publish func() error) error {
	var held []*os.File
	defer func() {
		for _, f := range held {
			f.Close()
		}
	}()
	for _, c := range changes {
		if !c.After.Present {
			continue
		}
		f, err := at(root, workPath(c.Name), read, false)
		if err != nil {
			return err
		}
		held = append(held, f)
		if id, err := fileID(f); err != nil || id != c.StagedID {
			return errStale
		}
	}
	for name, got := range scanFiles(root, paths, live, live) {
		if got.err != nil {
			return got.err
		}
		if got.version != desired.version(name) {
			return errStale
		}
	}
	return publish()
}
