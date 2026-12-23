package main

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/skt-t1-byungi/winrei/internal/devices"
	"golang.org/x/sys/unix"
)

// terminal returns the keyboard side and the program side of a new terminal.
func terminal(t *testing.T) (keys, tty *os.File) {
	t.Helper()
	keys, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { keys.Close() })
	name := make([]byte, 128)
	for _, req := range []uint{unix.TIOCPTYGRANT, unix.TIOCPTYUNLK} {
		if err := unix.IoctlSetInt(int(keys.Fd()), req, 0); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, keys.Fd(), unix.TIOCPTYGNAME, uintptr(unsafe.Pointer(&name[0]))); e != 0 {
		t.Fatal(e)
	}
	tty, err = os.OpenFile(string(name[:bytes.IndexByte(name, 0)]), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tty.Close() })
	return keys, tty
}

func TestCompare(t *testing.T) {
	for i, tc := range []struct {
		early, answer string
		want          error
	}{
		{"", "yes\n", nil}, {"", " Y \n", nil}, {"", "no\n", devices.ErrCheck}, {"", "\n", devices.ErrCheck},
		{"", "\x04", devices.ErrCheck}, {"", "012345\n", devices.ErrCheck}, {"", "yes no\n", devices.ErrCheck},
		{"yes\n", "no\n", devices.ErrCheck}, {"yes", "\n", devices.ErrCheck}, {"no\n", "yes\n", nil},
	} {
		keys, tty := terminal(t)
		keys.WriteString(tc.early)
		time.Sleep(50 * time.Millisecond)
		q := devices.Request{Name: "Mac ABCD", Check: "KMR-TWX"}
		want := []string{"KMR-TWX", "Mac ABCD"}
		switch i % 4 {
		case 1:
			q.Replaces = &devices.Former{Device: devices.Device{ID: "wr-1", Alias: "Windows PC"}, Default: true, Projects: []string{"/src/demo"}}
			want = append(want, `takes the place of "Windows PC" (wr-1)`, "default PC", "/src/demo", "turn the stored one on")
		case 2:
			q.Leftover = true
			want = append(want, "cannot use its earlier key for this PC")
		case 3:
			q.Replaces, q.Leftover = &devices.Former{Device: devices.Device{ID: "wr-1", Alias: "Windows PC"}}, true
			want = append(want, "(wr-1)", "can't find it or remove its access")
		}
		done := make(chan error, 1)
		go func() { done <- compare(t.Context(), tty, q) }()
		var shown strings.Builder
		for r := bufio.NewReader(keys); !strings.HasSuffix(shown.String(), "approve there: "); {
			b, err := r.ReadByte()
			if err != nil {
				t.Fatal(err)
			}
			shown.WriteByte(b)
		}
		keys.WriteString(tc.answer)
		text := strings.ReplaceAll(shown.String(), "", "")
		if err := <-done; err != tc.want || slices.ContainsFunc(want, func(v string) bool { return !strings.Contains(text, v) }) {
			t.Errorf("%q then %q: %v", tc.early, tc.answer, err)
		}
	}
	_, tty := terminal(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := compare(ctx, tty, devices.Request{Name: "Mac ABCD", Check: "KMR-TWX"}); err != context.Canceled {
		t.Fatal(err)
	}
}

// Without a terminal nobody can compare, whatever the pipe says.
func TestPairNeedsTerminal(t *testing.T) {
	if os.Getenv("WINREI_TEST_PAIR") != "" {
		os.Exit(execute(t.Context(), []string{"pair", "--code-stdin", "127.0.0.1"}, os.Stdin, os.Stdout, os.Stderr, nil))
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestPairNeedsTerminal$")
	cmd.Env = append(os.Environ(), "WINREI_TEST_PAIR=1", "HOME="+t.TempDir())
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Stdin = strings.NewReader("012345\nyes\n")
	out, _ := cmd.CombinedOutput()
	if cmd.ProcessState.ExitCode() != 2 || !strings.Contains(string(out), "pair in a terminal") {
		t.Fatalf("%v %s", cmd.ProcessState, out)
	}
}
