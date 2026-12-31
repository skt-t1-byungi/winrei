//go:build winrei_sync

package host

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

func TestLiveSyncAudit(t *testing.T) {
	l := newLoopback(t, "wait")
	caps := []string{"workspace", v1.SyncCapability, v1.ChangesCapability}
	p := l.connect(append(caps, "foreground", "live")...)
	lease := p.syncInput()
	r := p.call("start", &v1.Start{LeaseID: lease.LeaseID, Request: p.req, Mode: "background"}).(*contract.Result)
	defer killLive(l.admitted())
	p.call("close", lease)
	q := &v1.Audit{Target: v1.Target{Key: r.Key, RunID: r.RunID}}
	p.receive(p.send("audit", q), "unsupported")
	a := l.connect(append(caps, v1.AuditCapability)...)
	check := func(id string) {
		t.Helper()
		got := a.call("audit", q).(*v1.Audited)
		if *got != (v1.Audited{StartID: id, EndID: id}) {
			t.Fatal(got)
		}
	}
	check("") // no baseline yet
	foreign := *q
	foreign.Target.RunID = "other"
	a.receive(a.send("audit", &foreign), "stale")
	// A different control channel can already have the writer. An audit
	// cannot take it or issue a snapshot of its own.
	lease = p.call("sync", &v1.Sync{Target: q.Target}).(*v1.Lease)
	p.call("inspect", &v1.Inspect{LeaseID: lease.LeaseID, Files: p.in.Files})
	check(p.req.InputID)
	a.receive(a.send("inspect", &v1.Inspect{LeaseID: lease.LeaseID, Files: p.in.Files}), "stale")
	p.call("close", lease)
	lease = a.call("sync", &v1.Sync{Target: q.Target}).(*v1.Lease)
	a.receive(a.send("audit", q), "busy")
	a.call("close", lease)
	dir := filepath.Join(l.h.base(l.who, l.req.Key), "work")
	name := filepath.Join(dir, p.in.Files[0].Path)
	if err := os.WriteFile(name, []byte("windows edit"), 0600); err != nil {
		t.Fatal(err)
	}
	check("")
	if b, err := os.ReadFile(name); err != nil || string(b) != "windows edit" {
		t.Fatal("audit changed PC input", err)
	}
}

// Stop at the watcher's inter-batch cancellation poll outside both locks.
type auditBoundary struct {
	context.Context
	before func()
}

func (c auditBoundary) Done() <-chan struct{} {
	c.before()
	return c.Context.Done()
}

// Distinct channels have distinct Host values. Run a scoped commit between
// two batches, updating a path on each side of the cursor. No sleeps or
// timing assumptions about how long a Windows hash pass takes.
func TestLiveSyncAuditInterleavedCommit(t *testing.T) {
	h, who, r, in := fixture(t, "wait")
	for i := range 257 {
		name := fmt.Sprintf("audit-%03d.txt", i)
		b := []byte("old")
		in.Files = append(in.Files, fileOf(name, b))
		in.Payload[name] = b
	}
	r.InputID = workspace.InputID(in.Files)
	launch := acquireLease(t, h, who, r)
	launch.allowSync = true
	commitLease(t, launch, in)
	j, _, err := launch.Start(t.Context(), v1.Start{LeaseID: launch.ID, Request: r, Mode: "background"})
	if err != nil {
		t.Fatal(err)
	}
	defer killLive(j)
	target := v1.Target{Key: r.Key, RunID: j.ID()}
	writer, err := h.acquireSync(who, target)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	writer.watchChanges = true
	proposed(t, writer, in.Files)

	budget := Budget{Files: v1.MaxFiles, InputBytes: v1.MaxInputSize}
	other := &Host{Policy: h.Policy, shared: h.registry()}
	n := 0
	next := slices.Clone(in.Files)
	probe := auditBoundary{t.Context(), func() {
		n++
		// Baseline, first batch, second batch.
		if n != 3 {
			return
		}
		if _, err := h.audit(t.Context(), who, target, budget); !errors.Is(err, ErrBusy) {
			t.Fatal("second audit", err)
		}
		send := map[string]io.Reader{}
		for _, i := range []int{3, len(next) - 1} {
			edit := []byte("updated")
			next[i] = fileOf(next[i].Path, edit)
			send[next[i].Path] = bytes.NewReader(edit)
		}
		d, ok := v1.NewDelta(writer.ID, in.Files, next)
		if !ok {
			t.Fatal("bad fixture")
		}
		inv, err := writer.inspectChanges(v1.Changes(d), budget)
		if err != nil || inv.SnapshotID == "" {
			t.Fatal("writer starved", err)
		}
		q := v1.Commit{LeaseID: writer.ID, SnapshotID: inv.SnapshotID, InputID: d.InputID}
		if _, err = writer.Commit(t.Context(), q, send); err != nil {
			t.Fatal("scoped commit", err)
		}
	}}
	got, err := other.audit(probe, who, target, budget)
	if err != nil || n < 4 || got.StartID != r.InputID || got.EndID != workspace.InputID(next) || got.StartID == got.EndID {
		t.Fatal("stale audit", got, err, n)
	}
	if got, err = h.audit(t.Context(), who, target, budget); err != nil || got.StartID != workspace.InputID(next) || got.EndID != got.StartID {
		t.Fatal("follow-up", got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = h.audit(ctx, who, target, budget); !errors.Is(err, context.Canceled) {
		t.Fatal("ignored cancellation", err)
	}
	if _, err = h.audit(t.Context(), who, target, Budget{Files: 1, InputBytes: 1}); !errors.Is(err, ErrCapacity) {
		t.Fatal("ignored budget", err)
	}
	proposed(t, writer, next)
	if err := h.Policy.Pause(true); err != nil {
		t.Fatal(err)
	}
	if err := h.Policy.Pause(false); err != nil {
		t.Fatal(err)
	}
	if _, err = h.audit(t.Context(), who, target, budget); !errors.Is(err, access.ErrDenied) {
		t.Fatal("reused grant", err)
	}
}
