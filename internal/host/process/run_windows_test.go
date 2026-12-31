package process

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"testing/iotest"
	"time"
)

// Run the test binary itself as a native probe. No shell parses the arguments.
func TestProbe(t *testing.T) {
	if len(os.Args) < 4 || os.Args[2] != "--" {
		return
	}
	switch os.Args[3] {
	case "ok":
		os.Exit(0)
	case "raw":
		os.Stdout.Write([]byte{0, 0xfe})
		os.Exit(0)
	case "failure":
		f, err := os.OpenFile("launches", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
		if err != nil {
			panic(err)
		}
		fmt.Fprintln(f, "started")
		f.Close()
		fmt.Printf("%q", os.Args[4:])
		fmt.Fprint(os.Stderr, "실패")
		os.Exit(7)
	case "servers":
		fmt.Printf("%q %q", os.Getenv("MSBUILDDISABLENODEREUSE"), os.Getenv("UseSharedCompilation"))
		os.Exit(0)
	case "large":
		os.Stderr.Write(bytes.Repeat([]byte{0xfe}, 8*excerptLimit))
		os.Stdout.Write(bytes.Repeat([]byte{0}, excerptLimit))
		os.Exit(0)
	case "inherit":
		child := exec.Command(os.Args[0], "-test.run=^TestProbe$", "--", "hold")
		child.Stdout = os.Stdout
		if err := child.Start(); err != nil {
			panic(err)
		}
		os.Exit(7)
	case "hold":
		// Exit promptly when the Host closes its read handle.
		deadline := time.Now().Add(2 * drainTimeout)
		for time.Now().Before(deadline) {
			if _, err := os.Stdout.WriteString("."); err != nil {
				os.Exit(0)
			}
			time.Sleep(20 * time.Millisecond)
		}
		os.Exit(98)
	default:
		os.Exit(99)
	}
}

func probePath(t *testing.T) string {
	t.Helper()
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// run waits for one command and everything it started. A nil result means no
// launch.
func run(dir, program string, args ...string) (*Result, error) {
	child, err := Start(dir, program, false, nil, args...)
	if err != nil {
		return nil, err
	}
	result, err := child.Wait()
	return result, errors.Join(err, child.WaitFamily(nil))
}

func TestRunFailureOnce(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "한글 작업 공간")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	probe, err := os.ReadFile(probePath(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "실행 파일.exe"), probe, 0700); err != nil {
		t.Fatal(err)
	}
	args := []string{"한글 경로\\끝\\", "", "a\"b", "a\\\"b", "&|<>%PATH%", "a\tb"}
	probeArgs := append([]string{"-test.run=^TestProbe$", "--", "failure"}, args...)
	result, err := run(dir, ".\\실행 파일.exe", probeArgs...)
	if err != nil {
		t.Fatal(err)
	}
	if result.State.ExitCode() != 7 || result.Elapsed <= 0 {
		t.Fatalf("state %v, elapsed %v", result.State, result.Elapsed)
	}
	if string(result.Stdout.Bytes) != fmt.Sprintf("%q", args) || string(result.Stderr.Bytes) != "실패" {
		t.Fatalf("stdout %q, stderr %q", result.Stdout.Bytes, result.Stderr.Bytes)
	}
	launches, err := os.ReadFile(filepath.Join(dir, "launches"))
	if err != nil || string(launches) != "started\n" {
		t.Fatalf("launches %q, error %v", launches, err)
	}
}

func TestRunLargeOutput(t *testing.T) {
	result, err := run(t.TempDir(), probePath(t), "-test.run=^TestProbe$", "--", "large")
	if err != nil {
		t.Fatal(err)
	}
	if !result.State.Success() || len(result.Stdout.End) != 0 || len(result.Stderr.End) != excerptLimit {
		t.Fatalf("state %v, end stdout=%d stderr=%d", result.State, len(result.Stdout.End), len(result.Stderr.End))
	}
	if !bytes.Equal(result.Stdout.Bytes, make([]byte, excerptLimit)) ||
		!bytes.Equal(result.Stderr.Bytes, bytes.Repeat([]byte{0xfe}, excerptLimit)) {
		t.Fatal("incorrect raw output")
	}
}

func TestCaptureKeepsBothEnds(t *testing.T) {
	const limit = 100
	whole := make([]byte, 1000)
	for i := range whole {
		whole[i] = byte(i % 251)
	}
	for n := range len(whole) + 1 {
		for _, wrap := range []func(io.Reader) io.Reader{iotest.OneByteReader, iotest.HalfReader, func(r io.Reader) io.Reader { return r }} {
			out := <-capture(wrap(bytes.NewReader(whole[:n])), limit)
			cut := min(n, limit)
			if out.Err != nil || !bytes.Equal(out.Bytes, whole[:cut]) || !bytes.Equal(out.End, whole[max(cut, n-limit):n]) {
				t.Fatal(n, len(out.Bytes), len(out.End), out.Err)
			}
		}
	}
	k := keeper{limit: limit}
	for range 10 * limit {
		k.Write(whole[:7])
		if len(k.start) > limit || len(k.end) > 2*limit {
			t.Fatal("unbounded", len(k.start), len(k.end))
		}
	}
}

func TestRunInheritedPipe(t *testing.T) {
	result, err := run(t.TempDir(), probePath(t), "-test.run=^TestProbe$", "--", "inherit")
	if result == nil || result.State.ExitCode() != 7 || err == nil || result.Stdout.Err == nil || result.Stderr.Err != nil {
		t.Fatalf("expected exit 7 with incomplete stdout, result %+v, error %v", result, err)
	}
}

func TestRunNoLaunch(t *testing.T) {
	dir, tools := t.TempDir(), t.TempDir()
	for _, path := range []string{filepath.Join(dir, "script.cmd"), filepath.Join(tools, "winrei-tool.cmd"), filepath.Join(tools, "winrei-old.BAT")} {
		if err := os.WriteFile(path, []byte("@echo off\r\necho unexpected > \"%~dp0ran\"\r\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "text.exe"), []byte("not a program"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", tools+";"+os.Getenv("PATH"))
	t.Setenv("PATHEXT", ".COM;.EXE;.BAT;.CMD")
	for _, tc := range []struct {
		name, dir, program string
		want               error // nil for any other refusal
	}{
		{"relative directory", ".", probePath(t), nil},
		{"missing directory", filepath.Join(dir, "missing"), probePath(t), nil},
		{"missing executable", dir, ".\\missing.exe", ErrNotFound},
		{"missing without extension", dir, ".\\missing", ErrNotFound},
		{"missing on PATH", dir, "winrei-missing", ErrNotFound},
		{"missing batch script", dir, "winrei-missing.cmd", ErrNotFound},
		{"batch script", dir, ".\\script.cmd", ErrBatch},
		{"batch script alias", dir, ".\\script.cmd.", ErrBatch},
		{"batch script by extension list", dir, ".\\script", ErrBatch},
		{"batch script on PATH", dir, "winrei-tool", ErrBatch},
		{"named batch script on PATH", dir, "winrei-tool.cmd", ErrBatch},
		{"older batch script on PATH", dir, "winrei-old", ErrBatch},
		{"not a program", dir, ".\\text.exe", nil},
		{"empty executable", dir, "", nil},
		{"drive relative", dir, "C:probe.exe", nil},
		{"root relative", dir, "\\probe.exe", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := run(tc.dir, tc.program)
			if result != nil || err == nil {
				t.Fatalf("expected no launch, result %+v, error %v", result, err)
			}
			for _, reason := range []error{ErrBatch, ErrNotFound} {
				if errors.Is(err, reason) != (reason == tc.want) {
					t.Fatal("wrong reason", err)
				}
			}
		})
	}
	for _, d := range []string{dir, tools} {
		if _, err := os.Stat(filepath.Join(d, "ran")); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("batch script ran", err)
		}
	}
}

func TestRunGoCommands(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOWORK", "off")
	version, err := run(dir, "go", "version")
	if err != nil {
		t.Fatal(err)
	}
	if !version.State.Success() || !bytes.HasPrefix(version.Stdout.Bytes, []byte("go version ")) || len(version.Stderr.Bytes) != 0 {
		t.Fatal("expected version on stdout and empty stderr")
	}

	if err := os.WriteFile(filepath.Join(dir, "broken.go"), []byte("package main\nfunc main() { missingFunction() }\n"), 0600); err != nil {
		t.Fatal(err)
	}
	build, err := run(dir, "go", "build", "broken.go")
	if err != nil {
		t.Fatal(err)
	}
	if build.State.Success() || !bytes.Contains(build.Stderr.Bytes, []byte("missingFunction")) {
		t.Fatal("expected a failed build with compiler diagnostics on stderr")
	}
}

func TestRefusedResumeNeverRuns(t *testing.T) {
	dir := t.TempDir()
	refused := errors.New("admission lost")
	calls := 0
	child, err := Start(dir, probePath(t), false, func() error {
		calls++
		return refused
	}, "-test.run=^TestProbe$", "--", "failure")
	if child != nil || !errors.Is(err, refused) || calls != 1 {
		t.Fatal("unexpected launch", child, err, calls)
	}
	if _, err := os.Stat(filepath.Join(dir, "launches")); !os.IsNotExist(err) {
		t.Fatal("suspended child ran", err)
	}
}

// A build server would outlive its command. The PC can still ask for one.
func TestBuildServersAreOff(t *testing.T) {
	names := []string{"MSBUILDDISABLENODEREUSE", "UseSharedCompilation"}
	for _, name := range names {
		t.Setenv(name, "") // restores it after the test
		os.Unsetenv(name)
	}
	check := func(want string) {
		t.Helper()
		r, err := run(t.TempDir(), probePath(t), "-test.run=^TestProbe$", "--", "servers")
		if err != nil || string(r.Stdout.Bytes) != want {
			t.Fatal("environment of the command", r, err)
		}
	}
	check(`"1" "false"`)
	t.Setenv(names[1], "true")
	check(`"1" "true"`)
}
