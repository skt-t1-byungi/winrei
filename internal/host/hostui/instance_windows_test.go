package hostui

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
)

// The UI needs the main goroutine, which only TestMain has.
func TestMain(m *testing.M) {
	if len(os.Args) < 3 || os.Args[1] != "--instance-child" {
		os.Exit(m.Run())
	}
	b := &fakeLink{&fake{Installed: true, StartHidden: slices.Contains(os.Args, TrayOnly)}, make(chan struct{})}
	go func() {
		var order [1]byte
		if n, _ := os.Stdin.Read(order[:]); n != 0 {
			close(b.gone)
			return
		}
		mygo.App.Quit() // what Quit in the tray menu does
	}()
	if err := Run(b, os.Args[2], "WinRei Host test"); errors.Is(err, ErrLost) {
		os.Exit(lostExit)
	} else if err != nil {
		os.Exit(1)
	}
}

const lostExit = 33

type fakeLink struct {
	*fake
	gone chan struct{}
}

func (f *fakeLink) Lost() <-chan struct{} { return f.gone }

var shownBy map[uint32]windows.HWND
var listShown = syscall.NewCallback(func(h windows.HWND, _ uintptr) uintptr {
	if windows.IsWindowVisible(h) {
		var pid uint32
		windows.GetWindowThreadProcessId(h, &pid)
		shownBy[pid] = h
	}
	return 1
})

// Opening the program again shows the window that is already there. After
// Quit, or after the service dropped it, it opens a new one. What starts the
// program without the user shows no window, neither the first nor a second time.
func TestOpenAgain(t *testing.T) {
	if os.Getenv("WINREI_TEST_WINDOW") != "1" {
		t.Skip("set WINREI_TEST_WINDOW=1 to show a real window for a moment")
	}
	id := "WinRei test " + strconv.Itoa(os.Getpid())
	start := func(args ...string) (*exec.Cmd, io.WriteCloser) {
		t.Helper()
		cmd := exec.Command(os.Args[0], append([]string{"--instance-child", id}, args...)...)
		in, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		return cmd, in
	}
	wait := func(cmd *exec.Cmd, visible bool) windows.HWND {
		t.Helper()
		for until := time.Now().Add(10 * time.Second); time.Now().Before(until); time.Sleep(20 * time.Millisecond) {
			shownBy = map[uint32]windows.HWND{}
			windows.EnumWindows(listShown, nil)
			if h := shownBy[uint32(cmd.Process.Pid)]; (h != 0) == visible {
				return h
			}
		}
		t.Fatal("window visible is not", visible)
		return 0
	}
	first, quit := start()
	defer first.Process.Kill()
	h := wait(first, true)
	const wmClose = 0x10
	windows.NewLazySystemDLL("user32.dll").NewProc("PostMessageW").Call(uintptr(h), wmClose, 0, 0)
	wait(first, false)

	again := func(args ...string) {
		t.Helper()
		second, in := start(args...)
		defer in.Close()
		if err := second.Wait(); err != nil {
			t.Fatal("second start", err)
		}
	}
	hidden := func(cmd *exec.Cmd) {
		t.Helper()
		for until := time.Now().Add(time.Second); time.Now().Before(until); time.Sleep(20 * time.Millisecond) {
			wait(cmd, false)
		}
	}
	again(TrayOnly)
	hidden(first)
	again()
	wait(first, true)

	quit.Close()
	if err := first.Wait(); err != nil {
		t.Fatal("quit", err)
	}
	third, quit := start()
	defer third.Process.Kill()
	wait(third, true)
	quit.Write([]byte{1})
	if third.Wait(); third.ProcessState.ExitCode() != lostExit {
		t.Fatal("dead window kept", third.ProcessState)
	}
	fourth, quit := start(TrayOnly)
	defer fourth.Process.Kill()
	hidden(fourth)
	again()
	wait(fourth, true)
	quit.Close()
	if err := fourth.Wait(); err != nil {
		t.Fatal("quit again", err)
	}
}
