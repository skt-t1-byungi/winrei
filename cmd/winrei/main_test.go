package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/client"
	"github.com/skt-t1-byungi/winrei/internal/contract"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"github.com/skt-t1-byungi/winrei/internal/workspace/workspacetest"
	"github.com/skt-t1-byungi/winrei/testdata/phase0"
)

// Only linked into tests. Never execute submitted user programs locally.
type fake struct {
	*workspacetest.Host
	cases                                                       map[string]contract.Result
	device                                                      devices.Device
	starts                                                      []client.Launch
	disconnected, lost, wrong, cancelled, forced, placed, stale bool
	lookups                                                     int
}

func (f *fake) Resolve(target, project string) (devices.Device, error) {
	if target != "" && target != f.device.ID {
		return devices.Device{}, devices.ErrNotFound
	}
	return f.device, nil
}
func (f *fake) MacID() (string, error)                                     { return "mac", nil }
func (f *fake) Check(context.Context, string) (devices.Device, error)      { return f.device, nil }
func (f *fake) Live(context.Context, string) (devices.Device, error)       { return f.device, nil }
func (f *fake) Authorize(context.Context, devices.Device) error            { return nil }
func (f *fake) CurrentInput(context.Context, contract.Key) (string, error) { return "existing", nil }
func (f *fake) Start(_ context.Context, l client.Launch) (contract.Result, error) {
	f.starts = append(f.starts, l)
	res := phase0.Cases()["exit-7"].Want
	res.Key = l.Key
	res.RunID = fmt.Sprintf("job-%d", len(f.starts))
	res.VerifiedInputID = l.InputID
	if l.Background {
		res.State = contract.Running
		res.Exit = nil
	}
	if l.Program == "binary" {
		res.Exit = &contract.Exit{Stdout: contract.Stream{Bytes: []byte{0, 0xfe}}}
	}
	if l.Program == "noisy" {
		res.Exit = &contract.Exit{Stderr: contract.Stream{Bytes: []byte("token" + "=synthetic\n" + strings.Repeat("note ", 900))}}
	}
	if f.wrong {
		res.DeviceID = "other"
	}
	f.cases[l.RequestID] = res
	if f.lost {
		return contract.Result{}, io.EOF
	}
	return res, nil
}
func (f *fake) Lookup(_ context.Context, k contract.Key) (contract.Result, error) {
	f.lookups++
	if f.disconnected {
		return contract.Result{}, io.EOF
	}
	return f.cases[k.RequestID], nil
}
func (f *fake) Logs(_ context.Context, _ contract.Key, id string, w io.Writer) error {
	_, e := io.WriteString(w, id+"\npassword"+"=synthetic\n")
	return e
}
func (f *fake) Cancel(_ context.Context, k contract.Key, id string, force bool) (contract.Result, error) {
	f.forced = force
	if r := f.cases[k.RequestID]; force {
		r.State, r.Exit = contract.Exited, &contract.Exit{Code: 1}
		f.cases[k.RequestID] = r
	}
	f.cancelled = f.cases[k.RequestID].RunID == id
	return f.cases[k.RequestID], nil
}
func (f *fake) Pull(_ context.Context, _ contract.Key, path string, w io.Writer) (string, error) {
	b := []byte("artifact")
	w.Write(b)
	if path == "partial" {
		return "", io.ErrUnexpectedEOF
	}
	return fmt.Sprintf("%x", sha256.Sum256(b)), nil
}
func (f *fake) Windows(context.Context, contract.Key, string) ([]client.Window, error) {
	return []client.Window{{ID: "target"}, {ID: "dialog"}}, nil
}
func (f *fake) Capture(_ context.Context, k contract.Key, id, window string) (client.Image, error) {
	var buf bytes.Buffer
	png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2)))
	if f.stale {
		window = "different"
	}
	return client.Image{Key: k, RunID: id, WindowID: window, PNG: buf.Bytes()}, nil
}
func (f *fake) Place(_ context.Context, _ contract.Key, _, w string, r client.Rect) error {
	f.placed = w == "target" && r.Width == 500
	return nil
}

type rig struct {
	t    *testing.T
	f    *fake
	cli  *client.Client
	root string
}

