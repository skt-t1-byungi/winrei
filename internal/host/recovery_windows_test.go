package host

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/local"
	"github.com/skt-t1-byungi/winrei/internal/host/tree"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"github.com/skt-t1-byungi/winrei/testdata/phase0"
	"golang.org/x/sys/windows"
)

func TestRecheckReusedAndExisting(t *testing.T) {
	h, who, r, in := fixture(t, "stdout")
	j, _, err := h.Start(who, r, in, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = j.Wait(); err != nil {
		t.Fatal(err)
	}
	r.RequestID = "wrong-size"
	oldID := r.InputID
	in.Files[0].Size++
	r.InputID = workspace.InputID(in.Files)
	if _, result, e := h.Start(who, r, Input{Files: in.Files}, Options{}); e == nil || result.State != contract.TransferFailed {
		t.Fatal("accepted false size")
	}
	// A malformed size on one unchanged file must also preserve its sibling.
	bad := append([]workspace.File(nil), in.Files...)
	bad[1].SHA256 = digestOf([]byte("new"))
	r.RequestID = "wrong-size-and-edit"
	r.InputID = workspace.InputID(bad)
	if _, result, e := h.Start(who, r, Input{Files: bad, Streams: map[string]io.Reader{bad[1].Path: strings.NewReader("new")}}, Options{}); e == nil || result.State != contract.TransferFailed {
		t.Fatal("accepted partial update with false size")
	}
	if got, e := h.Pull(who, r.Key, bad[1].Path); e != nil || !bytes.Equal(got, in.Payload[bad[1].Path]) {
		t.Fatal("changed sibling despite invalid manifest", e)
	}
	in.Files[0].Size--
	base := h.base(who, r.Key)
	// Simulate a crash between committing tree ownership and accepted.dat.
	added := []byte("new source")
	in.Files = append(in.Files, fileOf("added.txt", added))
	in.Payload["added.txt"] = added
	tr, err := tree.Open(base)
	if err != nil {
		t.Fatal(err)
	}
	files, sizes, err := in.plan(workspace.InputID(in.Files))
	if err != nil {
		t.Fatal(err)
	}
	batch, err := tr.Stage(files, sizes, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = errors.Join(batch.Resolve(), batch.Close()); err != nil {
		t.Fatal(err)
	}
	release, err := tr.Pin(files, sizes)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(base, "work", "added.txt")
	if err = os.WriteFile(path, []byte("other data"), 0600); err == nil {
		t.Error("pinned write allowed")
	}
	release()
	r.InputID = oldID
	r.RequestID = "stale"
	if _, result, e := h.Start(who, r, Input{}, Options{Existing: true}); e == nil || result.State != contract.TransferFailed {
		t.Fatal("accepted stale manifest")
	}
	if b, e := os.ReadFile(path); e != nil || string(b) != string(added) {
		t.Fatal("existing deleted an edit")
	}
}

func TestConcurrentLookup(t *testing.T) {
	h, who, r, in := fixture(t, "exit-7")
	for i := range 6 {
		r.RequestID = fmt.Sprint(i)
		j, _, err := h.Start(who, r, in, Options{NoRetain: true})
		if err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		for range 2 {
			wg.Go(func() {
				for {
					select {
					case <-j.done:
						return
					default:
					}
					if _, _, err := h.Lookup(who, r.Key); err != nil {
						t.Error(err)
						return
					}
				}
			})
		}
		wg.Wait()
		if result, e := j.Wait(); e != nil || result.Exit.Code != 7 {
			t.Fatal("lost exit during concurrent lookup", e)
		}
	}
}

func TestDescendantHoldsLease(t *testing.T) {
	h, who, r, in := fixture(t, "spawn")
	j, _, err := h.Start(who, r, in, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer j.Wait()
	base := h.base(who, r.Key)
	stop := filepath.Join(base, "work", r.Dir, "release")
	defer os.WriteFile(stop, nil, 0600)
	deadline := time.Now().Add(5 * time.Second)
	for {
		var saved contract.Result
		if local.Read(receipt(base, r.Key), &saved) == nil && saved.Exit != nil && saved.Exit.Code == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("parent exit not observed")
		}
		time.Sleep(20 * time.Millisecond)
	}
	r.RequestID = "competing"
	r.Args[2] = "stdout"
	if _, _, err = h.Start(who, r, in, Options{}); !errors.Is(err, ErrBusy) {
		t.Fatal("workspace released before grandchild exit", err)
	}
	if out, lease, err := h.Lookup(who, j.key); err != nil || out.Exit == nil || lease != j {
		t.Fatal("missing family")
	}
	if !errors.Is(h.ReconcileAfterRestart(who, j.key, j.id), ErrBusy) {
		t.Fatal("released a surviving descendant")
	}
	if h.Cancel(who, j.key, j.id, false) == nil {
		t.Fatal("silent force")
	}
	if err = h.Cancel(who, j.key, j.id, true); err != nil {
		t.Fatal(err)
	}
}

func TestPhase1Receive(t *testing.T) {
	h, who, r, _ := fixture(t, "stdout")
	r.Dir = "."
	source := phase0.Cases()["interrupted"].Files
	in := Input{Streams: map[string]io.Reader{}}
	for _, f := range source {
		in.Files = append(in.Files, fileOf(f.Name, []byte(f.Source)))
	}
	const id = "8f86eb2161c9b83f388937b7f29596fc0bf46d3a31a4e51a39a99a5e53921c3c"
	if workspace.InputID(in.Files) != id {
		t.Fatal("input identity differs from the Phase 1 byte example")
	}
	r.InputID = id
	base := h.base(who, r.Key)
	for _, second := range []string{source[1].Received, "two!", "tWo"} {
		first := strings.NewReader(source[0].Received)
		in.Streams["first.bin"] = first
		in.Streams["둘.txt"] = strings.NewReader(second)
		j, res, err := h.Start(who, r, in, Options{})
		if j != nil || err == nil || res.State != contract.TransferFailed || res.Validate(r) != nil || first.Len() != 0 {
			t.Fatal("did not reject broken second file after staging first", res, err)
		}
		for _, name := range []string{"first.bin", "둘.txt", "launches"} {
			if _, err := os.Stat(filepath.Join(base, "work", name)); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("unexpected workspace entry %s: %v", name, err)
			}
		}
		assertNoStaging(t, base)
	}
	for _, f := range source {
		in.Streams[f.Name] = strings.NewReader(f.Source)
	}
	r.RequestID = "reconciled"
	j, res, err := h.Start(who, r, in, Options{})
	if err != nil || res.VerifiedInputID != id {
		t.Fatal(res, err)
	}
	out, err := j.Wait()
	if err != nil || out.Validate(r) != nil || out.Exit == nil || out.Exit.Code != 0 || !bytes.Equal(out.Exit.Stdout.Bytes, []byte{0x61, 0, 0xfe}) {
		t.Fatal("probe did not observe the exact accepted input", err)
	}
	for _, f := range source {
		got, err := h.Pull(who, r.Key, f.Name)
		if err != nil || string(got) != f.Source {
			t.Fatal("readback mismatch", f.Name, err)
		}
	}
	assertNoStaging(t, base)
}

func assertNoStaging(t *testing.T, base string) {
	t.Helper()
	entries, err := os.ReadDir(base)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if ext := filepath.Ext(e.Name()); ext == ".new" || ext == ".old" {
			t.Fatal("private staging file retained")
		}
	}
}

