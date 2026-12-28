package process

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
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
	if !result.State.Success() || result.Stdout.Truncated || !result.Stderr.Truncated {
		t.Fatalf("state %v, truncation stdout=%t stderr=%t", result.State, result.Stdout.Truncated, result.Stderr.Truncated)
	}
	if !bytes.Equal(result.Stdout.Bytes, make([]byte, excerptLimit)) ||
		!bytes.Equal(result.Stderr.Bytes, bytes.Repeat([]byte{0xfe}, excerptLimit)) {
		t.Fatal("incorrect raw output")
	}
}

func TestRunInheritedPipe(t *testing.T) {
	result, err := run(t.TempDir(), probePath(t), "-test.run=^TestProbe$", "--", "inherit")
	if result == nil || result.State.ExitCode() != 7 || err == nil || result.Stdout.Err == nil || result.Stderr.Err != nil {
		t.Fatalf("expected exit 7 with incomplete stdout, result %+v, error %v", result, err)
	}
}

func TestRunNoLaunch(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "script.cmd"), []byte("@echo unexpected"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, dir, program string }{
		{"relative directory", ".", probePath(t)},
		{"missing directory", filepath.Join(dir, "missing"), probePath(t)},
		{"missing executable", dir, ".\\missing.exe"},
		{"batch script", dir, ".\\script.cmd"},
		{"batch script alias", dir, ".\\script.cmd."},
		{"empty executable", dir, ""},
		{"drive relative", dir, "C:probe.exe"},
		{"root relative", dir, "\\probe.exe"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := run(tc.dir, tc.program)
			if result != nil || err == nil {
				t.Fatalf("expected no launch, result %+v, error %v", result, err)
			}
		})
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
