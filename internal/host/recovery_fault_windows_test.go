package host

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/local"
	"golang.org/x/sys/windows"
)

// Hold the Host at its first post-launch write until the child's first write
// has finished. This forces the scheduling order that can expose a sharing
// violation even when the Host usually wins the race.
func TestChildCanEditImmediately(t *testing.T) {
	h, who, r, in := fixture(t, "edit")
	var waited bool
	h.record = func(path string, value any) error {
		if !waited {
			if active, ok := h.active.Load(h.base(who, r.Key)); ok {
				waited = true
				waitProbe(active.(*Job))
			}
		}
		return local.Write(path, value)
	}
	j, _, err := h.Start(who, r, in, Options{})
	if err != nil {
		t.Fatal(err)
	}
	out, err := j.Wait()
	if err != nil || !waited || out.Exit == nil || out.Exit.Code != 0 {
		t.Fatal("could not edit managed input immediately", out.Exit, err)
	}
	if b, err := h.Pull(who, r.Key, r.Dir+"/first.bin"); err != nil || string(b) != "edited" {
		t.Fatal("lost child edit", err)
	}
	r.RequestID = "protect-edit"
	if j, _, err = h.Start(who, r, in, Options{}); j != nil || err == nil {
		t.Fatal("overwrote child edit")
	}
}

func waitProbe(j *Job) {
	if err := j.child.Process().WithHandle(func(handle uintptr) {
		if status, err := windows.WaitForSingleObject(windows.Handle(handle), 15000); err != nil || status != windows.WAIT_OBJECT_0 {
			panic("probe did not exit")
		}
	}); err != nil {
		panic(err)
	}
}

// Exit the test Host without running defers. The Host and probe are separate
// processes. All records are real DPAPI files under a temporary profile root.
func TestJournalCrashWindows(t *testing.T) {
	if len(os.Args) == 5 && os.Args[2] == "--" {
		crashAtWrite(t, os.Args[3], os.Args[4])
		return
	}
	if bootSequence() <= 1 {
		t.Skip("no preceding boot sequence available")
	}
	for _, tc := range []struct {
		step             string
		want             contract.State
		launched, fenced bool
	}{
		{"manifest", "", false, false},
		{"intent", contract.Unknown, false, false},
		{"fence", contract.Unknown, false, true},
		{"started", contract.Unknown, true, true},
		{"running", contract.Unknown, true, true},
		{"logs", contract.Unknown, true, true},
		{"exit", contract.Exited, true, true},
		{"failed", contract.LaunchFailed, false, true},
	} {
		t.Run(tc.step, func(t *testing.T) {
			h := &Host{Policy: access.Policy{Dir: t.TempDir()}}
			if err := h.Policy.Initialize(); err != nil {
				t.Fatal(err)
			}
			who := approve(t, h, "crash-test")
			r := crashRequest(who.Device)
			base := h.base(who, r.Key)
			cmd := exec.Command(os.Args[0], "-test.run=^TestJournalCrashWindows$", "--", h.Policy.Dir, tc.step)
			out, err := cmd.CombinedOutput()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 91 {
				t.Fatalf("fault was not injected: %v %s", err, out)
			}
			b, err := os.ReadFile(filepath.Join(base, "work", "launches"))
			if tc.launched && (err != nil || string(b) != "once\n") || !tc.launched && !errors.Is(err, os.ErrNotExist) {
				t.Fatal("wrong number of launches", string(b), err)
			}
			saved, live, err := h.Lookup(who, r.Key)
			if tc.want == "" {
				if !errors.Is(err, os.ErrNotExist) {
					t.Fatal("receipt before intent", err)
				}
			} else {
				if err != nil || live != nil || saved.Validate(r) != nil || saved.State != tc.want {
					t.Fatal("bad persisted result", saved, err)
				}
				if tc.want == contract.Exited && saved.Exit.Code != 7 {
					t.Fatal("changed exit")
				}
			}
			path := filepath.Join(base, "active")
			var f executionFence
			if err := local.Read(path, &f); tc.fenced {
				if err != nil || !f.Reserved || f.RunID == "" || f.Key != r.Key || f.InputID != r.InputID {
					t.Fatal("missing fence", err)
				}
				id, err := h.PendingRecoveryID(who, r.Key)
				if err != nil || id != f.RunID {
					t.Fatal("inconsistent recovery ID", err)
				}
				if tc.step == "fence" || tc.step == "failed" || tc.step == "started" {
					if saved.RunID != "" {
						t.Fatal("reserved ID exposed as confirmed launch")
					}
				} else if saved.RunID != id {
					t.Fatal("lost confirmed identity")
				}
				if !errors.Is(h.ReconcileAfterRestart(who, r.Key, f.RunID), ErrBusy) {
					t.Fatal("released same-boot fence")
				}
				f.Boot = bootSequence() - 1
				f.Uptime = windows.DurationSinceBoot() + time.Hour
				if err := local.Write(path, f); err != nil {
					t.Fatal(err)
				}
				if err := h.ReconcileAfterRestart(who, r.Key, f.RunID); err != nil {
					t.Fatalf("cannot recover exact fence after synthetic reboot: %v", err)
				}
				if got, _, err := h.Lookup(who, r.Key); err != nil || got.State != saved.State || got.RunID != saved.RunID || got.VerifiedInputID != saved.VerifiedInputID {
					t.Fatal("recovery altered receipt", err)
				}
			} else if !errors.Is(err, os.ErrNotExist) {
				t.Fatal("unexpected fence", err)
			}
			if tc.want != "" {
				if _, _, err := h.Start(who, r, Input{}, Options{}); !errors.Is(err, ErrLookup) {
					t.Fatal("lost replay protection", err)
				}
			}
			r.RequestID = "fresh"
			r.Args[2] = "exit-7"
			j, _, err := h.Start(who, r, Input{}, Options{})
			if err != nil {
				t.Fatal("workspace unusable after reconciliation", err)
			}
			if result, err := j.Wait(); err != nil || result.Exit == nil || result.Exit.Code != 7 {
				t.Fatal("new request failed", err)
			}
		})
	}
}

