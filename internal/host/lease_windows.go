package host

import (
	"context"
	"crypto/rand"
	"debug/pe"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/local"
	"github.com/skt-t1-byungi/winrei/internal/host/tree"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"golang.org/x/sys/windows"
)

var (
	ErrConflict = errors.New("workspace changed or ownership conflict")
	ErrStale    = errors.New("lease or snapshot is no longer current")
	ErrTransfer = errors.New("incomplete or unexpected transfer")
)

// Lease is scoped to one authenticated control channel. The dispatcher
// owns all open slots and cancels their I/O before closing the lease.
// writer reserves the workspace through staging and replacement. lock is
// the same workspace.lock handle later transferred to the job.
type Lease struct {
	ID                     string
	h                      *Host
	who                    access.Principal
	epoch, workspace, base string

	mu           sync.Mutex
	closed       atomic.Bool
	writer, lock *os.File
	tree         *tree.Tree
	replace      *v1.Replacement
	incumbent    *Job
	live         *Job // update-only lease, workspace.lock stays with the job
	allowSync    bool // grant an update channel to the job at launch
	adopt, tail  bool // negotiated by the control channel

	watchChanges       bool
	changes            *v1.Changes
	proposal           v1.Inspect
	view               *tree.View
	snapshot, verified string
}

func opaqueID() string {
	var b [16]byte
	rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}

func (h *Host) Acquire(who access.Principal, q v1.Acquire) (*Lease, error) {
	if q.DeviceID != who.Device || q.WorkspaceID == "" {
		return nil, access.ErrDenied
	}
	paused, epoch, err := h.grants().Access(who)
	if paused {
		return nil, access.ErrDenied
	}
	if err != nil {
		return nil, err
	}
	k := contract.Key{DeviceID: q.DeviceID, WorkspaceID: q.WorkspaceID}
	l := &Lease{ID: opaqueID(), h: h, who: who, epoch: epoch, workspace: q.WorkspaceID, base: h.base(who, k)}
	err = l.admit(func() error {
		if err := os.MkdirAll(l.base, 0700); err != nil {
			return err
		}
		if err := l.takeWriter(); err != nil {
			return err
		}
		if q.Replace != nil {
			r := *q.Replace
			active, ok := h.registry().Load(l.base)
			if !ok {
				return ErrInstance
			}
			j := active.(*Job)
			if !j.gui || j.who != who || j.key != r.Incumbent.Key || j.id != r.Incumbent.RunID {
				return ErrInstance
			}
			l.incumbent, l.replace = j, &r
			if err := h.matchReplacement(j, j, l.intent()); err != nil {
				return err
			}
		} else if err := l.takeLock(); err != nil {
			return err
		}
		l.tree, err = tree.Open(l.base)
		return err
	})
	if err != nil {
		return nil, errors.Join(err, l.Close())
	}
	return l, nil
}

// acquireSync cannot create a project, roll back an interrupted move, start a
// command or replace a job. Serialize writes with every other lease while
// the original job keeps its workspace lock, receipt and execution fence.
func (h *Host) acquireSync(who access.Principal, target v1.Target) (*Lease, error) {
	l, err := h.liveTarget(who, target)
	if err != nil {
		return nil, err
	}
	if err := l.admit(l.takeWriter); err != nil {
		return nil, errors.Join(err, l.Close())
	}
	return l, nil
}

// An audit never installs a lease on the control channel or acquires
// writer.lock. Use the same authorization, direct process and job checks
// as a writer at each boundary, without holding policy across disk I/O.
func (h *Host) audit(ctx context.Context, who access.Principal, target v1.Target, b Budget) (*v1.Audited, error) {
	l, err := h.liveTarget(who, target)
	if err != nil {
		return nil, err
	}
	if err = l.Check(); err != nil {
		return nil, err
	}
	grant := l.live.syncGrant
	if !grant.auditing.TryLock() {
		return nil, ErrBusy
	}
	defer grant.auditing.Unlock()
	check := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		return l.Check()
	}
	result, err := grant.watch.Audit(ctx, l.tree, b.Files, b.InputBytes, l.Check)
	if errors.Is(err, tree.ErrLimit) {
		return nil, ErrCapacity
	}
	if err != nil {
		return nil, err
	}
	return &result, check()
}

func (h *Host) liveTarget(who access.Principal, target v1.Target) (*Lease, error) {
	base := h.base(who, target.Key)
	active, ok := h.registry().Load(base)
	if !ok {
		return nil, ErrInstance
	}
	j := active.(*Job)
	if !v1.SyncEnabled || j.who != who || j.key != target.Key || j.id != target.RunID || j.syncGrant == nil {
		return nil, ErrInstance
	}
	return &Lease{ID: opaqueID(), h: h, who: who, base: base, workspace: j.key.WorkspaceID,
		live: j, epoch: j.syncGrant.epoch, tree: j.syncGrant.tree}, nil
}

