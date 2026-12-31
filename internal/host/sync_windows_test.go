//go:build winrei_sync

package host

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"golang.org/x/sys/windows"
)

// This child is the consumer. It watches its working directory for native
// rename notifications and writes evidence outside that directory. A commit
// can emit several events; a read during a move may need to wait.
func reloadProbe(t *testing.T) {
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	watch, err := windows.FindFirstChangeNotification(dir, false, windows.FILE_NOTIFY_CHANGE_FILE_NAME)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.FindCloseChangeNotification(watch)
	report := func(name string, data []byte) {
		if err := os.WriteFile(filepath.Join("..", name), fmt.Appendf(nil, "%d %s", os.Getpid(), data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	before, err := os.ReadFile("둘.txt")
	if err != nil {
		t.Fatal(err)
	}
	report("before", before)
	if status, err := windows.WaitForSingleObject(watch, 15000); err != nil || status != windows.WAIT_OBJECT_0 {
		t.Fatal("no change notification", status, err)
	}
	for until := time.Now().Add(3 * time.Second); time.Now().Before(until); time.Sleep(10 * time.Millisecond) {
		if data, err := os.ReadFile("둘.txt"); err == nil && !bytes.Equal(data, before) {
			report("after", data)
			for range 1000 {
				if _, err := os.Stat("../release"); err == nil {
					return
				}
				time.Sleep(10 * time.Millisecond)
			}
			t.Fatal("no release")
		}
	}
	t.Fatal("no new content")
}

func TestLiveSyncHotReload(t *testing.T) {
	if len(os.Args) == 4 && os.Args[2] == "--" && os.Args[3] == "reload" {
		reloadProbe(t)
		return
	}
	l := newLoopback(t, "reload")
	l.req.Args = []string{"-test.run=^TestLiveSyncHotReload$", "--", "reload"}
	p := l.connect("workspace", "foreground", "live", v1.SyncCapability)
	lease := p.syncInput()
	started := p.call("start", &v1.Start{LeaseID: lease.LeaseID, Request: p.req, Mode: "background"}).(*contract.Result)
	job := l.admitted()
	defer killLive(job)
	if started.State != contract.Running || job.ID() != started.RunID {
		t.Fatal("launch", started.State)
	}
	p.call("close", lease)
	p.conn.Close()

	root := filepath.Join(l.h.base(l.who, l.req.Key), "work")
	check := func(name, value string) {
		t.Helper()
		want := fmt.Sprintf("%d %s", job.child.Process().Pid, value)
		for until := time.Now().Add(6 * time.Second); time.Now().Before(until); time.Sleep(10 * time.Millisecond) {
			if b, err := os.ReadFile(filepath.Join(root, name)); err == nil && string(b) == want {
				return
			}
		}
		t.Fatalf("probe did not report %s with original PID (%s)", value, name)
	}
	check("before", "two")
	target := v1.Target{Key: l.req.Key, RunID: started.RunID}
	q := l.connect("workspace", v1.SyncCapability, "pull", "adopt", "foreground", "live")
	for _, wrong := range []v1.Target{
		{Key: target.Key, RunID: "other"},
		{Key: contract.Key{DeviceID: l.who.Device, WorkspaceID: target.Key.WorkspaceID, RequestID: "other"}, RunID: target.RunID},
	} {
		q.receive(q.send("sync", &v1.Sync{Target: wrong}), "stale")
	}
	acquire := &v1.Sync{Target: target}
	lease = q.call("sync", acquire).(*v1.Lease)
	other := l.connect("workspace", v1.SyncCapability)
	other.receive(other.send("sync", acquire), "busy")
	other.receive(other.send("acquire", &v1.Acquire{DeviceID: l.who.Device, WorkspaceID: l.req.WorkspaceID}), "busy")
	q.receive(q.send("current", lease), "stale")
	q.receive(q.send("pull", &v1.Pull{LeaseID: lease.LeaseID, Path: l.in.Files[0].Path}), "stale")

	files := slices.Clone(l.in.Files)
	next := []byte("new")
	files[1] = fileOf(files[1].Path, next)
	inspect := &v1.Inspect{LeaseID: lease.LeaseID, Files: files}
	start := time.Now()
	view := q.call("inspect", inspect).(*v1.Inventory)
	q.receive(q.send("read", &v1.Transfer{LeaseID: lease.LeaseID, SnapshotID: view.SnapshotID, File: files[0]}), "stale")
	slot := q.call("stage", &v1.Transfer{LeaseID: lease.LeaseID, SnapshotID: view.SnapshotID, File: files[1]}).(*v1.Slot)
	q.objects().Upload(slot.Token, next)
	id := workspace.InputID(files)
	commit := &v1.Commit{LeaseID: lease.LeaseID, SnapshotID: view.SnapshotID, InputID: id}
	q.call("commit", commit)
	verify := q.call("inspect", inspect).(*v1.Inventory)
	if !slices.Equal(verify.Current, files) || !slices.Equal(verify.Owned, files) {
		t.Fatal("updated inventory")
	}
	elapsed := time.Since(start)
	check("after", "new")
	t.Logf("Windows SSH loopback, same PID, two -> new, %d payload bytes, inspect through verification %v, probe confirmed by %v", len(next), elapsed, time.Since(start))
	lookup := &v1.Lookup{Key: target.Key, RunID: target.RunID, InputID: l.req.InputID}
	if current := q.call("lookup", lookup).(*contract.Result); current.State != contract.Running || current.VerifiedInputID != l.req.InputID {
		t.Fatal("lost launch input")
	}
	req := l.req
	req.InputID, req.RequestID = id, "second"
	q.receive(q.send("start", &v1.Start{LeaseID: lease.LeaseID, Mode: "background", Request: req}), "stale")
	q.call("close", lease)
	if err := os.WriteFile(filepath.Join(root, "release"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if r, err := job.Wait(); err != nil || r.Exit == nil || r.Exit.Code != 0 {
		t.Fatal("probe", r.State, err)
	}
	other.receive(other.send("sync", acquire), "stale")
	fresh := l.connect("workspace")
	lease = fresh.acquire()
	if got := fresh.call("current", lease).(*v1.Verified); got.InputID != id {
		t.Fatal("lost accepted input")
	}
	fresh.call("close", lease)
}

func TestLiveSyncProtection(t *testing.T) {
	for _, event := range []string{"not-enabled", "empty", "PC-edit", "foreign", "converged", "pause-resume", "disconnect", "locked", "exit", "exit-during-commit"} {
		t.Run(event, func(t *testing.T) {
			h, who, r, in := fixture(t, "wait")
			l := acquireLease(t, h, who, r)
			l.allowSync = event != "not-enabled"
			commitLease(t, l, in)
			job, _, err := l.Start(t.Context(), v1.Start{LeaseID: l.ID, Request: r, Mode: "background"})
			if err != nil || job == nil {
				t.Fatal("start", err)
			}
			defer killLive(job)
			target := v1.Target{Key: r.Key, RunID: job.ID()}
			update, err := h.acquireSync(who, target)
			if event == "not-enabled" {
				if !errors.Is(err, ErrInstance) {
					t.Fatal("updated unapproved run", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer update.Close()
			if event == "empty" {
				_, q := proposed(t, update, nil)
				if v, err := update.Commit(t.Context(), q, nil); !errors.Is(err, ErrConflict) || v.InputID != "" {
					t.Fatal("accepted empty live input", v, err)
				}
				view, _ := proposed(t, update, in.Files)
				if !slices.Equal(view.Current, in.Files) || !slices.Equal(view.Owned, in.Files) {
					t.Fatal("empty proposal changed the execution copy or ownership")
				}
				return
			}
			next := []byte("next")
			path := in.Files[0].Path
			if event == "foreign" {
				path = r.Dir + "/unmanaged"
				in.Files = append(in.Files, fileOf(path, next))
			} else {
				in.Files[0] = fileOf(path, next)
			}
			original := in.Payload[path]
			source := filepath.Join(l.base, "work", path)
			if event == "PC-edit" || event == "converged" || event == "foreign" {
				original = next
				if event == "PC-edit" {
					original = []byte("PC")
				}
				if err := os.WriteFile(source, original, 0600); err != nil {
					t.Fatal(err)
				}
			}
			_, commit := proposed(t, update, in.Files)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			want := ErrConflict
			in.Payload = map[string][]byte{path: next}
			switch event {
			case "PC-edit", "converged", "foreign":
				commit.UseMac = []string{path}
				if event != "PC-edit" {
					in.Payload = nil
				}
				if event == "converged" {
					want = nil
				}
			case "pause-resume":
				if h.Policy.Pause(true) != nil || h.Policy.Pause(false) != nil {
					t.Fatal("pause")
				}
				want = access.ErrDenied
			case "locked":
				// A reader that denies delete sharing must keep its original
				// bytes even if inspection finished before the file was opened.
				handle, err := windows.CreateFile(windows.StringToUTF16Ptr(source), windows.GENERIC_READ,
					windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
				if err != nil {
					t.Fatal(err)
				}
				defer windows.CloseHandle(handle)
			case "disconnect":
				cancel()
				want = context.Canceled
			case "exit":
				killLive(job)
				want = ErrInstance
			case "exit-during-commit":
				// End the job between the first move and ownership publication.
				h.authority = betweenMoves{h.Policy, func() {
					if info, err := os.Stat(source); err == nil && info.Size() == int64(len(next)) {
						killLive(job)
					}
				}}
				want = ErrInstance
			}
			verified, err := update.Commit(ctx, commit, streamsFor(in))
			if !errors.Is(err, want) || (want == nil) != (verified.InputID == commit.InputID) {
				t.Fatal("commit", verified, err)
			}
			if b, err := os.ReadFile(source); err != nil || !bytes.Equal(b, original) {
				t.Fatal("overwrote file", err)
			}
			if err := update.Close(); err != nil {
				t.Fatal(err)
			}
			if event == "pause-resume" {
				if _, err := h.acquireSync(who, target); !errors.Is(err, access.ErrDenied) {
					t.Fatal("revived grant", err)
				}
			}
			if event == "disconnect" {
				retry, err := h.acquireSync(who, target)
				if err != nil {
					t.Fatal(err)
				}
				defer retry.Close()
				commitLease(t, retry, in)
				if b, err := os.ReadFile(source); err != nil || !bytes.Equal(b, next) {
					t.Fatal("reconciliation failed", err)
				}
			}
		})
	}
}

// A descendant still holds the workspace, but is not the authorized target.
func TestLiveSyncAfterDirectExit(t *testing.T) {
	h, who, r, in := fixture(t, "spawn")
	l := acquireLease(t, h, who, r)
	l.allowSync = true
	commitLease(t, l, in)
	job, _, err := l.Start(t.Context(), v1.Start{LeaseID: l.ID, Request: r, Mode: "background"})
	if err != nil || job == nil {
		t.Fatal("start", err)
	}
	defer func() { os.WriteFile(filepath.Join(l.base, "work", r.Dir, "release"), nil, 0600); <-job.Done() }()
	select {
	case <-job.directDone:
	case <-time.After(7 * time.Second):
		t.Fatal("missing direct exit")
	}
	if active, _ := h.registry().Load(l.base); active != job {
		t.Fatal("expected live descendant")
	}
	if _, err := h.acquireSync(who, v1.Target{Key: r.Key, RunID: job.ID()}); !errors.Is(err, ErrInstance) {
		t.Fatal("updated a descendant", err)
	}
}

// A transient lock may outlive the move and ownership commit. Inspect the
// same job again once the private backup can be verified and removed.
func TestLiveSyncRetiredCleanup(t *testing.T) {
	h, who, r, in := fixture(t, "wait")
	l := acquireLease(t, h, who, r)
	l.allowSync = true
	commitLease(t, l, in)
	job, _, err := l.Start(t.Context(), v1.Start{LeaseID: l.ID, Request: r, Mode: "background"})
	if err != nil || job == nil {
		t.Fatal("start", err)
	}
	defer killLive(job)
	target := v1.Target{Key: r.Key, RunID: job.ID()}
	update, err := h.acquireSync(who, target)
	if err != nil {
		t.Fatal(err)
	}
	defer update.Close()
	path := in.Files[0].Path
	next := []byte("edited")
	in.Files[0] = fileOf(path, next)
	in.Payload = map[string][]byte{path: next}
	_, commit := proposed(t, update, in.Files)
	var held *os.File
	defer func() {
		if held != nil {
			held.Close()
		}
	}()
	h.authority = betweenMoves{h.Policy, func() {
		// At the end of ownership publication the move handles have
		// closed. Simulate a reader that denies deletion of the backup.
		names, _ := filepath.Glob(filepath.Join(l.base, "*.old"))
		if len(names) == 1 && held == nil {
			held, _ = os.Open(names[0])
		}
	}}
	v, err := update.Commit(t.Context(), commit, streamsFor(in))
	h.authority = nil
	if held == nil || !errors.Is(err, ErrConflict) || v.InputID != "" {
		t.Fatal("expected blocked cleanup", v, err)
	}
	if b, err := os.ReadFile(filepath.Join(l.base, "work", path)); err != nil || !bytes.Equal(b, next) {
		t.Fatal("lost committed edit", err)
	}
	if err := update.Close(); err != nil {
		t.Fatal(err)
	}
	retry, err := h.acquireSync(who, target)
	if err != nil {
		t.Fatal(err)
	}
	defer retry.Close()
	if _, err := retry.Inspect(v1.Inspect{LeaseID: retry.ID, Files: in.Files}); !errors.Is(err, ErrConflict) {
		t.Fatal("ignored held backup", err)
	}
	if err := held.Close(); err != nil {
		t.Fatal(err)
	}
	held = nil
	in.Payload = nil
	commitLease(t, retry, in)
	assertNoStaging(t, l.base)
	if !job.running() {
		t.Fatal("lost running job")
	}
}