func newRig(t *testing.T) rig {
	workspacetest.Home(t)
	f := &fake{Host: workspacetest.New(t, "lab"), device: devices.Device{ID: "lab", Enrollment: "test", State: "ready", Desktop: "ready", Arch: "x64"}, cases: map[string]contract.Result{}}
	root := t.TempDir()
	workspacetest.Write(t, root, "source.txt", "edit")
	return rig{t, f, &client.Client{Root: root, Registry: f, Host: f}, root}
}

// source and remote edit one file of the project and of its copy on the PC.
func (r rig) source(name, text string) { r.t.Helper(); workspacetest.Write(r.t, r.root, name, text) }
func (r rig) remote(name, text string) { r.t.Helper(); workspacetest.Write(r.t, r.copy(), name, text) }
func (r rig) copy() string             { return r.f.Dir(r.f.starts[0].WorkspaceID) }

func (r rig) call(want int, args ...string) (string, string) {
	r.t.Helper()
	var out, err bytes.Buffer
	code := execute(context.Background(), args, strings.NewReader(""), &out, &err, r.cli)
	if code != want {
		r.t.Fatalf("%v returned %d (want %d) %q %q", args, code, want, out.String(), err.String())
	}
	return out.String(), err.String()
}

func TestOneCall(t *testing.T) {
	r := newRig(t)
	args := phase0.Cases()["exit-7"].Request.Args
	for _, sent := range []int{1, 0} {
		out, _ := r.call(7, append([]string{"run", "--json", "--dir", "한글 작업 공간", "--", "probe.exe"}, args...)...)
		var receipt map[string]any
		if json.Unmarshal([]byte(out), &receipt) != nil || receipt["sent"] != float64(sent) || receipt["exitCode"] != float64(7) || receipt["stderr"] != "실패" {
			t.Fatal(out)
		}
		t.Log("simulated Host", strings.TrimSpace(out))
	}
	if len(r.f.starts) != 2 || !slices.Equal(r.f.starts[0].Args, args) || r.f.starts[0].Dir != "한글 작업 공간" {
		t.Fatal("arguments or launch count")
	}
	raw, stderr := r.call(0, "exec", "--raw", "--", "binary", "--json")
	if raw != "\x00\xfe" || stderr != "" || r.f.starts[2].InputID != "existing" {
		t.Fatal("exec changed bytes or input")
	}
	out, _ := r.call(0, "run", "--json", "--no-retain", "--", "noisy")
	if strings.Contains(out, "synthetic") || !strings.Contains(out, "stderrTruncated") || !r.f.starts[3].NoRetain {
		t.Fatal("unbounded or sensitive data")
	}
	log, _ := r.call(0, "logs", "job-1")
	if strings.Contains(log, "synthetic") {
		t.Fatal("leaked log")
	}
}

func TestUncertainSubmission(t *testing.T) {
	r := newRig(t)
	r.f.lost, r.f.disconnected = true, true
	out, _ := r.call(1, "run", "--json", "--", "builder")
	if !strings.Contains(out, `"state":"unknown"`) || strings.Contains(out, "exitCode") {
		t.Fatal(out)
	}
	t.Log("lost acknowledgement", strings.TrimSpace(out))
	r.f.disconnected = false
	r.call(7, "status", r.f.starts[0].RequestID)
	if len(r.f.starts) != 1 || r.f.lookups != 2 {
		t.Fatal("duplicate launch or missing lookup")
	}
	r.call(7, "run", "--", "builder")
	if len(r.f.starts) != 2 {
		t.Fatal("retry")
	}
	r.f.wrong = true
	r.call(1, "run", "--", "binary")
	r.call(1, "status", "foreign")
}

