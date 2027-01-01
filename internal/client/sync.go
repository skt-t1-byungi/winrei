package client

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/localfs"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

var errReinspect = errors.New("scoped commit needs fresh reconciliation")

var ErrUnstableSource = errors.New("source files kept changing; pause writes or move generated output outside the project before resuming sync")
var ErrNoSync = errors.New("live sync requires a compatible Host. Update WinRei on both computers")
var ErrNotLive = errors.New("choose a running job started with run --live and --background or --gui")

// SyncResult describes verified files only. It never changes the run's launch
// receipt or says that the program noticed or accepted an edit.
type SyncResult struct {
	RunID   string `json:"run"`
	InputID string `json:"input"`
	Sent    int    `json:"sent"`
	Deleted int    `json:"deleted"`
	Bytes   int64  `json:"bytes"`
	// When Scope is "changes", only Paths were verified against both disks.
	// InputID identifies the resulting ordered input, not a fresh tree audit.
	Scope string   `json:"scope,omitempty"`
	Paths []string `json:"paths,omitempty"`
}

type syncHost interface {
	AcquireSync(context.Context, v1.Target) (workspace.Lease, error)
}

// Only an attached watcher can reuse a successful in-memory checkpoint.
// Never reset the full reconciliation deadline on incremental success.
type watchBase struct {
	session   *watchSession
	audit     *watchAudit
	poll      func(bool) watchEvents
	manifest  workspace.Manifest
	fullAfter time.Time
}

type syncPeer struct {
	base   []workspace.File
	host   syncHost
	target v1.Target
}

func (p syncPeer) Acquire(ctx context.Context, device, workspaceID string) (workspace.Lease, error) {
	if device != p.target.Key.DeviceID || workspaceID != p.target.Key.WorkspaceID {
		return nil, ErrScope
	}
	lease, err := p.host.AcquireSync(ctx, p.target)
	if l, ok := lease.(*wireLease); ok && err == nil {
		l.base = p.base
	}
	return lease, err
}

func (h *remote) AcquireSync(ctx context.Context, target v1.Target) (workspace.Lease, error) {
	caps := []string{"workspace", v1.SyncCapability}
	deltaCaps := append(caps, v1.DeltaCapability)
	want := deltaCaps
	if h.watching {
		want = append(want, v1.ChangesCapability)
	}
	conn := h.session.take()
	var err error
	reuse := h.session
	if conn == nil && reuse != nil {
		conn, err = h.open(ctx, target.Key, append(want, v1.InlineCapability))
		if errors.Is(err, sshwire.Fault("unsupported")) {
			conn, reuse, err = nil, nil, nil
		}
	}
	if conn == nil && err == nil {
		conn, err = h.open(ctx, target.Key, want)
	}
	changes := h.watching && err == nil
	if h.watching && errors.Is(err, sshwire.Fault("unsupported")) {
		conn, err = h.open(ctx, target.Key, deltaCaps)
	}
	delta := err == nil
	if errors.Is(err, sshwire.Fault("unsupported")) {
		// Only retry the hello, before any lease or operation exists.
		conn, err = h.open(ctx, target.Key, caps)
	}
	if errors.Is(err, sshwire.Fault("unsupported")) {
		return nil, ErrNoSync
	}
	if err != nil {
		return nil, err
	}
	var ref v1.Lease
	if err = conn.Call(ctx, "sync", &v1.Sync{Target: target}, &ref); err != nil {
		conn.Close()
		return nil, err
	}
	h.lease = &wireLease{conn: conn, ref: ref, live: true, delta: delta, changes: changes, reuse: reuse}
	return h.lease, nil
}

func (c Client) syncTarget(id string) (activity.Entry, error) {
	if !v1.SyncEnabled {
		return activity.Entry{}, ErrNoSync
	}
	_, k, err := c.scope()
	if err != nil {
		return activity.Entry{}, err
	}
	entry, err := find(k, id)
	if err != nil {
		return activity.Entry{}, err
	}
	if entry.LiveSelection == "" || entry.State != string(contract.Running) || !v1.ValidRun(entry.RunID) {
		return activity.Entry{}, ErrNotLive
	}
	return entry, nil
}

// Sync reconciles once. On a conflict the returned error includes the new
// review ID. The job itself keeps its original request and input IDs.
func (c Client) Sync(ctx context.Context, id string) (SyncResult, error) {
	t, err := c.syncTarget(id)
	if err != nil {
		return SyncResult{}, err
	}
	return c.sync(ctx, t, nil, nil)
}

