//go:build unix

package client

import (
	"bytes"
	"context"
	"crypto/sha256"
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

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"github.com/skt-t1-byungi/winrei/internal/workspace/workspacetest"
)

// Exercise the production orchestration above the independently tested SSH
// codec. Each connection gets a new sequence, lease and set of capabilities.
type scriptedPC struct {
	inlineStages                   int
	noInline                       bool
	commits, conflictCommits       int
	exitOnCancel                   bool
	outlive                        bool // a foreground run loses its observer and keeps running
	refuseCancel                   bool
	stop                           func() (contract.State, error) // one forced stop
	lastDir, lastMode              string
	liveSync                       bool
	noDelta                        bool
	noChanges, declineChanges      bool
	changeCalls                    int
	changeErr                      error
	onSync, onInspect              func()
	deltas, inspections            int
	deltaErr                       error
	dropCommit                     bool
	interaction                    func(v1.Interaction) (v1.Observation, error)
	snapshot                       func(v1.Snapshot) v1.Shot
	picture                        []byte
	t                              *testing.T
	input                          []workspace.File
	result                         contract.Result
	starts, lookups, opens, closes int
	paused, lose, missing          bool
	busy                           bool // the lost command may still run
	replacement                    *v1.Replacement
	uploads                        [][]byte
	old                            bool // an earlier version without tail, adopt, name and console
	logs                           v1.Logs
	windows                        func() error // before each window operation
	list                           []v1.Window
	launchFailed                   string
	answer                         func(v1.Lookup) (contract.Result, error) // instead of the last result
}
type scriptedChannel struct {
	*scriptedPC
	hello        v1.Hello
	seq          uint32
	proposal     []workspace.File
	held, closed bool
}

func (pc *scriptedPC) open(_ context.Context, k contract.Key, caps []string) (channel, error) {
	if pc.noInline && slices.Contains(caps, v1.InlineCapability) {
		return nil, sshwire.Fault("unsupported")
	}
	if pc.noChanges && slices.Contains(caps, v1.ChangesCapability) {
		return nil, sshwire.Fault("unsupported")
	}
	if pc.noDelta && slices.Contains(caps, v1.DeltaCapability) {
		return nil, sshwire.Fault("unsupported")
	}
	if pc.old && slices.ContainsFunc(caps, func(c string) bool {
		return c == v1.SyncCapability || c == "tail" || c == "adopt" || c == "name" || c == "console"
	}) {
		return nil, sshwire.Fault("unsupported")
	}
	pc.opens++
	return &scriptedChannel{scriptedPC: pc, seq: 1, hello: v1.Hello{DeviceID: k.DeviceID, Capabilities: caps}}, nil
}
func (s *scriptedChannel) Close() error {
	if s.closed {
		s.t.Fatal("closed twice")
	}
	s.closed = true
	s.closes++
	return nil
}
func (s *scriptedChannel) Upload(_ context.Context, slot v1.Slot, r io.Reader) error {
	b, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	s.uploads = append(s.uploads, b)
	return slot.Verify(bytes.NewReader(b))
}
func (s *scriptedChannel) Download(_ context.Context, slot v1.Slot, w io.Writer) error {
	data := []byte("data")
	if s.picture != nil {
		data = s.picture
	}
	if err := slot.Verify(bytes.NewReader(data)); err != nil {
		return err
	}
	_, err := w.Write(data)
	return err
}