func TestScopedEvidence(t *testing.T) {
	r := newRig(t)
	r.call(0, "run", "--gui", "--", "editor")
	capture := filepath.Join(t.TempDir(), "capture.png")
	r.call(1, "screenshot", "--out", capture, "job-1")
	r.f.stale = true
	r.call(1, "screenshot", "--window", "dialog", "--out", capture, "job-1")
	r.f.stale = false
	r.f.device.Desktop = "locked"
	r.call(1, "screenshot", "--window", "target", "--out", capture, "job-1")
	r.call(1, "run", "--gui", "--replace", "--", "editor")
	if _, e := os.Stat(capture); !errors.Is(e, os.ErrNotExist) {
		t.Fatal("published blocked capture")
	}
	r.f.device.Desktop = "ready"
	r.call(0, "windows", "job-1")
	r.call(0, "place", "--window", "target", "--width", "500", "--height", "400", "job-1")
	r.call(0, "screenshot", "--window", "target", "--out", capture, "job-1")
	r.call(1, "pull", "--out", capture, "other")
	r.call(0, "run", "--gui", "--replace", "--", "editor")
	if r.f.starts[1].ReplaceRun != "job-1" || !r.f.placed {
		t.Fatal("wrong target")
	}
	r.call(1, "run", "--gui", "--replace", "--", "editor")
	r.call(0, "cancel", "job-2")
	if !r.f.cancelled {
		t.Fatal("not cancelled")
	}
	dest := filepath.Join(t.TempDir(), "artifact")
	r.call(1, "pull", "--out", dest, "../escape")
	r.call(1, "pull", "--out", dest, "partial")
	r.call(0, "pull", "--out", dest, `out\file`)
	if data, e := os.ReadFile(dest); e != nil || string(data) != "artifact" {
		t.Fatal("bad bytes")
	}
}

func TestConflictReview(t *testing.T) {
	r := newRig(t)
	r.call(7, "run", "--", "probe")
	r.remote("source.txt", "Windows change")
	r.call(1, "run", "--", "probe")
	entries, err := activity.Recent()
	if err != nil || len(entries) != 2 || entries[0].State != "conflict" {
		t.Fatal(entries, err)
	}
	id := entries[0].RequestID
	r.call(0, "conflict", id)
	dest := filepath.Join(t.TempDir(), "recovered")
	r.call(0, "recover", "--out", dest, id)
	r.f.device.State = "paused"
	if _, stderr := r.call(1, "recover", "--out", dest, id); stderr != "winrei [operation] choose a new output file\n" {
		t.Fatal(stderr)
	}
	r.f.device.State = "ready"
	patch := filepath.Join(t.TempDir(), "review.diff")
	r.call(0, "diff", "--out", patch, id)
	if b, e := os.ReadFile(patch); e != nil || !strings.Contains(string(b), "-edit") || !strings.Contains(string(b), "+Windows change") {
		t.Fatal("bad comparison", string(b), e)
	}
	r.call(1, "diff", "--out", patch, id)
	r.remote("source.txt", "newer Windows edit")
	stale := patch + ".stale"
	r.call(1, "diff", "--out", stale, id)
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatal("published stale comparison")
	}
	r.call(1, "run", "--resolve", id, "--", "probe")
	entries, _ = activity.Recent()
	r.call(7, "run", "--resolve", entries[0].RequestID, "--", "probe")
	if len(r.f.starts) != 2 {
		t.Fatal("ran during conflict")
	}
	workspacetest.Check(t, filepath.Dir(dest), "recovered", "Windows change")
}

func TestStopsBeforeSubmission(t *testing.T) {
	r := newRig(t)
	for _, args := range [][]string{{"run", "probe"}, {"exec", "--gui", "--", "x"}, {"run", "--replace", "--", "x"}, {"run", "--dir", `..\outside`, "--", "x"}, {"run", "--raw", "--json", "--", "x"}, {"place", "job-1"}, {"run", "--", ""}} {
		r.call(2, args...)
	}
	r.call(1, "run", "--target", "missing", "--", "x")
	r.f.device.State = "paused"
	r.call(1, "run", "--", "x")
	if len(r.f.starts) != 0 {
		t.Fatal("started unsafe operation")
	}
}

func TestMultipleConflicts(t *testing.T) {
	r := newRig(t)
	r.source("two.txt", "original")
	r.call(7, "run", "--", "app")
	for _, name := range []string{"source.txt", "two.txt"} {
		r.remote(name, "changed")
	}
	r.call(1, "run", "--", "app")
	a, _ := activity.Recent()
	r.call(1, "run", "--resolve", a[0].RequestID, "--", "app")
	b, _ := activity.Recent()
	r.call(7, "run", "--resolve", a[0].RequestID, "--resolve", b[0].RequestID, "--", "app")
	if len(r.f.starts) != 2 {
		t.Fatal("duplicate launch")
	}
}
func TestReplaceRequiresSameDirectory(t *testing.T) {
	r := newRig(t)
	r.call(0, "run", "--gui", "--dir", "first", "--", "app")
	r.call(1, "run", "--gui", "--dir", "second", "--replace", "--", "app")
	if len(r.f.starts) != 1 {
		t.Fatal("replaced different program")
	}
}
func TestRedactKeys(t *testing.T) {
	for _, k := range []string{"access_key", "PRIVATE_KEY", "Authorization", "AWS_SECRET_ACCESS_KEY"} {
		if strings.Contains(clean([]byte(k+"=synthetic")), "synthetic") {
			t.Fatal("unfiltered key")
		}
	}
}

