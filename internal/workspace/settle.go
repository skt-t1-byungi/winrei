package workspace

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Choice says which version of a reviewed conflict stays on both sides.
type Choice struct {
	Conflict
	UsePC bool
}

func (c Choice) want() *File {
	if c.UsePC {
		return c.Windows
	}
	return c.Mac
}

var (
	// ErrIncomplete is an ErrConflictChanged about a file without a choice.
	ErrIncomplete = fmt.Errorf("more files changed on the PC: %w", ErrConflictChanged)
	ErrNotApplied = errors.New("the PC did not apply the change; one of the files may be open or read-only there")
	// ErrUnconfirmed leaves the PC versions on the Mac, since the PC may have
	// recorded them as agreed. What they replaced is in the Trash.
	ErrUnconfirmed = errors.New("the PC did not confirm the change")
)

// Refused names a file that WinRei leaves out on this Mac, so that a version
// from the PC could never be sent back.
type Refused struct{ Path, Reason string }

func (e Refused) Error() string {
	return fmt.Sprintf("WinRei does not send %q from this Mac: %s", e.Path, e.Reason)
}

// NotRestored lists the Mac files that keep a change which was given up.
type NotRestored struct {
	Paths []string
	Err   error
}

func (e NotRestored) Unwrap() error { return e.Err }
func (e NotRestored) Error() string {
	return fmt.Sprintf("%v; could not undo the change on this Mac for %s, the previous versions are in the Trash", e.Err, strings.Join(e.Paths, ", "))
}