func (s *scriptedChannel) Call(_ context.Context, op string, req, res any) error {
	s.t.Helper()
	s.seq++
	q := v1.Frame{Version: 1, Seq: s.seq, Op: op, Body: req}
	if s.closed || s.hello.CheckRequest(q, s.seq) != nil {
		s.t.Fatalf("bad request %s, caps %v", op, s.hello.Capabilities)
	}
	if (op == "inspect-delta" || op == "inspect") && s.onInspect != nil {
		s.onInspect()
	}
	switch op {
	case "sync":
		if s.onSync != nil {
			s.onSync()
		}
		target := req.(*v1.Sync).Target
		if s.held || !s.liveSync || target.Key != s.result.Key || target.RunID != s.result.RunID {
			s.t.Fatal("unscoped sync")
		}
		s.held = true
		res.(*v1.Lease).LeaseID = "update"
	case "acquire":
		if s.held {
			s.t.Fatal("double acquire")
		}
		if s.busy {
			return sshwire.Fault("busy")
		}
		s.held = true
		s.replacement = req.(*v1.Acquire).Replace
		res.(*v1.Lease).LeaseID = "lease"
	case "close":
		if !s.held {
			s.t.Fatal("not held")
		}
		s.held = false
	case "status":
		access := "allowed"
		if s.paused {
			access = "paused"
		}
		*res.(*v1.Status) = v1.Status{Access: access, Desktop: "ready", RDP: "unknown"}
	case "inspect-changes":
		s.changeCalls++
		if s.changeErr != nil {
			return s.changeErr
		}
		c := req.(*v1.Changes)
		if full, ok := c.Expand(s.input); ok && !s.declineChanges {
			s.proposal = full.Files
			*res.(*v1.ChangesInventory) = v1.ChangesInventory{SnapshotID: token, BaseID: c.BaseID, InputID: c.InputID}
		}
	case "inspect-delta":
		s.deltas++
		if s.deltaErr != nil {
			return s.deltaErr
		}
		d := req.(*v1.Delta)
		if full, ok := d.Expand(s.input); ok {
			s.proposal = full.Files
			*res.(*v1.DeltaInventory) = v1.DeltaInventory{SnapshotID: token, BaseID: d.BaseID, InputID: d.InputID}
		}
	case "inspect":
		s.inspections++
		s.proposal = req.(*v1.Inspect).Files
		reverse := slices.Clone(s.input)
		slices.Reverse(reverse)
		*res.(*v1.Inventory) = v1.Inventory{SnapshotID: token, Owned: reverse, Current: reverse}
	case "stage-inline":
		q := req.(*v1.Inline)
		if !s.held || !slices.Contains(s.proposal, q.Transfer.File) {
			s.t.Fatal("unexpected inline stage")
		}
		s.inlineStages++
		s.uploads = append(s.uploads, slices.Clone(q.Data))
	case "stage":
		f := req.(*v1.Transfer).File
		if !slices.Contains(s.proposal, f) {
			s.t.Fatal("stage outside proposal")
		}
		*res.(*v1.Slot) = v1.Slot{Token: token, Size: f.Size, SHA256: f.SHA256}
	case "commit":
		s.commits++
		if req.(*v1.Commit).InputID != workspace.InputID(s.proposal) {
			s.t.Fatal("commit changed order")
		}
		if s.conflictCommits > 0 {
			s.conflictCommits--
			return sshwire.Fault("conflict")
		}
		s.input = s.proposal
		if s.dropCommit {
			s.dropCommit = false
			return sshwire.ErrConnection
		}
		res.(*v1.Verified).InputID = workspace.InputID(s.input)
	case "current":
		res.(*v1.Verified).InputID = workspace.InputID(s.input)
	case "start":
		s.starts++
		s.liveSync = slices.Contains(s.hello.Capabilities, v1.SyncCapability)
		start := req.(*v1.Start)
		s.lastDir, s.lastMode = start.Request.Dir, start.Mode
		if !s.held || start.LeaseID != "lease" || start.Request.InputID != workspace.InputID(s.input) {
			s.t.Fatal("launch without verified lease")
		}
		s.result = contract.Result{Key: start.Request.Key, VerifiedInputID: start.Request.InputID, RunID: fmt.Sprintf("run-%d", s.starts), State: contract.Running}
		if start.Mode == "foreground" && !s.outlive {
			s.result.State = contract.Exited
			s.result.Exit = &contract.Exit{Code: 7, LogRef: "log-id", Stdout: contract.Stream{Bytes: []byte("out"), Truncated: s.logs.Stdout.Truncated}}
		}
		if s.launchFailed != "" {
			s.result = contract.Result{Key: start.Request.Key, VerifiedInputID: start.Request.InputID, State: contract.LaunchFailed, Reason: s.launchFailed}
		}
		if s.lose || s.outlive {
			return sshwire.ErrConnection
		}
		*res.(*contract.Result) = s.result
	case "lookup":
		s.lookups++
		l := req.(*v1.Lookup)
		if s.missing {
			return sshwire.Fault("not-found")
		}
		if s.answer != nil {
			r, err := s.answer(*l)
			if err != nil {
				return err
			}
			*res.(*contract.Result) = r
			break
		}
		if l.Key != s.result.Key || l.InputID != s.result.VerifiedInputID || l.RunID != "" && l.RunID != s.result.RunID {
			s.t.Fatal("lookup changed identity")
		}
		if s.result.State == contract.Running && !slices.Contains(s.hello.Capabilities, "live") {
			s.t.Fatal("live not negotiated")
		}
		*res.(*contract.Result) = s.result
	case "logs":
		if req.(*v1.Log).LogRef != "log-id" {
			s.t.Fatal("invented log reference")
		}
		logs := s.logs
		logs.Stderr.Bytes = []byte("실패")
		*res.(*v1.Logs) = logs
	case "console":
		if s.paused {
			return sshwire.Fault("paused")
		}
		res.(*v1.Console).CodePage = 949
	case "pull":
		*res.(*v1.Slot) = v1.Slot{Token: token, Size: 4, SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("data")))}
	case "windows":
		if s.windows != nil {
			if err := s.windows(); err != nil {
				return err
			}
		}
		*res.(*v1.List) = v1.List{Target: *req.(*v1.Target), Windows: s.list}
	case "cancel":
		if s.refuseCancel {
			return sshwire.Fault("unsupported")
		}
		if s.exitOnCancel {
			s.result.State = contract.Exited
			s.result.Exit = &contract.Exit{Code: 5}
		}
		*res.(*contract.Result) = s.result
	case "stop":
		state, err := s.stop()
		if err != nil {
			return err
		}
		if s.result.State = state; state == contract.Exited && s.result.Exit == nil {
			s.result.Exit = &contract.Exit{Code: 1}
		}
		*res.(*contract.Result) = s.result
	case "interact":
		r, err := s.interaction(*req.(*v1.Interaction))
		if err != nil {
			return err
		}
		*res.(*v1.Observation) = r
	case "snapshot":
		*res.(*v1.Shot) = s.snapshot(*req.(*v1.Snapshot))
	case "capture":
		return s.windows()
	case "place":
		if s.windows != nil {
			return s.windows()
		}
		if req.(*v1.Placement).Selection.WindowID != "stable" {
			s.t.Fatal("wrong window")
		}
	default:
		s.t.Fatal(op)
	}
	if !q.Match(v1.Frame{Version: 1, Seq: s.seq, Reply: true, Op: op, Body: res}) {
		s.t.Fatal("invalid reply", op)
	}
	return nil
}

