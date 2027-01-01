package host

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/objects"
	"github.com/skt-t1-byungi/winrei/internal/host/prereq"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/desktop"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"golang.org/x/sys/windows"
)

const idleLimit = 120 * time.Second

// Only the control loop owns the lease and snapshot. SFTP can read the
// epoch concurrently but never accesses the lease or the execution tree.
type control struct {
	gate     *Gateway
	who      access.Principal
	hello    v1.Hello
	store    *objects.Store
	epoch    atomic.Pointer[string]
	lease    *Lease
	snapshot string
	changed  map[string]workspace.File
}

func (c *control) has(capability string) bool {
	return slices.Contains(c.hello.Capabilities, capability)
}

func (c *control) authorize() error {
	generation := c.epoch.Load()
	if generation == nil {
		return access.ErrDenied
	}
	return c.gate.host.grants().AdmitGeneration(c.who, *generation, func() error { return nil })
}

func (c *control) reset() error {
	c.snapshot = ""
	c.changed = nil
	return c.store.Reset()
}

func (c *control) release() error {
	c.epoch.Store(nil)
	err := c.reset()
	if c.lease != nil {
		err = errors.Join(err, c.lease.Close())
		c.lease = nil
	}
	return err
}

func (g *Gateway) serveControl(ctx context.Context, who access.Principal, rw, data io.ReadWriteCloser) error {
	c := &control{gate: g, who: who}
	// Bound partial frames, slow readers and abandoned leases. An admitted
	// foreground wait has its own lifetime and never times out the job.
	idle := watchIdle(func() { rw.Close() })
	c.store = objects.New(g.host.Policy.Dir, c.authorize, idle.progress)
	c.store.Verifying = idle.begin
	var workers sync.WaitGroup
	workers.Go(func() {
		if c.store.Serve(data) != nil {
			rw.Close()
		}
	})
	defer func() {
		rw.Close()
		data.Close()
		workers.Wait()
		idle.timer.Stop()
		c.release()
	}()
	// Grant EOF may close the worker's control handle before its peer EOF
	// arrives. Only a read between frames is a clean disconnect. Count the
	// length prefix too, so losing the entire body still reports truncation.
	const frameBytes = 4 + v1.MaxFrame
	input := io.LimitedReader{R: rw}
	for next := uint32(1); next != 0; next++ {
		input.N = frameBytes
		f, err := v1.Read(&input)
		if err != nil {
			if errors.Is(context.Cause(ctx), errGrantDisconnect) && (errors.Is(err, os.ErrClosed) || errors.Is(err, io.ErrClosedPipe)) {
				err = io.EOF
			}
			if errors.Is(err, io.EOF) && input.N != frameBytes {
				return io.ErrUnexpectedEOF
			}
			return err
		}
		if f.Reply || f.Seq != next || ctx.Err() != nil {
			return v1.ErrFrame
		}
		resume := idle.begin()
		reply := c.answer(ctx, f)
		if inline, ok := f.Body.(*v1.Inline); ok {
			clear(inline.Data)
		}
		if !f.Match(reply) {
			return v1.ErrFrame
		}
		b, err := v1.Encode(reply)
		if err != nil {
			return err
		}
		// Recheck after encoding a potentially large inventory, log or PNG
		// reference. Never hold the policy lock during socket writes. A lost
		// post-dispatch response requires lookup, never a blind resubmission.
		if reply.Fault == "" && c.epoch.Load() != nil && f.Op != "revoke" && f.Op != "status" && c.authorize() != nil {
			return access.ErrDenied
		}
		resume()
		if n, err := rw.Write(b); err != nil || n != len(b) {
			return io.ErrShortWrite
		}
		if next == 1 && reply.Fault != "" || f.Op == "revoke" && reply.Fault == "" || reply.Fault == "denied" {
			return nil
		}
	}
	return v1.ErrFrame
}

