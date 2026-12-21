package host

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/local"
	"github.com/skt-t1-byungi/winrei/internal/host/objects"
	"github.com/skt-t1-byungi/winrei/internal/host/objects/objtest"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

func interruptionInput(version string) Input {
	in := Input{Payload: map[string][]byte{}}
	for _, path := range []string{"first.bin", "second.bin"} {
		data := []byte(path + version)
		in.Files = append(in.Files, workspace.File{Path: path, Size: int64(len(data)), SHA256: fmt.Sprintf("%x", sha256.Sum256(data))})
		in.Payload[path] = data
	}
	return in
}

// No defer runs at the interruption. The first stage is already complete
// and the second has received some bytes.
type stopMidCopy struct{}

func (stopMidCopy) Read([]byte) (int, error) { os.Exit(94); return 0, io.ErrUnexpectedEOF }

func interruptedLeaseWorker(t *testing.T, step, dir, ledgerDir string) {
	ledger := access.Policy{Dir: ledgerDir}
	s, err := ledger.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	g := s.Macs["interruption"]
	who := access.Principal{Device: s.Device, Mac: "interruption", Fingerprint: g.Fingerprint, Generation: g.Generation}
	h := &Host{authority: ledger, Policy: access.Policy{Dir: dir}}
	req := crashRequest(who.Device)
	l := acquireLease(t, h, who, req)
	in := interruptionInput("new")
	req.InputID = workspace.InputID(in.Files)
	_, q := proposed(t, l, in.Files)
	store := objects.New(dir, l.Check, nil)
	server, client := net.Pipe()
	go store.Serve(server)
	remote := objtest.New(t, client)
	for _, f := range in.Files {
		slot, err := store.Upload(f)
		if err != nil {
			t.Fatal(err)
		}
		remote.Upload(slot.Token, in.Payload[f.Path])
	}
	if step == "staged" {
		os.Exit(94)
	}
	uploads, err := store.TakeUploads()
	if err != nil {
		t.Fatal(err)
	}
	if step == "copy" {
		uploads["second.bin"] = io.MultiReader(io.LimitReader(uploads["second.bin"], 3), stopMidCopy{})
	}
	h.record = func(path string, value any) error {
		if step == "ownership" && filepath.Base(path) == "accepted.dat" {
			os.Exit(94)
		}
		if err := local.Write(path, value); err != nil {
			return err
		}
		if step == "fence" && filepath.Base(path) == "active" {
			os.Exit(94)
		}
		return nil
	}
	if _, err := l.Commit(t.Context(), q, uploads); err != nil {
		t.Fatal(err)
	}
	if step == "commit" {
		os.Exit(94)
	}
	if err := store.Reset(); err != nil {
		t.Fatal(err)
	}
	j, _, err := l.Start(t.Context(), v1.Start{LeaseID: l.ID, Request: req, Mode: "background"})
	if err != nil || j == nil {
		t.Fatal("start", err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	if step == "close" {
		os.Exit(94)
	}
	t.Fatal("missed interruption", step)
}

func TestV1InterruptedLease(t *testing.T) {
	if len(os.Args) == 6 && os.Args[2] == "--" {
		interruptedLeaseWorker(t, os.Args[3], os.Args[4], os.Args[5])
		return
	}
	for _, step := range []string{"staged", "copy", "ownership", "commit", "fence", "close"} {
		t.Run(step, func(t *testing.T) {
			service := &Host{Policy: access.Policy{Dir: t.TempDir()}}
			if err := service.Policy.Initialize(); err != nil {
				t.Fatal(err)
			}
			who := approve(t, service, "interruption")
			worker := &Host{Policy: access.Policy{Dir: t.TempDir()}, authority: service.Policy}
			req := crashRequest(who.Device)
			old, next := interruptionInput("old"), interruptionInput("new")
			req.InputID = workspace.InputID(next.Files)
			l := acquireLease(t, worker, who, req)
			commitLease(t, l, old)
			if err := l.Close(); err != nil {
				t.Fatal(err)
			}
			base := worker.base(who, req.Key)
			work := filepath.Join(base, "work")
			if step == "close" {
				defer os.WriteFile(filepath.Join(work, "release"), nil, 0600)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestV1InterruptedLease$", "--", step, worker.Policy.Dir, service.Policy.Dir)
			out, err := cmd.CombinedOutput()
			var status *exec.ExitError
			if !errors.As(err, &status) || status.ExitCode() != 94 {
				t.Fatalf("interruption missed: %v %s", err, out)
			}
			files, err := filepath.Glob(filepath.Join(worker.Policy.Dir, ".upload-*"))
			if err != nil || len(files) != 0 {
				t.Fatal("retained upload", err)
			}
			want := next
			if step == "staged" || step == "copy" {
				want = old
			}
			assertBytes := func() {
				t.Helper()
				for name, expected := range want.Payload {
					got, err := os.ReadFile(filepath.Join(work, name))
					if err != nil || !bytes.Equal(got, expected) {
						t.Fatal("unexpected live tree", name, err)
					}
				}
			}
			assertBytes()
			saved, live, err := worker.Lookup(who, req.Key)
			if step != "fence" && step != "close" {
				if !errors.Is(err, os.ErrNotExist) || live != nil {
					t.Fatal("unsubmitted run recorded", err)
				}
				fresh := acquireLease(t, worker, who, req)
				current, e := fresh.Current()
				if step == "ownership" {
					if !errors.Is(e, ErrConflict) {
						t.Fatal("used unaccepted bytes", e)
					}
				} else if e != nil || current.InputID != workspace.InputID(want.Files) {
					t.Fatal("wrong accepted input", e)
				}
				view, commit := proposed(t, fresh, want.Files)
				if len(view.Current) != len(want.Files) || len(view.Owned) != len(want.Files) {
					t.Fatal("incomplete inventory")
				}
				if _, e := fresh.Commit(t.Context(), commit, nil); e != nil {
					t.Fatal("fresh inspection cannot reconcile", e)
				}
				assertBytes()
				assertNoStaging(t, base)
			} else {
				if err != nil || live != nil || saved.State != contract.Unknown || saved.VerifiedInputID != req.InputID || saved.Exit != nil {
					t.Fatal("lost evidence", saved, err)
				}
				id, e := worker.PendingRecoveryID(who, req.Key)
				if e != nil || id == "" || step == "close" && saved.RunID != id || step == "fence" && saved.RunID != "" {
					t.Fatal("incorrect run identity", e)
				}
				if !errors.Is(worker.ReconcileAfterRestart(who, req.Key, id), ErrBusy) {
					t.Fatal("same boot released")
				}
				if _, e := worker.Acquire(who, v1.Acquire{DeviceID: who.Device, WorkspaceID: req.WorkspaceID}); !errors.Is(e, ErrBusy) {
					t.Fatal("fence bypassed", e)
				}
				if _, _, e := worker.Start(who, req, next, Options{}); !errors.Is(e, ErrLookup) {
					t.Fatal("silent replay", e)
				}
				if step == "close" {
					if e := os.WriteFile(filepath.Join(work, "release"), nil, 0600); e != nil {
						t.Fatal(e)
					}
					deadline := time.Now().Add(6 * time.Second)
					for {
						if _, e := os.Stat(filepath.Join(work, "completed")); e == nil {
							break
						}
						if time.Now().After(deadline) {
							t.Fatal("lost surviving worker")
						}
						time.Sleep(20 * time.Millisecond)
					}
					if !errors.Is(worker.ReconcileAfterRestart(who, req.Key, id), ErrBusy) {
						t.Fatal("trusted worker artifact")
					}
				}
			}
			b, e := os.ReadFile(filepath.Join(work, "launches"))
			if step == "close" {
				if e != nil || string(b) != "once\n" {
					t.Fatal("launch count", e)
				}
			} else if !errors.Is(e, os.ErrNotExist) {
				t.Fatal("unexpected launch", e)
			}
			if _, e := os.Stat(filepath.Join(worker.Policy.Dir, "access.dat")); !errors.Is(e, os.ErrNotExist) {
				t.Fatal("worker copied authority")
			}
		})
	}
}
