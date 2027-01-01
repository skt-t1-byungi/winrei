package v1_test

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"testing"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

func TestLiveSyncDelta(t *testing.T) {
	base := []workspace.File{{Path: "a/b", SHA256: strings.Repeat("1", 64), Size: 2}, {Path: "a.txt", SHA256: strings.Repeat("2", 64), Size: 3}}
	next := slices.Clone(base)
	next[1].SHA256 = strings.Repeat("3", 64)
	d, ok := v1.NewDelta("lease", base, next)
	if !ok || !slices.Equal(d.Updates, next[1:]) {
		t.Fatal(d)
	}
	q := v1.Frame{Version: 1, Seq: 2, Op: "inspect-delta", Body: &d}
	for _, caps := range [][]string{{"workspace"}, {"workspace", v1.SyncCapability}, {"workspace", v1.DeltaCapability}, {"workspace", v1.SyncCapability, v1.DeltaCapability}} {
		h := v1.Hello{DeviceID: "pc", Capabilities: caps}
		if (h.CheckRequest(q, 2) == nil) != (v1.SyncEnabled && len(caps) == 3) {
			t.Fatal(caps)
		}
	}
	b, e := v1.Encode(q)
	if e != nil {
		t.Fatal(e)
	}
	f, e := v1.Read(bytes.NewReader(b))
	if e != nil {
		t.Fatal(e)
	}
	full, ok := f.Body.(*v1.Delta).Expand(base)
	if !ok || !slices.Equal(full.Files, next) || full.LeaseID != "lease" || base[1] == next[1] {
		t.Fatal(full)
	}
	reply := v1.DeltaInventory{SnapshotID: strings.Repeat("A", 22), BaseID: d.BaseID, InputID: d.InputID}
	r := v1.Frame{Version: 1, Seq: 2, Op: q.Op, Reply: true, Body: &reply}
	if !q.Match(r) {
		t.Fatal("matching snapshot")
	}
	reply.InputID = d.BaseID
	if q.Match(r) {
		t.Fatal("wrong result")
	}
	reply = v1.DeltaInventory{}
	if !q.Match(r) {
		t.Fatal("miss")
	}
	reply.BaseID = d.BaseID
	if q.Match(r) {
		t.Fatal("partial match")
	}
	for _, bad := range []func(*v1.Delta){
		func(d *v1.Delta) { d.BaseID = d.InputID },
		func(d *v1.Delta) { d.InputID = d.BaseID },
		func(d *v1.Delta) { d.Updates = append(d.Updates, d.Updates[0]) },
		func(d *v1.Delta) { d.Updates[0].Path = "b" },
		func(d *v1.Delta) { d.Updates[0].Size = -1 },
		func(d *v1.Delta) { d.Updates = make([]workspace.File, v1.MaxUpdates+1) },
	} {
		c := d
		c.Updates = slices.Clone(d.Updates)
		bad(&c)
		if _, ok := c.Expand(base); ok {
			t.Fatal("bad patch accepted")
		}
	}
	if _, ok := d.Expand(next); ok {
		t.Fatal("stale base")
	}
	for _, other := range [][]workspace.File{nil, next[:1], {next[1], next[0]}} {
		if _, ok := v1.NewDelta("lease", base, other); ok {
			t.Fatal("structure change")
		}
	}
}

func TestLiveSyncChanges(t *testing.T) {
	base := []workspace.File{{Path: "a", SHA256: strings.Repeat("1", 64)}, {Path: "b", SHA256: strings.Repeat("2", 64)}}
	next := slices.Clone(base)
	next[1].SHA256 = strings.Repeat("3", 64)
	d, _ := v1.NewDelta("lease", base, next)
	c := v1.Changes(d)
	q := v1.Frame{Version: 1, Seq: 2, Op: "inspect-changes", Body: &c}
	for _, caps := range [][]string{{"workspace", v1.ChangesCapability}, {"workspace", v1.SyncCapability, v1.DeltaCapability}, {"workspace", v1.SyncCapability, v1.ChangesCapability}} {
		h := v1.Hello{DeviceID: "pc", Capabilities: caps}
		if (h.CheckRequest(q, 2) == nil) != (v1.SyncEnabled && len(caps) == 3 && caps[2] == v1.ChangesCapability) {
			t.Fatal(caps)
		}
	}
	if expanded, ok := c.Expand(base); !ok || !slices.Equal(expanded.Files, next) {
		t.Fatal("replacement")
	}
	reply := v1.ChangesInventory{SnapshotID: strings.Repeat("A", 22), BaseID: c.BaseID, InputID: c.InputID}
	r := v1.Frame{Version: 1, Seq: 2, Op: q.Op, Reply: true, Body: &reply}
	if !q.Match(r) {
		t.Fatal("scoped response")
	}
	reply.BaseID = c.InputID
	if q.Match(r) {
		t.Fatal("stale input")
	}
	reply = v1.ChangesInventory{}
	if !q.Match(r) {
		t.Fatal("full scan request")
	}
	c.Updates = append(c.Updates, base[0])
	if _, ok := c.Expand(base); ok {
		t.Fatal("unchanged path")
	}
	c.Updates = nil
	c.InputID = c.BaseID
	if _, ok := c.Expand(base); ok {
		t.Fatal("empty changes")
	}
}

