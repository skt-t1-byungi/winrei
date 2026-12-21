package service

import (
	"os"
	"os/exec"
	"testing"

	"golang.org/x/sys/windows"
)

func TestPinPeerLifetime(t *testing.T) {
	self := windows.CurrentProcess()
	var original windows.Handle
	if err := windows.DuplicateHandle(self, self, self, &original, peerRights, false, 0); err != nil {
		t.Fatal(err)
	}
	p, err := PinPeer(original)
	if e := windows.CloseHandle(original); e != nil {
		t.Fatal("consumed original", e)
	}
	if err != nil || !LivePeer(p) {
		t.Fatal("did not keep independent handle", err)
	}
	defer p.Close()

	held, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		var result error
		err := p.WithHandle(func(h uintptr) {
			close(held)
			<-release
			if id, e := windows.GetProcessId(windows.Handle(h)); e != nil || id != windows.GetCurrentProcessId() {
				result = ErrHelper
			}
		})
		if err != nil {
			result = err
		}
		done <- result
	}()
	select {
	case err := <-done:
		t.Fatal("missing handle", err)
	case <-held:
	}
	err = p.Close()
	close(release)
	if e := <-done; e != nil || err != nil {
		t.Fatal("in-flight handle lost", err, e)
	}
	if LivePeer(p) || p.Close() != nil || p.WithHandle(func(uintptr) { t.Fatal("closed handle reused") }) == nil {
		t.Fatal("close did not invalidate pin")
	}
}

func TestPinPeerRefusal(t *testing.T) {
	event, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(event)
	for _, h := range []windows.Handle{0, windows.InvalidHandle, event} {
		if p, err := PinPeer(h); err == nil {
			p.Close()
			t.Fatal("non-process or pseudo handle")
		}
	}
	if LivePeer((*os.Process)(nil)) || LivePeer((*pinnedPeer)(nil)) || LivePeer(nil) {
		t.Fatal("nil peer")
	}
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^$")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Wait()
	if err := cmd.Process.WithHandle(func(raw uintptr) {
		h := windows.Handle(raw)
		if state, e := windows.WaitForSingleObject(h, 5000); e != nil || state != windows.WAIT_OBJECT_0 {
			t.Fatal("fixture did not exit", e)
		}
		if p, e := PinPeer(h); e == nil {
			p.Close()
			t.Fatal("accepted dead process")
		}
	}); err != nil {
		t.Fatal(err)
	}
}
