package service

import (
	"context"
	"crypto/rand"
	"errors"
	"testing"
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
