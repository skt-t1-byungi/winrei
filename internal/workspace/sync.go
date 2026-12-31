package workspace

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"syscall"
)

// Peer is a client-side dependency, not a wire format. Acquire must verify
// the selected device and lease that specific workspace through Close. A
// native Host must also block conflicting work with surviving processes.
type Peer interface {
	Acquire(ctx context.Context, deviceID, workspaceID string) (Lease, error)
}

// Inventory contains all previously managed files and the actual bytes
// (as fingerprints) for those paths and proposed destinations. Missing
// files are absent. Host adapters must reject aliases and unsafe transfers.
type Inventory struct {
	Owned, Current map[string]File
}

// Lease stages payloads outside the execution copy. Commit must check Before
// again, verify all staged bytes, apply only the proposed writes and removals,
// and record ownership. An interruption never authorizes a launch. Close
// discards pending stages and releases the lock. It can be repeated.
type Lease interface {
	Inspect(context.Context, []File) (Inventory, error)
	Stage(context.Context, File, io.Reader) error
	Commit(context.Context, ChangeSet) error
	Read(context.Context, File, io.Writer) error
	Close() error
}

type ChangeSet struct {
	Before      Inventory
	Files, Send []File
	Delete      []string
	UseMac      []string // Only exact, current, individually approved conflicts.
}
type Verified struct {
	WorkspaceID, InputID, Architecture string
	Sent, Deleted                      int
	Bytes                              int64
}

// Conflict captures the exact versions shown to a user. A decision is stale
// if either copy changes. Only Settle can take ownership of a foreign file.
type Conflict struct {
	WorkspaceID, Path   string
	Owned, Mac, Windows *File
	// LeftOut tells a file that the Mac no longer sends from a deleted one.
	LeftOut bool `json:",omitempty"`
}

// Conflicts retains deterministic path order for one review. The CLI still
// uses REQUEST_ID for the first path and REQUEST_ID:N for an explicit choice.
type Conflicts []Conflict

func (cs Conflicts) Error() string { return cs[0].Error() }
func (cs Conflicts) Unwrap() error { return &cs[0] }

func (c *Conflict) Error() string {
	if c.Owned == nil {
		return fmt.Sprintf("%q is already on the PC and WinRei did not send it; choose the version to keep", c.Path)
	}
	return fmt.Sprintf("%q changed on the PC; choose the version to keep", c.Path)
}

// Change says where a conflicting file differs from the last agreed version.
type Change string

const (
	ChangedPC   Change = "changed on the PC"
	ChangedBoth Change = "changed on both"
	DeletedMac  Change = "deleted on the Mac"
	DeletedPC   Change = "deleted on the PC"
	Unsent      Change = "not sent by WinRei"
	LeftOutMac  Change = "changed on the PC, no longer sent"
)

func (c Conflict) Change() Change {
	switch {
	case c.Owned == nil:
		return Unsent
	case c.LeftOut:
		return LeftOutMac
	case c.Mac == nil:
		return DeletedMac
	case c.Windows == nil:
		return DeletedPC
	case same(c.Owned, c.Mac):
		return ChangedPC
	}
	return ChangedBoth
}

func optional(files map[string]File, name string) *File {
	if f, ok := files[name]; ok {
		return &f
	}
	return nil
}

func same(a, b *File) bool { return a == b || (a != nil && b != nil && *a == *b) }

func (c Conflict) matches(d Conflict) bool {
	return c.WorkspaceID == d.WorkspaceID && c.Path == d.Path && same(c.Owned, d.Owned) && same(c.Mac, d.Mac) && same(c.Windows, d.Windows)
}

// Index keys files by their path.
func Index(files []File) map[string]File {
	set := make(map[string]File, len(files))
	for _, f := range files {
		set[f.Path] = f
	}
	return set
}

func validateInventory(desired map[string]File, inv Inventory) error {
	seen := names{}
	for _, set := range []map[string]File{desired, inv.Owned, inv.Current} {
		for name, f := range set {
			if f.Path != name || f.Size < 0 || len(f.SHA256) != 64 {
				return errors.New("inconsistent workspace inventory")
			}
			if err := seen.add(name); err != nil {
				return err
			}
		}
	}
	return nil
}