func TestArchitectureHintAndMultiline(t *testing.T) {
	r := newRig(t)
	r.source("winrei.yaml", "architecture: arm64\n")
	out, _ := r.call(7, "run", "--json", "--", "app")
	if !strings.Contains(out, `"arch":"x64"`) || !strings.Contains(out, `"requestedArch":"arm64"`) || r.f.starts[0].RequestedArch != "arm64" {
		t.Fatal(out)
	}
	for _, name := range []string{"password", "private_key", "token"} {
		if strings.Contains(clean([]byte(name+":\n  synthetic")), "synthetic") {
			t.Fatal("unfiltered multiline value")
		}
	}
}

func TestRecoverAfterOneUseGrant(t *testing.T) {
	r := newRig(t)
	r.source(".env", "dummy")
	r.call(0, "run", "--allow-once", ".env", "--", "binary")
	r.remote(".env", "changed")
	r.call(1, "run", "--allow-once", ".env", "--", "binary")
	receipts, _ := activity.Recent()
	dest := filepath.Join(t.TempDir(), "copy")
	r.call(0, "recover", "--out", dest, receipts[0].RequestID)
	workspacetest.Check(t, filepath.Dir(dest), "copy", "changed")
}

func TestPermissionScope(t *testing.T) {
	r := newRig(t)
	r.source(".env", "dummy")
	r.f.device.Enrollment = "first"
	r.call(1, "allow", ".env")
	r.call(1, "allow", "--target", "other", ".env")
	r.call(0, "allow", "--target", "lab", ".env")
	if len(r.f.starts) != 0 {
		t.Fatal("permission started a command")
	}
	check := func(want bool) {
		t.Helper()
		r.call(0, "run", "--", "binary")
		id := r.f.starts[len(r.f.starts)-1].WorkspaceID
		_, err := os.Stat(filepath.Join(r.f.Dir(id), ".env"))
		if want && err != nil || !want && !os.IsNotExist(err) {
			t.Fatalf("expected file present=%v, got %v", want, err)
		}
	}
	check(true)
	r.f.device.Enrollment = "second"
	check(false)
	r.f.device.Enrollment = "first"
	check(true)
	r.call(0, "forget", "--target", "lab", ".env")
	check(false)
}

type onAcquire struct {
	*fake
	before func()
}

func (h onAcquire) Acquire(ctx context.Context, device, id string) (workspace.Lease, error) {
	h.before()
	return h.fake.Acquire(ctx, device, id)
}

func TestRevocationWhileWaitingForTransfer(t *testing.T) {
	for _, kind := range []string{"permission", "enrollment"} {
		t.Run(kind, func(t *testing.T) {
			r := newRig(t)
			r.source(".env", "before")
			r.call(1, "run", "--allow-once", "absent.env", "--", "binary")
			r.call(0, "allow", "--target", "lab", ".env")
			r.call(1, "forget", "--target", "lab", ".ENV")
			policy, _ := r.call(0, "preview")
			target, _ := r.call(0, "preview", "--target", "lab")
			if !strings.Contains(policy, "Base policy only") || !strings.Contains(target, "2 selected") {
				t.Fatal(policy, target)
			}
			r.cli.Host = onAcquire{r.f, func() {
				if kind == "permission" {
					r.call(0, "forget", "--target", "lab", ".env")
				} else {
					r.f.device.Enrollment = "replacement"
				}
				r.source(".env", "after")
			}}
			out, _ := r.call(1, "run", "--", "binary")
			if len(r.f.starts) != 0 {
				t.Fatal("started command", out)
			}
			old, e := workspace.ID(workspace.Options{Root: r.root, MacID: "mac.test", DeviceID: "lab"})
			if e != nil {
				t.Fatal(e)
			}
			if _, e = os.Stat(filepath.Join(r.f.Dir(old), ".env")); !os.IsNotExist(e) {
				t.Fatal("sent after revocation")
			}
		})
	}
}