func TestRevokeDuringStream(t *testing.T) {
	h, who, r, in := fixture(t, "stdout")
	reader, writer := io.Pipe()
	defer reader.Close()
	defer writer.Close()
	name := in.Files[0].Path
	payload := in.Payload[name]
	delete(in.Payload, name)
	in.Streams = map[string]io.Reader{name: reader}
	done := make(chan error, 1)
	go func() {
		defer reader.Close()
		_, res, err := h.Start(who, r, in, Options{})
		if !errors.Is(err, access.ErrDenied) || res.State != contract.Denied || res.Validate(r) != nil {
			done <- fmt.Errorf("revoked transfer: %v %v", res, err)
			return
		}
		done <- nil
	}()
	// A successful synchronous pipe write proves that the lease holder is
	// waiting for the rest of this file. Compete through a second Host.
	if _, err := writer.Write(payload[:1]); err != nil {
		t.Fatal(err)
	}
	other := &Host{Policy: h.Policy}
	competing := r
	competing.RequestID = "competing"
	completed := make(chan error, 1)
	go func() {
		if _, _, err := other.Start(who, competing, Input{}, Options{}); !errors.Is(err, ErrBusy) {
			completed <- fmt.Errorf("workspace available during transfer: %v", err)
			return
		}
		completed <- other.Policy.Revoke(who.Mac)
	}()
	select {
	case err := <-completed:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("revocation blocked on stream")
	}
	if _, err := writer.Write(payload[1:]); err != nil {
		t.Fatal(err)
	}
	writer.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	base := h.base(who, r.Key)
	assertNoStaging(t, base)
	if entries, err := os.ReadDir(filepath.Join(base, "work")); err != nil || len(entries) != 0 {
		t.Fatal("revoked content installed", err)
	}
}

