//go:build winrei_sync

package host

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

// Reuse an authenticated control channel, never the writer lease, snapshot
// or private stage. SFTP and inline uploads are mutually exclusive here.
func TestLiveSyncInline(t *testing.T) {
	l := newLoopback(t, "wait")
	caps := []string{"workspace", v1.SyncCapability, v1.ChangesCapability}
	p := l.connect(append(caps, "foreground", "live")...)
	lease := p.syncInput()
	r := p.call("start", &v1.Start{LeaseID: lease.LeaseID, Request: p.req, Mode: "background"}).(*contract.Result)
	defer killLive(l.admitted())
	p.call("close", lease)
	q := l.connect(append(caps, v1.InlineCapability)...)
	target := &v1.Sync{Target: v1.Target{Key: r.Key, RunID: r.RunID}}
	acquire := func() *v1.Lease {
		return q.call("sync", target).(*v1.Lease)
	}
	lease = acquire()
	base := slices.Clone(p.in.Files)
	full := func() string {
		return q.call("inspect", &v1.Inspect{LeaseID: lease.LeaseID, Files: base}).(*v1.Inventory).SnapshotID
	}
	snapshot := full()
	next := slices.Clone(base)
	name := base[1].Path
	targetFile := filepath.Join(l.h.base(l.who, l.req.Key), "work", name)
	data := bytes.Repeat([]byte{0, 255}, v1.MaxInline/2)
	inline := func(id string) *v1.Inline {
		return &v1.Inline{Transfer: v1.Transfer{LeaseID: lease.LeaseID, SnapshotID: id, File: fileOf(name, data)}, Data: data}
	}
	inspect := func() string {
		t.Helper()
		next[1] = fileOf(name, data)
		d, ok := v1.NewDelta(lease.LeaseID, base, next)
		if !ok {
			t.Fatal("fixture")
		}
		changes := v1.Changes(d)
		return q.call("inspect-changes", &changes).(*v1.ChangesInventory).SnapshotID
	}
	commit := func(id string) v1.Frame {
		return q.send("commit", &v1.Commit{LeaseID: lease.LeaseID, SnapshotID: id, InputID: workspace.InputID(next)})
	}
	check := func(want []byte) {
		t.Helper()
		b, err := os.ReadFile(targetFile)
		if err != nil || !bytes.Equal(b, want) {
			t.Fatal("unexpected Windows content", err)
		}
	}
	p.receive(p.send("stage-inline", inline(snapshot)), "unsupported")
	q.receive(q.send("stage-inline", inline(snapshot)), "stale") // no scoped inspection
	id := inspect()
	q.receive(q.send("stage-inline", inline(snapshot)), "stale")
	bad := inline(id)
	bad.Data = []byte("wrong")
	q.receive(q.send("stage-inline", bad), "invalid")
	bad = inline(id)
	bad.Transfer.File.Path = "other"
	q.receive(q.send("stage-inline", bad), "transfer-failed")
	q.call("stage-inline", inline(id))
	q.receive(q.send("stage-inline", inline(id)), "transfer-failed")
	q.receive(q.send("stage", &inline(id).Transfer), "transfer-failed")
	check(p.in.Payload[name])
	q.receive(commit(id), "")
	q.receive(commit(id), "stale")
	q.call("close", lease)
	check(data)
	base = slices.Clone(next)

	lease = acquire()
	data = append(data, '!')
	id = inspect()
	q.receive(q.send("stage-inline", inline(id)), "limit")
	slot := q.call("stage", &inline(id).Transfer).(*v1.Slot)
	q.objects().Upload(slot.Token, data)
	q.receive(commit(id), "")
	q.call("close", lease)
	check(data)
	base = slices.Clone(next)
	last := data

	lease = acquire()
	data = []byte("abandoned")
	id = inspect()
	q.call("stage-inline", inline(id))
	q.call("close", lease)
	check(last)

	lease = acquire()
	q.receive(commit(id), "stale")
	if inspect() != "" {
		t.Fatal("abandoned observation reused")
	}
	full()
	next[0] = fileOf(base[0].Path, []byte("sibling"))
	id = inspect()
	q.receive(q.send("stage-inline", inline(id)), "transfer-failed") // multiple changes
	q.call("close", lease)
	check(last)

	lease = acquire()
	full()
	next = slices.Clone(base)
	data = nil // empty replacement
	id = inspect()
	q.call("stage-inline", inline(id))
	pc := []byte("PC edit after upload")
	if err := os.WriteFile(targetFile, pc, 0600); err != nil {
		t.Fatal(err)
	}
	q.receive(commit(id), "conflict")
	q.call("close", lease)
	check(pc)
}

// Unlike SFTP, an inline upload has no separate slot request before its
// bytes. Exercise the last client status check on a real scoped lease.
func TestLiveSyncInlinePreflight(t *testing.T) {
	for _, mode := range []string{"paused", "resumed", "exited", "ordinary"} {
		t.Run(mode, func(t *testing.T) {
			l := newLoopback(t, "wait")
			caps := []string{"workspace", "foreground", "live", v1.SyncCapability, v1.ChangesCapability}
			if mode != "ordinary" {
				caps = append(caps, v1.InlineCapability)
			}
			p := l.connect(caps...)
			lease := p.syncInput()
			r := p.call("start", &v1.Start{LeaseID: lease.LeaseID, Request: p.req, Mode: "background"}).(*contract.Result)
			j := l.admitted()
			defer killLive(j)
			p.call("close", lease)
			lease = p.call("sync", &v1.Sync{Target: v1.Target{Key: r.Key, RunID: r.RunID}}).(*v1.Lease)
			p.call("inspect", &v1.Inspect{LeaseID: lease.LeaseID, Files: p.in.Files})
			next := slices.Clone(p.in.Files)
			next[1] = fileOf(next[1].Path, []byte("pending"))
			d, _ := v1.NewDelta(lease.LeaseID, p.in.Files, next)
			changes := v1.Changes(d)
			if p.call("inspect-changes", &changes).(*v1.ChangesInventory).SnapshotID == "" {
				t.Fatal("missing scoped inspection")
			}
			status := func(want string) {
				t.Helper()
				if got := p.call("status", &v1.Empty{}).(*v1.Status); got.Access != want {
					t.Fatal("access", got.Access, want)
				}
			}
			status("allowed")
			if mode == "exited" {
				killLive(j)
			} else {
				if err := l.ledger.Pause(true); err != nil {
					t.Fatal(err)
				}
				if mode == "paused" {
					status("paused")
					return
				}
				if err := l.ledger.Pause(false); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "ordinary" {
				status("allowed")
				return
			}
			p.receive(p.send("status", &v1.Empty{}), "stale")
			p.receive(p.send("close", lease), "stale")
			status("allowed") // outside the expired lease, device status is unchanged
		})
	}
}
