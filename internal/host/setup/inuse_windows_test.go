package setup

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/host/local"
	"golang.org/x/sys/windows"
)

func TestWorkerActivityOtherAccount(t *testing.T) {
	other, err := windows.CreateWellKnownSid(windows.WinBuiltinUsersSid)
	if err != nil {
		t.Fatal(err)
	}
	for _, sid := range []*windows.SID{nil, other} {
		if workerActivity(sid) != ActivityUnknown {
			t.Fatal("used the installer's profile for another account")
		}
	}
}

func TestInUse(t *testing.T) {
	dir := t.TempDir()
	check := func(want Activity) {
		t.Helper()
		if got := inUse(dir); got != want {
			t.Fatalf("activity %d, want %d", got, want)
		}
	}
	check(ActivityIdle)
	if inUse(filepath.Join(dir, "missing")) != ActivityUnknown {
		t.Fatal("treated a missing worker directory as an idle worker")
	}
	base := filepath.Join(dir, "workspaces", "synthetic")
	if err := os.MkdirAll(base, 0700); err != nil {
		t.Fatal(err)
	}
	check(ActivityUnknown) // the lock file is missing
	path := filepath.Join(base, "workspace.lock")
	lock, err := local.Lock(path, false)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	check(ActivityBusy)
	if err = lock.Close(); err != nil {
		t.Fatal(err)
	}
	check(ActivityIdle)
	link := filepath.Join(dir, "other")
	if err = os.Link(path, link); err != nil {
		t.Fatal(err)
	}
	check(ActivityUnknown)
	if err = os.Remove(link); err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(windows.StringToUTF16Ptr(path), windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	check(ActivityUnknown) // setup has no read access
}

func TestInUseRejectsRedirectedWorkspaces(t *testing.T) {
	dir := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(dir, "workspaces")); err != nil {
		t.Skip("creating a symbolic link is unavailable")
	}
	if inUse(dir) != ActivityUnknown {
		t.Fatal("trusted a redirected worker folder")
	}
}