func (l *Lease) takeWriter() error {
	writer, err := local.Lock(filepath.Join(l.base, "writer.lock"), false)
	if err != nil {
		return ErrBusy
	}
	l.writer = writer
	return nil
}

func (l *Lease) intent() contract.Request {
	return contract.Request{Key: l.incumbent.key, Dir: l.replace.Dir, Program: l.replace.Program}
}

func (l *Lease) takeLock() error {
	f, err := l.h.takeWorkspace(l.who, l.base)
	if err != nil {
		return err
	}
	l.lock = f
	return nil
}

func (l *Lease) admit(op func() error) error {
	if l.closed.Load() {
		return ErrStale
	}
	return l.h.grants().AdmitGeneration(l.who, l.epoch, func() error {
		if l.closed.Load() {
			return ErrStale
		}
		// Recheck the exact launch under the policy lock at every write
		// batch and before publishing ownership and the accepted manifest.
		if l.live != nil {
			active, _ := l.h.registry().Load(l.base)
			if active != l.live || !l.live.running() {
				return ErrInstance
			}
		}
		return op()
	})
}

// Check may also run while Commit reads a private upload.
func (l *Lease) Check() error { return l.admit(func() error { return nil }) }

func (l *Lease) Close() error {
	l.closed.Store(true)
	l.mu.Lock()
	defer l.mu.Unlock()
	err := l.forget()
	if l.lock != nil {
		err = errors.Join(err, l.lock.Close())
		l.lock = nil
	}
	if l.writer != nil {
		err = errors.Join(err, l.writer.Close())
		l.writer = nil
	}
	return err
}

func (l *Lease) forget() error {
	if l.changes != nil {
		// A failed or abandoned replacement may have consumed directory
		// notifications. No later lease may reuse that observation.
		l.live.syncGrant.watch.Invalidate()
		l.changes = nil
	}
	err := l.view.ReleaseReads()
	l.view = nil
	l.proposal = v1.Inspect{}
	l.snapshot = ""
	return err
}

func (l *Lease) Inspect(q v1.Inspect) (v1.Inventory, error) {
	return l.inspect(q, nil, Budget{Files: v1.MaxFiles, InputBytes: v1.MaxInputSize})
}

// Both representations consume the previous snapshot, including on a delta
// miss. Only a fully observed, matching base may open a compact snapshot.
func (l *Lease) inspect(q v1.Inspect, delta *v1.Delta, b Budget) (v1.Inventory, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var empty v1.Inventory
	if err := l.forget(); err != nil {
		return empty, err
	}
	if delta != nil {
		if l.live == nil {
			return empty, ErrStale
		}
		q.LeaseID = delta.LeaseID
	}
	if q.LeaseID != l.ID {
		return empty, ErrStale
	}
	if err := l.Check(); err != nil {
		return empty, err
	}
	var base []workspace.File
	var id string
	if delta != nil {
		if err := local.Read(filepath.Join(l.base, "accepted.dat"), &base); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return empty, l.Check()
			}
			return empty, err
		}
		var ok bool
		if q, ok = delta.Expand(base); !ok {
			return empty, l.Check()
		}
		id = delta.InputID
	} else {
		id = workspace.InputID(q.Files)
		if err := v1.CheckManifest(q.Files, id); err != nil {
			return empty, err
		}
	}
	if !fitsInspection(q.Files, b) {
		return empty, ErrCapacity
	}
	files, _, err := (Input{Files: q.Files}).plan(id)
	if err != nil {
		return empty, v1.ErrFrame
	}
	var v *tree.View
	if l.live != nil {
		if l.watchChanges {
			l.live.syncGrant.watch.Begin(l.tree)
		} else {
			l.live.syncGrant.watch.Invalidate()
		}
		v, err = l.tree.ObserveLive(files)
	} else {
		v, err = l.tree.Observe(files, l.lock != nil)
	}
	if errors.Is(err, tree.ErrLimit) {
		return empty, ErrCapacity
	}
	if err != nil {
		return empty, errors.Join(ErrConflict, err)
	}
	reply := v1.Inventory{SnapshotID: opaqueID(), Owned: v.Owned, Current: v.Current}
	request := v1.Frame{Version: v1.Version, Seq: ^uint32(0), Op: "inspect", Body: &q}
	response := v1.Frame{Version: v1.Version, Seq: request.Seq, Op: request.Op, Reply: true, Body: &reply}
	if !request.Match(response) {
		return empty, ErrCapacity
	}
	if _, err := v1.Encode(response); err != nil {
		return empty, ErrCapacity
	}
	if err := l.Check(); err != nil {
		return empty, err
	}
	if delta != nil {
		// Both reports are path sorted. Mac input order can differ.
		if len(base) != len(v.Owned) || !slices.Equal(v.Owned, v.Current) {
			return empty, nil
		}
		for i, f := range base {
			if v.Current[i] != f && !v.Has(f) {
				return empty, nil
			}
		}
	} else {
		q.Files = slices.Clone(q.Files)
		reply.Owned, reply.Current = slices.Clone(v.Owned), slices.Clone(v.Current)
	}
	if l.watchChanges && slices.Equal(v.Owned, v.Current) {
		// A post-commit check appends retired paths to the accepted files.
		// Keep them in the inspection, but arm only the exact ordered prefix
		// that this lease published. Equal inventories and a complete prefix
		// match prove every distinct suffix path was absent.
		confirmed := q.Files
		if n := len(v.Owned); n < len(confirmed) && l.verified != "" && workspace.InputID(confirmed[:n]) == l.verified {
			confirmed, id = confirmed[:n], l.verified
		}
		if len(confirmed) == len(v.Owned) && !slices.ContainsFunc(confirmed, func(f workspace.File) bool { return !v.Has(f) }) {
			l.live.syncGrant.watch.Confirm(id, confirmed)
		}
	}
	l.proposal, l.snapshot, l.view = q, reply.SnapshotID, v
	return reply, nil
}

