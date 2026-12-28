package service

import (
	"context"
	"errors"
	"os"
	"testing"
	"testing/synctest"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

type fakeExact struct {
	state   svc.State
	changed error
	stops   int
}

func TestStoppedPID(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		held := svc.Status{State: svc.Stopped, ProcessId: 42}
		calls := 0
		query := func() (svc.Status, error) {
			calls++
			if calls < 3 {
				return held, nil
			}
			return svc.Status{State: svc.Stopped}, nil
		}
		if err := await(t.Context(), query, svc.Stopped); err != nil || calls != 3 {
			t.Fatal("returned before process release", calls, err)
		}
		start := time.Now()
		err := released(t.Context(), func() (svc.Status, error) { return held, nil }, held)
		if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 3*time.Second {
			t.Fatal("unbounded stop", err)
		}
		err = released(t.Context(), func() (svc.Status, error) { return svc.Status{State: svc.Running}, nil }, held)
		if !errors.Is(err, ErrStart) {
			t.Fatal("accepted a restart", err)
		}
	})
}

func TestSignInDuringBoot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		neverStarted := svc.Status{State: svc.Stopped, Win32ExitCode: uint32(windows.ERROR_SERVICE_NEVER_STARTED)}
		states := []svc.Status{neverStarted, {State: svc.Stopped}, {State: svc.StartPending}, {State: svc.Running}}
		err := waitRunning(t.Context(), func() (svc.Status, error) {
			state := states[0]
			states = states[1:]
			return state, nil
		})
		if err != nil || len(states) != 0 {
			t.Fatal("launcher did not wait for startup", err)
		}
		for _, stopped := range []svc.Status{neverStarted, {State: svc.Stopped}} {
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			err = waitRunning(ctx, func() (svc.Status, error) { return stopped, nil })
			cancel()
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatal("missing startup deadline", stopped, err)
			}
		}
		for _, s := range []svc.Status{
			{State: svc.StopPending},
			{State: svc.Stopped, Win32ExitCode: 1064},
			{State: svc.StartPending, Win32ExitCode: neverStarted.Win32ExitCode},
		} {
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			err := waitRunning(ctx, func() (svc.Status, error) { return s, nil })
			cancel()
			if !errors.Is(err, ErrStart) || errors.Is(err, context.DeadlineExceeded) {
				t.Fatal("expected immediate failure", s, err)
			}
		}
	})
}

func (f *fakeExact) match(_ mgr.Config, stopped bool) error {
	if stopped && f.state != svc.Stopped {
		return Mismatch("status")
	}
	return f.changed
}
func (f *fakeExact) Query() (svc.Status, error) { return svc.Status{State: f.state}, nil }
func (f *fakeExact) Control(svc.Cmd) (svc.Status, error) {
	f.stops++
	f.state = svc.Stopped
	return svc.Status{}, nil
}

// A service that Start would refuse must keep running.
func TestStopChecksFirst(t *testing.T) {
	f := &fakeExact{state: svc.Running, changed: Mismatch("FailureActions")}
	if err := stopExact(t.Context(), f, mgr.Config{}); !errors.Is(err, ErrPreserved) || f.stops != 0 || f.state != svc.Running {
		t.Fatal("stopped a changed service", err)
	}
	f.changed = nil
	for range 2 {
		if err := stopExact(t.Context(), f, mgr.Config{}); err != nil || f.stops != 1 {
			t.Fatal(err, f.stops)
		}
	}
}

// Read-only, against a real installation. It neither stops nor changes it.
func TestInstalledRegistration(t *testing.T) {
	if os.Getenv("WINREI_TEST_INSTALLED") != "1" {
		t.Skip("reads the installed service")
	}
	h, err := open(windows.SERVICE_QUERY_STATUS | windows.SERVICE_QUERY_CONFIG | windows.READ_CONTROL)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	root, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		t.Fatal(err)
	}
	c := Controls{Image: Installation{Path: root + `\WinRei\WinReiHost.exe`}}
	want, err := c.expected(h)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.match(want, false); err != nil {
		t.Fatal(err)
	}
	if running, err := c.Running(); err != nil || !running {
		t.Fatal(running, err)
	}
}