func scripted(t *testing.T) (Client, *scriptedPC) {
	workspacetest.Home(t)
	root := t.TempDir()
	workspacetest.Write(t, root, "한글.txt", "data")
	workspacetest.Write(t, root, "empty", "")
	pc := &scriptedPC{t: t, list: []v1.Window{{ID: "stable", Bounds: v1.Rect{Width: 100, Height: 123}}}}
	t.Cleanup(func() {
		if pc.opens != pc.closes {
			t.Error("unreleased channels", pc.opens, pc.closes)
		}
	})
	registry := &reviewHost{device: devices.Device{ID: "lab", Alias: "STUDIO-PC", Enrollment: "generation", State: "ready", Desktop: "ready", Arch: "x64"}}
	return Client{Root: root, Registry: registry, Host: &remote{open: pc.open}}, pc
}

func TestRemoteRoundTrip(t *testing.T) {
	c, pc := scripted(t)
	ctx := t.Context()
	pc.lose = true
	o, err := c.Run(ctx, Options{Program: "test", Dir: "."})
	if err != nil || o.Exit == nil || o.Exit.Code != 7 || o.Sent != 2 || len(pc.uploads) != 2 || len(pc.uploads[0]) != 0 || string(pc.uploads[1]) != "data" || pc.starts != 1 || pc.lookups != 1 {
		t.Fatal(o, err, pc)
	}
	var b bytes.Buffer
	if err = c.Logs(ctx, o.RequestID, &b); err != nil || b.String() != "실패" {
		t.Fatal(err, b.String())
	}
	dest := filepath.Join(t.TempDir(), "artifact")
	if err = c.Pull(ctx, "a", dest); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(dest); err != nil || string(data) != "data" {
		t.Fatal(err)
	}
	pc.lose = false
	another, err := c.Run(ctx, Options{Program: "test", Dir: ".", Exec: true})
	if err != nil || another.Sent != 0 || pc.starts != 2 || another.RequestID == o.RequestID || len(pc.uploads) != 2 {
		t.Fatal(err, another)
	}
}

