//go:build winrei_sync

package host

import (
	"bytes"
	"errors"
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

func TestLiveSyncChanges(t *testing.T) {
	l := newLoopback(t, "wait")
	caps := []string{"workspace", v1.SyncCapability, v1.DeltaCapability, v1.ChangesCapability}
	p := l.connect(append(caps, "foreground", "live")...)
	lease := p.syncInput()
	base := slices.Clone(l.in.Files)
	next := slices.Clone(base)
	edit := []byte("new")
	next[1] = fileOf(next[1].Path, edit)
	diff, ok := v1.NewDelta(lease.LeaseID, base, next)
	if !ok {
		t.Fatal("setup")
	}
	d := v1.Changes(diff)
	p.receive(p.send("inspect-changes", &d), "stale")
	r := p.call("start", &v1.Start{LeaseID: lease.LeaseID, Request: p.req, Mode: "background"}).(*contract.Result)
	defer killLive(l.admitted())
	p.call("close", lease)
	p.conn.Close()
	acquire := &v1.Sync{Target: v1.Target{Key: r.Key, RunID: r.RunID}}
	q := l.connect(caps[:3]...)
	lease = q.call("sync", acquire).(*v1.Lease)
	d.LeaseID = lease.LeaseID
	q.receive(q.send("inspect-changes", &d), "unsupported")
	q.call("close", lease)
	q.conn.Close()

	q = l.connect(caps...)
	lease = q.call("sync", acquire).(*v1.Lease)
	inspect := func(expect bool) string {
		t.Helper()
		d.LeaseID = lease.LeaseID
		v := q.call("inspect-changes", &d).(*v1.ChangesInventory)
		if (v.SnapshotID != "") != expect {
			t.Fatalf("accepted incremental snapshot = %v, want %v", v.SnapshotID != "", expect)
		}
		return v.SnapshotID
	}
	inspect(false) // no full observation for this job
	live, _ := v1.NewDelta(lease.LeaseID, base, base)
	if q.call("inspect-delta", &live).(*v1.DeltaInventory).SnapshotID == "" {
		t.Fatal("full observation")
	}
	q.call("close", lease)
	q.conn.Close()
	// The next connection to the same job may use the baseline. An
	// unrelated Windows output is neither managed nor authorized to upload.
	dir := filepath.Join(l.h.base(l.who, l.req.Key), "work")
	if err := os.WriteFile(filepath.Join(dir, "app.log"), []byte("ready"), 0600); err != nil {
		t.Fatal(err)
	}
	q = l.connect(caps...)
	lease = q.call("sync", acquire).(*v1.Lease)
	snap := inspect(true)
	slot := func(f workspace.File) *v1.Transfer {
		return &v1.Transfer{LeaseID: d.LeaseID, SnapshotID: snap, File: f}
	}
	q.receive(q.send("stage", slot(next[0])), "transfer-failed")
	token := q.call("stage", slot(next[1])).(*v1.Slot)
	q.objects().Upload(token.Token, edit)
	// A running compiler can create an output beside the source during upload.
	output := filepath.Join(dir, filepath.Dir(next[1].Path), "build.log")
	if err := os.WriteFile(output, []byte("working"), 0600); err != nil {
		t.Fatal(err)
	}
	commit := &v1.Commit{LeaseID: d.LeaseID, SnapshotID: snap, InputID: d.InputID}
	q.call("commit", commit)
	q.receive(q.send("commit", commit), "stale")
	inspect(false) // old ID
	diff, _ = v1.NewDelta(lease.LeaseID, next, base)
	d = v1.Changes(diff)
	inspect(true)
	q.call("close", lease)
	q.conn.Close()
	// A fresh channel cannot reuse an abandoned inspection.
	q = l.connect(caps...)
	lease = q.call("sync", acquire).(*v1.Lease)
	inspect(false)
	full := &v1.Inspect{LeaseID: lease.LeaseID, Files: next}
	got := q.call("inspect", full).(*v1.Inventory)
	if !slices.Equal(got.Owned, next) || !slices.Equal(got.Current, next) {
		t.Fatal("ledger after incremental commit")
	}
	// A sharing violation can happen before any observable write.
	// A later request cannot skip the required new full baseline.
	lock, err := os.OpenFile(filepath.Join(dir, next[1].Path), os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	func() {
		defer lock.Close()
		inspect(false)
	}()
	inspect(false)
	q.call("inspect", full)
	// A same-length Windows edit to another managed path must force
	// an ordinary inventory, including when its mtime is restored.
	pc := filepath.Join(dir, next[0].Path)
	stat, err := os.Stat(pc)
	if err != nil {
		t.Fatal(err)
	}
	changed := bytes.Repeat([]byte("W"), int(stat.Size()))
	if err = os.WriteFile(pc, changed, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Chtimes(pc, stat.ModTime(), stat.ModTime()); err != nil {
		t.Fatal(err)
	}
	inspect(false)
	got = q.call("inspect", full).(*v1.Inventory)
	if !slices.Equal(got.Owned, next) || !slices.Contains(got.Current, fileOf(next[0].Path, changed)) {
		t.Fatal("missed conflict")
	}
	q.call("close", lease)
}

func TestLiveSyncChangesDuringUpload(t *testing.T) {
	for _, tc := range []struct {
		name  string
		index int
	}{{"target", 1}, {"sibling", 0}} {
		t.Run(tc.name, func(t *testing.T) {
			h, who, r, in := fixture(t, "wait")
			l := acquireLease(t, h, who, r)
			l.allowSync = true
			commitLease(t, l, in)
			j, _, err := l.Start(t.Context(), v1.Start{LeaseID: l.ID, Request: r, Mode: "background"})
			if err != nil {
				t.Fatal(err)
			}
			defer killLive(j)
			a, err := h.acquireSync(who, v1.Target{Key: r.Key, RunID: j.ID()})
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			a.watchChanges = true
			proposed(t, a, in.Files)
			newBytes := []byte("new")
			next := slices.Clone(in.Files)
			next[1] = fileOf(next[1].Path, newBytes)
			d, _ := v1.NewDelta(a.ID, in.Files, next)
			if _, err = a.inspectChanges(v1.Changes(d), Budget{Files: 1, InputBytes: 1}); !errors.Is(err, ErrCapacity) {
				t.Fatal("quota ignored", err)
			}
			view, err := a.inspectChanges(v1.Changes(d), Budget{Files: v1.MaxFiles, InputBytes: v1.MaxInputSize})
			if err != nil || view.SnapshotID == "" || len(a.view.Current) != 1 {
				t.Fatal("preimage", err)
			}
			path := filepath.Join(a.base, "work", in.Files[tc.index].Path)
			if err := os.WriteFile(path, []byte("win"), 0600); err != nil {
				t.Fatal(err)
			}
			commit := v1.Commit{LeaseID: a.ID, SnapshotID: view.SnapshotID, InputID: d.InputID}
			_, err = a.Commit(t.Context(), commit, map[string]io.Reader{next[1].Path: bytes.NewReader(newBytes)})
			if !errors.Is(err, ErrConflict) {
				t.Fatal("granted stale move", err)
			}
			for i, f := range in.Files {
				b, e := os.ReadFile(filepath.Join(a.base, "work", f.Path))
				want := in.Payload[f.Path]
				if i == tc.index {
					want = []byte("win")
				}
				if e != nil || !bytes.Equal(b, want) {
					t.Fatal("input changed", i, e)
				}
			}
		})
	}
}

// Before publishing ownership the move handles have been released. Simulate
// a compiler that takes a read handle without sharing delete at that point.
type liveReader struct {
	Authority
	before func()
}

func (b liveReader) AdmitGeneration(who access.Principal, epoch string, op func() error) error {
	b.before()
	return b.Authority.AdmitGeneration(who, epoch, op)
}

func TestLiveSyncOutputAfterMove(t *testing.T) {
	h, who, r, in := fixture(t, "wait")
	l := acquireLease(t, h, who, r)
	l.allowSync = true
	commitLease(t, l, in)
	j, _, err := l.Start(t.Context(), v1.Start{LeaseID: l.ID, Request: r, Mode: "background"})
	if err != nil {
		t.Fatal(err)
	}
	defer killLive(j)
	a, err := h.acquireSync(who, v1.Target{Key: r.Key, RunID: j.ID()})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.watchChanges = true
	proposed(t, a, in.Files)
	edit := append(slices.Clone(in.Payload[in.Files[1].Path]), '!')
	next := slices.Clone(in.Files)
	next[1] = fileOf(next[1].Path, edit)
	d, _ := v1.NewDelta(a.ID, in.Files, next)
	budget := Budget{Files: v1.MaxFiles, InputBytes: v1.MaxInputSize}
	view, err := a.inspectChanges(v1.Changes(d), budget)
	if err != nil || view.SnapshotID == "" {
		t.Fatal("inspection", err)
	}
	dir := filepath.Join(a.base, "work")
	target := filepath.Join(dir, next[1].Path)
	output := filepath.Join(dir, "result.log")
	published := false
	var reader *os.File
	defer func() {
		if reader != nil {
			reader.Close()
		}
	}()
	h.authority = betweenMoves{liveReader{h.Policy, func() {
		if published && reader == nil {
			f, err := os.Open(target) // Windows os.Open denies delete sharing.
			if err != nil {
				t.Fatal(err)
			}
			reader = f
		}
	}}, func() {
		info, err := os.Stat(target)
		if err != nil {
			t.Fatal(err)
		}
		if published || info.Size() != int64(len(edit)) {
			return
		}
		tmp := filepath.Join(dir, "result.tmp")
		if err := os.WriteFile(tmp, []byte("ok"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(tmp, output); err != nil {
			t.Fatal(err)
		}
		published = true
	}}
	q := v1.Commit{LeaseID: a.ID, SnapshotID: view.SnapshotID, InputID: d.InputID}
	got, err := a.Commit(t.Context(), q, map[string]io.Reader{next[1].Path: bytes.NewReader(edit)})
	if err != nil || got.InputID != d.InputID || reader == nil {
		t.Fatal("output interfered with committed input", err)
	}
	if b, err := io.ReadAll(reader); err != nil || !bytes.Equal(b, edit) {
		t.Fatal("reader missed update", err)
	}
	if b, err := os.ReadFile(output); err != nil || string(b) != "ok" {
		t.Fatal("output lost", err)
	}
	reverse, _ := v1.NewDelta(a.ID, next, in.Files)
	if v, err := a.inspectChanges(v1.Changes(reverse), budget); err != nil || v.SnapshotID != "" {
		t.Fatal("reused uncertain observation", err)
	}
	full, err := a.Inspect(v1.Inspect{LeaseID: a.ID, Files: next})
	if err != nil || !slices.Equal(full.Owned, next) || !slices.Equal(full.Current, next) {
		t.Fatal("cannot reconcile while the app is running", err)
	}
}
