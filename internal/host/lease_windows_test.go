package host

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/local"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

func acquireLease(t *testing.T, h *Host, who access.Principal, r contract.Request) *Lease {
	t.Helper()
	l, err := h.Acquire(who, v1.Acquire{DeviceID: who.Device, WorkspaceID: r.WorkspaceID})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := l.Close(); err != nil {
			t.Error(err)
		}
	})
	return l
}

func proposed(t *testing.T, l *Lease, files []workspace.File) (v1.Inventory, v1.Commit) {
	t.Helper()
	v, err := l.Inspect(v1.Inspect{LeaseID: l.ID, Files: files})
	if err != nil || len(v.SnapshotID) != 22 {
		t.Fatal("inspect", err)
	}
	return v, v1.Commit{LeaseID: l.ID, SnapshotID: v.SnapshotID, InputID: workspace.InputID(files)}
}

func streamsFor(in Input) map[string]io.Reader {
	m := map[string]io.Reader{}
	for path, b := range in.Payload {
		m[path] = bytes.NewReader(b)
	}
	return m
}

func commitLease(t *testing.T, l *Lease, in Input) {
	t.Helper()
	_, q := proposed(t, l, in.Files)
	v, err := l.Commit(t.Context(), q, streamsFor(in))
	if err != nil || v.InputID != q.InputID {
		t.Fatal(v, err)
	}
}

func TestV1LeaseForeground(t *testing.T) {
	h, who, r, in := fixture(t, "exit-7")
	l := acquireLease(t, h, who, r)
	other := &Host{Policy: h.Policy}
	if _, _, e := other.Start(who, r, in, Options{}); !errors.Is(e, ErrBusy) {
		t.Fatal("staging did not reserve workspace", e)
	}
	if _, e := l.Current(); !errors.Is(e, os.ErrNotExist) {
		t.Fatal("invented accepted manifest", e)
	}
	commitLease(t, l, in)
	before, _ := proposed(t, l, in.Files)
	view, _ := proposed(t, l, in.Files)
	if before.SnapshotID == view.SnapshotID || len(view.Current) != len(in.Files) || !slices.Equal(view.Current, view.Owned) {
		t.Fatal("snapshot", view)
	}
	for _, file := range in.Files {
		q := v1.Transfer{LeaseID: l.ID, SnapshotID: before.SnapshotID, File: file}
		if _, err := l.Read(q); !errors.Is(err, ErrStale) {
			t.Fatal("reused snapshot", err)
		}
		q.SnapshotID = view.SnapshotID
		reader, err := l.Read(q)
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(reader)
		if reader.Close() != nil || err != nil || !bytes.Equal(got, in.Payload[file.Path]) {
			t.Fatal("readback", err)
		}
	}
	start := v1.Start{LeaseID: l.ID, Mode: "foreground", Request: r, NoRetain: true}
	start.Architecture = "incorrect"
	if j, _, err := l.Start(t.Context(), start); j != nil || !errors.Is(err, v1.ErrFrame) {
		t.Fatal("incompatible architecture", err)
	}
	start.Architecture = ""
	j, res, err := l.Start(t.Context(), start)
	if err != nil || j == nil || res.RunID != j.ID() || res.VerifiedInputID != r.InputID {
		t.Fatal(res, err)
	}
	if l.Close() != nil || !errors.Is(l.Check(), ErrStale) {
		t.Fatal("observer still owns workspace")
	}
	res, err = j.Wait()
	if err != nil || res.Exit == nil || res.Exit.Code != 7 || res.Exit.LogRef != "" {
		t.Fatal(res, err)
	}
	l = acquireLease(t, other, who, r)
	current, err := l.Current()
	if err != nil || current.InputID != r.InputID {
		t.Fatal(current, err)
	}
	start.LeaseID = l.ID
	if _, _, err := l.Start(t.Context(), start); !errors.Is(err, ErrLookup) {
		t.Fatal("duplicate", err)
	}
	reader, meta, err := l.Pull(r.Dir + "/launches")
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(reader)
	if reader.Close() != nil || err != nil || string(b) != "once\n" || meta.Size != int64(len(b)) {
		t.Fatal("launch count", err)
	}
	if _, _, e := l.Pull("../accepted.dat"); e == nil {
		t.Fatal("path traversal")
	}
}

