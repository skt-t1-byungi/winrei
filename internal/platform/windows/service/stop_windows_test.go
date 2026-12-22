package service

import (
	"errors"
	"os"
	"testing"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

type fakeExact struct {
	state   svc.State
	changed error
	stops   int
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
	if err := h.match(c.manual(), false); err != nil {
		t.Fatal(err)
	}
	if running, err := c.Running(); err != nil || !running {
		t.Fatal(running, err)
	}
}
