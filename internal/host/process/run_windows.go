// Package process runs individual foreground commands for the Windows Host.
package process

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

const (
	excerptLimit = 64 << 10 // bytes per stream
	drainTimeout = 2 * time.Second
)

// Output is a raw prefix, potentially sensitive and not necessarily UTF-8.
// Err means capture failed, even if the process returned an exit code.
type Output struct {
	Bytes        []byte
	Truncated    bool
	Err          error
	Log          []byte // Optional longer prefix. Always consult LogTruncated and Err.
	LogTruncated bool
}

// Result is local to the Host. Only a non-nil State proves an exit code.
type Result struct {
	State          *os.ProcessState
	Elapsed        time.Duration
	Stdout, Stderr Output
}

// Run starts one authorized command in an absolute working directory under
// the caller's identity. It never adds a shell or retries. A nil result means
// no launch. After launch, wait and capture errors accompany the available
// evidence. A nonzero exit alone is a completed command, not a Run error.
func Run(dir, program string, args ...string) (*Result, error) {
	child, err := startChild(dir, program, false, false, nil, args...)
	if err != nil {
		return nil, err
	}
	return child.Wait()
}

// Child owns the original process handle until Wait. Operations on Process
// must use WithHandle or Kill to avoid targeting a recycled PID.
type Child struct {
	mu             sync.Mutex
	family         family
	cmd            *exec.Cmd
	program        string
	image, cwd     os.FileInfo
	start          time.Time
	out, errOut    *os.File
	stdout, stderr <-chan Output
}

func (c *Child) Process() *os.Process { return c.cmd.Process }

// File.Stat records the Windows file ID immediately. os.Stat can defer that
// lookup until SameFile, by which point the path may refer to another file.
func fileIdentity(path string) os.FileInfo {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	info, _ := f.Stat()
	return info
}

// MatchesLaunch checks the requested command and its current resolution.
// Arguments may change. A missing launch identity disables replacement only.
func (c *Child) MatchesLaunch(dir, program string) bool {
	if program != c.program || dir != c.cmd.Dir || c.image == nil || c.cwd == nil {
		return false
	}
	path, err := executable(dir, program)
	return err == nil && path == c.cmd.Path && os.SameFile(c.image, fileIdentity(path)) && os.SameFile(c.cwd, fileIdentity(dir))
}

// Start is the asynchronous form of Run. Its caller must arrange exactly
// one Wait followed by WaitFamily even when the initiating client disconnects.
func Start(dir, program string, retain bool, args ...string) (*Child, error) {
	return StartPinned(dir, program, retain, nil, args...)
}

// StartPinned drops the caller's verification handles after CreateProcess and
// job assignment, immediately before the suspended child can edit its inputs.
// The caller must also release the handles if setup fails before that point.
func StartPinned(dir, program string, retain bool, release func(), args ...string) (*Child, error) {
	return startChild(dir, program, retain, true, release, args...)
}

func startChild(dir, program string, retain, managed bool, release func(), args ...string) (*Child, error) {
	if !filepath.IsAbs(dir) {
		return nil, errors.New("working directory must be absolute")
	}
	path, err := executable(dir, program)
	if err != nil {
		return nil, fmt.Errorf("resolve executable: %w", err)
	}
	cmd := exec.Command(path, args...)
	cmd.Dir = dir
	if managed {
		// The worker has no console. A new one would open a terminal window,
		// which can also outlive the command. Windows of the program itself
		// are not affected.
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_SUSPENDED | windows.CREATE_NO_WINDOW}
	}

	// Own the pipes so a nonzero exit cannot mask a capture failure in Cmd.Wait.
	out, outW, err := os.Pipe()
	if err != nil {
		return nil, fmt.Errorf("create stdout pipe: %w", err)
	}
	defer func() {
		if err != nil {
			out.Close()
		}
	}()
	errOut, errW, err := os.Pipe()
	if err != nil {
		outW.Close()
		return nil, fmt.Errorf("create stderr pipe: %w", err)
	}
	defer func() {
		if err != nil {
			errOut.Close()
		}
	}()
	cmd.Stdout, cmd.Stderr = outW, errW
	start := time.Now()
	err = cmd.Start()
	outW.Close()
	errW.Close()
	if err != nil {
		return nil, fmt.Errorf("start process: %w", err)
	}

	var group family
	var image, cwd os.FileInfo
	if managed {
		// Record the targets while the new process is still suspended.
		image, cwd = fileIdentity(path), fileIdentity(dir)
		group, err = track(cmd.Process, release)
		if err != nil {
			cmd.Process.Kill()
			cmd.Wait()
			return nil, err
		}
	}
	return &Child{family: group, cmd: cmd, program: program, image: image, cwd: cwd,
		start: start, out: out, errOut: errOut, stdout: capture(out, retain), stderr: capture(errOut, retain)}, nil
}

func (c *Child) Wait() (*Result, error) {
	cmd, start, out, errOut := c.cmd, c.start, c.out, c.errOut
	defer out.Close()
	defer errOut.Close()
	stdout, stderr := c.stdout, c.stderr
	var err error
	err = cmd.Wait()
	result := &Result{State: cmd.ProcessState, Elapsed: time.Since(start)}
	if _, exited := err.(*exec.ExitError); exited {
		err = nil
	}

	// A descendant may keep a write handle open after the direct child exits.
	// Bound only the drain, never the command's lifetime.
	timer := time.AfterFunc(drainTimeout, func() {
		out.Close()
		errOut.Close()
	})
	defer timer.Stop()
	result.Stdout, result.Stderr = <-stdout, <-stderr
	return result, errors.Join(err, result.Stdout.Err, result.Stderr.Err)
}

func executable(dir, name string) (string, error) {
	if name == "" {
		return "", errors.New("missing executable name")
	}
	// Resolve explicit relative paths against the workspace, not the Host.
	if strings.ContainsAny(name, ":\\/") && !filepath.IsAbs(name) {
		if filepath.VolumeName(name) != "" || os.IsPathSeparator(name[0]) {
			return "", errors.New("ambiguous Windows executable path")
		}
		name = filepath.Join(dir, name)
	}
	path, err := exec.LookPath(name)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(path) {
		return "", errors.New("executable resolved to a relative path")
	}
	// Windows can ignore trailing dots and spaces when opening a file.
	switch strings.ToLower(filepath.Ext(strings.TrimRight(path, ". "))) {
	case ".bat", ".cmd":
		return "", errors.New("batch scripts require an explicit interpreter")
	}
	return path, nil
}

func capture(pipe *os.File, retain bool) <-chan Output {
	done := make(chan Output, 1)
	go func() {
		limit := excerptLimit
		if retain {
			limit = 4 << 20
		}
		data, err := io.ReadAll(io.LimitReader(pipe, int64(limit+1)))
		truncated := len(data) > limit
		if truncated {
			data = data[:limit]
			// Continue consuming so even a very noisy child can exit.
			if err == nil {
				_, err = io.Copy(io.Discard, pipe)
			}
		}
		o := Output{Bytes: data[:min(len(data), excerptLimit)], Truncated: len(data) > excerptLimit || truncated, Err: err}
		if retain {
			o.Log, o.LogTruncated = data, truncated
		}
		done <- o
	}()
	return done
}
