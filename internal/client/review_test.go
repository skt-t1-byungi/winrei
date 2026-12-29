package client

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"github.com/skt-t1-byungi/winrei/internal/workspace/workspacetest"
	"github.com/skt-t1-byungi/winrei/testdata/phase0"
)

// Only a lease is available. An accidental command launch fails the test.
type reviewHost struct {
	Host
	peer    *workspacetest.Host
	device  devices.Device
	event   func(string)
	liveErr error
}

func (h *reviewHost) Acquire(ctx context.Context, device, id string) (workspace.Lease, error) {
	lease, err := h.peer.Acquire(ctx, device, id)
	if err != nil || h.event == nil {
		return lease, err
	}
	h.event("acquire")
	return trackedLease{lease, h.event}, nil
}
func (h *reviewHost) MacID() (string, error)                         { return "mac", nil }
func (h *reviewHost) Resolve(string, string) (devices.Device, error) { return h.device, nil }
func (h *reviewHost) Check(context.Context, string) (devices.Device, error) {
	return h.device, h.liveErr
}
func (h *reviewHost) Live(context.Context, string) (devices.Device, error) {
	return h.device, h.liveErr
}
func (h *reviewHost) Authorize(context.Context, devices.Device) error { return h.liveErr }

func reviewPair(t *testing.T) (Client, string) {
	t.Helper()
	workspacetest.Home(t)
	h := &reviewHost{peer: workspacetest.New(t, "lab"), device: devices.Device{ID: "lab", Enrollment: "pair", State: "ready"}}
	c := Client{Registry: h, Host: h, Root: t.TempDir(), Target: "lab"}
	for _, p := range []string{"a", "b", "other"} {
		workspacetest.Write(t, c.Root, p, "initial")
	}
	opts, k, err := c.scope()
	if err != nil {
		t.Fatal(err)
	}
	if err := workspace.Sync(t.Context(), opts, h, nil); err != nil {
		t.Fatal(err)
	}
	return c, h.peer.Dir(k.WorkspaceID)
}

func findConflicts(t *testing.T, c Client, n int) activity.Entry {
	t.Helper()
	outcome, err := c.Run(t.Context(), Options{Program: "test", Dir: "."})
	var first *workspace.Conflict
	if !errors.As(err, &first) {
		t.Fatal("expected conflict", err)
	}
	rs, err := activity.Recent()
	if err != nil || len(rs) != 1 || len(rs[0].Conflicts) != n || rs[0].RequestID != outcome.RequestID || rs[0].ProjectRoot != c.Root || rs[0].Conflict.Path != first.Path {
		t.Fatal("missing conflict details", rs, err)
	}
	b, err := json.Marshal(rs[0])
	if err != nil || strings.Contains(string(b), c.Root) || strings.Contains(string(b), "Conflicts") {
		t.Fatal("private review escaped through jobs")
	}
	return rs[0]
}

func TestReviewAndResolveSelection(t *testing.T) {
	ctx := t.Context()
	c, pc := reviewPair(t)
	workspacetest.Write(t, pc, "a", "PC\r\n")
	workspacetest.Write(t, c.Root, "a", "맥\n")
	workspacetest.Write(t, pc, "b", "manual")
	workspacetest.Write(t, c.Root, "other", "unrelated")
	workspacetest.Write(t, c.Root, "new", "unrelated")
	r := findConflicts(t, c, 2)
	id := r.RequestID
	if r.Conflicts[0].Path != "a" || r.Conflicts[1].Path != "b" {
		t.Fatal("unstable order")
	}
	got, err := c.Review(ctx, id, 0)
	if err != nil || got != (Comparison{Mac: "맥\n", Windows: "PC\r\n"}) {
		t.Fatal(got, err)
	}
	dest := t.TempDir()
	output := filepath.Join(dest, "a.copy")
	if err = c.SaveCopy(ctx, id, 0, output); err != nil {
		t.Fatal(err)
	}
	workspacetest.Check(t, dest, "a.copy", "PC\r\n")
	if err = c.SaveCopy(ctx, id, 1, output); err == nil {
		t.Fatal("overwrote copy")
	}
	if err = c.SaveCopy(ctx, id, 0, filepath.Join(c.Root, "a")); err == nil {
		t.Fatal("overwrote original")
	}
	for _, indices := range [][]int{nil, {-1}, {0, 2}, {1, 1}} {
		if c.ApplyMac(ctx, id, indices) == nil {
			t.Fatal("accepted", indices)
		}
	}
	workspacetest.Check(t, pc, "a", "PC\r\n")
	if err = c.ApplyMac(ctx, id, []int{1}); err != nil {
		t.Fatal(err)
	}
	workspacetest.Check(t, pc, "a", "PC\r\n")
	workspacetest.Check(t, pc, "b", "initial")
	workspacetest.Check(t, pc, "other", "initial")
	if _, err = os.Stat(filepath.Join(pc, "new")); !os.IsNotExist(err) {
		t.Fatal("unrelated upload")
	}
	rs, _ := activity.Recent()
	if rs[0].State != "conflict" || !slices.Equal(rs[0].Resolved, []string{"b"}) {
		t.Fatal("missing partial progress", rs)
	}
	if !errors.Is(c.ApplyMac(ctx, id, []int{1}), ErrConflictChanged) {
		t.Fatal("accepted retry")
	}
	if err = c.ApplyMac(ctx, id, []int{0}); err != nil {
		t.Fatal(err)
	}
	workspacetest.Check(t, pc, "a", "맥\n")
	rs, _ = activity.Recent()
	if rs[0].State != "resolved" || len(rs[0].Resolved) != 2 {
		t.Fatal("missing completed progress", rs)
	}
	if !errors.Is(c.ApplyMac(ctx, id, []int{0}), ErrConflictChanged) {
		t.Fatal("replayed completed resolution")
	}
}

