package desktop

import (
	"golang.org/x/sys/windows"
	"os"
	"testing"
	"time"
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