func crashAtWrite(t *testing.T, dir, step string) {
	h := &Host{Policy: access.Policy{Dir: dir}}
	state, err := h.Policy.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	g := state.Macs["crash-test"]
	who := access.Principal{Device: state.Device, Mac: "crash-test", Fingerprint: g.Fingerprint, Generation: g.Generation}
	r := crashRequest(who.Device)
	r.Args[2] = "exit-7"
	steps := []string{"manifest", "intent", "fence", "running", "exit"}
	if step == "failed" {
		r.Program = "missing-probe.exe"
		steps[3] = "failed"
	}
	h.record = func(path string, v any) error {
		current := steps[0]
		steps = steps[1:]
		if current == "running" {
			active, _ := h.active.Load(h.base(who, r.Key))
			waitProbe(active.(*Job))
			if step == "started" {
				os.Exit(91)
			}
		}
		if current == "exit" && step == "logs" {
			os.Exit(91)
		}
		if err := local.Write(path, v); err != nil {
			return err
		}
		if current == step {
			os.Exit(91)
		}
		return nil
	}
	j, _, err := h.Start(who, r, Input{}, Options{})
	if j != nil {
		_, err = j.Wait()
	}
	t.Fatalf("missed crash %s: %v", step, err)
}

func TestRecoveryReservations(t *testing.T) {
	h, who, r, _ := fixture(t, "stdout")
	base := h.base(who, r.Key)
	if err := os.MkdirAll(base, 0700); err != nil {
		t.Fatal(err)
	}
	if bootSequence() <= 1 {
		t.Skip("no preceding boot sequence available")
	}
	f := executionFence{Key: r.Key, InputID: r.InputID, RunID: "reserved", Reserved: true, Boot: bootSequence() - 1, Uptime: windows.DurationSinceBoot() + time.Hour}
	path := filepath.Join(base, "active")
	if err := local.Write(path, f); err != nil {
		t.Fatal(err)
	}
	res := contract.Result{Key: r.Key, VerifiedInputID: r.InputID, State: contract.Unknown, Reason: "uncertain"}
	launchFailed := res
	launchFailed.State = contract.LaunchFailed
	launchFailed.RunID = f.RunID
	contradiction := res
	contradiction.RunID = "different"
	for _, bad := range []pendingReceipt{
		{res, ""}, {res, "wrong"}, {launchFailed, ""}, {contradiction, ""}, {contradiction, f.RunID},
	} {
		if err := local.Write(receipt(base, r.Key), bad); err != nil {
			t.Fatal(err)
		}
		if id, err := h.PendingRecoveryID(who, r.Key); id != "" || !errors.Is(err, ErrBusy) {
			t.Fatal("accepted inconsistent identity", id, err)
		}
		if err := h.ReconcileAfterRestart(who, r.Key, f.RunID); !errors.Is(err, ErrBusy) {
			t.Fatal("released inconsistent fence", err)
		}
	}
	// Old builds could lose the run reference in exactly these two states.
	f.Reserved = false
	for _, state := range []contract.State{contract.Unknown, contract.LaunchFailed} {
		res.State = state
		if err := local.Write(path, f); err != nil {
			t.Fatal(err)
		}
		if err := local.Write(receipt(base, r.Key), res); err != nil {
			t.Fatal(err)
		}
		id, err := h.PendingRecoveryID(who, r.Key)
		if err != nil || id != f.RunID {
			t.Fatal("cannot identify legacy fence", err)
		}
		if err := h.ReconcileAfterRestart(who, r.Key, id); err != nil {
			t.Fatal("legacy recovery", err)
		}
		if got, _, err := h.Lookup(who, r.Key); err != nil || got != res {
			t.Fatal("legacy result changed", err)
		}
	}
}