func TestBinaryConflictRequiresRecovery(t *testing.T) {
	r := newRig(t)
	r.call(0, "run", "--", "binary")
	r.remote("source.txt", "\x00\x01\x02")
	r.call(1, "run", "--", "binary")
	entries, _ := activity.Recent()
	dest := filepath.Join(t.TempDir(), "compare.diff")
	r.call(1, "diff", "--out", dest, entries[0].RequestID)
	if _, e := os.Stat(dest); !os.IsNotExist(e) {
		t.Fatal("binary notice presented as patch")
	}
}

// A lookup can finish after another CLI instance has already learnt the outcome.
type delayedLookup struct {
	*fake
	beforeReply func()
}

func (h delayedLookup) Lookup(ctx context.Context, k contract.Key) (contract.Result, error) {
	r, err := h.fake.Lookup(ctx, k)
	h.beforeReply()
	return r, err
}

func TestLateLookupCannotReviveCompletedRun(t *testing.T) {
	r := newRig(t)
	r.call(0, "run", "--background", "--", "probe")
	request := r.f.starts[0].RequestID
	other := r
	other.cli = &client.Client{Root: r.root, Registry: r.f, Host: r.f}
	r.cli.Host = delayedLookup{r.f, func() {
		done := r.f.cases[request]
		done.State, done.Exit = contract.Exited, &contract.Exit{Code: 7}
		r.f.cases[request] = done
		other.call(7, "status", request)
	}}
	r.call(1, "cancel", request)
	entries, err := activity.Recent()
	if err != nil || len(entries) != 1 || entries[0].State != "exited" || entries[0].ExitCode == nil || *entries[0].ExitCode != 7 || r.f.cancelled {
		t.Fatal("stale cancellation or overwritten result", entries, err)
	}
}

func TestInterruptedRunCannotBecomeSuccess(t *testing.T) {
	r := newRig(t)
	r.call(0, "run", "--background", "--", "probe")
	request := r.f.starts[0].RequestID
	reply := r.f.cases[request]
	reply.State, reply.Reason = "interrupted", "Host restarted"
	r.f.cases[request] = reply
	r.call(1, "status", request)
	reply.State, reply.Exit = contract.Exited, &contract.Exit{}
	r.f.cases[request] = reply
	out, _ := r.call(1, "status", "--json", request)
	entries, err := activity.Recent()
	if strings.Contains(out, "exitCode") || err != nil || len(entries) != 1 || entries[0].State != "interrupted" {
		t.Fatal(out, entries, err)
	}
}

func TestRestartAfterLostAck(t *testing.T) {
	r := newRig(t)
	r.f.lost, r.f.disconnected = true, true
	r.call(1, "run", "--", "probe")
	first := r.f.starts[0]
	// Reconstruct from disk and the same enrollment without any live client state.
	r.cli = &client.Client{Root: r.root, Registry: r.f, Host: r.f}
	out, _ := r.call(1, "status", "--json", first.RequestID)
	if !strings.Contains(out, first.InputID) || !strings.Contains(out, "do not resubmit") {
		t.Fatal(out)
	}
	r.f.disconnected = false
	good := r.f.cases[first.RequestID]
	for _, state := range []contract.State{contract.TransportFailed, contract.Denied, contract.Unsupported, contract.TransferFailed} {
		r.f.cases[first.RequestID] = contract.Result{Key: first.Key, State: state, Reason: "lookup failed"}
		out, _ := r.call(1, "status", "--json", first.RequestID)
		if !strings.Contains(out, `"state":"unknown"`) || strings.Contains(out, "exitCode") {
			t.Fatal(out)
		}
	}
	// The request alone cannot identify the input or workspace.
	foreign := good
	foreign.VerifiedInputID = "different"
	r.f.cases[first.RequestID] = foreign
	out, _ = r.call(1, "status", "--json", first.RequestID)
	if strings.Contains(out, "exitCode") || !strings.Contains(out, first.InputID) {
		t.Fatal(out)
	}
	r.f.cases[first.RequestID] = good
	r.f.device.Enrollment = "changed"
	lookups := r.f.lookups
	r.call(1, "status", first.RequestID)
	if r.f.lookups != lookups {
		t.Fatal("looked up a different pairing")
	}
	r.f.device.Enrollment = "test"
	r.call(7, "status", first.RequestID)
	if len(r.f.starts) != 1 {
		t.Fatal("resubmitted after lost acknowledgement")
	}
}