type SyncConflict struct {
	ID    string
	Files workspace.Conflicts
}

func (e SyncConflict) Error() string { return e.Files.Error() }
func (e SyncConflict) Unwrap() error { return e.Files }

func (c Client) sync(ctx context.Context, job activity.Entry, previous *watchBase, paths []string) (SyncResult, error) {
	var result SyncResult
	k := keyFor(job)
	t := v1.Target{Key: k, RunID: job.RunID}
	w, current, err := c.scope()
	if err != nil {
		return result, err
	}
	if current.DeviceID != k.DeviceID || current.WorkspaceID != k.WorkspaceID {
		return result, ErrScope
	}
	var session *watchSession
	if previous != nil {
		session = previous.session
	}
	d, err := c.watchReady(ctx, k, session)
	if err != nil {
		return result, err
	}
	if base, ok := c.Host.(*remote); ok {
		c.Host = &remote{open: base.open, watching: previous != nil, session: session}
	}
	h, ok := c.Host.(syncHost)
	if !ok {
		return result, ErrNoSync
	}
	w.Live = true
	w.WatchOutput = c.WatchOutput
	if err := c.prepare(ctx, &w, k); err != nil {
		return result, err
	}
	var base workspace.Manifest
	if previous != nil {
		base = previous.manifest
		w.LastVerified = base.InputID
	}
	var proposed workspace.Manifest
	w.CheckInput = func(m workspace.Manifest) error {
		proposed = m
		if m.SelectionID != job.LiveSelection {
			return workspace.ErrSelectionChanged
		}
		if m.Architecture != "" && m.Architecture != d.Arch {
			return fmt.Errorf("requested %s requires a matching PC (selected %s)", m.Architecture, d.Arch)
		}
		return nil
	}
	peer := syncPeer{host: h, target: t, base: base.Files}
	if _, remoteHost := h.(*remote); remoteHost && len(paths) != 0 && base.InputID != "" && (previous.poll != nil || time.Now().Before(previous.fullAfter)) {
		lease, e := peer.Acquire(ctx, k.DeviceID, k.WorkspaceID)
		if e != nil {
			return result, e
		}
		l := lease.(*wireLease)
		next, verified, e := workspace.Manifest{}, workspace.Verified{}, workspace.ErrFullSync
		afterRead := previous.audit.afterRead()
		if l.changes {
			l.checkEvents = func() error { return previous.checkPending(ctx, w.Root, paths) }
			next, verified, e = workspace.SyncChanges(ctx, w, l, base, paths)
		}
		if closeErr := l.Close(); closeErr != nil {
			return result, errors.Join(e, closeErr)
		}
		if e == nil {
			if verified.InputID != "" {
				previous.manifest = next
				if a := previous.audit; a != nil {
					a.advance(next.InputID, l.paths, afterRead)
				}
				result = SyncResult{RunID: t.RunID, InputID: verified.InputID, Sent: verified.Sent, Bytes: verified.Bytes, Scope: "changes", Paths: l.paths}
			}
			return result, nil
		}
		// Loss of coverage can look like a conflict even after staging.
		// Reconcile once from disk under a fresh lease. A real divergence
		// produces a review ID. Never replay the scoped commit.
		if e != workspace.ErrFullSync && e != errReinspect {
			return result, e
		}
		// The scoped attempt returned its transport to the cache. Reopen
		// for the new lease so the original selector and pairing are
		// resolved again, even if they changed during inspection.
		session.close()
		if e == errReinspect {
			w.LastVerified = ""
			peer.base = nil
		}
	}
	if previous != nil {
		previous.stopAudit()
	}
	err = workspace.Sync(ctx, w, peer, func(v workspace.Verified) error {
		result = SyncResult{RunID: t.RunID, InputID: v.InputID, Sent: v.Sent, Deleted: v.Deleted, Bytes: v.Bytes}
		return nil
	})
	if cs, ok := errors.AsType[workspace.Conflicts](err); ok && len(cs) > 0 {
		root, e := filepath.Abs(w.Root)
		if e != nil {
			return SyncResult{}, e
		}
		id := rand.Text()
		if activity.Save(activity.Entry{DeviceID: k.DeviceID, WorkspaceID: k.WorkspaceID, RequestID: id, State: "conflict", Path: cs[0].Path, Conflict: &cs[0], Conflicts: cs, ProjectRoot: root}) != nil {
			return SyncResult{}, ErrReceipt
		}
		return SyncResult{}, SyncConflict{id, cs}
	}
	if err != nil {
		return SyncResult{}, err
	}
	if previous != nil {
		// Align with the Host's registration before the final inventory.
		// Starting the clock after verification can exhaust its admission
		// window on every cycle when the disks are slow.
		start := time.Now()
		if r, ok := h.(*remote); ok && r.lease != nil && !r.lease.inspected.IsZero() {
			start = r.lease.inspected
		}
		*previous = watchBase{session: session, poll: previous.poll, manifest: proposed, fullAfter: nextAudit(start, time.Now())}
	}
	return result, nil
}