func TestLiveSyncAudit(t *testing.T) {
	var a v1.Audit
	a.Target.Key.DeviceID, a.Target.Key.WorkspaceID, a.Target.Key.RequestID, a.Target.RunID = "pc", "work", "req", "run"
	q := v1.Frame{Version: 1, Seq: 2, Op: "audit", Body: &a}
	h := v1.Hello{DeviceID: "pc", Capabilities: []string{"workspace", v1.SyncCapability, v1.ChangesCapability, v1.AuditCapability}}
	if (h.CheckRequest(q, 2) == nil) != v1.SyncEnabled {
		t.Fatal("audit gate")
	}
	for i := range h.Capabilities {
		other := v1.Hello{DeviceID: "pc", Capabilities: slices.Delete(slices.Clone(h.Capabilities), i, i+1)}
		if other.CheckRequest(q, 2) == nil {
			t.Fatal(other)
		}
	}
	a.Target.Key.DeviceID = "wrong"
	if h.CheckRequest(q, 2) == nil {
		t.Fatal("foreign device")
	}
	a.Target.Key.DeviceID = "pc"
	reply := v1.Audited{}
	r := v1.Frame{Version: 1, Seq: 2, Op: q.Op, Reply: true, Body: &reply}
	if !q.Match(r) {
		t.Fatal("miss")
	}
	reply.StartID = strings.Repeat("a", 64)
	if q.Match(r) {
		t.Fatal("partial")
	}
	reply.EndID = strings.Repeat("b", 64)
	for _, f := range []v1.Frame{q, r} {
		data, err := v1.Encode(f)
		if err != nil {
			t.Fatal(err)
		}
		got, err := v1.Read(bytes.NewReader(data))
		if err != nil || f.Reply && !q.Match(got) || !f.Reply && !got.Match(r) {
			t.Fatal(got, err)
		}
	}
}

func TestLiveSyncInline(t *testing.T) {
	h := v1.Hello{DeviceID: "pc", Capabilities: []string{"workspace", v1.SyncCapability, v1.ChangesCapability, v1.InlineCapability}}
	for _, n := range []int{0, 1, v1.MaxInline, v1.MaxInline + 1} {
		data := bytes.Repeat([]byte{0xff}, n)
		f := workspace.File{Path: "x", Size: int64(n), SHA256: fmt.Sprintf("%x", sha256.Sum256(data))}
		r := v1.Inline{Transfer: v1.Transfer{LeaseID: "l", SnapshotID: strings.Repeat("A", 22), File: f}, Data: data}
		q := v1.Frame{Version: 1, Seq: 2, Op: "stage-inline", Body: &r}
		b, err := v1.Encode(q)
		if err != nil {
			t.Fatal(err)
		}
		got, err := v1.Read(bytes.NewReader(b))
		if err != nil || (h.CheckRequest(got, 2) == nil) != (v1.SyncEnabled && n <= v1.MaxInline) {
			t.Fatal(n, err)
		}
		for i := range h.Capabilities {
			other := h
			other.Capabilities = slices.Delete(slices.Clone(h.Capabilities), i, i+1)
			if other.CheckRequest(q, 2) == nil {
				t.Fatal("missing prerequisite", other)
			}
		}
		for _, damage := range []func(*v1.Inline){
			func(r *v1.Inline) { r.Transfer.LeaseID = "" },
			func(r *v1.Inline) { r.Transfer.SnapshotID = "bad" },
			func(r *v1.Inline) { r.Transfer.File.Path = "../x" },
			func(r *v1.Inline) { r.Transfer.File.SHA256 = strings.Repeat("f", 64) },
			func(r *v1.Inline) { r.Transfer.File.Size++ },
		} {
			bad := r
			damage(&bad)
			q.Body = &bad
			if h.CheckRequest(q, 2) == nil {
				t.Fatal("accepted malformed small stage")
			}
		}
	}
}