type interruptedTransfer struct{ *fake }
type partialLease struct{ workspace.Lease }

func (h interruptedTransfer) Acquire(ctx context.Context, device, id string) (workspace.Lease, error) {
	l, err := h.fake.Acquire(ctx, device, id)
	return partialLease{l}, err
}

func (l partialLease) Stage(ctx context.Context, f workspace.File, r io.Reader) error {
	if f.Path == "two.txt" {
		r = io.LimitReader(r, 2)
	}
	return l.Lease.Stage(ctx, f, r)
}

func TestInterruptedTransferThenExplicitRetry(t *testing.T) {
	r := newRig(t)
	r.source("two.txt", "two")
	r.cli.Host = interruptedTransfer{r.f}
	out, _ := r.call(1, "run", "--json", "--", "probe")
	if !strings.Contains(out, `"error":"transfer-failed"`) || len(r.f.starts) != 0 || r.f.lookups != 0 {
		t.Fatal(out)
	}
	if entries, e := activity.Recent(); e != nil || len(entries) != 0 {
		t.Fatal(entries, e)
	}
	r.source("two.txt", "new")
	r.cli.Host = r.f
	r.call(7, "run", "--", "probe")
	if len(r.f.starts) != 1 {
		t.Fatal("unexpected number of launches")
	}
	workspacetest.Check(t, r.copy(), "source.txt", "edit")
	workspacetest.Check(t, r.copy(), "two.txt", "new")
}

type lostWithRun struct{ *fake }

func (h lostWithRun) Start(ctx context.Context, cmd client.Launch) (contract.Result, error) {
	r, _ := h.fake.Start(ctx, cmd)
	r.State, r.Exit, r.Reason = contract.Unknown, nil, "lost exit"
	return r, io.ErrUnexpectedEOF
}

func (h lostWithRun) Lookup(ctx context.Context, k contract.Key) (contract.Result, error) {
	// Simulate another process reading the receipt while this lookup blocks.
	entries, err := activity.Recent()
	if err != nil || len(entries) != 1 || entries[0].RunID != "job-1" || entries[0].State != "unknown" {
		return contract.Result{}, errors.New("missing identity")
	}
	r, err := h.fake.Lookup(ctx, k)
	r.RunID = "other-run"
	return r, err
}

func TestRunIdentityCheckpoint(t *testing.T) {
	r := newRig(t)
	r.cli.Host = lostWithRun{r.f}
	out, _ := r.call(1, "run", "--json", "--", "probe")
	if !strings.Contains(out, `"run":"job-1"`) || strings.Contains(out, "other-run") || r.f.lookups != 1 {
		t.Fatal(out, r.f.lookups)
	}
	r.cli.Host = r.f
	r.call(7, "status", "job-1")
	if len(r.f.starts) != 1 || r.f.lookups != 2 {
		t.Fatal("repeated start or missing lookup")
	}
}

func TestUnlinkRequiresSelection(t *testing.T) {
	r := newRig(t)
	r.call(2, "unlink")
	r.call(2, "unlink", "--all")
	r.call(2, "unlink", "--cli", "--project", r.root)
	r.call(0, "unlink", "--codex")
}

type incompleteLookup struct{ *fake }

func (h incompleteLookup) Lookup(ctx context.Context, k contract.Key) (contract.Result, error) {
	r, _ := h.fake.Lookup(ctx, k)
	return r, io.ErrUnexpectedEOF
}
func TestInterruptedLookupPreservesIdentityOnly(t *testing.T) {
	r := newRig(t)
	r.f.lost = true
	r.cli.Host = incompleteLookup{r.f}
	out, _ := r.call(1, "run", "--json", "--", "probe")
	if !strings.Contains(out, `"run":"job-1"`) || !strings.Contains(out, `"state":"unknown"`) || strings.Contains(out, "exitCode") {
		t.Fatal(out)
	}
	r.cli.Host = r.f
	r.call(7, "status", "job-1")
	if len(r.f.starts) != 1 {
		t.Fatal("started twice")
	}
}