func TestRecoverOutputConflict(t *testing.T) {
	c, pc := reviewPair(t)
	workspacetest.Write(t, pc, "a", "PC edit")
	id := findConflicts(t, c, 1).RequestID
	dir := t.TempDir()
	dest := filepath.Join(dir, "copy")
	h := c.Host.(*reviewHost)
	h.event = func(event string) {
		if event == "read" {
			workspacetest.Write(t, dir, "copy", "Mac edit")
		}
	}
	refuse := func() {
		t.Helper()
		if _, err := c.Conflict(t.Context(), id, dest); !errors.Is(err, errNewOutput) {
			t.Fatal(err)
		}
		workspacetest.Check(t, dir, "copy", "Mac edit")
	}
	refuse()
	h.event = func(event string) { t.Fatalf("unexpected Host operation: %s", event) }
	refuse()
}

func TestReviewStaleAndForeign(t *testing.T) {
	ctx := t.Context()
	c, pc := reviewPair(t)
	workspacetest.Write(t, pc, "a", "pc")
	workspacetest.Write(t, pc, "b", "pc")
	workspacetest.Write(t, pc, "foreign", "cache")
	workspacetest.Write(t, c.Root, "foreign", "source")
	id := findConflicts(t, c, 3).RequestID
	if c.ApplyMac(ctx, id, []int{0, 2}) == nil {
		t.Fatal("foreign ownership accepted")
	}
	workspacetest.Write(t, c.Root, "b", "new Mac edit")
	if _, err := c.Review(ctx, id, 1); !errors.Is(err, ErrConflictChanged) {
		t.Fatal("stale Mac", err)
	}
	if !errors.Is(c.ApplyMac(ctx, id, []int{0, 1}), ErrConflictChanged) {
		t.Fatal("accepted stale selection")
	}
	workspacetest.Write(t, pc, "b", "new PC edit")
	if c.SaveCopy(ctx, id, 1, filepath.Join(t.TempDir(), "b")) == nil {
		t.Fatal("recovered stale version")
	}
	c.Registry.(*reviewHost).device.Enrollment = "new"
	if c.ApplyMac(ctx, id, []int{0}) == nil {
		t.Fatal("reused approval")
	}
	workspacetest.Check(t, pc, "a", "pc")
	workspacetest.Check(t, pc, "b", "new PC edit")
	workspacetest.Check(t, pc, "foreign", "cache")
}

func TestReviewMissingAndNonText(t *testing.T) {
	ctx := t.Context()
	c, pc := reviewPair(t)
	workspacetest.Write(t, pc, "a", "\x00hidden")
	workspacetest.Write(t, pc, "b", strings.Repeat("z", 256<<10+1))
	if err := os.Remove(filepath.Join(c.Root, "other")); err != nil {
		t.Fatal(err)
	}
	workspacetest.Write(t, pc, "other", "preserved")
	id := findConflicts(t, c, 3).RequestID
	for index, want := range []Comparison{{Binary: true, MacSize: 7, WindowsSize: 7}, {TooLarge: true, MacSize: 7, WindowsSize: 256<<10 + 1}, {Windows: "preserved"}} {
		got, err := c.Review(ctx, id, index)
		if err != nil || got != want {
			t.Fatal("invalid comparison", index, err)
		}
	}
	if c.ApplyMac(ctx, id, []int{2}) == nil {
		t.Fatal("deleted PC edit")
	}
	workspacetest.Check(t, pc, "other", "preserved")
	if err := c.ApplyMac(ctx, id, []int{0, 1}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"a", "b"} {
		workspacetest.Check(t, pc, p, "initial")
	}
}