func fitsInspection(files []workspace.File, b Budget) bool {
	if len(files) > b.Files {
		return false
	}
	for _, f := range files {
		if f.Size > b.InputBytes {
			return false
		}
		b.InputBytes -= f.Size
	}
	return true
}

// A miss consumes the old snapshot. The caller must submit a complete
// inspection; it cannot stage against a partial or unobserved base.
func (l *Lease) inspectChanges(d v1.Changes, b Budget) (v1.ChangesInventory, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var miss v1.ChangesInventory
	if err := l.forget(); err != nil {
		return miss, err
	}
	if !l.watchChanges || l.live == nil || d.LeaseID != l.ID {
		return miss, ErrStale
	}
	if err := l.Check(); err != nil {
		return miss, err
	}
	w := &l.live.syncGrant.watch
	if !w.Check(l.tree, d.BaseID) {
		return miss, nil
	}
	var base []workspace.File
	if err := local.Read(filepath.Join(l.base, "accepted.dat"), &base); err != nil {
		w.Invalidate()
		return miss, nil
	}
	q, ok := d.Expand(base)
	if !ok {
		w.Invalidate()
		return miss, nil
	}
	if !fitsInspection(q.Files, b) {
		return miss, ErrCapacity
	}
	v := l.tree.ObserveChanges(base, d.Updates)
	if v == nil {
		// Never forget a known discrepancy, even if the file system
		// supplied no notification (e.g. an open writer).
		w.Invalidate()
		return miss, nil
	}
	if !w.Check(l.tree, d.BaseID) {
		return miss, nil
	}
	if err := l.Check(); err != nil {
		return miss, err
	}
	v.Owned = base
	l.proposal, l.snapshot, l.view, l.changes = q, opaqueID(), v, &d
	return v1.ChangesInventory{SnapshotID: l.snapshot, BaseID: d.BaseID, InputID: d.InputID}, nil
}

func (l *Lease) Read(q v1.Transfer) (io.ReadCloser, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if q.LeaseID != l.ID || l.view == nil || q.SnapshotID != l.snapshot || !l.view.Has(q.File) {
		return nil, ErrStale
	}
	r, file, err := l.open(q.File.Path, l.view)
	if err != nil {
		return nil, err
	}
	if file != q.File {
		return nil, errors.Join(ErrConflict, r.Close())
	}
	return r, nil
}

func (l *Lease) Pull(path string) (io.ReadCloser, workspace.File, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.open(path, nil)
}

func (l *Lease) open(path string, view *tree.View) (io.ReadCloser, workspace.File, error) {
	if l.live != nil {
		return nil, workspace.File{}, ErrStale
	}
	if err := l.Check(); err != nil {
		return nil, workspace.File{}, err
	}
	r, file, err := l.tree.OpenRead(path, view)
	if errors.Is(err, tree.ErrLimit) {
		return nil, workspace.File{}, ErrCapacity
	}
	if err != nil {
		return nil, workspace.File{}, err
	}
	if err := l.Check(); err != nil {
		return nil, workspace.File{}, errors.Join(err, r.Close())
	}
	return r, file, nil
}