func plan(m Manifest, inv Inventory) (ChangeSet, error) {
	desired := Index(m.Files)
	paths := maps.Clone(desired)
	maps.Copy(paths, inv.Owned)
	if err := validateInventory(desired, inv); err != nil {
		return ChangeSet{}, err
	}
	var conflicts Conflicts
	changes := ChangeSet{Before: inv, Files: m.Files}
	for _, name := range slices.Sorted(maps.Keys(paths)) {
		mac, owned, windows := optional(desired, name), optional(inv.Owned, name), optional(inv.Current, name)
		if !same(owned, windows) && !(mac == nil && windows == nil) {
			if owned == nil || !same(mac, windows) {
				conflicts = append(conflicts, Conflict{m.WorkspaceID, name, owned, mac, windows, mac == nil && excluded(m, name) != ""})
				continue
			}
			// Both sides made the same change, so nothing can be lost.
			changes.UseMac = append(changes.UseMac, name)
		}
		if mac == nil {
			changes.Delete = append(changes.Delete, name)
		} else if !same(mac, windows) {
			changes.Send = append(changes.Send, *mac)
		}
	}
	if len(conflicts) > 0 {
		return ChangeSet{}, conflicts
	}
	return changes, nil
}

// The peer can take time to allocate a slot and open its SFTP handle.
// Recheck local eligibility at first use, before releasing any payload.
// Never issue an access RPC from a reader on the same connection.
type stageReader struct {
	source io.Reader
	local  func() error
	err    error
}

func (r *stageReader) Read(p []byte) (int, error) {
	if r.local != nil {
		r.err = r.local()
		r.local = nil
	}
	if r.err != nil {
		return 0, r.err
	}
	return r.source.Read(p)
}

// Use a private, unlinked snapshot for each changed file. Re-reading directly
// into a network writer could transmit a new secret before noticing a change.
func stage(ctx context.Context, root *os.Root, lease Lease, want File, output os.FileInfo, access, local func() error) error {
	tmp, err := os.CreateTemp("", "winrei-stage-*")
	if err != nil {
		return err
	}
	defer tmp.Close()
	if err := os.Remove(tmp.Name()); err != nil {
		return err
	}
	got, err := fingerprintExcept(ctx, root, want.Path, tmp, nil, output)
	if err != nil {
		return sourceReadError(err)
	}
	if got != want {
		return ErrSourceChanged
	}
	if _, err = tmp.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if access != nil {
		if err = access(); err != nil {
			return err
		}
	}
	if local != nil {
		if err = local(); err != nil {
			return err
		}
	}
	r := &stageReader{source: cancellable{ctx, tmp}, local: local}
	err = lease.Stage(ctx, want, r)
	// The transport may map a failed read to a framing error.
	if r.err != nil {
		// A refused first read breaks SFTP framing and invalidates
		// the connection. Release it here so a secondary close fault
		// cannot disguise the refusal or trigger a connection retry.
		// Lease.Close is idempotent.
		_ = lease.Close()
		return r.err
	}
	return err
}

// ErrCommitConflict marks an explicit refusal, never a transport error.
// The reservation may still be used to identify diverging versions.
var ErrCommitConflict = errors.New("commit refused due to a possible conflict")

var ErrSelectionChanged = errors.New("live file selection changed; check winrei preview and start a new live run to use it")

// ErrSourceChanged invalidates the scan. A watcher can start over from
// both inventories, without inferring whether a commit completed.
var ErrSourceChanged = errors.New("source changed during transfer; verify a fresh input before running")

func withLease(ctx context.Context, opts Options, peer Peer, work func(*os.Root, Lease, Manifest) error) (err error) {
	name, err := project(opts.Root)
	if err != nil {
		return err
	}
	id, err := identity(name, opts.MacID, opts.DeviceID)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(name)
	if err != nil {
		return err
	}
	defer root.Close()
	lease, err := peer.Acquire(ctx, opts.DeviceID, id)
	if err != nil {
		return err
	}
	defer func() {
		if e := lease.Close(); e != nil {
			err = errors.Join(err, e)
		}
	}()
	m, err := scan(ctx, root, opts)
	if err != nil {
		return err
	}
	if m.WorkspaceID != id {
		return errors.New("project identity changed")
	}
	if err = opts.checkAccess(); err != nil {
		return err
	}
	return work(root, lease, m)
}