type trackedLease struct {
	workspace.Lease
	event func(string)
}

func (l trackedLease) Inspect(ctx context.Context, files []workspace.File) (workspace.Inventory, error) {
	inv, err := l.Lease.Inspect(ctx, files)
	l.event("inspect")
	return inv, err
}
func (l trackedLease) Read(ctx context.Context, f workspace.File, w io.Writer) error {
	l.event("read")
	return l.Lease.Read(ctx, f, w)
}
func (l trackedLease) Stage(ctx context.Context, f workspace.File, r io.Reader) error {
	l.event("stage")
	return l.Lease.Stage(ctx, f, r)
}
func (l trackedLease) Commit(ctx context.Context, changes workspace.ChangeSet) error {
	l.event("commit")
	return l.Lease.Commit(ctx, changes)
}

func TestReviewRechecksAccess(t *testing.T) {
	for _, operation := range []string{"review", "save", "apply"} {
		for _, state := range []string{"paused", "denied", "identity-changed", "live-denial"} {
			for _, when := range []string{"acquire", "inspect", "stage"} {
				if when == "stage" && operation != "apply" {
					continue
				}
				t.Run(operation+"/"+state+"/"+when, func(t *testing.T) {
					c, pc := reviewPair(t)
					workspacetest.Write(t, pc, "a", "manual")
					id := findConflicts(t, c, 1).RequestID
					h := c.Registry.(*reviewHost)
					revoked := false
					h.event = func(op string) {
						if revoked && (op == "read" || op == "stage" || op == "commit") {
							t.Fatalf("%s attempted after authorization loss", op)
						}
						if op == when {
							revoked = true
							if state == "live-denial" {
								h.liveErr = devices.ErrDenied
							} else {
								h.device.State = state
							}
						}
					}
					dest := filepath.Join(t.TempDir(), "copy")
					var err error
					switch operation {
					case "review":
						var got Comparison
						got, err = c.Review(t.Context(), id, 0)
						if got != (Comparison{}) {
							t.Fatal("returned blocked data")
						}
					case "save":
						err = c.SaveCopy(t.Context(), id, 0, dest)
					case "apply":
						err = c.ApplyMac(t.Context(), id, []int{0})
					}
					if !revoked || err == nil {
						t.Fatal("failed to block stale access", err)
					}
					if _, err = os.Stat(dest); !os.IsNotExist(err) {
						t.Fatal("saved after authorization loss")
					}
					workspacetest.Check(t, pc, "a", "manual")
				})
			}
		}
	}
}

func TestReviewVersionChangesBeforeApply(t *testing.T) {
	for _, side := range []string{"Mac", "Windows", "both"} {
		t.Run(side, func(t *testing.T) {
			c, pc := reviewPair(t)
			workspacetest.Write(t, pc, "a", "manual")
			id := findConflicts(t, c, 1).RequestID
			if _, err := c.Review(t.Context(), id, 0); err != nil {
				t.Fatal(err)
			}
			remote := "manual"
			if side != "Windows" {
				workspacetest.Write(t, c.Root, "a", "changed")
			}
			if side != "Mac" {
				remote = "edited"
				workspacetest.Write(t, pc, "a", remote)
			}
			if err := c.ApplyMac(t.Context(), id, []int{0}); !errors.Is(err, ErrConflictChanged) {
				t.Fatal("accepted stale review", err)
			}
			workspacetest.Check(t, pc, "a", remote)
		})
	}
}

func TestObservationCompatibility(t *testing.T) {
	for name, x := range phase0.Cases() {
		entry := activity.Entry{DeviceID: x.Request.DeviceID, WorkspaceID: x.Request.WorkspaceID, RequestID: x.Request.RequestID, InputID: x.Request.InputID}
		if !valid(x.Want, entry) {
			t.Errorf("rejected %s", name)
		}
	}
}
