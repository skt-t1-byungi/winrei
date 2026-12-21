package desktop

import (
	"os"
	"testing"
	"testing/synctest"
	"time"

	"golang.org/x/sys/windows"
)

func TestWindowLifetime(t *testing.T) {
	if os.Getenv("WINREI_TEST_DESKTOP") != "1" {
		t.Skip("requires unlocked test desktop")
	}
	a := launchSample(t)
	lifetime, err := Watch(a.h)
	if err != nil {
		t.Fatal("watch", err)
	}
	defer lifetime.Close()
	bind := func(w Window) Window {
		t.Helper()
		got, err := lifetime.Bind(w)
		if err != nil || !got.SameLifetime(got) {
			t.Fatal("bind", err)
		}
		return got
	}
	fresh := func() Window {
		t.Helper()
		windows, err := List(a.h)
		if err != nil || len(windows) != 1 {
			t.Fatal("list", err)
		}
		return bind(windows[0])
	}
	invalidated := func(w Window) {
		t.Helper()
		deadline := time.Now().Add(time.Second)
		for w.SameLifetime(w) {
			if time.Now().After(deadline) {
				t.Fatal("missed invalidation")
			}
			time.Sleep(time.Millisecond)
		}
		if data, err := Capture(a.h, w); err == nil || data != nil {
			t.Fatal("stale capture succeeded")
		}
		if Move(a.h, w, 100, 120, 450, 200) == nil {
			t.Fatal("stale move succeeded")
		}
	}
	w := fresh()
	if _, err := lifetime.Bind(w); err == nil {
		t.Fatal("restamped previously bound window")
	}
	if w.SameLifetime(a.w) || !w.SameLifetime(fresh()) {
		t.Fatal("unstable identity")
	}
	if err := Move(a.h, w, 110, 130, 460, 180); err != nil {
		t.Fatal("move", err)
	}
	// a.w predates the move. Bind must re-inspect after obtaining the
	// lifetime stamp, not return earlier bounds or title with that stamp.
	old := a.w
	old.Title = "stale snapshot"
	if current := bind(old); !current.SameLifetime(w) || current.Title != w.Title ||
		current.X != 110 || current.Y != 130 || current.Width != 460 || current.Height != 180 {
		t.Fatal("stale metadata attached to a current reference")
	}
	if data, err := Capture(a.h, w); err != nil || len(data) == 0 {
		t.Fatal("capture", err)
	}
	a.send("dialog")
	list, err := awaitWindows(t, a.h, 2)
	if err != nil || len(list) != 2 {
		t.Fatal(err)
	}
	d := list[0]
	if d.Handle == w.Handle {
		d = list[1]
	}
	dialog := bind(d)
	a.send("dismiss")
	invalidated(dialog)
	if !w.SameLifetime(fresh()) {
		t.Fatal("other window invalidated")
	}
	a.send("reuse")
	invalidated(w)
	w = fresh()
	if ok, _, _ := post.Call(lifetime.receiver, wmSessionChange, windows.WTS_SESSION_LOCK, 1); ok == 0 {
		t.Fatal("test notification")
	}
	invalidated(w)
	w = fresh()
	lifetime.Close()
	invalidated(w)
	if _, err := lifetime.Bind(a.w); err == nil {
		t.Fatal("bound after close")
	}
	second, err := Watch(a.h)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	current, err := second.Bind(a.w)
	if err != nil || current.SameLifetime(w) {
		t.Fatal("watch replacement", err)
	}
	if err := Close(a.h); err != nil {
		t.Fatal(err)
	}
	if err := a.cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	invalidated(current)
	select {
	case <-second.done:
	case <-time.After(time.Second):
		t.Fatal("watcher survived process exit")
	}
}

func TestObserverStall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		wake, err := windows.CreateEvent(nil, 0, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer windows.CloseHandle(wake)
		l := &Lifetime{wake: wake, done: make(chan struct{}), request: make(chan stampRequest, 1), stopped: make(chan struct{})}
		// Simulate a native callback that stalls after taking the request.
		late := make(chan struct{})
		go func() {
			r := <-l.request
			<-late
			r.reply <- &stamp{owner: l}
			close(l.done)
		}()
		start := time.Now()
		if l.lookup(1, true) != nil || time.Since(start) != observerWait {
			t.Fatal("unbounded lookup or stale success")
		}
		select {
		case <-l.stopped:
		default:
			t.Fatal("timeout failed to retire observer")
		}
		l.Close()
		if time.Since(start) != 2*observerWait {
			t.Fatal("unbounded shutdown")
		}
		close(late)
		<-l.done
		if l.lookup(1, true) != nil {
			t.Fatal("stale reply reused")
		}
	})
}

func TestObserverConcurrentShutdown(t *testing.T) {
	if os.Getenv("WINREI_TEST_DESKTOP") != "1" {
		t.Skip("requires unlocked test desktop")
	}
	a := launchSample(t)
	l, err := Watch(a.h)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	w, err := l.Bind(a.w)
	if err != nil {
		t.Fatal(err)
	}

	ready := make(chan bool, 12)
	done := make(chan struct{}, cap(ready))
	for range cap(done) {
		go func() {
			ready <- w.SameLifetime(w)
			for range 12 {
				if !w.SameLifetime(w) {
					break
				}
			}
			done <- struct{}{}
		}()
	}
	for range cap(ready) {
		if !<-ready {
			t.Fatal("concurrent lookups interfered")
		}
	}
	l.Close()
	for range cap(done) {
		<-done
	}
	select {
	case <-l.done:
	default:
		t.Fatal("observer still running after close")
	}
	if w.SameLifetime(w) {
		t.Fatal("reference outlived observer")
	}
}
