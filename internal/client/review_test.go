package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"github.com/skt-t1-byungi/winrei/internal/workspace/workspacetest"
	"github.com/skt-t1-byungi/winrei/testdata/phase0"
)

const token = "AAAAAAAAAAAAAAAAAAAAAA"

// reviewHost is the registry of one PC and answers its v1 requests from a
// disposable Host. An accidental command launch fails the test.
type reviewHost struct {
	t       *testing.T
	peer    *workspacetest.Host
	device  devices.Device
	liveErr error
	old     bool               // an earlier version without tail and adopt
	event   func(string)       // before each request that reads or changes files
	reply   func(string) error // instead of the answer to a completed request
	trash   func(string) error // before a folder gets there
	bin     string             // the Trash
	refuse  bool               // commits, like for a file that is open there
	release error              // the answer when a lease ends
	conns   []*reviewChannel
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

func (h *reviewHost) Trash(dir string) (string, error) {
	if h.trash != nil {
		if err := h.trash(dir); err != nil {
			return "", err
		}
	}
	to := filepath.Join(h.bin, filepath.Base(dir))
	for n := 2; ; n++ {
		if _, err := os.Lstat(to); err != nil {
			return to, os.Rename(dir, to)
		}
		to = fmt.Sprintf("%s %d", filepath.Join(h.bin, filepath.Base(dir)), n)
	}
}

func (h *reviewHost) open(_ context.Context, k contract.Key, caps []string) (channel, error) {
	if h.old && (slices.Contains(caps, "tail") || slices.Contains(caps, "adopt")) {
		return nil, sshwire.Fault("unsupported")
	}
	conn := &reviewChannel{reviewHost: h, seq: 1, hello: v1.Hello{DeviceID: k.DeviceID, Capabilities: caps}}
	h.conns = append(h.conns, conn)
	return conn, nil
}

type reviewChannel struct {
	*reviewHost
	hello    v1.Hello
	seq      uint32
	lease    workspace.Lease
	before   workspace.Inventory
	proposal []workspace.File
	file     workspace.File
	broken   bool
}

func (c *reviewChannel) Close() error {
	if c.lease == nil {
		return nil
	}
	return c.lease.Close()
}
func (c *reviewChannel) Upload(ctx context.Context, _ v1.Slot, r io.Reader) error {
	return c.lease.Stage(ctx, c.file, r)
}
func (c *reviewChannel) Download(ctx context.Context, _ v1.Slot, w io.Writer) error {
	return c.lease.Read(ctx, c.file, w)
}

func (c *reviewChannel) Call(ctx context.Context, op string, q, r any) error {
	c.t.Helper()
	c.seq++
	if c.hello.CheckRequest(v1.Frame{Version: 1, Seq: c.seq, Op: op, Body: q}, c.seq) != nil {
		c.t.Fatalf("bad request %s, caps %v", op, c.hello.Capabilities)
	}
	if c.broken || ctx.Err() != nil {
		return sshwire.ErrConnection
	}
	files := op != "status" && op != "close"
	if files && c.event != nil {
		c.event(op)
	}
	if err := c.answer(ctx, op, q, r); err != nil {
		return err
	}
	if files && c.reply != nil {
		err := c.reply(op)
		c.broken = err == sshwire.ErrConnection
		return err
	}
	return nil
}

func (c *reviewChannel) answer(ctx context.Context, op string, q, r any) (err error) {
	switch op {
	case "status":
		access := "allowed"
		if c.liveErr != nil || c.device.State != "ready" {
			access = "denied"
		}
		*r.(*v1.Status) = v1.Status{Access: access, Desktop: "ready", RDP: "unknown"}
	case "acquire":
		k := q.(*v1.Acquire)
		c.peer.Adopt = slices.Contains(c.hello.Capabilities, "adopt")
		// A second lease would wait for the first one.
		ctx, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		c.lease, err = c.peer.Acquire(ctx, k.DeviceID, k.WorkspaceID)
		r.(*v1.Lease).LeaseID = "lease"
	case "close":
		return errors.Join(c.lease.Close(), c.release)
	case "inspect":
		c.proposal = q.(*v1.Inspect).Files
		c.before, err = c.lease.Inspect(ctx, c.proposal)
		list := func(files map[string]workspace.File) []workspace.File {
			return slices.Collect(maps.Values(files))
		}
		*r.(*v1.Inventory) = v1.Inventory{SnapshotID: token, Owned: list(c.before.Owned), Current: list(c.before.Current)}
	case "read", "stage":
		c.file = q.(*v1.Transfer).File
		*r.(*v1.Slot) = v1.Slot{Token: token, Size: c.file.Size, SHA256: c.file.SHA256}
	case "commit":
		commit := q.(*v1.Commit)
		if commit.InputID != workspace.InputID(c.proposal) {
			c.t.Fatal("commit without its proposal")
		}
		if c.refuse {
			return sshwire.Fault("conflict")
		}
		r.(*v1.Verified).InputID = commit.InputID
		if err := c.lease.Commit(ctx, workspace.ChangeSet{Before: c.before, Files: c.proposal, UseMac: commit.UseMac}); err != nil {
			c.t.Log("refused:", err)
			return sshwire.Fault("conflict")
		}
	default:
		c.t.Fatal("unexpected request ", op)
	}
	return err
}

func reviewPair(t *testing.T) (Client, string) {
	t.Helper()
	workspacetest.Home(t)
	h := &reviewHost{t: t, peer: workspacetest.New(t, "lab"), bin: t.TempDir(), device: devices.Device{ID: "lab", Enrollment: "pair", State: "ready"}}
	c := Client{Registry: h, Host: &remote{open: h.open}, Root: t.TempDir(), Target: "lab", Trash: h.Trash}
	for _, p := range []string{"a", "b", "other"} {
		workspacetest.Write(t, c.Root, p, "initial")
	}
	syncFiles(t, c)
	_, k, err := c.scope()
	if err != nil {
		t.Fatal(err)
	}
	return c, h.peer.Dir(k.WorkspaceID)
}

func syncFiles(t *testing.T, c Client) {
	t.Helper()
	opts, k, err := c.scope()
	if err == nil {
		err = c.prepare(t.Context(), &opts, k)
	}
	if err == nil {
		err = workspace.Sync(t.Context(), opts, c.Host, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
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

func TestReviewAndSaveCopy(t *testing.T) {
	ctx := t.Context()
	c, pc := reviewPair(t)
	workspacetest.Write(t, pc, "a", "PC\r\n")
	workspacetest.Write(t, c.Root, "a", "맥\n")
	workspacetest.Write(t, pc, "b", "manual")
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
}

// Only the previous Mac app still applies one side for some of the files.
func TestApplyMac(t *testing.T) {
	c, pc := reviewPair(t)
	workspacetest.Write(t, pc, "a", "PC edit")
	workspacetest.Write(t, pc, "b", "PC edit")
	id := findConflicts(t, c, 2).RequestID
	for _, indices := range [][]int{nil, {-1}, {0, 2}, {1, 1}} {
		if c.ApplyMac(t.Context(), id, indices) == nil {
			t.Fatal("accepted", indices)
		}
	}
	if err := c.ApplyMac(t.Context(), id, []int{1}); !errors.Is(err, ErrReviewIncomplete) {
		t.Fatal(err)
	}
	workspacetest.Check(t, pc, "a", "PC edit")
	workspacetest.Check(t, pc, "b", "PC edit")
	if err := c.ApplyMac(t.Context(), id, []int{0, 1}); err != nil {
		t.Fatal(err)
	}
	workspacetest.Check(t, pc, "a", "initial")
	if !errors.Is(c.ApplyMac(t.Context(), id, []int{0, 1}), ErrConflictChanged) {
		t.Fatal("replayed completed resolution")
	}
}

func TestRecoverOutputConflict(t *testing.T) {
	c, pc := reviewPair(t)
	workspacetest.Write(t, pc, "a", "PC edit")
	id := findConflicts(t, c, 1).RequestID
	dir := t.TempDir()
	dest := filepath.Join(dir, "copy")
	h := c.Registry.(*reviewHost)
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

func TestReviewStale(t *testing.T) {
	ctx := t.Context()
	c, pc := reviewPair(t)
	workspacetest.Write(t, pc, "a", "pc")
	workspacetest.Write(t, pc, "b", "pc")
	id := findConflicts(t, c, 2).RequestID
	workspacetest.Write(t, c.Root, "b", "new Mac edit")
	if _, err := c.Review(ctx, id, 1); !errors.Is(err, ErrConflictChanged) {
		t.Fatal("stale Mac", err)
	}
	workspacetest.Write(t, pc, "b", "new PC edit")
	if c.SaveCopy(ctx, id, 1, filepath.Join(t.TempDir(), "b")) == nil {
		t.Fatal("recovered stale version")
	}
	c.Registry.(*reviewHost).device.Enrollment = "new"
	if c.Settle(ctx, id, []Side{KeepMac, KeepMac}) == nil {
		t.Fatal("reused approval")
	}
	workspacetest.Check(t, pc, "a", "pc")
	workspacetest.Check(t, pc, "b", "new PC edit")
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
						err = c.Settle(t.Context(), id, []Side{KeepMac})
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

func TestObservationCompatibility(t *testing.T) {
	for name, x := range phase0.Cases() {
		entry := activity.Entry{DeviceID: x.Request.DeviceID, WorkspaceID: x.Request.WorkspaceID, RequestID: x.Request.RequestID, InputID: x.Request.InputID}
		if !valid(x.Want, entry) {
			t.Errorf("rejected %s", name)
		}
	}
}
