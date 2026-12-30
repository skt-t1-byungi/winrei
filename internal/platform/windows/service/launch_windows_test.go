package service

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// This subprocess is the test binary, with a synthetic same-login parent.
// Only a limited process handle is passed. No service or listener is involved.
func TestWorkerLaunchChild(t *testing.T) {
	if len(os.Args) != 6 || os.Args[2] != "--" {
		return
	}
	me, session := syntheticSession(t)
	if leaked, e := inheritedBroker(os.Args[4], me, session); e == nil {
		leaked.Close()
		os.Exit(104)
	}
	p, err := inheritedBroker(os.Args[5], me, session)
	if err != nil || !LivePeer(p) {
		os.Exit(101)
	}
	if _, err = inheritedBroker(os.Args[5], me, session); err == nil {
		os.Exit(102)
	}
	if !LivePeer(p) {
		os.Exit(103)
	}
	p.Close()
	switch os.Args[3] {
	case "failure":
		os.Exit(11)
	case "step":
		os.Exit(HelperExit(At(StepChannel, windows.ERROR_ACCESS_DENIED)))
	case "busy":
		os.Exit(HelperBusy)
	}
	os.Exit(0)
}

func TestWorkerLaunchPinned(t *testing.T) {
	me, session := syntheticSession(t)
	self, err := pinProcess(windows.CurrentProcess())
	if err != nil {
		t.Fatal(err)
	}
	defer self.Close()
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// An additional inheritable process handle is outside the allowlist.
	var unrelated windows.Handle
	proc := windows.CurrentProcess()
	if err = windows.DuplicateHandle(proc, proc, proc, &unrelated, peerRights, true, 0); err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(unrelated)
	extra := strconv.FormatUint(uint64(unrelated), 10)
	for _, mode := range []string{"success", "failure", "wrong-session", "cancel-before-resume"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			verified := false
			worker, err := startWorker(ctx, path, []string{"-test.run=^TestWorkerLaunchChild$", "--", mode, extra}, self, func(p PinnedPeer, _ windows.Handle) bool {
				verified = true
				// Still suspended. An observer timeout cannot race a fast child exit.
				if mode == "success" {
					observer, stop := context.WithTimeout(ctx, 5*time.Millisecond)
					defer stop()
					w := &Worker{Peer: p}
					if e := w.Wait(observer); !errors.Is(e, context.DeadlineExceeded) || !LivePeer(p) {
						t.Error("observer canceled child", e)
						return false
					}
				}
				if mode == "cancel-before-resume" {
					cancel()
				}
				if mode == "wrong-session" {
					return matchesProcess(p, 0, session+1, me)
				}
				return matchesProcess(p, 0, session, me)
			})
			if !verified {
				t.Fatal("child image or startup verification skipped", err)
			}
			if mode == "wrong-session" || mode == "cancel-before-resume" {
				if worker != nil || !errors.Is(err, ErrHelper) {
					t.Fatal("resumed rejected child", err)
				}
				if mode == "cancel-before-resume" && !errors.Is(err, context.Canceled) {
					t.Fatal("lost cancellation")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer worker.Peer.Close()
			wait, stop := context.WithTimeout(ctx, 5*time.Second)
			defer stop()
			err = worker.Wait(wait)
			if mode == "failure" && !errors.Is(err, ErrHelper) || mode == "success" && err != nil {
				t.Fatal("exit", err)
			}
			if LivePeer(worker.Peer) {
				t.Fatal("dead worker reported live")
			}
			if worker.Peer.Close() != nil || worker.Peer.Close() != nil || !errors.Is(worker.Wait(ctx), ErrHelper) {
				t.Fatal("closed observation handle")
			}
		})
	}
}

// The launcher learns why a helper ended early. A helper that still runs is
// fine, and so is one that found another instance.
func TestWorkerEarlyExit(t *testing.T) {
	// The child requires a standard interactive token. If it skips, it exits
	// successfully before it can return either of the expected failure codes.
	syntheticSession(t)
	self, err := pinProcess(windows.CurrentProcess())
	if err != nil {
		t.Fatal(err)
	}
	defer self.Close()
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for mode, want := range map[string]*StepError{"success": nil, "busy": nil, "failure": {Step: StepStart, Code: 11}, "step": {Step: StepChannel, Code: uint16(windows.ERROR_ACCESS_DENIED)}} {
		t.Run(mode, func(t *testing.T) {
			worker, err := startWorker(t.Context(), path, []string{"-test.run=^TestWorkerLaunchChild$", "--", mode, "0"}, self, func(p PinnedPeer, _ windows.Handle) bool {
				ctx, cancel := context.WithTimeout(t.Context(), 5*time.Millisecond)
				defer cancel()
				if err := (&Worker{Peer: p}).Early(ctx); err != nil {
					t.Error("live helper reported", err)
				}
				return true
			})
			if err != nil {
				t.Fatal(err)
			}
			defer worker.Peer.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			var got *StepError
			if err = worker.Early(ctx); want == nil && err != nil || want != nil && (!errors.As(err, &got) || got.Step != want.Step || got.Code != want.Code) {
				t.Fatal(err)
			}
			if ctx.Err() != nil {
				t.Fatal("helper did not exit")
			}
			if cancel(); worker.Early(ctx) != nil {
				t.Fatal("reported too late")
			}
		})
	}
}

func TestWorkerLaunchRefusal(t *testing.T) {
	me, session := syntheticSession(t)
	self, err := pinProcess(windows.CurrentProcess())
	if err != nil {
		t.Fatal(err)
	}
	defer self.Close()
	valid := pipePrefix + strings.Repeat("A", 26)
	if !validPipeName(valid) {
		t.Fatal("bad fixture")
	}
	for _, name := range []string{"", pipePrefix + "X", valid + "\\..", valid + " ", valid + "1", valid + "\x00", valid + strings.Repeat("A", 39)} {
		if validPipeName(name) {
			t.Fatal("invalid local channel")
		}
	}
	// The current process is never an authenticated service in session zero.
	for _, run := range []struct {
		sid     *windows.SID
		session uint32
		digest  [32]byte
		peer    Peer
	}{
		{me, session, [32]byte{1}, self},
		{nil, session, [32]byte{1}, self},
		{me, 0, [32]byte{1}, self},
		{me, session, [32]byte{}, self},
		{me, session, [32]byte{1}, nil},
	} {
		if w, e := launchHelper(t.Context(), run.sid, run.session, run.digest, valid, run.peer, []string{WorkerMode.flag()}, nil); w != nil || !errors.Is(e, ErrHelper) {
			t.Fatal("unsafe launch", e)
		}
	}
	if !LivePeer(self) {
		t.Fatal("parent consumed")
	}
	if err = self.WithHandle(func(h uintptr) {
		if sameImage(windows.Handle(h), "other.exe") {
			t.Error("mismatched executable")
		}
		for _, raw := range []string{"", "0", "00", "+1", "-1", "18446744073709551616", strconv.FormatUint(uint64(h), 10)} {
			if p, e := inheritedBroker(raw, me, session); e == nil {
				p.Close()
				t.Error("invalid or non-inherited handle accepted")
			}
		}
		if _, e := windows.GetProcessId(windows.Handle(h)); e != nil {
			t.Error("closed unowned handle")
		}
	}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, e := launchHelper(ctx, me, session, [32]byte{1}, valid, self, []string{WorkerMode.flag()}, nil); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}