func requiredUploads(desired, current []workspace.File, uploads map[string]io.Reader) bool {
	seen := make(map[string]workspace.File, len(current))
	for _, f := range current {
		seen[f.Path] = f
	}
	required := 0
	for _, f := range desired {
		if seen[f.Path] != f {
			if uploads[f.Path] == nil {
				return false
			}
			required++
		}
	}
	return required == len(uploads)
}

// Commit consumes a snapshot exactly once. Even for a zero-byte change the
// slot must have been supplied and closed. No remote reads under policy lock.
func (l *Lease) Commit(ctx context.Context, q v1.Commit, uploads map[string]io.Reader) (v1.Verified, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var empty v1.Verified
	if q.LeaseID != l.ID || l.view == nil || q.SnapshotID != l.snapshot {
		return empty, ErrStale
	}
	if l.live != nil {
		defer l.live.syncGrant.watch.SuspendAudit()()
	}
	defer l.forget()
	l.verified = ""
	if err := l.view.ReleaseReads(); err != nil {
		return empty, err
	}
	if err := l.Check(); err != nil {
		return empty, err
	}
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	if l.replace != nil && l.lock != nil {
		return empty, ErrStale
	}
	// An empty inspection is valid, but a live update must never retire
	// every managed file, even if the client omitted its own check.
	if l.live != nil && len(l.proposal.Files) == 0 && len(l.view.Owned) > 0 {
		return empty, ErrConflict
	}
	// Only commits need room for a later verification. A postcommit
	// inspect may itself include many retired paths that no longer exist.
	if l.proposal.Preflight(l.view.Owned) != nil {
		return empty, ErrCapacity
	}
	files, sizes, err := (Input{Files: l.proposal.Files}).plan(q.InputID)
	if err != nil {
		return empty, ErrConflict
	}
	desired := l.proposal.Files
	var writes map[string]workspace.File
	if d := l.changes; d != nil {
		if len(q.UseMac) != 0 || d.InputID != q.InputID || !l.live.syncGrant.watch.CheckCommit(l.tree, d.BaseID, nil) {
			return empty, ErrConflict
		}
		desired = d.Updates
		writes = workspace.Index(desired)
	}
	if !requiredUploads(desired, l.view.Current, uploads) {
		return empty, ErrTransfer
	}
	tr, err := l.tree.StageLease(files, sizes, uploads)
	if err != nil {
		return empty, errors.Join(ErrTransfer, err)
	}
	approved, err := tr.Match(l.view, q.UseMac, l.adopt)
	if err != nil || l.live != nil && slices.ContainsFunc(approved, func(c tree.Conflict) bool { return !c.Converged() }) {
		return empty, errors.Join(ErrConflict, err, tr.Close())
	}
	if l.replace != nil {
		opts := Options{Replace: l.incumbent, GUI: true}
		if err := l.h.replace(ctx, l.who, l.intent(), opts, tr, approved, &l.epoch); err != nil {
			return empty, errors.Join(err, tr.Close())
		}
		if err := l.takeLock(); err != nil {
			return empty, errors.Join(err, tr.Close())
		}
	}
	// A scoped commit always starts with a nonempty move batch. Once it
	// succeeds, a notification alone must not roll the app back to old
	// files. Still authorize every batch and publication, and independently
	// verify each preimage, installed path and the complete ownership record.
	moved := false
	admit := func(op func() error) error {
		if d := l.changes; d != nil && !moved && !l.live.syncGrant.watch.CheckCommit(l.tree, d.BaseID, nil) {
			return ErrConflict
		}
		return l.admit(func() error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := op(); err != nil {
				return err
			}
			moved = true
			return nil
		})
	}
	err = tr.ResolveAdmitted(admit, approved...)
	if err = errors.Join(err, tr.Close()); err != nil {
		if errors.Is(err, ErrInstance) || errors.Is(err, access.ErrDenied) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return empty, err
		}
		return empty, errors.Join(ErrConflict, err)
	}
	var release func()
	if l.changes != nil {
		release, err = l.tree.PinChanges(l.view, files, sizes)
	} else {
		release, err = l.tree.Pin(files, sizes)
	}
	if err != nil {
		return empty, errors.Join(ErrConflict, err)
	}
	defer release()
	if err = admit(func() error {
		return l.h.write(filepath.Join(l.base, "accepted.dat"), l.proposal.Files)
	}); err != nil {
		return empty, err
	}
	if d := l.changes; d != nil {
		// Lost coverage, including a temporary output that vanished,
		// forces the next inspection to reconcile the complete input.
		watch := &l.live.syncGrant.watch
		if watch.CheckCommit(l.tree, d.BaseID, writes) {
			watch.Advance(q.InputID, l.proposal.Files)
		}
		l.changes = nil
	}
	l.verified = q.InputID
	return v1.Verified{InputID: q.InputID}, nil
}