func TestRemoteLaunchBoundaries(t *testing.T) {
	for _, mode := range []string{"paused", "unknown", "gui"} {
		t.Run(mode, func(t *testing.T) {
			c, pc := scripted(t)
			pc.paused = mode == "paused"
			pc.lose, pc.missing = mode == "unknown", mode == "unknown"
			opt := Options{Program: "app", Dir: ".", GUI: mode == "gui"}
			ctx := t.Context()
			o, err := c.Run(ctx, opt)
			switch mode {
			case "paused":
				if !errors.Is(err, devices.ErrPaused) || pc.starts != 0 || len(pc.uploads) > 0 {
					t.Fatal(err)
				}
			case "unknown":
				if !errors.Is(err, ErrUnknown) || o.State != contract.Unknown || pc.starts != 1 || pc.lookups != 1 {
					t.Fatal(err, o)
				}
			case "gui":
				if err != nil || o.State != contract.Running {
					t.Fatal(err, o)
				}
				if err = c.WindowAction(ctx, o.RunID, "stable", "", &Rect{-1, 1, 640, 480}); err != nil {
					t.Fatal(err)
				}
				if err = c.WindowAction(ctx, o.RunID, "stable", "", &Rect{0, 0, 1 << 33, 480}); !errors.Is(err, ErrScope) {
					t.Fatal("integer overflow", err)
				}
				opt.Replace = true
				next, err := c.Run(ctx, opt)
				if err != nil || next.Sent != 0 || pc.replacement == nil || pc.replacement.Incumbent.Key != o.Key || pc.replacement.Incumbent.RunID != o.RunID {
					t.Fatal(err, pc.replacement)
				}
				if observed, err := c.Cancel(ctx, next.RunID, false); err != nil || observed.State != contract.Running {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestPreflightBeforeRemoteMutation(t *testing.T) {
	for input, want := range map[string]string{"./src": "src", "src/": "src", "src\\unit": "src/unit", "../a": "", "/x": "", "NUL.txt": "", "x:stream": ""} {
		c, pc := scripted(t)
		_, err := c.Run(t.Context(), Options{Program: "app", Dir: input})
		if want == "" {
			if err == nil || pc.opens != 0 {
				t.Fatal(input, err)
			}
		} else if err != nil || pc.lastDir != want || pc.starts != 1 {
			t.Fatal(input, err, pc.lastDir)
		}
	}
	c, pc := scripted(t)
	workspacetest.Write(t, c.Root, "winrei.yaml", "architecture: arm64\n")
	if _, err := c.Run(t.Context(), Options{Program: "app", Dir: "."}); err == nil || pc.starts != 0 || len(pc.uploads) != 0 || len(pc.input) != 0 {
		t.Fatal("incompatible input reached Host", err)
	}
}

func TestCancelPreservesRacingExit(t *testing.T) {
	c, pc := scripted(t)
	pc.exitOnCancel = true
	o, err := c.Run(t.Context(), Options{Program: "app", Dir: ".", Background: true})
	if err != nil {
		t.Fatal(err)
	}
	after, err := c.Cancel(t.Context(), o.RunID, false)
	if err != nil || after.Exit == nil || after.Exit.Code != 5 {
		t.Fatal(after, err)
	}
	e, err := find(o.Key, o.RequestID)
	if err != nil || e.State != "exited" || e.ExitCode == nil || *e.ExitCode != 5 {
		t.Fatal(e, err)
	}
}

func TestForcedCancel(t *testing.T) {
	stopped := func() (contract.State, error) { return contract.Exited, nil }
	for _, tc := range []struct {
		name string
		done bool // the command already returned 5 and only children remain
		stop func() (contract.State, error)
		want error
		code uint32
	}{
		{"running", false, stopped, nil, 1},
		{"children only", true, stopped, nil, 5},
		{"old Host", false, func() (contract.State, error) { return "", sshwire.Fault("unsupported") }, ErrNoForce, 0},
		{"lost reply", false, func() (contract.State, error) { return "", sshwire.ErrConnection }, ErrNotStopped, 0},
		{"lost reply for children", true, func() (contract.State, error) { return "", sshwire.ErrConnection }, ErrNotStopped, 0},
		{"other run", false, nil, ErrNotStopped, 0},
		{"still running", false, func() (contract.State, error) { return contract.Running, nil }, ErrNotStopped, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, pc := scripted(t)
			calls := 0
			pc.stop = func() (contract.State, error) {
				calls++
				if tc.stop == nil {
					pc.result.VerifiedInputID = strings.Repeat("0", 64)
					return contract.Exited, nil
				}
				return tc.stop()
			}
			o, err := c.Run(t.Context(), Options{Program: "app", Dir: ".", Background: true})
			if err != nil {
				t.Fatal(err)
			}
			if tc.done {
				pc.result.State, pc.result.Exit = contract.Exited, &contract.Exit{Code: 5}
				if _, err := c.Cancel(t.Context(), o.RunID, false); err == nil || calls != 0 {
					t.Fatal("a plain cancel must not stop children")
				}
			}
			r, err := c.Cancel(t.Context(), o.RunID, true)
			if !errors.Is(err, tc.want) || calls != 1 {
				t.Fatal(r, err, calls)
			}
			if tc.want != nil {
				return
			}
			e, err := find(o.Key, o.RequestID)
			if r.Exit == nil || r.Exit.Code != tc.code || err != nil || e.State != "exited" || e.ExitCode == nil || *e.ExitCode != tc.code {
				t.Fatal(r, e, err)
			}
		})
	}
}

func TestForcedCancelAfterLostForegroundRun(t *testing.T) {
	c, pc := scripted(t)
	pc.outlive = true
	pc.stop = func() (contract.State, error) { return contract.Exited, nil }
	o, err := c.Run(t.Context(), Options{Program: "app", Dir: "."})
	if !errors.Is(err, ErrUnknown) || o.State != contract.Unknown || o.RunID == "" {
		t.Fatal("an unobserved command must not look successful", o, err)
	}
	if r, err := c.Status(t.Context(), o.RequestID); err != nil || r.State != contract.Running {
		t.Fatal(r, err)
	}
	if r, err := c.Cancel(t.Context(), o.RequestID, true); err != nil || r.State != contract.Exited {
		t.Fatal(r, err)
	}
}

// A daemon of a finished command can keep the project busy. Name that command,
// because the list of jobs shows nothing that still runs.
func TestLeftoverOfFinishedCommand(t *testing.T) {
	c, pc := scripted(t)
	run := func() (Outcome, error) { return c.Run(t.Context(), Options{Program: "app", Dir: "."}) }
	pc.busy = true
	if _, err := run(); !errors.Is(err, sshwire.Fault("busy")) || errors.As(err, new(Leftover)) {
		t.Fatal("blamed a command that this Mac did not send", err)
	}
	pc.busy = false
	done, err := run()
	if err != nil || done.State != contract.Exited {
		t.Fatal(done, err)
	}
	pc.busy = true
	var left Leftover
	if _, err := run(); !errors.As(err, &left) || left.RunID != done.RunID || !errors.Is(err, sshwire.Fault("busy")) || pc.starts != 1 {
		t.Fatal("finished command not named", err)
	}
}

// The PC lost a command and later restarted. Until then nothing may start, and
// a forced stop can't confirm anything. Afterwards only the next command runs.
func TestNextCommandAfterRestart(t *testing.T) {
	c, pc := scripted(t)
	ctx := t.Context()
	lost, err := c.Run(ctx, Options{Program: "app", Dir: ".", Background: true})
	if err != nil {
		t.Fatal(err)
	}
	pc.result.State, pc.result.Reason, pc.busy = contract.Unknown, "unknown", true
	gone := pc.result
	if r, err := c.Cancel(ctx, lost.RunID, true); !errors.Is(err, ErrUnknown) || r.State != contract.Unknown {
		t.Fatal("claimed to end a lost command", r, err)
	}
	if _, err := c.Run(ctx, Options{Program: "app", Dir: "."}); !errors.Is(err, sshwire.Fault("busy")) || errors.As(err, new(Leftover)) || pc.starts != 1 {
		t.Fatal("started next to a lost command", pc.starts, err)
	}
	pc.busy = false // the PC knows that Windows has restarted
	next, err := c.Run(ctx, Options{Program: "app", Dir: "."})
	if err != nil || next.Exit == nil || next.RequestID == lost.RequestID || pc.starts != 2 {
		t.Fatal("next command", next, pc.starts, err)
	}
	pc.answer = func(l v1.Lookup) (contract.Result, error) {
		if l.Key != lost.Key || l.RunID != lost.RunID {
			t.Fatal("asked for another command")
		}
		return gone, nil
	}
	if r, err := c.Status(ctx, lost.RunID); !errors.Is(err, ErrUnknown) || r.State != contract.Unknown || r.Exit != nil {
		t.Fatal("the restart decided the lost result", r, err)
	}
}

func TestPlainCancelIgnoresForceErrors(t *testing.T) {
	c, pc := scripted(t)
	o, err := c.Run(t.Context(), Options{Program: "app", Dir: ".", Background: true})
	if err != nil {
		t.Fatal(err)
	}
	pc.refuseCancel = true
	if r, err := c.Cancel(t.Context(), o.RunID, false); err != nil || r.State != contract.Running {
		t.Fatal(r, err)
	}
}

func TestControlNegotiation(t *testing.T) {
	c, pc := scripted(t)
	opt := Options{Program: "app", Dir: ".", GUI: true, Control: true}
	if !v1.ControlEnabled {
		if _, err := c.Run(t.Context(), opt); err == nil || pc.opens != 0 {
			t.Fatal("default build negotiated control")
		}
		return
	}
	host := c.Host.(*remote)
	host.open = func(_ context.Context, _ contract.Key, caps []string) (channel, error) {
		if !slices.Contains(caps, v1.ControlCapability) || slices.Contains(caps, v1.InputCapability) {
			t.Fatal("changed control capabilities", caps)
		}
		return nil, sshwire.Fault("unsupported")
	}
	if _, err := c.Run(t.Context(), opt); !errors.Is(err, ErrNoControl) || pc.starts != 0 || len(pc.uploads) != 0 {
		t.Fatal("old Host touched", err)
	}
	host.open = pc.open
	o, err := c.Run(t.Context(), opt)
	if err != nil || pc.lastMode != "control" {
		t.Fatal(o, err)
	}
	pc.interaction = func(q v1.Interaction) (v1.Observation, error) {
		if !q.Valid() || q.Selection.Target.Key != o.Key || q.Selection.Target.RunID != o.RunID || q.Selection.WindowID != "stable" || q.Element != "E1" {
			t.Fatal("lost scope")
		}
		return v1.Observation{Selection: q.Selection, ActionID: q.ActionID, State: "dispatched"}, nil
	}
	q := v1.Interaction{Kind: "invoke", Element: "E1"}
	r, err := c.Interact(t.Context(), o.RequestID, q)
	if err != nil || r.State != "dispatched" || r.ActionID == "" {
		t.Fatal(r, err)
	}
	q.ActionID = r.ActionID
	if _, err := c.Interact(t.Context(), o.RunID, q); !errors.Is(err, ErrScope) {
		t.Fatal("reused action", err)
	}
}

func TestInputNegotiation(t *testing.T) {
	c, pc := scripted(t)
	ctx := t.Context()
	opt := Options{Program: "app", Dir: ".", GUI: true, Input: true}
	if _, err := c.Run(ctx, opt); err == nil || pc.opens != 0 {
		t.Fatal("input without control")
	}
	opt.Control = true
	if !v1.ControlEnabled {
		if _, err := c.Run(ctx, opt); err == nil || pc.opens != 0 {
			t.Fatal("input negotiated by a default build")
		}
		return
	}

	support := false
	negotiated := 0
	host := c.Host.(*remote)
	host.open = func(ctx context.Context, k contract.Key, caps []string) (channel, error) {
		input := slices.Contains(caps, v1.InputCapability)
		if slices.Contains(caps, "workspace") && !input {
			t.Fatal("launch downgraded", caps)
		}
		if input {
			negotiated++
			if !slices.Contains(caps, v1.ControlCapability) {
				t.Fatal("missing UI Automation", caps)
			}
			if !support {
				return nil, sshwire.Fault("unsupported")
			}
		}
		return pc.open(ctx, k, caps)
	}
	for _, opt.Exec = range []bool{false, true} {
		if _, err := c.Run(ctx, opt); !errors.Is(err, ErrNoInput) || pc.starts != 0 || len(pc.uploads) != 0 || pc.opens != 0 {
			t.Fatal("incompatible peer received work", err)
		}
	}
	support = true
	opt.Exec = false
	o, err := c.Run(ctx, opt)
	if err != nil || pc.lastMode != "input" || pc.starts != 1 {
		t.Fatal("input launch", err)
	}
	q := v1.Interaction{Kind: "press", Value: "Ctrl+S"}
	support = false
	before := negotiated
	r, err := c.Interact(ctx, o.RunID, q)
	if err == nil || r.State != "rejected" || negotiated != before+1 {
		t.Fatal("missing capability reached a dispatch or caused a retry", err, r.State)
	}

	support = true
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	pc.picture = picture.Bytes()
	region := v1.Rect{X: 5, Y: 6, Width: 3, Height: 2}
	oversized := false
	pc.snapshot = func(q v1.Snapshot) v1.Shot {
		if q.Selection.WindowID != "stable" || q.Selection.Target.Key != o.Key || q.Selection.Target.RunID != o.RunID || q.Region != region {
			t.Fatal("wrong snapshot selection")
		}
		slot := v1.Slot{Token: token, Size: int64(len(pc.picture)), SHA256: fmt.Sprintf("%x", sha256.Sum256(pc.picture))}
		if oversized {
			slot.Size = 160<<20 + 1
		}
		return v1.Shot{Selection: q.Selection, ScalePercent: 125, CaptureID: "reference", Bounds: v1.Rect{X: -123, Y: 10, Width: 3, Height: 2}, PNG: slot}
	}
	dest := filepath.Join(t.TempDir(), "window.png")
	shot, err := c.Snapshot(ctx, o.RequestID, "", dest, region)
	if err != nil || shot.CaptureID != "reference" || shot.Bounds.X != -123 || negotiated != before+2 {
		t.Fatal("snapshot", err)
	}
	if data, err := os.ReadFile(dest); err != nil || !bytes.Equal(data, pc.picture) {
		t.Fatal("wrong PNG", err)
	}
	oversized = true
	if shot, err := c.Snapshot(ctx, o.RequestID, "stable", dest+".large", region); err == nil || shot.CaptureID != "" || !strings.Contains(err.Error(), "too large") {
		t.Fatal("oversized snapshot", err)
	}

	actions := 0
	pc.interaction = func(q v1.Interaction) (v1.Observation, error) {
		actions++
		if q.Kind == "press" {
			return v1.Observation{}, io.EOF
		}
		if q.Kind != "status" {
			t.Fatal("unexpected action", q.Kind)
		}
		return v1.Observation{Selection: q.Selection, ActionID: q.ActionID, State: "dispatched"}, nil
	}
	before = negotiated
	r, err = c.Interact(ctx, o.RunID, q)
	if !errors.Is(err, ErrUnknown) || actions != 1 || negotiated != before+1 {
		t.Fatal("lost physical action", err)
	}
	support = false
	if _, err := c.Interact(ctx, o.RunID, v1.Interaction{Kind: "status", ActionID: r.ActionID}); err != nil || actions != 2 || negotiated != before+1 {
		t.Fatal("delivery lookup needs only UI Automation", err)
	}
}