// Settle makes both sides equal for every choice, or changes neither. It gives
// trash one folder with every version that is about to disappear, and replaces
// nothing if that fails. No command is launched and no other file is sent.
func Settle(ctx context.Context, opts Options, peer Peer, choices []Choice, trash func(dir string) error) error {
	dir, err := os.MkdirTemp("", "winrei-settle-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	settled := false
	err = withLease(ctx, opts, peer, func(root *os.Root, lease Lease, m Manifest) error {
		s := &settlement{
			opts: opts, workspace: m.WorkspaceID, root: root, dir: dir, choices: choices,
			modes: make([]fs.FileMode, len(choices)), temps: make([]string, len(choices)),
		}
		defer s.discard()
		changes, err := s.propose(ctx, lease, m)
		if err != nil {
			return err
		}
		lost, err := s.collect(ctx, lease)
		if err != nil {
			return err
		}
		for _, f := range changes.Send {
			if err := stage(ctx, root, lease, f, nil, opts.CheckAccess, nil); errors.Is(err, ErrSourceChanged) {
				return ErrConflictChanged
			} else if err != nil {
				return err
			}
		}
		if err := s.prepare(ctx); err != nil {
			return err
		}
		if err := opts.checkAccess(); err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if lost != "" {
			if err := trash(lost); err != nil {
				return err
			}
		}
		// From here on, finish or undo even if the caller gives up.
		ctx := context.WithoutCancel(ctx)
		if err := s.replace(ctx); err != nil {
			return s.undo(ctx, err)
		}
		if err := s.commit(ctx, peer, lease, changes); err != nil {
			return err
		}
		settled = true
		return nil
	})
	if settled {
		return nil // whatever happened to the lease afterwards
	}
	return err
}

type settlement struct {
	opts      Options
	workspace string
	root      *os.Root
	dir       string // private copies
	choices   []Choice
	modes     []fs.FileMode // of the replaced Mac files
	temps     []string      // new versions next to the Mac files
	replaced  []int
}

func (s *settlement) copyOf(version string, i int) string {
	return filepath.Join(s.dir, version, strconv.Itoa(i))
}

// writes reports whether the choice changes the file on the Mac.
func (c Choice) writes() bool { return c.UsePC && !same(c.Mac, c.Windows) }

// propose verifies every version and asks the PC to prepare exactly the
// agreed result. Files without a choice keep the version last agreed.
func (s *settlement) propose(ctx context.Context, lease Lease, m Manifest) (ChangeSet, error) {
	sent := Index(m.Files)
	var unsent []File
	for _, c := range s.choices {
		if c.Owned == nil && c.Mac != nil {
			unsent = append(unsent, *c.Mac)
		}
		// A file that is left out looks like a deleted one. Never replace it.
		if _, ok := sent[c.Path]; ok || c.Mac == nil && !c.writes() {
			continue
		}
		if _, err := s.root.Lstat(c.Path); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if reason := excluded(m, c.Path); reason != "" {
			return ChangeSet{}, Refused{c.Path, reason}
		}
		return ChangeSet{}, ErrConflictChanged // e.g. a folder took its place
	}
	inv, err := lease.Inspect(ctx, unsent)
	if err != nil {
		return ChangeSet{}, err
	}
	changes, err := agree(m, inv, s.choices)
	if err != nil {
		return ChangeSet{}, err
	}
	changes.Before, err = lease.Inspect(ctx, changes.Files)
	if err != nil {
		return ChangeSet{}, err
	}
	if !maps.Equal(changes.Before.Owned, inv.Owned) || !maps.Equal(changes.Before.Current, inv.Current) {
		return ChangeSet{}, ErrConflictChanged
	}
	return changes, nil
}

func excluded(m Manifest, name string) string {
	for _, x := range m.Excluded {
		if x.Path == name || strings.HasPrefix(name, x.Path+"/") {
			return x.Reason
		}
	}
	return ""
}

func agree(m Manifest, inv Inventory, choices []Choice) (ChangeSet, error) {
	var changes ChangeSet
	conflicts := make([]Conflict, len(choices))
	for i, c := range choices {
		conflicts[i] = c.Conflict
	}
	if err := unchanged(m, inv, conflicts); err != nil {
		return changes, err
	}
	want := map[string]File{}
	maps.Copy(want, inv.Owned)
	set := func(name string, f *File) {
		if f == nil {
			delete(want, name)
		} else {
			want[name] = *f
		}
	}
	chosen := map[string]bool{}
	for _, c := range choices {
		if chosen[c.Path] || same(c.Owned, c.Windows) {
			return changes, ErrConflictChanged
		}
		chosen[c.Path] = true
		set(c.Path, c.want())
	}
	mac := Index(m.Files)
	for name, owned := range inv.Owned {
		windows := optional(inv.Current, name)
		if chosen[name] || same(&owned, windows) {
			continue
		}
		// A run also accepts the same change on both sides without a question.
		if !same(optional(mac, name), windows) {
			return changes, ErrIncomplete
		}
		set(name, windows)
	}
	paths := maps.Clone(want)
	maps.Copy(paths, inv.Owned)
	for _, name := range slices.Sorted(maps.Keys(paths)) {
		next, owned, windows := optional(want, name), optional(inv.Owned, name), optional(inv.Current, name)
		if !same(owned, windows) && !(next == nil && windows == nil) {
			changes.UseMac = append(changes.UseMac, name)
		}
		if next == nil {
			changes.Delete = append(changes.Delete, name)
			continue
		}
		changes.Files = append(changes.Files, *next)
		if !same(next, windows) {
			changes.Send = append(changes.Send, *next)
		}
	}
	return changes, nil
}

// collect gets every version that the Mac needs. It returns the folder with
// those that are about to disappear, or "" if there are none.
func (s *settlement) collect(ctx context.Context, lease Lease) (string, error) {
	folder := filepath.Join(s.dir, "WinRei "+time.Now().Format("2006-01-02 15.04.05"))
	lost := ""
	for i, c := range s.choices {
		if same(c.Mac, c.Windows) {
			continue
		}
		if c.Windows != nil {
			name := s.copyOf("new", i)
			if !c.UsePC {
				name, lost = filepath.Join(folder, "PC", filepath.FromSlash(c.Path)), folder
			}
			if err := s.download(ctx, lease, c, name); err != nil {
				return "", err
			}
		}
		if c.UsePC && c.Mac != nil {
			lost = folder
			info, err := s.root.Lstat(c.Path)
			if err != nil {
				return "", err
			}
			s.modes[i] = info.Mode().Perm()
			name := filepath.Join(folder, "Mac", filepath.FromSlash(c.Path))
			if err := save(name, func(w io.Writer) error {
				got, err := fingerprint(ctx, s.root, c.Path, w, nil)
				if err == nil && got != *c.Mac {
					err = ErrConflictChanged
				}
				return err
			}); err != nil {
				return "", err
			}
			// macOS may not let WinRei read the Trash, so keep a way back here.
			old := s.copyOf("old", i)
			if err := errors.Join(os.Chmod(name, s.modes[i]), os.MkdirAll(filepath.Dir(old), 0700), os.Link(name, old)); err != nil {
				return "", err
			}
		}
	}
	return lost, nil
}

func (s *settlement) download(ctx context.Context, lease Lease, c Choice, name string) error {
	if err := s.opts.checkAccess(); err != nil {
		return err
	}
	h := sha256.New()
	var check detector
	if err := save(name, func(w io.Writer) error { return lease.Read(ctx, *c.Windows, io.MultiWriter(w, h, &check)) }); err != nil {
		return err
	}
	if fmt.Sprintf("%x", h.Sum(nil)) != c.Windows.SHA256 {
		return errors.New("a file from the PC failed verification")
	}
	switch {
	case !c.UsePC:
	case check.private:
		return Refused{c.Path, authentication}
	case check.sensitive && !slices.Contains(s.opts.Grants, Grant{s.workspace, c.Path}):
		return Refused{c.Path, sensitive}
	}
	return nil
}

// save writes a new private file and returns once it is on the disk.
func save(name string, write func(io.Writer) error) error {
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if err = write(f); err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}

// expect looks at a Mac file again. An editor may have saved it meanwhile.
func (s *settlement) expect(ctx context.Context, name string, want *File) error {
	for p := path.Dir(name); p != "."; p = path.Dir(p) {
		if info, err := s.root.Lstat(p); err == nil && !info.IsDir() {
			return ErrConflictChanged // e.g. a link to another folder
		}
	}
	var got *File
	if f, err := fingerprint(ctx, s.root, name, io.Discard, nil); err == nil {
		got = &f
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if !same(got, want) {
		return ErrConflictChanged
	}
	return nil
}

// place copies a version next to the file that it will replace.
func (s *settlement) place(version string, i int) error {
	name := s.choices[i].Path
	in, err := os.Open(s.copyOf(version, i))
	if err != nil {
		return err
	}
	defer in.Close()
	dir := path.Dir(name)
	if err := s.root.MkdirAll(dir, 0777); err != nil {
		return err
	}
	temp := path.Join(dir, tempPrefix+rand.Text())
	out, err := s.root.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0666)
	if err != nil {
		return err
	}
	s.temps[i] = temp
	_, err = io.Copy(out, in)
	if err == nil && s.modes[i] != 0 {
		err = out.Chmod(s.modes[i])
	}
	if err == nil {
		err = out.Sync()
	}
	return errors.Join(err, out.Close())
}

func (s *settlement) discard() {
	for _, temp := range s.temps {
		if temp != "" {
			s.root.Remove(temp)
		}
	}
}

// swap puts the placed version into effect, or removes the file.
func (s *settlement) swap(i int, version *File) error {
	name := s.choices[i].Path
	if version == nil {
		return s.root.Remove(name)
	}
	err := s.root.Rename(s.temps[i], name)
	if err == nil {
		s.temps[i] = ""
	}
	return err
}

func (s *settlement) prepare(ctx context.Context) error {
	for i, c := range s.choices {
		if !c.writes() {
			continue
		}
		if err := s.expect(ctx, c.Path, c.Mac); err != nil {
			return err
		}
		if c.Windows != nil {
			if err := s.place("new", i); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *settlement) replace(ctx context.Context) error {
	for i, c := range s.choices {
		if !c.writes() {
			continue
		}
		if err := s.expect(ctx, c.Path, c.Mac); err != nil {
			return err
		}
		if err := s.swap(i, c.Windows); err != nil {
			return err
		}
		s.replaced = append(s.replaced, i)
	}
	// The next run must find exactly the versions that the PC records now.
	m, err := scan(ctx, s.root, s.opts)
	if err != nil {
		return err
	}
	sent := Index(m.Files)
	for _, c := range s.choices {
		if same(optional(sent, c.Path), c.want()) {
			continue
		}
		if reason := excluded(m, c.Path); reason != "" && c.want() != nil {
			return Refused{c.Path, reason}
		}
		return ErrConflictChanged
	}
	return nil
}

// undo returns the cause, with the files that it could not put back.
func (s *settlement) undo(ctx context.Context, cause error) error {
	var left []string
	for _, i := range slices.Backward(s.replaced) {
		c := s.choices[i]
		err := s.expect(ctx, c.Path, c.Windows)
		if err == nil && c.Mac != nil {
			// The copy takes time, and an editor can react to a new file.
			err = errors.Join(s.place("old", i), s.expect(ctx, c.Path, c.Windows))
		}
		if err == nil {
			err = s.swap(i, c.Mac)
		}
		if err != nil {
			left = append(left, c.Path)
		}
	}
	if len(left) > 0 {
		slices.Sort(left)
		return NotRestored{left, cause}
	}
	return cause
}

func (s *settlement) commit(ctx context.Context, peer Peer, lease Lease, changes ChangeSet) error {
	limited, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cause := lease.Commit(limited, changes)
	if cause == nil {
		return nil
	}
	// The PC can fail to answer, or even refuse, after it applied the change.
	// Undoing the Mac side then would make the next run replace the PC version
	// for good, so only the PC's own record decides.
	lease.Close()
	limited, cancel = context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	for {
		if again, err := peer.Acquire(limited, s.opts.DeviceID, s.workspace); err == nil {
			inv, err := again.Inspect(limited, changes.Files)
			if err == nil {
				err = s.conclude(ctx, inv, cause)
				again.Close()
				return err
			}
			again.Close()
		}
		select {
		case <-limited.Done():
			return fmt.Errorf("%w: %w", ErrUnconfirmed, cause)
		case <-time.After(time.Second):
		}
	}
}

func (s *settlement) conclude(ctx context.Context, inv Inventory, cause error) error {
	applied, untouched, changed := true, true, false
	for _, c := range s.choices {
		owned, windows := optional(inv.Owned, c.Path), optional(inv.Current, c.Path)
		applied = applied && same(owned, c.want()) && same(windows, c.want())
		untouched = untouched && same(owned, c.Owned)
		changed = changed || !same(windows, c.Windows)
	}
	switch {
	case applied:
		return nil
	case !untouched:
		return fmt.Errorf("%w: %w", ErrUnconfirmed, cause)
	case changed:
		return s.undo(ctx, ErrConflictChanged)
	}
	return s.undo(ctx, fmt.Errorf("%w: %w", ErrNotApplied, cause))
}