// A deletion and a newly excluded file are both absent from the input
// hash. Check the reason again on every scan before retiring an owned file.
func checkRetired(ctx context.Context, root *os.Root, opts Options, m Manifest, deleted []string) error {
	for _, name := range deleted {
		if reason := excluded(m, name); reason != "" {
			// A save can hide a file during permission selection. A marker
			// alone is insufficient: Git or a private key may now exclude
			// the path. Only a currently eligible grant merits a fresh scan.
			if reason == sensitive && slices.Contains(m.markers, marker(m.WorkspaceID, name)) {
				// Confirm only an independent exclusion. Disappearance or
				// ordinary content during a second save requires a retry.
				opts.Grants = append(slices.Clone(opts.Grants), Grant{m.WorkspaceID, name})
				confirmed, err := scan(ctx, root, opts)
				if err != nil {
					return err
				}
				if confirmed.WorkspaceID != m.WorkspaceID || confirmed.SelectionID != m.SelectionID {
					return ErrSelectionChanged
				}
				reason = excluded(confirmed, name)
				if reason == "" {
					return ErrSourceChanged
				}
				if _, err := root.Lstat(name); err != nil {
					return sourceReadError(err)
				}
			}
			// An untracked file absent from ls-files may already have
			// returned by the time we walk its directory. Distinguish
			// that race from a stable exclusion before stopping a watch.
			if reason == gitIgnored {
				// Git also prunes directories with no eligible files left.
				// Confirm the exact path is gone before accepting a deletion.
				before, err := root.Lstat(name)
				if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
					// The exact path no longer exists, including when an
					// ignored regular file now occupies its parent path.
					continue
				}
				if err != nil {
					return err
				}
				git, err := gitFiles(ctx, root.Name())
				if err != nil {
					return err
				}
				if git == nil || git.contains(root, name) {
					return ErrSourceChanged
				}
				after, err := root.Lstat(name)
				if err != nil {
					return sourceReadError(err)
				}
				if !os.SameFile(before, after) {
					return ErrSourceChanged
				}
			}
			return fmt.Errorf("%q is now excluded; review the selection before replacing a live input", name)
		}
	}
	return nil
}

