package client

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/activity"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

const auditInterval = 30 * time.Second

// If a full reconciliation consumed the entire period, give the disks a
// rest instead of immediately starting another pass. Queued events still
// run on the next tick. The Host independently enforces registration age.
func nextAudit(start, finished time.Time) time.Time {
	due := start.Add(auditInterval)
	if !due.After(finished) {
		return finished.Add(auditInterval)
	}
	return due
}

// Only the watch loop owns the manifest, event stream, history and writer.
// The worker reads both trees independently. Its results are hints, never
// receipts or a replacement for a newer checkpoint.
type watchAudit struct {
	started   time.Time
	history   []string
	read      chan struct{}
	rechecked map[string]bool
	cancel    context.CancelFunc
	done      chan struct{}
	mac       workspace.Manifest
	pc        v1.Audited
}

func (w *watchBase) stopAudit() {
	if a := w.audit; a != nil {
		a.cancel()
		<-a.done
		w.audit = nil
	}
}

func (w *watchBase) beginAudit(ctx context.Context, c Client, job activity.Entry) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	a := &watchAudit{
		started: time.Now(), history: []string{w.manifest.InputID}, cancel: cancel,
		read: make(chan struct{}), done: make(chan struct{}),
	}
	w.audit = a
	go func() {
		defer close(a.done)
		defer cancel()
		a.mac, a.pc = c.audit(ctx, job, a.read)
	}()
}

// Use a separate authenticated channel with no writer reservation. A timeout,
// unsupported peer or ambiguous read requires the normal full reconciliation.
func (c Client) audit(ctx context.Context, job activity.Entry, read chan struct{}) (workspace.Manifest, v1.Audited) {
	var miss v1.Audited
	k := keyFor(job)
	h, ok := c.Host.(*remote)
	if !ok {
		return workspace.Manifest{}, miss
	}
	opts, scope, err := c.scope()
	if err != nil || scope.DeviceID != k.DeviceID || scope.WorkspaceID != k.WorkspaceID {
		return workspace.Manifest{}, miss
	}
	if _, err = c.ready(ctx, k, false); err != nil {
		return workspace.Manifest{}, miss
	}
	conn, err := h.open(ctx, k, []string{"workspace", v1.SyncCapability, v1.ChangesCapability, v1.AuditCapability})
	if err != nil {
		return workspace.Manifest{}, miss
	}
	defer conn.Close()
	// Reuse the authorization check on this connection, only when idle.
	c.Host = &remote{lease: &wireLease{conn: conn}}
	opts.Live, opts.WatchOutput = true, c.WatchOutput
	if c.prepare(ctx, &opts, k) != nil || opts.CheckAccess() != nil {
		return workspace.Manifest{}, miss
	}

	var reply v1.Audited
	q := v1.Audit{Target: v1.Target{Key: k, RunID: job.RunID}}
	remoteDone := make(chan error, 1)
	go func() { remoteDone <- conn.Call(ctx, "audit", &q, &reply) }()
	m, err := workspace.Preview(ctx, opts)
	if errors.Is(err, workspace.ErrSourceChanged) {
		// An editor can move its temporary file during the directory walk.
		m, err = workspace.Preview(ctx, opts)
	}
	close(read)
	if <-remoteDone != nil || err != nil || ctx.Err() != nil || opts.CheckAccess() != nil {
		return workspace.Manifest{}, miss
	}
	return m, reply
}

// Only suppress an old difference when the writer started a fresh read
// after the local scan finished and successfully reverified that file.
// Pending filesystem notifications are always processed independently.
func (a *watchAudit) afterRead() bool {
	if a != nil {
		select {
		case <-a.read:
			return true
		default:
		}
	}
	return false
}

func (a *watchAudit) advance(id string, paths []string, afterRead bool) {
	a.history = append(a.history, id)
	if afterRead {
		if a.rechecked == nil {
			a.rechecked = make(map[string]bool)
		}
		for _, p := range paths {
			a.rechecked[p] = true
		}
	}
}

// Both endpoints must have occurred in order on *this* watch. A full
// reconciliation, error or detach cancels and joins the worker first.
// Re-read any local difference against the current manifest, including a
// missed event or an older version of a file already replaced while scanning.
func (a *watchAudit) compare(m workspace.Manifest) watchEvents {
	first := slices.Index(a.history, a.pc.StartID)
	if first < 0 || !slices.Contains(a.history[first:], a.pc.EndID) || a.history[len(a.history)-1] != m.InputID ||
		a.mac.WorkspaceID != m.WorkspaceID || a.mac.SelectionID != m.SelectionID ||
		a.mac.Architecture != m.Architecture || len(a.mac.Files) != len(m.Files) {
		return watchEvents{full: true}
	}
	var b watchEvents
	for i, f := range m.Files {
		if a.mac.Files[i].Path != f.Path {
			return watchEvents{full: true}
		}
		if a.mac.Files[i] != f && !a.rechecked[f.Path] {
			if len(b.paths) == v1.MaxUpdates {
				return watchEvents{full: true}
			}
			b.paths = append(b.paths, f.Path)
		}
	}
	return b
}

// A successful save never postpones the next audit. Do not wait for an
// in-flight scan to service events or let scans accumulate behind a writer.
func (w *watchBase) wait(ctx context.Context, c Client, job activity.Entry, root string) ([]string, error) {
	delay := 25 * time.Millisecond
	if w.poll == nil {
		delay = 2 * time.Second
	}
	ticker := time.NewTicker(delay)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
		}
		if w.poll == nil {
			return nil, nil
		}
		if s := w.session; s != nil && s.idle != nil && time.Now().After(s.until) {
			s.close()
		}
		if w.audit == nil && !time.Now().Before(w.fullAfter) {
			w.beginAudit(ctx, c, job)
		}
		var due watchEvents
		if a := w.audit; a != nil {
			select {
			case <-a.done:
				w.stopAudit()
				due = a.compare(w.manifest)
				if due.full {
					return nil, nil
				}
				w.fullAfter = a.started.Add(auditInterval)
			default:
			}
		}
		// Drain coalesced source events while the disks are busy. Only the
		// watch loop touches the stream, including this last tick of a scan.
		b := w.candidates(ctx, root, w.audit != nil || len(due.paths) != 0)
		if b.full {
			return nil, nil
		}
		for _, p := range due.paths {
			if !slices.Contains(b.paths, p) {
				b.paths = append(b.paths, p)
			}
		}
		if len(b.paths) > v1.MaxUpdates {
			return nil, nil
		}
		if len(b.paths) > 0 {
			return b.paths, nil
		}
	}
}