// Watch subscribes before the first full inspection. A lost event cannot
// authorize a deletion. The fixed full-scan deadline also covers PC-only edits.
func (c Client) Watch(ctx context.Context, id string, emit func(SyncResult) error) error {
	if emit == nil {
		return errors.New("missing sync observer")
	}
	t, err := c.syncTarget(id)
	if err != nil {
		return err
	}
	c.Target = t.DeviceID
	root, err := filepath.Abs(c.Root)
	if err != nil {
		return err
	}
	root, err = localfs.Resolve(root)
	if err != nil {
		return err
	}
	changed, stop := watchChanges(root)
	defer stop()
	var paths []string
	var previous watchBase
	var session watchSession
	defer session.close()
	defer previous.stopAudit()
	retries, sourceRetries := 0, 0
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		previous.poll = changed
		if changed != nil {
			previous.session = &session
		}
		r, err := c.sync(ctx, t, &previous, paths)
		paths = nil
		if err != nil {
			previous.stopAudit()
			session.close()
			previous = watchBase{} // require a new confirmation even if the last reply was lost
			// Every retry starts with a new reservation and full inventory. Never
			// replay a commit, resolve a conflict, or submit another command.
			delay := 150 * time.Millisecond
			if errors.Is(err, workspace.ErrSourceChanged) {
				if sourceRetries >= 8 {
					return ErrUnstableSource
				}
				delay <<= min(sourceRetries, 3)
				sourceRetries++
			} else {
				if retries >= 3 || !(errors.Is(err, devices.ErrOffline) || errors.Is(err, sshwire.ErrConnection) || errors.Is(err, sshwire.Fault("busy"))) {
					return err
				}
				delay = time.Second << retries
				retries++
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(delay):
			}
			continue
		}
		retries, sourceRetries = 0, 0
		if r.InputID != "" {
			if err := emit(r); err != nil {
				return err
			}
		}
		paths, err = previous.wait(ctx, c, t, root)
		if err == context.Canceled {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// inspectDelta sends only changes to an identical path list. On attachment,
// ask if the entire proposal is already present. After a commit, check the
// new proposal again. Retired paths force a full post-commit inspection.
func (l *wireLease) inspectDelta(ctx context.Context, files []workspace.File) (v1.Inventory, error) {
	base := l.base
	if l.input != "" {
		base = l.proposal
	} else if base == nil {
		base = files
	}
	q, ok := v1.NewDelta(l.ref.LeaseID, base, files)
	if !ok {
		return v1.Inventory{}, nil
	}
	if err := v1.CheckManifest(files, q.InputID); err != nil {
		return v1.Inventory{}, err
	}
	var r v1.DeltaInventory
	l.inspected = time.Now()
	if err := l.conn.Call(ctx, "inspect-delta", &q, &r); err != nil {
		return v1.Inventory{}, err
	}
	// The channel validates both IDs. Only the all-empty response permits
	// another inspection. A fault is never a reason to replay an operation.
	if r == (v1.DeltaInventory{}) {
		return v1.Inventory{}, nil
	}
	return v1.Inventory{SnapshotID: r.SnapshotID, Owned: base, Current: base}, nil
}

// InspectChanges uses a separate capability because the existing delta reply
// attests to every managed path. Only the all-empty reply requests a full scan.
func (l *wireLease) InspectChanges(ctx context.Context, base, files []workspace.File) (bool, error) {
	d, ok := v1.NewDelta(l.ref.LeaseID, base, files)
	if !l.changes || !ok || len(d.Updates) == 0 {
		return false, nil
	}
	q := v1.Changes(d)
	var r v1.ChangesInventory
	if err := l.conn.Call(ctx, "inspect-changes", &q, &r); err != nil {
		return false, err
	}
	if r == (v1.ChangesInventory{}) {
		return false, nil
	}
	l.snapshot, l.proposal, l.owned = r.SnapshotID, files, base
	for _, update := range q.Updates {
		l.paths = append(l.paths, update.Path)
	}
	return true, nil
}
