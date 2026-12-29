package service

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
)

func TestServiceSessionChanges(t *testing.T) {
	for _, stop := range []svc.Cmd{svc.Stop, svc.Shutdown} {
		commands := make(chan svc.ChangeRequest, 4)
		status := make(chan svc.Status, 4)
		result := make(chan uint32, 1)
		setup := make(chan *Bridge, 1)
		h := Handler{Run: func(ctx context.Context, bridge *Bridge, ready func()) error {
			setup <- bridge
			ready()
			ready()
			<-ctx.Done()
			return ctx.Err()
		}}
		go func() { _, code := h.Execute(nil, commands, status); result <- code }()
		if st := <-status; st.State != svc.StartPending || st.WaitHint == 0 {
			t.Fatal(st)
		}
		running := <-status
		if running.State != svc.Running || running.Accepts != svc.AcceptStop|svc.AcceptShutdown|svc.AcceptSessionChange {
			t.Fatal(running)
		}
		bridge := <-setup
		bind := func() *Binding {
			t.Helper()
			b, err := bridge.bind(func() error { return nil })
			if err != nil {
				t.Fatal(err)
			}
			return b
		}
		for _, event := range []uint32{windows.WTS_SESSION_LOCK, windows.WTS_SESSION_UNLOCK, windows.WTS_SESSION_LOGOFF, windows.WTS_REMOTE_DISCONNECT, windows.WTS_REMOTE_CONNECT, windows.WTS_CONSOLE_DISCONNECT, windows.WTS_SESSION_TERMINATE, 999} {
			b := bind()
			got, err := Observe(t.Context(), b, func(ctx context.Context) (string, error) {
				commands <- svc.ChangeRequest{Cmd: svc.SessionChange, EventType: event, EventData: 1}
				select {
				case <-ctx.Done():
				case <-time.After(2 * time.Second):
					t.Fatal("visual request stayed live")
				}
				return "private image", nil
			})
			if !errors.Is(err, ErrHelper) || got != "" {
				t.Fatal("stale reply", event, err)
			}
			commands <- svc.ChangeRequest{Cmd: svc.Interrogate}
			if current := <-status; current != running {
				t.Fatal("session change stopped background activity", current)
			}
		}
		b := bind()
		commands <- svc.ChangeRequest{Cmd: stop}
		if st := <-status; st.State != svc.StopPending || st.WaitHint == 0 || st.Accepts != 0 {
			t.Fatal(st)
		}
		if code := <-result; code != 0 || b.lifetime.Err() == nil {
			t.Fatal("unclean stop", code)
		}
		if _, err := bridge.bind(func() error { return nil }); err != ErrHelper {
			t.Fatal("binding after shutdown")
		}
	}
}

func TestServiceFailure(t *testing.T) {
	if _, code := (Handler{}).Execute(nil, nil, nil); code != uint32(windows.ERROR_INVALID_PARAMETER) {
		t.Fatal(code)
	}
	status := make(chan svc.Status, 8)
	h := Handler{Run: func(context.Context, *Bridge, func()) error { return errors.New("init failed") }}
	if _, code := h.Execute(nil, nil, status); code != uint32(windows.ERROR_EXCEPTION_IN_SERVICE) {
		t.Fatal(code)
	}
	h.timeout = 100 * time.Millisecond
	h.Run = func(ctx context.Context, _ *Bridge, _ func()) error { <-ctx.Done(); return ctx.Err() }
	if _, code := h.Execute(nil, nil, status); code != uint32(windows.ERROR_TIMEOUT) {
		t.Fatal(code)
	}
	release := make(chan struct{})
	defer close(release)
	h.Run = func(ctx context.Context, _ *Bridge, ready func()) error { ready(); <-release; return nil }
	stop := make(chan svc.ChangeRequest, 1)
	stop <- svc.ChangeRequest{Cmd: svc.Stop}
	if _, code := h.Execute(nil, stop, status); code != uint32(windows.ERROR_TIMEOUT) {
		t.Fatal(code)
	}
}

