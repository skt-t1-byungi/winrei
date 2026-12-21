package client

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"github.com/skt-t1-byungi/winrei/internal/workspace/workspacetest"
)

// Only a lease is available. An accidental command launch fails the test.
type reviewHost struct {
	Host
	peer   *workspacetest.Host
	device devices.Device
}

func (h *reviewHost) Acquire(ctx context.Context, device, id string) (workspace.Lease, error) {
	return h.peer.Acquire(ctx, device, id)
}
func (h *reviewHost) MacID() (string, error)                                { return "mac", nil }
func (h *reviewHost) Resolve(string, string) (devices.Device, error)        { return h.device, nil }
func (h *reviewHost) Check(context.Context, string) (devices.Device, error) { return h.device, nil }

func writeSource(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}
func assertSource(t *testing.T, dir, name, body string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil || string(b) != body {
		t.Errorf("%s changed: %v", name, err)
	}
}

func reviewPair(t *testing.T) (Client, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	h := &reviewHost{peer: workspacetest.New(t, "lab"), device: devices.Device{ID: "lab", Enrollment: "pair", State: "ready"}}
	c := Client{Registry: h, Host: h, Root: t.TempDir(), Target: "lab"}
	for _, p := range []string{"a", "b", "other"} {
		writeSource(t, c.Root, p, "initial")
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
	writeSource(t, pc, "a", "PC\r\n")
	writeSource(t, c.Root, "a", "맥\n")
	writeSource(t, pc, "b", "manual")
	writeSource(t, c.Root, "other", "unrelated")
	writeSource(t, c.Root, "new", "unrelated")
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
	assertSource(t, dest, "a.copy", "PC\r\n")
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
	assertSource(t, pc, "a", "PC\r\n")
	if err = c.ApplyMac(ctx, id, []int{1}); err != nil {
		t.Fatal(err)
	}
	assertSource(t, pc, "a", "PC\r\n")
	assertSource(t, pc, "b", "initial")
	assertSource(t, pc, "other", "initial")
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
	assertSource(t, pc, "a", "맥\n")
	rs, _ = activity.Recent()
	if rs[0].State != "resolved" || len(rs[0].Resolved) != 2 {
		t.Fatal("missing completed progress", rs)
	}
	if !errors.Is(c.ApplyMac(ctx, id, []int{0}), ErrConflictChanged) {
		t.Fatal("replayed completed resolution")
	}
}

func TestReviewStaleAndForeign(t *testing.T) {
	ctx := t.Context()
	c, pc := reviewPair(t)
	writeSource(t, pc, "a", "pc")
	writeSource(t, pc, "b", "pc")
	writeSource(t, pc, "foreign", "cache")
	writeSource(t, c.Root, "foreign", "source")
	id := findConflicts(t, c, 3).RequestID
	if c.ApplyMac(ctx, id, []int{0, 2}) == nil {
		t.Fatal("foreign ownership accepted")
	}
	writeSource(t, c.Root, "b", "new Mac edit")
	if _, err := c.Review(ctx, id, 1); !errors.Is(err, ErrConflictChanged) {
		t.Fatal("stale Mac", err)
	}
	if !errors.Is(c.ApplyMac(ctx, id, []int{0, 1}), ErrConflictChanged) {
		t.Fatal("accepted stale selection")
	}
	writeSource(t, pc, "b", "new PC edit")
	if c.SaveCopy(ctx, id, 1, filepath.Join(t.TempDir(), "b")) == nil {
		t.Fatal("recovered stale version")
	}
	c.Registry.(*reviewHost).device.Enrollment = "new"
	if c.ApplyMac(ctx, id, []int{0}) == nil {
		t.Fatal("reused approval")
	}
	assertSource(t, pc, "a", "pc")
	assertSource(t, pc, "b", "new PC edit")
	assertSource(t, pc, "foreign", "cache")
}

func TestReviewMissingAndNonText(t *testing.T) {
	ctx := t.Context()
	c, pc := reviewPair(t)
	writeSource(t, pc, "a", "\x00hidden")
	writeSource(t, pc, "b", strings.Repeat("z", 256<<10+1))
	if err := os.Remove(filepath.Join(c.Root, "other")); err != nil {
		t.Fatal(err)
	}
	writeSource(t, pc, "other", "preserved")
	id := findConflicts(t, c, 3).RequestID
	for index, want := range []Comparison{{Binary: true}, {TooLarge: true}, {Windows: "preserved"}} {
		got, err := c.Review(ctx, id, index)
		if err != nil || got != want {
			t.Fatal("invalid comparison", index, err)
		}
	}
	if c.ApplyMac(ctx, id, []int{2}) == nil {
		t.Fatal("deleted PC edit")
	}
	assertSource(t, pc, "other", "preserved")
	if err := c.ApplyMac(ctx, id, []int{0, 1}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"a", "b"} {
		assertSource(t, pc, p, "initial")
	}
}
