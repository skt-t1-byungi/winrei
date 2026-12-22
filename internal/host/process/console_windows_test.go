package process

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// TestDetachedChild runs without a console, like the installed worker.
func TestDetachedChild(t *testing.T) {
	if os.Getenv("WINREI_DETACHED") == "" {
		return
	}
	dir := t.TempDir()
	for range 10 {
		c, err := StartPinned(dir, "cmd.exe", false, nil, "/D", "/C", "exit", "0")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.Wait(); err != nil {
			t.Fatal(err)
		}
		if err := c.WaitFamilyObserved(func() { t.Error("own console host reported as a descendant") }); err != nil {
			t.Fatal(err)
		}
	}
	// A real descendant is still reported at once.
	c, err := StartPinned(dir, "cmd.exe", false, nil, "/D", "/C", "start /b ping -n 6 127.0.0.1 >nul 2>nul <nul")
	if err != nil {
		t.Fatal(err)
	}
	// The descendant holds the output pipes, so only the exit is certain.
	if r, _ := c.Wait(); r == nil || r.State == nil {
		t.Fatal("no direct exit")
	}
	start := time.Now()
	reported := time.Duration(-1)
	if err := c.WaitFamilyObserved(func() { reported = time.Since(start) }); err != nil {
		t.Fatal(err)
	}
	if reported < 0 || reported > consoleLimit/2 {
		t.Fatal("descendant hidden or late", reported)
	}
}

func TestConsoleHostIsNotADescendant(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestDetachedChild$")
	cmd.Env = append(os.Environ(), "WINREI_DETACHED=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