func TestReviewMultipleConflictsByExactChoice(t *testing.T) {
	r := newRig(t)
	r.source("two.txt", "second")
	r.call(7, "run", "--", "probe")
	for _, name := range []string{"source.txt", "two.txt"} {
		r.remote(name, "PC "+name)
	}
	r.call(1, "run", "--", "probe")
	entries, err := activity.Recent()
	if err != nil || len(entries) != 2 {
		t.Fatal(err)
	}
	id := entries[0].RequestID
	out, _ := r.call(0, "conflict", "--list", "--json", id)
	var list []client.ConflictChoice
	if json.Unmarshal([]byte(out), &list) != nil || len(list) != 2 || list[1].ID != id+":2" || list[1].Path != "two.txt" {
		t.Fatal(out)
	}
	dest := filepath.Join(t.TempDir(), "saved")
	r.call(0, "recover", "--out", dest, id+":2")
	workspacetest.Check(t, filepath.Dir(dest), "saved", "PC two.txt")
	for _, suffix := range []string{":0", ":02", ":3", ":-1", ":1:2"} {
		r.call(1, "conflict", id+suffix)
	}
	r.call(1, "run", "--resolve", id, "--resolve", id+":1", "--", "probe")
	r.call(1, "run", "--resolve", id, "--", "probe")
	other, err := activity.Recent()
	if err != nil || other[0].RequestID == id {
		t.Fatal("expected a second receipt", err)
	}
	for _, name := range []string{"source.txt", "two.txt"} {
		workspacetest.Check(t, r.copy(), name, "PC "+name) // no partial approval
	}
	r.call(7, "run", "--resolve", id+":1", "--resolve", id+":2", "--", "probe")
	duplicate, _ := r.call(0, "conflict", "--json", "--list", other[0].RequestID)
	if strings.TrimSpace(duplicate) != "[]" {
		t.Fatal("identical conflict left open", duplicate)
	}
	pending, _ := r.call(0, "conflict", "--json", "--list", id)
	if strings.TrimSpace(pending) != "[]" {
		t.Fatal("resolved entries still pending", pending)
	}
	r.remote("two.txt", "PC two.txt")
	r.call(1, "run", "--resolve", id+":2", "--", "probe") // consumed by the last run
	workspacetest.Check(t, r.copy(), "two.txt", "PC two.txt")
	if len(r.f.starts) != 2 {
		t.Fatal("wrong launch count")
	}
}

func TestCancelPairInput(t *testing.T) {
	in, writer := io.Pipe()
	defer in.Close()
	defer writer.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := readCode(ctx, in); done <- err }()
	if _, err := writer.Write([]byte("00")); err != nil {
		t.Fatal(err)
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("blocked on producer")
	}
}

func TestForceIsExplicit(t *testing.T) {
	r := newRig(t)
	r.call(0, "run", "--background", "--", "probe")
	id := r.f.starts[0].RequestID
	if out, _ := r.call(0, "cancel", "--json", id); r.f.forced || !strings.Contains(out, "cancel --force") {
		t.Fatal("forced or no way forward", out)
	}
	if out, _ := r.call(0, "cancel", "--force", "--json", id); !r.f.forced || !strings.Contains(out, `"exitCode":1`) {
		t.Fatal(out)
	}
	r.call(2, "status", "--force", id)
}

type tidying struct {
	*fake
	done chan struct{}
}

func (f tidying) Tidy(context.Context) { time.Sleep(100 * time.Millisecond); close(f.done) }

func TestInspectFinishesRemoval(t *testing.T) {
	for target, code := range map[string]int{"lab": 0, "gone": 1} {
		synctest.Test(t, func(t *testing.T) {
			r := newRig(t)
			f := tidying{r.f, make(chan struct{})}
			r.cli.Registry = f
			r.call(code, "inspect", "--target", target)
			select {
			case <-f.done:
			default:
				t.Fatal("left before the removal was finished", target)
			}
		})
	}
}

type delayedRemoval struct {
	*fake
	delay time.Duration
}

func (f delayedRemoval) Tidy(ctx context.Context) {
	select {
	case <-ctx.Done():
	case <-time.After(f.delay):
	}
}