func fault(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, access.ErrDenied):
		return "denied"
	case errors.Is(err, ErrCapacity):
		return "limit"
	case errors.Is(err, ErrBusy):
		return "busy"
	case errors.Is(err, ErrConflict):
		return "conflict"
	case errors.Is(err, v1.ErrFrame):
		return "invalid"
	case errors.Is(err, ErrTransfer), errors.Is(err, objects.ErrTransfer):
		return "transfer-failed"
	case errors.Is(err, ErrInstance), errors.Is(err, ErrStale):
		return "stale"
	case errors.Is(err, os.ErrNotExist):
		return "not-found"
	case errors.Is(err, ErrLookup), errors.Is(err, desktop.ErrSettings):
		return "unknown"
	}
	return "unavailable"
}

// Distinguish unsupported capability sets and interoperability quotas
// from malformed input without granting any unnegotiated capability.
func requestFault(f v1.Frame) string {
	switch q := f.Body.(type) {
	case *v1.Changes:
		return requestFault(v1.Frame{Body: (*v1.Delta)(q)})
	case *v1.Delta:
		if len(q.Updates) > v1.MaxUpdates {
			return "limit"
		}
		return requestFault(v1.Frame{Body: &v1.Inspect{Files: q.Updates}})
	case *v1.Inspect:
		if len(q.Files) > v1.MaxFiles {
			return "limit"
		}
		left := int64(v1.MaxInputSize)
		for _, file := range q.Files {
			if file.Size < 0 {
				return "invalid"
			}
			if file.Size > v1.MaxFileSize || file.Size > left {
				return "limit"
			}
			left -= file.Size
		}
	case *v1.Inline:
		if len(q.Data) > v1.MaxInline || q.Transfer.File.Size > v1.MaxInline {
			return "limit"
		}
	case *v1.Transfer:
		if q.File.Size > v1.MaxFileSize {
			return "limit"
		}
	case *v1.Commit:
		if len(q.UseMac) > v1.MaxFiles {
			return "limit"
		}
	}
	return "invalid"
}

func (c *control) answer(ctx context.Context, f v1.Frame) v1.Frame {
	rep := v1.Frame{Version: v1.Version, Seq: f.Seq, Reply: true, Op: f.Op, Body: &v1.Empty{}}
	fail := func(reason string) v1.Frame { rep.Body = &v1.Empty{}; rep.Fault = reason; return rep }
	p := c.gate.host.grants()
	paused, epoch, err := p.Access(c.who)
	if err != nil {
		return fail("denied")
	}
	if f.Op == "hello" {
		hello := *f.Body.(*v1.Hello)
		if hello.DeviceID != c.who.Device {
			return fail("denied")
		}
		if hello.Accept(hello) != nil {
			return fail("unsupported")
		}
		c.hello = hello
		rep.Body = &hello
		return rep
	}
	// Even an invalid control operation ends the preceding read slot.
	pending := c.store.Next()
	if c.hello.CheckRequest(f, f.Seq) != nil {
		full := v1.Hello{DeviceID: c.hello.DeviceID, Capabilities: []string{"workspace", "foreground", "live", "desktop", "replace", "pull", "logs", "force", "label", "tail", "adopt", "name", "console", "account"}}
		if v1.ControlEnabled {
			full.Capabilities = append(full.Capabilities, v1.ControlCapability, v1.InputCapability)
		}
		if (f.Op == "sync" || f.Op == "stage-inline" || f.Op == "audit" || f.Op == "inspect-delta" || f.Op == "inspect-changes") && v1.SyncEnabled {
			full.Capabilities = append(full.Capabilities, v1.SyncCapability, v1.DeltaCapability, v1.ChangesCapability, v1.AuditCapability, v1.InlineCapability)
		}
		if full.CheckRequest(f, f.Seq) == nil {
			return fail("unsupported")
		}
		return fail(requestFault(f))
	}
	if f.Op == "revoke" {
		if err := p.RevokeEnrollment(c.who); err != nil {
			return fail(fault(err))
		}
		return rep
	}
	// A small inline stage carries bytes in the next request. Once this
	// channel has reserved a live job, its pre-upload status must still
	// name a usable grant. A new, allowed device epoch is insufficient.
	liveStatus := f.Op == "status" && !paused && c.has(v1.InlineCapability) && c.lease != nil && c.lease.live != nil
	if prev := c.epoch.Load(); prev != nil && (*prev != epoch || paused) {
		if err := c.release(); err != nil {
			return fail("unavailable")
		}
		if liveStatus {
			return fail("stale")
		}
	}
	if pending != nil {
		return fail(fault(pending))
	}
	if f.Op == "status" {
		// Pausing WinRei does not affect Remote Desktop.
		s := v1.Status{Access: "allowed", Desktop: "unavailable", RDP: prereq.RemoteDesktop()}
		if paused {
			s.Access = "paused"
			s.Desktop = "unknown"
		} else {
			switch desktop.Status() {
			case "available":
				s.Desktop = "ready"
			case "locked-or-secure":
				s.Desktop = "locked"
			}
		}
		if liveStatus {
			if err := c.lease.Check(); err != nil {
				return fail(fault(errors.Join(err, c.release())))
			}
		}
		rep.Body = &s
		return rep
	}
	if paused {
		return fail("paused")
	}
	c.epoch.Store(&epoch)
	rep.Body, err = c.dispatch(ctx, f)
	// An operation can outlive access. Never convert an admitted submission
	// to a pre-launch fault or send a stale output after pause+resume.
	paused, after, authErr := p.Access(c.who)
	if authErr != nil || paused || epoch != after {
		reason := "denied"
		if authErr == nil {
			reason = "paused"
		}
		c.release()
		if r, ok := rep.Body.(*contract.Result); ok && r != nil && r.VerifiedInputID != "" && (r.RunID != "" || r.State == contract.Unknown) {
			r.State, r.Exit, r.Reason = contract.Unknown, nil, reason
			return rep
		}
		if action, ok := f.Body.(*v1.Interaction); ok && action.ActionID != "" && action.Kind != "status" {
			return fail("unknown") // a pause can race the native call
		}
		return fail(reason)
	}
	if err != nil {
		return fail(fault(err))
	}
	return rep
}

