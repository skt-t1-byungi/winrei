package service

import (
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"golang.org/x/sys/windows"
)

// The worker and panel share a single-instance listener. Recreate the gap
// between launches without connecting to the real service or opening a UI.
func TestLaunchListenerGap(t *testing.T) {
	me, session := syntheticSession(t)
	broker, err := pinProcess(windows.CurrentProcess())
	if err != nil {
		t.Fatal(err)
	}
	defer broker.Close()
	name := pipePrefix + rand.Text()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if c, err := dialNamed(ctx, name, broker, me, session); !errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		if c != nil {
			c.Close()
		}
		t.Fatalf("missing listener: %v", err)
	}
	ready := make(chan error, 1)
	release := make(chan struct{})
	defer close(release)
	go func() {
		time.Sleep(80 * time.Millisecond)
		h, err := createPipe(name, me, me, session)
		if err == nil {
			defer windows.CloseHandle(h)
			err = connect(ctx, h)
			if err == nil {
				ready <- nil
				<-release
				return
			}
		}
		ready <- err
	}()
	c, err := dialLaunch(ctx, name, broker, me, session)
	if err != nil {
		cancel()
		<-ready
		t.Fatal(err)
	}
	defer c.Close()
	if err := <-ready; err != nil {
		t.Fatal(err)
	}
}

func TestLaunchListenerBusy(t *testing.T) {
	me, session := syntheticSession(t)
	broker, err := pinProcess(windows.CurrentProcess())
	if err != nil {
		t.Fatal(err)
	}
	defer broker.Close()
	listener, err := listen(me, me, session)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	c, err := dialNamed(t.Context(), listener.Name(), broker, me, session)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 120*time.Millisecond)
	defer cancel()
	if second, err := dialLaunch(ctx, listener.Name(), broker, me, session); !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, windows.ERROR_PIPE_BUSY) {
		if second != nil {
			second.Close()
		}
		t.Fatalf("busy listener: %v", err)
	}
}

func TestLaunchListenerDoesNotRetryUntrustedPeer(t *testing.T) {
	me, session := syntheticSession(t)
	broker, err := pinProcess(windows.CurrentProcess())
	if err != nil {
		t.Fatal(err)
	}
	defer broker.Close()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if c, err := dialLaunch(ctx, pipePrefix+rand.Text(), broker, me, session+1); !errors.Is(err, ErrHelper) || ctx.Err() != nil {
		if c != nil {
			c.Close()
		}
		t.Fatalf("wrong session: %v", err)
	}
}

func TestLoginPanel(t *testing.T) {
	// The observed startup ran the worker 66 seconds before unlock, longer
	// than both the service startup deadline and the helper handshake.
	for _, tc := range []struct {
		name                    string
		login                   bool
		unlock, stop, elapsed   time.Duration
		watchWorker, watchPanel bool
	}{
		{"unlocked", true, 0, 0, 0, true, true},
		{"automatic locked sign-in", true, 67 * time.Second, 0, 67 * time.Second, false, true},
		{"early worker failure", true, time.Hour, time.Second, time.Second, true, false},
		{"worker exits at unlock", true, time.Minute, time.Minute, time.Minute, false, false},
		{"worker exits before unlock", true, time.Hour, time.Minute, time.Minute, false, false},
		{"manual launch", false, time.Hour, 0, 0, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				broker, err := pinProcess(windows.CurrentProcess())
				if err != nil {
					t.Fatal(err)
				}
				defer broker.Close()
				me, err := pinProcess(windows.CurrentProcess())
				if err != nil {
					t.Fatal(err)
				}
				defer me.Close()
				worker := &Worker{Peer: me}
				panel := &Worker{}
				start := time.Now()
				var calls []Mode
				launch := func(mode Mode) (*Worker, error) {
					calls = append(calls, mode)
					if mode == WorkerMode {
						if time.Since(start) != 0 {
							t.Fatal("worker delayed")
						}
						return worker, nil
					}
					if tc.login && time.Since(start) < tc.unlock {
						t.Fatal("panel requested before unlock")
					}
					return panel, nil
				}
				ready := func() error {
					if !tc.login || !slices.Equal(calls, []Mode{WorkerMode}) {
						t.Fatal("unexpected readiness check")
					}
					if tc.stop > 0 && time.Since(start) >= tc.stop {
						me.Close()
					}
					if time.Since(start) < tc.unlock {
						return errors.New("locked")
					}
					return nil
				}
				var check func() error
				if tc.login {
					check = ready
				}
				got, err := launchHelpers(broker, check, launch)
				modes := []Mode{WorkerMode}
				var watch []*Worker
				if tc.watchWorker {
					watch = append(watch, worker)
				}
				if tc.watchPanel {
					modes = append(modes, PanelMode)
					watch = append(watch, panel)
				}
				if err != nil || !slices.Equal(calls, modes) || !slices.Equal(got, watch) || time.Since(start) != tc.elapsed {
					t.Fatalf("calls %q, watching %d, elapsed %v, err %v", calls, len(got), time.Since(start), err)
				}
			})
		})
	}
}

func TestLoginServiceStopped(t *testing.T) {
	broker, err := pinProcess(windows.CurrentProcess())
	if err != nil {
		t.Fatal(err)
	}
	defer broker.Close()
	worker, err := pinProcess(windows.CurrentProcess())
	if err != nil {
		t.Fatal(err)
	}
	defer worker.Close()
	watch, err := launchHelpers(broker, func() error {
		broker.Close() // the worker is still draining a job at unlock
		return nil
	}, func(m Mode) (*Worker, error) {
		if m != WorkerMode {
			t.Fatal("requested panel after stop")
		}
		return &Worker{Peer: worker}, nil
	})
	if err != nil || len(watch) != 0 || !LivePeer(worker) {
		t.Fatalf("after stop: %v, %v", watch, err)
	}
}