func TestLateHelper(t *testing.T) {
	b := new(Bridge)
	ready := func() error { return nil }
	first, err := b.bind(ready)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.bind(func() error { return ErrHelper }); err != ErrHelper || first.lifetime.Err() != nil {
		t.Fatal("failed replacement disturbed current helper")
	}
	if _, err := b.bind(func() error { b.reset(false); return nil }); err != ErrHelper {
		t.Fatal("accepted validation from previous session")
	}
	next, err := b.bind(ready)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = Observe(t.Context(), first, func(context.Context) (int, error) { t.Fatal("dispatched stale operation"); return 0, nil }); err != ErrHelper {
		t.Fatal(err)
	}
	stale := false
	current, err := b.bind(func() error {
		if stale {
			return ErrHelper
		}
		return nil
	})
	if err != nil || next.lifetime.Err() == nil {
		t.Fatal("old binding survived reconnect")
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Observe(canceled, current, func(context.Context) (int, error) { t.Fatal("dispatched canceled work"); return 0, nil }); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if n, err := Observe(t.Context(), current, func(context.Context) (int, error) { stale = true; return 1, nil }); err != ErrHelper || n != 0 || current.lifetime.Err() == nil {
		t.Fatal("lost helper produced evidence")
	}
}

func TestLocalHelperHandle(t *testing.T) {
	if len(os.Args) == 4 && os.Args[2] == "--" && os.Args[3] == "probe" {
		os.Stdin.Read(make([]byte, 1))
		os.Exit(0)
	}
	me, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	var session uint32
	if err := windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &session); err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestLocalHelperHandle$", "--", "probe")
	input, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if command.ProcessState == nil {
			input.Close()
			command.Wait()
		}
	}()
	bridge := new(Bridge)
	other, err := windows.CreateWellKnownSid(windows.WinNullSid)
	if err != nil {
		t.Fatal(err)
	}
	owner := me.User.Sid
	for _, bad := range []uint32{0, ^uint32(0), session + 1} {
		if _, err := bridge.Bind(command.Process, bad, owner); err == nil {
			t.Fatal("accepted wrong session")
		}
	}
	if _, err := bridge.Bind(command.Process, session, other); err == nil {
		t.Fatal("accepted other user")
	}
	binding, err := bridge.Bind(command.Process, session, owner)
	if windows.GetCurrentProcessToken().IsElevated() || session == 0 {
		if err == nil {
			t.Fatal("accepted elevated helper")
		}
		t.Log("elevated session, rejection only")
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if n, err := Observe(t.Context(), binding, func(context.Context) (int, error) { return 1, nil }); n != 1 || err != nil {
		t.Fatal(err)
	}
	got, err := Observe(t.Context(), binding, func(ctx context.Context) (int, error) {
		input.Close()
		if err := command.Wait(); err != nil {
			t.Fatal(err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
			t.Fatal("helper death did not cancel pending work")
		}
		return 1, nil
	})
	if got != 0 || err != ErrHelper {
		t.Fatal("accepted evidence from exited process", err)
	}
}

func TestProvisionCommand(t *testing.T) {
	for _, tc := range []struct {
		args []string
		err  error
		code uint32
		runs int
	}{
		{[]string{Name, ProvisionCommand}, nil, 0, 1},
		{[]string{Name, ProvisionCommand}, errors.New("exists"), uint32(windows.ERROR_EXCEPTION_IN_SERVICE), 1},
		{[]string{Name, "other"}, nil, uint32(windows.ERROR_INVALID_PARAMETER), 0},
		{[]string{Name, ProvisionCommand, "extra"}, nil, uint32(windows.ERROR_INVALID_PARAMETER), 0},
	} {
		runs := 0
		h := Handler{Provision: func() error { runs++; return tc.err }, Run: func(context.Context, *Bridge, func()) error {
			t.Error("served during provisioning")
			return nil
		}}
		if _, code := h.Execute(tc.args, nil, make(chan svc.Status, 4)); code != tc.code || runs != tc.runs {
			t.Fatal(tc.args, code, runs)
		}
	}
}

func TestAwait(t *testing.T) {
	for _, tc := range []struct {
		want   svc.State
		states []svc.Status
		ok     bool
	}{
		{svc.Running, []svc.Status{{State: svc.StartPending}, {State: svc.Running}}, true},
		{svc.Running, []svc.Status{{State: svc.StartPending}, {State: svc.Stopped}}, false},
		{svc.Stopped, []svc.Status{{State: svc.StartPending}, {State: svc.Stopped}}, true},
		{svc.Stopped, []svc.Status{{State: svc.Stopped, Win32ExitCode: 1064}}, false},
		{svc.Running, []svc.Status{{State: svc.StartPending}}, false}, // never finishes
	} {
		ctx, cancel := context.WithTimeout(t.Context(), 400*time.Millisecond)
		i := 0
		err := await(ctx, func() (svc.Status, error) {
			s := tc.states[min(i, len(tc.states)-1)]
			i++
			return s, nil
		}, tc.want)
		cancel()
		if (err == nil) != tc.ok || err != nil && !errors.Is(err, ErrStart) {
			t.Fatal(tc, err)
		}
	}
}

// The code must survive the service manager, which keeps only two numbers.
func TestStepCode(t *testing.T) {
	inner := At(StepHostKey, errors.Join(errors.New("private detail"), windows.ERROR_ACCESS_DENIED))
	outer := At(StepLedger, inner)
	h := Handler{Run: func(context.Context, *Bridge, func()) error { return outer }, Provision: func() error { return outer }}
	for _, args := range [][]string{nil, {Name, ProvisionCommand}} {
		specific, code := h.Execute(args, nil, make(chan svc.Status, 4))
		if !specific {
			t.Fatal("not service-specific")
		}
		err := await(t.Context(), func() (svc.Status, error) {
			return svc.Status{State: svc.Stopped, Win32ExitCode: uint32(windows.ERROR_SERVICE_SPECIFIC_ERROR), ServiceSpecificExitCode: code}, nil
		}, svc.Running)
		var step *StepError
		if !errors.Is(err, ErrStart) || !errors.As(err, &step) || step.Step != StepHostKey || step.Code != uint16(windows.ERROR_ACCESS_DENIED) || strings.Contains(err.Error(), "private") {
			t.Fatal(err)
		}
	}
	if At(StepLedger, nil) != nil {
		t.Fatal("success marked as failure")
	}
	for s := Step(1); s < setupEnd; s++ {
		if unused := s >= stepEnd && s < StepElevate; int(setupEnd) != len(stepNames) || (stepNames[s] == "") != unused {
			t.Fatal("unnamed step", s)
		}
	}
}