func TestInspectRemovalDeadline(t *testing.T) {
	for _, tc := range []struct {
		name        string
		delay, wait time.Duration
		interrupt   bool
	}{
		{"nothing pending", 0, 0, false},
		{"old address silent through rediscovery", 35 * time.Second, 35 * time.Second, false},
		{"unresponsive", time.Minute, 40 * time.Second, false},
		{"interrupt", time.Minute, 100 * time.Millisecond, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := newRig(t)
				r.cli.Registry = delayedRemoval{r.f, tc.delay}
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				if tc.interrupt {
					time.AfterFunc(tc.wait, cancel)
				}
				start := time.Now()
				var out, stderr bytes.Buffer
				code := execute(ctx, []string{"inspect", "--json", "--target", "gone"}, strings.NewReader(""), &out, &stderr, r.cli)
				if code != 1 || !json.Valid(out.Bytes()) || stderr.Len() != 0 || time.Since(start) != tc.wait {
					t.Fatal(code, out.String(), stderr.String(), time.Since(start))
				}
			})
		})
	}
}

func TestInspectShowsResultBeforeSlowRemoval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		r.cli.Registry = delayedRemoval{r.f, 5 * time.Second}
		var out, stderr bytes.Buffer
		go execute(t.Context(), []string{"inspect"}, strings.NewReader(""), &out, &stderr, r.cli)
		synctest.Wait()
		if !strings.Contains(out.String(), "lab") {
			t.Fatal(out.String())
		}
		time.Sleep(5 * time.Second)
		synctest.Wait()
		if strings.Count(stderr.String(), "pending PC removals") != 1 {
			t.Fatal(stderr.String())
		}
	})
}

func TestDescribeStoredPC(t *testing.T) {
	var out bytes.Buffer
	if describe(&out, "Mac K7QX", nil); out.String() != "The PC will show this Mac as Mac K7QX.\n" {
		t.Fatal(out.String())
	}
	old := &devices.Former{Device: devices.Device{ID: "wr-1", Alias: "Windows PC"}, Default: true, Projects: []string{"/src/demo"}}
	for noKey, last := range map[bool]string{false: "Then both stay", true: "any PC that answers"} {
		out.Reset()
		old.NoKey = noKey
		describe(&out, "Mac K7QX", old)
		for _, want := range []string{`"Windows PC" (wr-1)`, "takes its place", "default PC", "/src/demo", last} {
			if !strings.Contains(out.String(), want) {
				t.Fatalf("%q is missing: %s", want, out.String())
			}
		}
	}
}

func TestReportPairing(t *testing.T) {
	old := &devices.Former{Device: devices.Device{ID: "wr-1", Alias: "Windows PC"}}
	same, fresh := old.Device, devices.Device{ID: "wr-2", Alias: "Windows PC"}
	for _, tc := range []struct {
		pc   devices.Paired
		old  *devices.Former
		err  error
		want string
	}{
		{old: old, err: devices.ErrCode},
		{pc: devices.Paired{Device: fresh}},
		{pc: devices.Paired{Device: same}, old: old},
		{pc: devices.Paired{Device: fresh, Replaced: true}, old: old, want: "It took the place of \"Windows PC\" (wr-1).\n"},
		{pc: devices.Paired{Device: fresh}, old: old, want: "The stored \"Windows PC\" (wr-1) stays as well.\n"},
		{pc: devices.Paired{Device: same, Twice: true}, old: old, want: "If the PC lists this Mac twice, remove the older entry there.\n"},
		{pc: devices.Paired{Device: same, Kept: true}, old: old, want: "Kept the existing pairing with this PC.\n"},
		{pc: devices.Paired{Device: same, Kept: true}, old: old, err: context.Canceled},
		{pc: devices.Paired{Device: fresh}, err: context.Canceled, want: "\"Windows PC\" (wr-2) is connected, but its check did not finish. To undo it, use winrei revoke.\n"},
	} {
		var out bytes.Buffer
		if report(&out, tc.pc, tc.old, tc.err); out.String() != tc.want {
			t.Errorf("%q, want %q", out.String(), tc.want)
		}
	}
}

// The code comes from a pipe only, and no terminal is needed for it.
func TestPairReadsPipe(t *testing.T) {
	workspacetest.Home(t)
	in, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	w.WriteString("12345\n")
	w.Close()
	var out, stderr bytes.Buffer
	if execute(t.Context(), []string{"pair", "--code-stdin", "pc.local"}, in, &out, &stderr, nil) == 0 || !strings.Contains(stderr.String(), devices.ErrCode.Error()) || strings.Contains(stderr.String(), "12345") {
		t.Fatal(stderr.String())
	}
}