// Sync calls run exactly once after full verification, while the workspace
// is exclusively leased. A nil callback requests transfer only. A non-nil
// return can include a callback or lease release error; never retry blindly.
// A live watch with LastVerified skips the callback on an unchanged poll.
func Sync(ctx context.Context, opts Options, peer Peer, run func(Verified) error) error {
	return withLease(ctx, opts, peer, func(root *os.Root, lease Lease, m Manifest) error {
		if opts.CheckInput != nil {
			if err := opts.CheckInput(m); err != nil {
				return err
			}
		}
		if len(opts.Grants) > 0 {
			selected := Index(m.Files)
			for _, g := range opts.Grants {
				if _, ok := selected[g.Path]; !ok || g.WorkspaceID != m.WorkspaceID {
					if opts.Live && g.WorkspaceID == m.WorkspaceID {
						return ErrSourceChanged
					}
					return errors.New("permitted input missing or excluded; review preview and the exact path")
				}
			}
		}
		inv, err := lease.Inspect(ctx, m.Files)
		if err != nil {
			return err
		}
		changes, err := plan(m, inv)
		if err != nil {
			return err
		}
		if opts.Live {
			// Idle polls still check both inventories for conflicts. Only
			// skip a redundant commit when the watch has already reported
			// this exact input and all of it is still present and owned.
			if m.InputID == opts.LastVerified && len(changes.Send)+len(changes.Delete)+len(changes.UseMac) == 0 {
				return nil
			}
			if err := checkRetired(ctx, root, opts, m, changes.Delete); err != nil {
				return err
			}
			if len(m.Files) == 0 && len(inv.Owned) > 0 {
				return errors.New("refusing to empty a live workspace")
			}
		}
		// Eligibility may have changed while waiting for the PC inventory.
		if opts.livePolicy() && len(changes.Send) > 0 && m.rules != nil {
			git, err := gitFiles(ctx, root.Name())
			if err != nil {
				return err
			}
			for _, file := range changes.Send {
				if !git.contains(root, file.Path) {
					return ErrSourceChanged
				}
			}
		}
		var sent int64
		for _, file := range changes.Send {
			sent += file.Size
			var access, local func() error
			if slices.Contains(opts.Grants, Grant{m.WorkspaceID, file.Path}) {
				access = opts.CheckAccess
			}
			if opts.livePolicy() {
				local = func() error { return m.readyToStage(ctx, root, opts, file.Path) }
			}
			if err := stage(ctx, root, lease, file, opts.WatchOutput, access, local); err != nil {
				return err
			}
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		if err := opts.checkAccess(); err != nil {
			return err
		}
		verifySource := func() error {
			latest, err := Preview(ctx, opts)
			if err != nil {
				return err
			}
			if latest.WorkspaceID != m.WorkspaceID || latest.InputID != m.InputID || latest.Architecture != m.Architecture || opts.livePolicy() && latest.SelectionID != m.SelectionID {
				return ErrSourceChanged
			}
			if opts.Live {
				if err := checkRetired(ctx, root, opts, latest, changes.Delete); err != nil {
					return err
				}
			}
			return ctx.Err()
		}
		if opts.Replacing || opts.livePolicy() {
			if err := verifySource(); err != nil {
				return err
			}
			if err := opts.checkAccess(); err != nil {
				return err
			}
		}
		if err = lease.Commit(ctx, changes); err != nil {
			if opts.Live && errors.Is(err, ErrCommitConflict) {
				// A writer can touch an installed path between batches. The
				// Host has already attempted rollback. Diagnose only, under
				// this same reservation. Never approve or retry the write.
				if accessErr := opts.checkAccess(); accessErr != nil {
					return accessErr
				}
				actual, inspectErr := lease.Inspect(ctx, m.Files)
				if inspectErr == nil {
					if accessErr := opts.checkAccess(); accessErr != nil {
						return accessErr
					}
					if _, e := plan(m, actual); e != nil {
						return e
					}
				}
			}
			return err
		}
		// Check retired paths too, even after they leave the ownership ledger.
		verify := slices.Clone(m.Files)
		for _, name := range changes.Delete {
			verify = append(verify, inv.Owned[name])
		}
		actual, err := lease.Inspect(ctx, verify)
		if err != nil {
			return err
		}
		expected := Index(m.Files)
		if !maps.Equal(actual.Current, expected) || !maps.Equal(actual.Owned, expected) {
			return errors.New("workspace failed input verification")
		}
		if err := verifySource(); err != nil {
			return err
		}
		if err := opts.checkAccess(); err != nil {
			return err
		}
		if run == nil {
			return nil
		}
		return run(Verified{WorkspaceID: m.WorkspaceID, InputID: m.InputID, Architecture: m.Architecture, Sent: len(changes.Send), Deleted: len(changes.Delete), Bytes: sent})
	})
}

// Recover saves a Windows version for local comparison, including edits to
// a file since deleted on the Mac. It never replaces any existing file.
func Recover(ctx context.Context, opts Options, peer Peer, c Conflict, dest string) error {
	return withLease(ctx, opts, peer, func(_ *os.Root, lease Lease, m Manifest) error {
		if c.WorkspaceID != m.WorkspaceID || c.Windows == nil || c.Windows.Path != c.Path {
			return errors.New("no Windows version in this workspace")
		}
		inv, err := lease.Inspect(ctx, []File{*c.Windows})
		if err != nil {
			return err
		}
		// Recovery reads the reviewed Windows copy into a new file. A local
		// selection change (including an expired one-use grant) must not require
		// a new transfer grant. Only replacement depends on both current copies.
		current := Conflict{WorkspaceID: m.WorkspaceID, Path: c.Path, Owned: optional(inv.Owned, c.Path), Mac: c.Mac, Windows: optional(inv.Current, c.Path)}
		if !c.matches(current) {
			return ErrConflictChanged
		}
		if err = opts.checkAccess(); err != nil {
			return err
		}
		f, err := os.CreateTemp(filepath.Dir(dest), ".winrei-recovery-*")
		if err != nil {
			return err
		}
		defer os.Remove(f.Name())
		h := sha256.New()
		err = lease.Read(ctx, *c.Windows, io.MultiWriter(f, h))
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		if fmt.Sprintf("%x", h.Sum(nil)) != c.Windows.SHA256 {
			return errors.New("recovered file failed verification")
		}
		if err = opts.checkAccess(); err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		return os.Link(f.Name(), dest)
	})
}

// Diff compares only the two versions identified by the conflict. Missing
// or excluded inputs have no reviewable pair. Recovery remains available.
func Diff(ctx context.Context, opts Options, peer Peer, c Conflict, out io.Writer) error {
	if c.Mac == nil || c.Windows == nil || c.Mac.Path != c.Path {
		return errors.New("comparison requires both files; review the conflict metadata")
	}
	dir, err := os.MkdirTemp("", "winrei-review-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	pc := filepath.Join(dir, "Windows")
	if err = Recover(ctx, opts, peer, c, pc); err != nil {
		return err
	}
	root, err := os.OpenRoot(opts.Root)
	if err != nil {
		return err
	}
	defer root.Close()
	mac := filepath.Join(dir, "Mac")
	f, err := os.OpenFile(mac, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	got, err := fingerprint(ctx, root, c.Path, f, nil)
	closeErr := f.Close()
	if err != nil || got != *c.Mac {
		return ErrSourceChanged
	}
	if closeErr != nil {
		return closeErr
	}
	cmd := exec.CommandContext(ctx, "/usr/bin/diff", "-u", "-L", "Mac", "-L", "Windows", mac, pc)
	cmd.Env = []string{"LC_ALL=C"}
	// A binary-files-differ notice is not a usable patch.
	var header patchHeader
	cmd.Stdout = io.MultiWriter(out, &header)
	err = cmd.Run()
	var status *exec.ExitError
	if errors.As(err, &status) && status.ExitCode() == 1 {
		if header.String() != "--- " {
			return errors.New("no text patch available; recover the Windows copy for comparison")
		}
		return nil
	}
	return err
}

// Retain just the unified diff marker, even for large files.
type patchHeader struct{ bytes.Buffer }

func (h *patchHeader) Write(p []byte) (int, error) {
	h.Buffer.Write(p[:min(len(p), 4-h.Len())])
	return len(p), nil
}