// Drop the Host process itself after it starts a worker, bypassing finish.
// The synthetic worker waits for the parent test's release file and also
// times out independently. No external process or persistent Host is used.
func TestCrashAfterStart(t *testing.T) {
	if len(os.Args) != 4 || os.Args[2] != "--" {
		return
	}
	h := &Host{Policy: access.Policy{Dir: os.Args[3]}}
	state, err := h.Policy.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	g := state.Macs["crash-test"]
	who := access.Principal{Device: state.Device, Mac: "crash-test", Fingerprint: g.Fingerprint, Generation: g.Generation}
	r := crashRequest(who.Device)
	j, _, err := h.Start(who, r, Input{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	fmt.Print(j.ID())
	os.Exit(0)
}

func crashRequest(device string) contract.Request {
	return contract.Request{
		DeviceID: device, WorkspaceID: "crash", RequestID: "before-crash",
		InputID: workspace.InputID(nil), Dir: ".", Program: os.Args[0],
		Args: []string{"-test.run=^TestWorker$", "--", "crash-worker"},
	}
}

func TestRecoverIdentityAfterHostCrash(t *testing.T) {
	h := &Host{Policy: access.Policy{Dir: t.TempDir()}}
	if err := h.Policy.Initialize(); err != nil {
		t.Fatal(err)
	}
	who := approve(t, h, "crash-test")
	cmd := exec.Command(os.Args[0], "-test.run=^TestCrashAfterStart$", "--", h.Policy.Dir)
	id, err := cmd.Output()
	if err != nil || len(id) == 0 {
		t.Fatal("helper did not acknowledge the run", err)
	}
	r := crashRequest(who.Device)
	dir := filepath.Join(h.base(who, r.Key), "work")
	if !errors.Is(h.ReconcileAfterRestart(who, r.Key, string(id)), ErrBusy) {
		t.Fatal("released a worker after losing the Host process")
	}
	if err := os.WriteFile(filepath.Join(dir, "release"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(dir, "completed")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("worker did not complete after Host exit")
		}
		time.Sleep(20 * time.Millisecond)
	}
	res, live, err := h.Lookup(who, r.Key)
	if err != nil || live != nil || res.Validate(r) != nil || res.State != contract.Unknown || res.RunID != string(id) {
		t.Fatal("forgot identity or inferred an unobserved outcome", err)
	}
	if _, _, err := h.Start(who, r, Input{}, Options{}); !errors.Is(err, ErrLookup) {
		t.Fatal("duplicate after lost acknowledgement", err)
	}
	if !errors.Is(h.ReconcileAfterRestart(who, r.Key, string(id)), ErrBusy) {
		t.Fatal("trusted a worker-written completion file")
	}
	r.RequestID = "different"
	if _, _, err := h.Start(who, r, Input{}, Options{}); !errors.Is(err, ErrBusy) {
		t.Fatal("ignored unresolved execution", err)
	}
	// A different workspace and a deliberately new command remain available.
	r.WorkspaceID = "independent"
	r.Args[2] = "exit-7"
	job, _, err := h.Start(who, r, Input{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if out, err := job.Wait(); err != nil || out.Exit == nil || out.Exit.Code != 7 {
		t.Fatal("independent workspace blocked", err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "launches"))
	if err != nil || string(b) != "once\n" {
		t.Fatal("wrong launch count", err)
	}
}

func TestInputPreflight(t *testing.T) {
	body := []byte("abc")
	f := fileOf("src/file", body)
	alias := f
	alias.Path = "SRC/file"
	bad := f
	bad.Path = "../file"
	upper := f
	upper.SHA256 = strings.ToUpper(f.SHA256)
	for _, in := range []Input{
		{Files: []workspace.File{f, alias}},
		{Files: []workspace.File{bad}},
		{Files: []workspace.File{upper}},
		{Files: []workspace.File{f}, Payload: map[string][]byte{f.Path: []byte("def")}},
	} {
		if _, _, err := in.plan(workspace.InputID(in.Files)); err == nil {
			t.Fatal("accepted invalid input before admission")
		}
	}
}

func TestReconcileSyntheticPriorBoot(t *testing.T) {
	h, who, r, in := fixture(t, "stdout")
	base := h.base(who, r.Key)
	if err := os.MkdirAll(base, 0700); err != nil {
		t.Fatal(err)
	}
	boot := bootSequence()
	if boot <= 1 {
		t.Skip("no preceding boot sequence available")
	}

	// Only synthetic local state. Never restart the PC or edit a live lease.
	const id = "synthetic-run"
	saved := contract.Result{Key: r.Key, RunID: id, State: contract.Unknown, VerifiedInputID: r.InputID, Reason: "unconfirmed"}
	if err := local.Write(receipt(base, r.Key), saved); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(base, "active")
	prior := executionFence{Key: r.Key, InputID: r.InputID, RunID: id, Boot: boot - 1, Uptime: windows.DurationSinceBoot() + time.Hour}
	for _, bad := range []any{
		id,
		executionFence{Key: r.Key, InputID: "different", RunID: id, Boot: boot - 1, Uptime: prior.Uptime},
		executionFence{Key: r.Key, InputID: r.InputID, RunID: id, Boot: 0, Uptime: prior.Uptime},
		executionFence{Key: r.Key, InputID: r.InputID, RunID: id, Boot: boot, Uptime: prior.Uptime},
		executionFence{Key: r.Key, InputID: r.InputID, RunID: id, Boot: boot - 1, Uptime: time.Millisecond},
		executionFence{Key: r.Key, InputID: r.InputID, RunID: "stale", Boot: boot - 1, Uptime: prior.Uptime},
	} {
		if err := local.Write(path, bad); err != nil {
			t.Fatal(err)
		}
		if err := h.ReconcileAfterRestart(who, r.Key, id); !errors.Is(err, ErrBusy) {
			t.Fatal("released insufficient restart evidence", err)
		}
	}
	if err := local.Write(path, prior); err != nil {
		t.Fatal(err)
	}
	if err := h.ReconcileAfterRestart(who, r.Key, "wrong"); !errors.Is(err, ErrBusy) {
		t.Fatal("released another run", err)
	}
	if err := h.Policy.Pause(true); err != nil {
		t.Fatal(err)
	}
	if err := h.ReconcileAfterRestart(who, r.Key, id); !errors.Is(err, access.ErrDenied) {
		t.Fatal("release bypassed pause", err)
	}
	if err := h.Policy.Pause(false); err != nil {
		t.Fatal(err)
	}
	if err := h.ReconcileAfterRestart(who, r.Key, id); err != nil {
		t.Fatal(err)
	}
	if got, live, err := h.Lookup(who, r.Key); err != nil || live != nil || got != saved {
		t.Fatal("reconciliation changed prior receipt", err)
	}
	if _, _, err := h.Start(who, r, in, Options{}); !errors.Is(err, ErrLookup) {
		t.Fatal("replayed prior command", err)
	}
	// The direct process exited, then the Host was lost while waiting for
	// descendants. Keep the real exit and require the same boot evidence.
	if err := local.Write(path, prior); err != nil {
		t.Fatal(err)
	}
	saved.State, saved.Reason = contract.Exited, ""
	if err := local.Write(receipt(base, r.Key), saved); err != nil {
		t.Fatal(err)
	}
	if err := h.ReconcileAfterRestart(who, r.Key, id); !errors.Is(err, ErrBusy) {
		t.Fatal("unconfirmed exit accepted", err)
	}
	saved.Exit = &contract.Exit{Code: 7}
	if err := local.Write(receipt(base, r.Key), saved); err != nil {
		t.Fatal(err)
	}
	if err := h.ReconcileAfterRestart(who, r.Key, id); err != nil {
		t.Fatal(err)
	}
	if got, live, err := h.Lookup(who, r.Key); err != nil || live != nil || got.RunID != id || got.State != contract.Exited || got.Exit == nil || got.Exit.Code != 7 {
		t.Fatal("lost confirmed direct exit", err)
	}
	if _, _, err := h.Start(who, r, in, Options{}); !errors.Is(err, ErrLookup) {
		t.Fatal("replayed exited command", err)
	}
	r.RequestID = "new-request"
	j, _, err := h.Start(who, r, in, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := j.Wait(); err != nil || got.Exit == nil || got.Exit.Code != 0 {
		t.Fatal("new request did not run", err)
	}
}

// afterRestart makes a fence look as it does once Windows has restarted: the
// boot has a later number and began after the fence was written. By then the PC
// can have run for longer than it had when the command started.
func afterRestart(t *testing.T, fence string) {
	t.Helper()
	boot := bootSequence
	if boot() == 0 {
		t.Fatal("Windows does not number this boot")
	}
	bootSequence = func() uint32 { return boot() + 1 }
	t.Cleanup(func() { bootSequence = boot })
	age(t, fence)
}

// age dates a fence before the current boot.
func age(t *testing.T, fence string) {
	t.Helper()
	before := time.Now().Add(-windows.DurationSinceBoot() - time.Minute)
	if err := os.Chtimes(fence, before, before); err != nil {
		t.Fatal(err)
	}
}

// Lose the Host process during a command, then let Windows restart. The next
// command may use the project. The lost one is not repeated and stays unknown.
func TestNextCommandAfterRestart(t *testing.T) {
	h := &Host{Policy: access.Policy{Dir: t.TempDir()}}
	if err := h.Policy.Initialize(); err != nil {
		t.Fatal(err)
	}
	who := approve(t, h, "crash-test")
	id, err := exec.Command(os.Args[0], "-test.run=^TestCrashAfterStart$", "--", h.Policy.Dir).Output()
	if err != nil || len(id) == 0 {
		t.Fatal("helper did not acknowledge the run", err)
	}
	r := crashRequest(who.Device)
	base := h.base(who, r.Key)
	work := filepath.Join(base, "work")
	if err := os.WriteFile(filepath.Join(work, "release"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	for until := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(work, "completed")); err == nil {
			break
		}
		if time.Now().After(until) {
			t.Fatal("worker did not complete after Host exit")
		}
	}
	q := v1.Acquire{DeviceID: who.Device, WorkspaceID: r.WorkspaceID}
	if _, err := h.Acquire(who, q); !errors.Is(err, ErrBusy) {
		t.Fatal("released without a restart", err)
	}
	afterRestart(t, filepath.Join(base, "active"))
	l, err := h.Acquire(who, q)
	if err != nil {
		t.Fatal("still blocked after a restart: ", err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	if res, live, err := h.Lookup(who, r.Key); err != nil || live != nil || res.State != contract.Unknown || res.RunID != string(id) || res.Exit != nil {
		t.Fatal("changed the lost result", res, err)
	}
	if _, _, err := h.Start(who, r, Input{}, Options{}); !errors.Is(err, ErrLookup) {
		t.Fatal("repeated the lost command", err)
	}
	if b, err := os.ReadFile(filepath.Join(work, "launches")); err != nil || string(b) != "once\n" {
		t.Fatal("wrong launch count", string(b), err)
	}
	r.RequestID = "next"
	r.Args[2] = "exit-7"
	j, _, err := h.Start(who, r, Input{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if out, err := j.Wait(); err != nil || out.Exit == nil || out.Exit.Code != 7 {
		t.Fatal("next command failed", err)
	}
}

// A project stays blocked until both the boot number and the time show that
// Windows has restarted. Either of them alone can mislead.
func TestRestartEvidence(t *testing.T) {
	boot := bootSequence
	bootSequence = func() uint32 { return 8 }
	t.Cleanup(func() { bootSequence = boot })
	up := windows.DurationSinceBoot()
	for _, tc := range []struct {
		name   string
		boot   uint32
		uptime time.Duration
		old    bool // written before the current boot
		run    string
		free   bool
	}{
		{"soon after the restart", 7, up + time.Hour, false, "run", true},
		{"long after the restart", 7, time.Minute, true, "run", true},
		{"same boot", 8, time.Minute, true, "run", false},
		{"later number, same boot", 7, time.Millisecond, false, "run", false},
		{"no number", 0, up + time.Hour, true, "run", false},
		{"receipt of another run", 7, up + time.Hour, true, "other", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, who, r, in := fixture(t, "exit-7")
			base := h.base(who, r.Key)
			path := filepath.Join(base, "active")
			if err := os.MkdirAll(base, 0700); err != nil {
				t.Fatal(err)
			}
			lost := contract.Result{Key: r.Key, RunID: "run", State: contract.Unknown, VerifiedInputID: r.InputID, Reason: "unconfirmed"}
			fence := executionFence{Key: r.Key, InputID: r.InputID, RunID: tc.run, Reserved: true, Boot: tc.boot, Uptime: tc.uptime}
			if err := errors.Join(local.Write(receipt(base, r.Key), lost), local.Write(path, fence)); err != nil {
				t.Fatal(err)
			}
			if tc.old {
				age(t, path)
			}
			r.RequestID = "next"
			j, _, err := h.Start(who, r, in, Options{})
			if tc.free {
				if err != nil {
					t.Fatal(err)
				}
				if out, err := j.Wait(); err != nil || out.Exit == nil || out.Exit.Code != 7 {
					t.Fatal("next command failed", err)
				}
			} else if _, e := os.Lstat(path); !errors.Is(err, ErrBusy) || e != nil {
				t.Fatal("released", err, e)
			}
		})
	}
}