func (l *Lease) pinAccepted(expected string) (string, func(), error) {
	var in Input
	if err := local.Read(filepath.Join(l.base, "accepted.dat"), &in.Files); err != nil {
		return "", nil, err
	}
	id := workspace.InputID(in.Files)
	if expected != "" && expected != id || v1.CheckManifest(in.Files, id) != nil {
		return "", nil, ErrConflict
	}
	files, sizes, err := in.plan(id)
	if err != nil {
		return "", nil, ErrConflict
	}
	release, err := l.tree.Pin(files, sizes)
	if err != nil {
		return "", nil, errors.Join(ErrConflict, err)
	}
	return id, release, nil
}

func (l *Lease) Current() (v1.Verified, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.verified = ""
	if err := l.forget(); err != nil {
		return v1.Verified{}, err
	}
	if l.replace != nil || l.live != nil || l.allowSync {
		return v1.Verified{}, ErrStale
	}
	if err := l.Check(); err != nil {
		return v1.Verified{}, err
	}
	id, release, err := l.pinAccepted("")
	if err != nil {
		return v1.Verified{}, err
	}
	defer release()
	if err := l.Check(); err != nil {
		return v1.Verified{}, err
	}
	l.verified = id
	return v1.Verified{InputID: id}, nil
}

func compatibleArchitecture(arch string) bool {
	if arch == "" {
		return true
	}
	var process, native uint16
	return windows.IsWow64Process2(windows.CurrentProcess(), &process, &native) == nil &&
		(arch == "x64" && native == pe.IMAGE_FILE_MACHINE_AMD64 || arch == "arm64" && native == pe.IMAGE_FILE_MACHINE_ARM64)
}

func (l *Lease) Start(ctx context.Context, q v1.Start) (*Job, contract.Result, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	req := q.Request
	var res contract.Result
	if q.LeaseID != l.ID || l.lock == nil || l.verified == "" || req.InputID != l.verified {
		return nil, res, ErrStale
	}
	if req.DeviceID != l.who.Device || req.WorkspaceID != l.workspace || req.RequestID == "" {
		return nil, res, access.ErrDenied
	}
	control := v1.ControlEnabled && (q.Mode == "control" || q.Mode == "input")
	if !compatibleArchitecture(q.Architecture) || q.Mode != "foreground" && q.Mode != "background" && q.Mode != "gui" && !control {
		return nil, res, v1.ErrFrame
	}
	if r := l.replace; r != nil && (q.Mode != "gui" && !control || req.RequestID == r.Incumbent.Key.RequestID || req.Dir != r.Dir || req.Program != r.Program) {
		return nil, res, ErrInstance
	}
	if err := l.Check(); err != nil {
		return nil, res, err
	}
	if err := ctx.Err(); err != nil {
		return nil, res, err
	}
	if err := l.forget(); err != nil {
		return nil, res, err
	}
	_, unpin, err := l.pinAccepted(req.InputID)
	if err != nil {
		return nil, res, err
	}
	dir, unpinDir, err := l.tree.PinDir(req.Dir)
	if err != nil {
		unpin()
		return nil, res, err
	}
	release := sync.OnceFunc(func() { unpin(); unpinDir() })
	defer release()
	var j *Job
	err = l.admit(func() error {
		if _, err := os.Lstat(receipt(l.base, req.Key)); !errors.Is(err, os.ErrNotExist) {
			return ErrLookup
		}
		opts := Options{GUI: q.Mode == "gui" || control, NoRetain: q.NoRetain, Tail: l.tail}
		if v1.SyncEnabled && l.allowSync && q.Mode != "foreground" {
			opts.syncGrant = &syncGrant{epoch: l.epoch, tree: l.tree}
		}
		if control {
			var e error
			opts.control, e = newControlRun(l.epoch, q.Mode == "input")
			if e != nil {
				return e
			}
		}
		j, res, err = l.h.launch(ctx, l.who, req, opts, dir, l.lock, release)
		return err
	})
	// An uncertain submission may already have written an execution fence.
	// Do not let this lease bypass it by issuing another start.
	if j != nil || res.State == contract.Unknown || res.State == contract.LaunchFailed {
		l.closed.Store(true)
		if j != nil {
			l.lock = nil
			l.writer.Close()
			l.writer = nil
		}
	}
	return j, res, err
}
