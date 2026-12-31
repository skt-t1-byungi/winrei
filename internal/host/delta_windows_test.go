//go:build winrei_sync

package host

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/host/local"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

func TestLiveSyncDelta(t *testing.T) {
	l := newLoopback(t, "wait")
	p := l.connect("workspace", "foreground", "live", v1.SyncCapability, v1.DeltaCapability)
	lease := p.syncInput()
	base := l.in.Files
	next := slices.Clone(base)
	data := []byte("next")
	next[0] = fileOf(next[0].Path, data)
	d, ok := v1.NewDelta(lease.LeaseID, base, next)
	if !ok {
		t.Fatal("delta")
	}
	p.receive(p.send("inspect-delta", &d), "stale") // not a live lease
	r := p.call("start", &v1.Start{LeaseID: lease.LeaseID, Request: p.req, Mode: "background"}).(*contract.Result)
	defer killLive(l.admitted())
	p.call("close", lease)
	p.conn.Close()
	target := &v1.Sync{Target: v1.Target{Key: r.Key, RunID: r.RunID}}
	plain := l.connect("workspace", v1.SyncCapability)
	lease = plain.call("sync", target).(*v1.Lease)
	d.LeaseID = lease.LeaseID
	plain.receive(plain.send("inspect-delta", &d), "unsupported")
	plain.call("close", lease)
	plain.conn.Close()
	q := l.connect("workspace", v1.SyncCapability, v1.DeltaCapability)
	lease = q.call("sync", target).(*v1.Lease)
	d.LeaseID = lease.LeaseID
	inspect := func(delta v1.Delta, match bool) string {
		t.Helper()
		view := q.call("inspect-delta", &delta).(*v1.DeltaInventory)
		if (view.SnapshotID != "") != match {
			t.Fatalf("delta match = %v, want %v", view.SnapshotID != "", match)
		}
		return view.SnapshotID
	}
	stage := func() *v1.Commit {
		t.Helper()
		id := inspect(d, true)
		q.receive(q.send("stage", &v1.Transfer{LeaseID: d.LeaseID, SnapshotID: id, File: next[1]}), "transfer-failed")
		slot := q.call("stage", &v1.Transfer{LeaseID: d.LeaseID, SnapshotID: id, File: next[0]}).(*v1.Slot)
		q.objects().Upload(slot.Token, data)
		return &v1.Commit{LeaseID: d.LeaseID, SnapshotID: id, InputID: d.InputID}
	}
	verify, _ := v1.NewDelta(d.LeaseID, next, next)
	stale := stage()
	inspect(verify, false) // next has not been committed yet; invalidate upload
	q.receive(q.send("commit", stale), "stale")
	q.call("commit", stage())
	inspect(d, false)
	inspect(verify, true)

	// Same-size PC edit outside the delta must force a full inspection.
	pc := []byte("win")
	root := l.h.base(l.who, l.req.Key)
	if err := os.WriteFile(filepath.Join(root, "work", next[1].Path), pc, 0600); err != nil {
		t.Fatal(err)
	}
	inspect(verify, false)
	full := q.call("inspect", &v1.Inspect{LeaseID: d.LeaseID, Files: next}).(*v1.Inventory)
	if !slices.Equal(full.Owned, next) || !slices.Contains(full.Current, fileOf(next[1].Path, pc)) {
		t.Fatal("full inspection lost conflict")
	}
	q.call("close", lease)
}

func TestLiveSyncDeltaBase(t *testing.T) {
	h, who, r, in := fixture(t, "wait")
	slices.Reverse(in.Files) // accepted Mac order differs from the sorted inventory
	r.InputID = workspace.InputID(in.Files)
	l := acquireLease(t, h, who, r)
	l.allowSync = true
	commitLease(t, l, in)
	job, _, err := l.Start(t.Context(), v1.Start{LeaseID: l.ID, Request: r, Mode: "background"})
	if err != nil || job == nil {
		t.Fatal("start", err)
	}
	defer killLive(job)
	update, err := h.acquireSync(who, v1.Target{Key: r.Key, RunID: job.ID()})
	if err != nil {
		t.Fatal(err)
	}
	defer update.Close()
	check := func(b Budget, want error, match bool) {
		t.Helper()
		d, ok := v1.NewDelta(update.ID, in.Files, in.Files)
		if !ok {
			t.Fatal("delta")
		}
		v, err := update.inspect(v1.Inspect{}, &d, b)
		if !errors.Is(err, want) || (v.SnapshotID != "") != match || (update.view != nil) != match || update.snapshot != v.SnapshotID {
			t.Fatalf("match = %v, want %v, err = %v", v.SnapshotID != "", match, err)
		}
	}
	budget := Budget{Files: len(in.Files), InputBytes: loopbackInput}
	check(budget, nil, true)
	check(Budget{Files: 1, InputBytes: loopbackInput}, ErrCapacity, false)
	check(Budget{Files: budget.Files, InputBytes: 1}, ErrCapacity, false)

	// Current and owned still agree, but neither matches the new base.
	pc := []byte("win")
	in.Files[0] = fileOf(in.Files[0].Path, pc)
	if err := local.Write(filepath.Join(l.base, "accepted.dat"), in.Files); err != nil {
		t.Fatal(err)
	}
	check(budget, nil, false)
	// Now current matches the accepted base, but ownership still differs.
	if err := os.WriteFile(filepath.Join(l.base, "work", in.Files[0].Path), pc, 0600); err != nil {
		t.Fatal(err)
	}
	check(budget, nil, false)
	killLive(job)
	check(budget, ErrInstance, false)
}