func TestV1LeaseFamilyHandoff(t *testing.T) {
	h, who, r, in := fixture(t, "spawn")
	l := acquireLease(t, h, who, r)
	commitLease(t, l, in)
	original := l.lock
	j, _, err := l.Start(t.Context(), v1.Start{LeaseID: l.ID, Mode: "background", Request: r})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { os.WriteFile(filepath.Join(l.base, "work", r.Dir, "release"), nil, 0600); <-j.Done() }()
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-j.directDone:
	case <-time.After(7 * time.Second):
		t.Fatal("missing direct exit")
	}
	if _, err := original.Stat(); err != nil {
		t.Fatal("original lock released at or before direct exit", err)
	}
	if f, err := local.Lock(filepath.Join(l.base, "workspace.lock"), false); err == nil {
		f.Close()
		t.Fatal("lock not held")
	}
	if _, err := h.Acquire(who, v1.Acquire{DeviceID: who.Device, WorkspaceID: r.WorkspaceID}); !errors.Is(err, ErrBusy) {
		t.Fatal("writer admitted before last descendant exit", err)
	}
}

func TestV1LeaseSnapshotAndOwnership(t *testing.T) {
	h, who, r, in := fixture(t, "exit-7")
	l := acquireLease(t, h, who, r)
	commitLease(t, l, in)
	f := in.Files[0]
	name := filepath.Join(l.base, "work", f.Path)
	change := func(data string) {
		if err := os.WriteFile(name, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	v, q := proposed(t, l, in.Files)
	v.Current[0].Path = "spoof"
	change("windows change")
	if _, err := l.Commit(t.Context(), q, nil); !errors.Is(err, ErrConflict) {
		t.Fatal("accepted stale snapshot", err)
	}
	if _, err := l.Current(); !errors.Is(err, ErrConflict) {
		t.Fatal("accepted stale exec input", err)
	}
	v, q = proposed(t, l, in.Files)
	if !slices.Contains(v.Owned, f) || slices.Contains(v.Current, f) {
		t.Fatal("lost original", v)
	}
	q.UseMac = []string{f.Path}
	change("changed again")
	if _, err := l.Commit(t.Context(), q, map[string]io.Reader{f.Path: bytes.NewReader(in.Payload[f.Path])}); !errors.Is(err, ErrConflict) {
		t.Fatal("stale approval", err)
	}
	_, q = proposed(t, l, in.Files)
	q.UseMac = []string{f.Path}
	if _, err := l.Commit(t.Context(), q, map[string]io.Reader{f.Path: bytes.NewReader(in.Payload[f.Path])}); err != nil {
		t.Fatal("reviewed version", err)
	}
	_, q = proposed(t, l, nil)
	if _, err := l.Commit(t.Context(), q, nil); err != nil {
		t.Fatal("retire", err)
	}
	v, _ = proposed(t, l, in.Files)
	if len(v.Current)+len(v.Owned) != 0 {
		t.Fatal("retired paths present", v)
	}
	change(string(in.Payload[f.Path]))
	_, q = proposed(t, l, []workspace.File{f})
	q.UseMac = []string{f.Path}
	if _, err := l.Commit(t.Context(), q, nil); !errors.Is(err, ErrConflict) {
		t.Fatal("adopted foreign bytes", err)
	}
	if err := os.WriteFile(name+":note", []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := l.Pull(f.Path); err == nil {
		t.Fatal("ADS pull")
	}
	if _, err := l.Inspect(v1.Inspect{LeaseID: l.ID, Files: in.Files}); err == nil {
		t.Fatal("ADS inspection")
	}
}

func TestV1LeaseUploads(t *testing.T) {
	h, who, r, _ := fixture(t, "exit-7")
	l := acquireLease(t, h, who, r)
	files := []workspace.File{fileOf("empty.bin", nil)}
	for _, bad := range []map[string]io.Reader{nil, {"empty.bin": bytes.NewReader([]byte("x"))}, {"empty.bin": bytes.NewReader(nil), "extra": bytes.NewReader(nil)}} {
		_, q := proposed(t, l, files)
		if _, err := l.Commit(t.Context(), q, bad); !errors.Is(err, ErrTransfer) {
			t.Fatal("invalid slot", err)
		}
		if _, err := l.Commit(t.Context(), q, nil); !errors.Is(err, ErrStale) {
			t.Fatal("reused snapshot", err)
		}
	}
	_, q := proposed(t, l, files)
	if _, err := l.Commit(t.Context(), q, map[string]io.Reader{"empty.bin": bytes.NewReader(nil)}); err != nil {
		t.Fatal("valid empty slot", err)
	}
	_, q = proposed(t, l, files)
	if _, err := l.Commit(t.Context(), q, map[string]io.Reader{"empty.bin": bytes.NewReader(nil)}); !errors.Is(err, ErrTransfer) {
		t.Fatal("unexpected reuse upload", err)
	}
}

func TestV1LeaseLostAuthority(t *testing.T) {
	for _, event := range []string{"disconnect", "pause-resume", "revoke"} {
		t.Run(event, func(t *testing.T) {
			h, who, r, in := fixture(t, "exit-7")
			l := acquireLease(t, h, who, r)
			commitLease(t, l, in)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			want := access.ErrDenied
			switch event {
			case "disconnect":
				cancel()
				want = context.Canceled
			case "pause-resume":
				if h.Policy.Pause(true) != nil || h.Policy.Pause(false) != nil {
					t.Fatal("pause")
				}
			case "revoke":
				if h.Policy.RevokeEnrollment(who) != nil {
					t.Fatal("revoke")
				}
			}
			if j, _, err := l.Start(ctx, v1.Start{LeaseID: l.ID, Mode: "foreground", Request: r}); j != nil || !errors.Is(err, want) {
				t.Fatal("lost authority", err)
			}
			if _, err := os.Lstat(receipt(l.base, r.Key)); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("recorded intent without admission", err)
			}
		})
	}
}

// A synthetic GUI marker exercises a real supervised windowless process.
// No case should progress as far as desktop.Close.
func TestV1LeaseReplacementReservation(t *testing.T) {
	for _, event := range []string{"disconnect", "pause-resume", "exit", "corrupt"} {
		t.Run(event, func(t *testing.T) {
			h, who, r, in := fixture(t, "wait")
			old, _, err := h.Start(who, r, in, Options{})
			if err != nil {
				t.Fatal(err)
			}
			defer killLive(old)
			old.gui = true
			rep := v1.Replacement{Incumbent: v1.Target{Key: r.Key, RunID: "wrong"}, Program: r.Program, Dir: r.Dir}
			q := v1.Acquire{DeviceID: r.DeviceID, WorkspaceID: r.WorkspaceID, Replace: &rep}
			if _, err := h.Acquire(who, q); !errors.Is(err, ErrInstance) {
				t.Fatal("wrong run reserved", err)
			}
			rep.Incumbent.RunID = old.ID()
			l, err := h.Acquire(who, q)
			if err != nil {
				t.Fatal(err)
			}
			defer l.Close()
			if _, err := l.Current(); !errors.Is(err, ErrStale) {
				t.Fatal("exec bypassed reservation", err)
			}
			next := []byte("next")
			file := fileOf(in.Files[0].Path, next)
			_, commit := proposed(t, l, []workspace.File{file})
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			rd, wr := io.Pipe()
			defer wr.Close()
			done := make(chan error, 1)
			go func() {
				defer rd.Close()
				_, err := l.Commit(ctx, commit, map[string]io.Reader{file.Path: rd})
				done <- err
			}()
			if _, err := wr.Write(next[:1]); err != nil {
				t.Fatal(err)
			}
			want := error(ErrTransfer)
			switch event {
			case "disconnect":
				cancel()
				want = context.Canceled
			case "pause-resume":
				if h.Policy.Pause(true) != nil || h.Policy.Pause(false) != nil {
					t.Fatal("pause")
				}
				want = access.ErrDenied
			case "exit":
				if old.child.Process().Kill() != nil {
					t.Fatal("worker exit")
				}
				<-old.Done()
				want = ErrInstance
			case "corrupt":
				next[1] ^= 1
			}
			if _, err := h.Acquire(who, v1.Acquire{DeviceID: q.DeviceID, WorkspaceID: q.WorkspaceID}); !errors.Is(err, ErrBusy) {
				t.Fatal("competing writer", err)
			}
			if _, err := wr.Write(next[1:]); err != nil {
				t.Fatal(err)
			}
			wr.Close()
			if err := <-done; !errors.Is(err, want) {
				t.Fatal(event, err)
			}
			assertNoStaging(t, l.base)
			if event != "exit" {
				if _, live, err := h.Lookup(who, r.Key); live != old || err != nil {
					t.Fatal("incumbent lost", err)
				}
			}
			for name, want := range in.Payload {
				got, err := os.ReadFile(filepath.Join(l.base, "work", name))
				if err != nil || !bytes.Equal(got, want) {
					t.Fatal("live tree changed", err)
				}
			}
		})
	}
}

func TestV1LeaseFencedAfterUncertainStart(t *testing.T) {
	h, who, r, in := fixture(t, "exit-7")
	l := acquireLease(t, h, who, r)
	commitLease(t, l, in)
	stopped := errors.New("interrupted after saving fence")
	h.record = func(path string, value any) error {
		if err := local.Write(path, value); err != nil {
			return err
		}
		if filepath.Base(path) == "active" {
			return stopped
		}
		return nil
	}
	start := v1.Start{LeaseID: l.ID, Request: r, Mode: "foreground"}
	j, res, err := l.Start(t.Context(), start)
	if j != nil || !errors.Is(err, stopped) || res.State != contract.Unknown || res.RunID != "" || res.VerifiedInputID != r.InputID {
		t.Fatal(res, err)
	}
	start.Request.RequestID = "another"
	if _, _, err := l.Start(t.Context(), start); !errors.Is(err, ErrStale) {
		t.Fatal("same lease bypassed fence", err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Acquire(who, v1.Acquire{DeviceID: r.DeviceID, WorkspaceID: r.WorkspaceID}); !errors.Is(err, ErrBusy) {
		t.Fatal("fresh lease bypassed fence", err)
	}
	if _, err := os.Stat(filepath.Join(l.base, "work", r.Dir, "launches")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("launched uncertain request")
	}
}

// Metadata is reusable only while pinned. The actual requested file is
// re-opened and fingerprinted on every access, even on the same snapshot.
func TestV1LeaseReadPin(t *testing.T) {
	h, who, r, in := fixture(t, "exit-7")
	l := acquireLease(t, h, who, r)
	commitLease(t, l, in)
	path := filepath.Join(l.base, "ownership.json")
	writeable := func(want bool) {
		t.Helper()
		f, err := os.OpenFile(path, os.O_WRONLY, 0)
		if f != nil {
			f.Close()
		}
		if (err == nil) != want {
			t.Fatalf("expected writeable=%v, got %v", want, err)
		}
	}
	read := func(q v1.Transfer) {
		t.Helper()
		reader, err := l.Read(q)
		if err != nil {
			t.Fatal(err)
		}
		if err := reader.Close(); err != nil {
			t.Fatal(err)
		}
	}
	v, _ := proposed(t, l, in.Files)
	q := v1.Transfer{LeaseID: l.ID, SnapshotID: v.SnapshotID, File: in.Files[0]}
	read(q)
	writeable(false)
	q.File = in.Files[1]
	read(q)
	wrong := q
	wrong.File.Size++
	if _, err := l.Read(wrong); !errors.Is(err, ErrStale) {
		t.Fatal("unreviewed size", err)
	}
	file := filepath.Join(l.base, "work", q.File.Path)
	if err := os.WriteFile(file, []byte("changed after first read"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Read(q); !errors.Is(err, ErrConflict) {
		t.Fatal("stale bytes", err)
	}
	if err := os.WriteFile(file, in.Payload[q.File.Path], 0600); err != nil {
		t.Fatal(err)
	}
	v, commit := proposed(t, l, in.Files[:1])
	writeable(true)
	q.SnapshotID = v.SnapshotID
	read(q)
	if _, err := l.Commit(t.Context(), commit, nil); err != nil {
		t.Fatal("metadata pin prevented retirement", err)
	}
	writeable(true)
	v, _ = proposed(t, l, in.Files[:1])
	q.SnapshotID, q.File = v.SnapshotID, in.Files[0]
	read(q)
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	writeable(true)
}

// Observe the actual workspace after the service has released its ledger.
// A pause or a revocation between batches must abort the *whole* transaction.
type betweenMoves struct {
	Authority
	after func()
}

func (b betweenMoves) AdmitGeneration(who access.Principal, epoch string, op func() error) error {
	err := b.Authority.AdmitGeneration(who, epoch, op)
	if err == nil {
		b.after()
	}
	return err
}

func TestCommitYieldsToAccessChanges(t *testing.T) {
	for _, action := range []string{"pause-resume", "revoke", "disconnect"} {
		t.Run(action, func(t *testing.T) {
			h, who, r, _ := fixture(t, "stdout")
			l := acquireLease(t, h, who, r)
			input := func(value string) Input {
				in := Input{Payload: map[string][]byte{}}
				for i := range 70 {
					name := fmt.Sprintf("item-%03d", i)
					in.Payload[name] = []byte(value)
					in.Files = append(in.Files, fileOf(name, in.Payload[name]))
				}
				return in
			}
			old, next := input("old"), input("next")
			commitLease(t, l, old)
			_, q := proposed(t, l, next.Files)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			read := func(name string) string {
				b, err := os.ReadFile(filepath.Join(l.base, "work", name))
				if err != nil {
					t.Fatal(err)
				}
				return string(b)
			}
			changed := false
			h.authority = betweenMoves{h.Policy, func() {
				// The move handles still exclude other readers here.
				info, err := os.Stat(filepath.Join(l.base, "work", "item-000"))
				if err != nil {
					t.Fatal(err)
				}
				if changed || info.Size() != int64(len("next")) {
					return
				}
				if read("item-069") != "old" {
					t.Fatal("ledger held across all moves")
				}
				changed = true
				switch action {
				case "pause-resume":
					if h.Policy.Pause(true) != nil || h.Policy.Pause(false) != nil {
						t.Fatal("pause")
					}
				case "revoke":
					if err := h.Policy.RevokeEnrollment(who); err != nil {
						t.Fatal(err)
					}
				case "disconnect":
					cancel()
				}
			}}
			got, err := l.Commit(ctx, q, streamsFor(next))
			want := access.ErrDenied
			if action == "disconnect" {
				want = context.Canceled
			}
			if !changed || !errors.Is(err, want) || got.InputID != "" || l.verified != "" {
				t.Fatalf("interrupted commit: %v, %v", got, err)
			}
			for name := range old.Payload {
				if read(name) != "old" {
					t.Fatal("partial input", name)
				}
			}
			id, unpin, err := l.pinAccepted(workspace.InputID(old.Files))
			if err != nil || id == "" {
				t.Fatal("lost prior manifest", err)
			}
			unpin()
		})
	}
}

// The ownership journal may have committed just before a lost Leave.
// That is not a verified input and cannot authorize an old or new Start.
func TestLostOwnershipReplyDoesNotAuthorizeStart(t *testing.T) {
	h, who, r, _ := fixture(t, "stdout")
	l := acquireLease(t, h, who, r)
	old, next := interruptionInput("old"), interruptionInput("new")
	commitLease(t, l, old)
	_, q := proposed(t, l, next.Files)
	calls := 0
	h.authority = betweenMoves{h.Policy, func() {
		calls++
		if calls == 3 { // entry check, one batch, durable ownership
			if h.Policy.Pause(true) != nil || h.Policy.Pause(false) != nil {
				t.Fatal("pause")
			}
		}
	}}
	if _, err := l.Commit(t.Context(), q, streamsFor(next)); !errors.Is(err, access.ErrDenied) {
		t.Fatal("lost epoch", err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	l = acquireLease(t, h, who, r)
	if _, err := l.Current(); !errors.Is(err, ErrConflict) {
		t.Fatal("stale manifest", err)
	}
	for _, in := range []Input{old, next} {
		r.InputID = workspace.InputID(in.Files)
		j, _, err := l.Start(t.Context(), v1.Start{LeaseID: l.ID, Mode: "foreground", Request: r})
		if j != nil || !errors.Is(err, ErrStale) {
			t.Fatal("unverified start", err)
		}
	}
}