func (c *control) inspect(q v1.Inspect, delta *v1.Delta) (any, error) {
	if err := c.reset(); err != nil {
		return nil, err
	}
	r, err := c.lease.inspect(q, delta, c.gate.budget)
	if err != nil {
		return nil, err
	}
	files := q.Files
	if delta != nil {
		if r.SnapshotID == "" {
			return &v1.DeltaInventory{}, nil
		}
		// All other files were just observed at their accepted versions.
		files = delta.Updates
	}
	c.snapshot = r.SnapshotID
	c.changed = workspace.Index(files)
	for _, file := range r.Current {
		if len(c.changed) == 0 {
			break
		}
		if c.changed[file.Path] == file {
			delete(c.changed, file.Path)
		}
	}
	if delta != nil {
		return &v1.DeltaInventory{SnapshotID: r.SnapshotID, BaseID: delta.BaseID, InputID: delta.InputID}, nil
	}
	return &r, nil
}

func (c *control) dispatch(ctx context.Context, f v1.Frame) (any, error) {
	switch q := f.Body.(type) {
	case *v1.Acquire:
		if c.lease != nil {
			return nil, ErrBusy
		}
		l, err := c.gate.host.Acquire(c.who, *q)
		if err != nil {
			return nil, err
		}
		l.adopt, l.tail = c.has("adopt"), c.has("tail")
		l.allowSync = c.has(v1.SyncCapability)
		c.lease = l
		return &v1.Lease{LeaseID: l.ID}, nil
	case *v1.Audit:
		if c.lease != nil {
			return nil, ErrBusy
		}
		return c.gate.host.audit(ctx, c.who, q.Target, c.gate.budget)
	case *v1.Sync:
		if c.lease != nil {
			return nil, ErrBusy
		}
		l, err := c.gate.host.acquireSync(c.who, q.Target)
		if err != nil {
			return nil, err
		}
		l.watchChanges = c.has(v1.ChangesCapability)
		c.lease = l
		return &v1.Lease{LeaseID: l.ID}, nil
	case *v1.Lookup:
		return c.lookup(q.Key, q.InputID, q.RunID)
	case *v1.Label:
		return &v1.Empty{}, c.gate.host.grants().SetLabel(c.who, q.Name)
	case *v1.Empty: // the operations without arguments
		switch f.Op {
		case "console":
			number, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetOEMCP").Call()
			return &v1.Console{CodePage: uint32(number)}, nil
		case "account":
			return account()
		case "signin":
			if err := desktop.Ready(); err != nil {
				return nil, err
			}
			// Again right before it opens, for the same access as this request.
			// Windows may take its time then, and a pause must not wait for
			// that, so it stays out of the lock.
			if err := c.authorize(); err != nil {
				return nil, err
			}
			return &v1.Empty{}, desktop.OpenSignInOptions()
		}
		name, err := os.Hostname()
		if err == nil && !v1.ValidName(name) {
			err = errors.New("computer name cannot be shown")
		}
		return &v1.Label{Name: name}, err
	case *v1.Snapshot:
		return c.visualSnapshot(ctx, *q)
	case *v1.Interaction:
		return c.interact(ctx, *q)
	case *v1.Log, *v1.Selection, *v1.Placement, *v1.Target:
		return c.evidence(f)
	}
	l := c.lease
	if l == nil {
		return nil, ErrStale
	}
	var id string
	switch q := f.Body.(type) {
	case *v1.Changes:
		id = q.LeaseID
	case *v1.Delta:
		id = q.LeaseID
	case *v1.Inspect:
		id = q.LeaseID
	case *v1.Inline:
		id = q.Transfer.LeaseID
	case *v1.Transfer:
		id = q.LeaseID
	case *v1.Commit:
		id = q.LeaseID
	case *v1.Lease:
		id = q.LeaseID
	case *v1.Start:
		id = q.LeaseID
	case *v1.Pull:
		id = q.LeaseID
	}
	if id != l.ID {
		return nil, ErrStale
	}
	switch q := f.Body.(type) {
	case *v1.Inspect:
		return c.inspect(*q, nil)
	case *v1.Delta:
		return c.inspect(v1.Inspect{}, q)
	case *v1.Changes:
		if err := c.reset(); err != nil {
			return nil, err
		}
		r, err := l.inspectChanges(*q, c.gate.budget)
		if err == nil && r.SnapshotID != "" {
			c.snapshot = r.SnapshotID
			c.changed = workspace.Index(q.Updates)
		}
		return &r, err
	case *v1.Inline:
		slot := q.Transfer
		if slot.SnapshotID != c.snapshot || l.live == nil || l.changes == nil {
			return nil, ErrStale
		}
		if len(c.changed) != 1 || c.changed[slot.File.Path] != slot.File {
			return nil, ErrTransfer
		}
		if err := l.Check(); err != nil {
			return nil, err
		}
		if err := c.store.Inline(slot.File, q.Data); err != nil {
			return nil, err
		}
		return &v1.Empty{}, l.Check()
	case *v1.Transfer:
		if q.SnapshotID != c.snapshot {
			return nil, ErrStale
		}
		if f.Op == "stage" {
			if l.live != nil {
				if err := l.Check(); err != nil {
					return nil, err
				}
			}
			if c.changed[q.File.Path] != q.File {
				return nil, ErrTransfer
			}
			slot, err := c.store.Upload(q.File)
			return &slot, err
		}
		r, err := l.Read(*q)
		if err != nil {
			return nil, err
		}
		slot, err := c.store.Download(q.File, r)
		return &slot, err
	case *v1.Commit:
		if q.SnapshotID != c.snapshot {
			return nil, ErrStale
		}
		uploads, err := c.store.TakeUploads()
		if err != nil {
			return nil, errors.Join(err, c.reset())
		}
		r, err := l.Commit(ctx, *q, uploads)
		return &r, errors.Join(err, c.reset())
	case *v1.Lease:
		if f.Op == "close" {
			return &v1.Empty{}, c.release()
		}
		if err := c.reset(); err != nil {
			return nil, err
		}
		r, err := l.Current()
		return &r, err
	case *v1.Pull:
		r, file, err := l.Pull(q.Path)
		if err != nil {
			return nil, err
		}
		slot, err := c.store.Download(file, r)
		return &slot, err
	case *v1.Start:
		if err := c.reset(); err != nil {
			return nil, err
		}
		return c.start(ctx, *q)
	}
	return nil, v1.ErrFrame
}
