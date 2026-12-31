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

var ErrUnstableSource = errors.New("source files kept changing; pause writes or move generated output outside the project before resuming sync")
var ErrNoSync = errors.New("live sync requires matching WinRei builds with live sync enabled")
var ErrNotLive = errors.New("choose a running job started with run --live and --background or --gui")

// SyncResult describes verified files only. It never changes the run's launch
// receipt or says that the program noticed or accepted an edit.
type SyncResult struct {
	RunID   string `json:"run"`
	InputID string `json:"input"`
	Sent    int    `json:"sent"`
	Deleted int    `json:"deleted"`
	Bytes   int64  `json:"bytes"`
}

type syncHost interface {
	AcquireSync(context.Context, v1.Target) (workspace.Lease, error)
}

// Only a successful watch checkpoint can supply a dictionary to a later
// poll. It is not a substitute for inspecting either side.
type watchBase struct {
	input string
	files []workspace.File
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
	conn, err := h.open(ctx, target.Key, append(caps, v1.DeltaCapability))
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
	h.lease = &wireLease{conn: conn, ref: ref, delta: delta}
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
	return c.sync(ctx, t, &watchBase{})
}

type SyncConflict struct {
	ID    string
	Files workspace.Conflicts
}

func (e SyncConflict) Error() string { return e.Files.Error() }
func (e SyncConflict) Unwrap() error { return e.Files }

func (c Client) sync(ctx context.Context, job activity.Entry, previous *watchBase) (SyncResult, error) {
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
	d, err := c.ready(ctx, k, false)
	if err != nil {
		return result, err
	}
	if base, ok := c.Host.(*remote); ok {
		c.Host = &remote{open: base.open}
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
	w.LastVerified = previous.input
	var proposed []workspace.File
	w.CheckInput = func(m workspace.Manifest) error {
		proposed = m.Files
		if m.SelectionID != job.LiveSelection {
			return workspace.ErrSelectionChanged
		}
		if m.Architecture != "" && m.Architecture != d.Arch {
			return fmt.Errorf("requested %s requires a matching PC (selected %s)", m.Architecture, d.Arch)
		}
		return nil
	}
	err = workspace.Sync(ctx, w, syncPeer{host: h, target: t, base: previous.files}, func(v workspace.Verified) error {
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
	if result.InputID != "" {
		*previous = watchBase{input: result.InputID, files: proposed}
	}
	return result, nil
}

// Watch subscribes before the first reconciliation. One dirty bit coalesces
// bursts, including saves during a transfer. Notifications never supply paths
// or bytes. Periodic reconciliation catches lost events and remote-only edits.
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
	interval := 30 * time.Second
	if changed == nil {
		interval = 2 * time.Second
	}
	var previous watchBase
	retries, sourceRetries := 0, 0
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		r, err := c.sync(ctx, t, &previous)
		if err != nil {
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
		next := time.Now().Add(interval)
		for {
			delay := interval
			if changed != nil {
				delay = 100 * time.Millisecond
			}
			select {
			case <-ctx.Done():
				// Stopping between verified batches has no pending transfer.
				if ctx.Err() == context.Canceled {
					return nil
				}
				return ctx.Err()
			case <-time.After(delay):
			}
			if changed == nil || changed() || !time.Now().Before(next) {
				break
			}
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
