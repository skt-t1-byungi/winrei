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
	"time"
)

const (
	excerptLimit = 64 << 10 // bytes per stream
	drainTimeout = 2 * time.Second
)

// Output is a raw prefix, potentially sensitive and not necessarily UTF-8.
// Err means capture failed, even if the process returned an exit code.
type Output struct {
	Bytes     []byte
	Truncated bool
	Err       error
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
	if !filepath.IsAbs(dir) {
		return nil, errors.New("working directory must be absolute")
	}
	path, err := executable(dir, program)
	if err != nil {
		return nil, fmt.Errorf("resolve executable: %w", err)
	}
	cmd := exec.Command(path, args...)
	cmd.Dir = dir

	// Own the pipes so a nonzero exit cannot mask a capture failure in Cmd.Wait.
	out, outW, err := os.Pipe()
	if err != nil {
		return nil, fmt.Errorf("create stdout pipe: %w", err)
	}
	defer out.Close()
	errOut, errW, err := os.Pipe()
	if err != nil {
		outW.Close()
		return nil, fmt.Errorf("create stderr pipe: %w", err)
	}
	defer errOut.Close()
	cmd.Stdout, cmd.Stderr = outW, errW
	start := time.Now()
	err = cmd.Start()
	outW.Close()
	errW.Close()
	if err != nil {
		return nil, fmt.Errorf("start process: %w", err)
	}

	stdout, stderr := capture(out), capture(errOut)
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

func capture(pipe *os.File) <-chan Output {
	done := make(chan Output, 1)
	go func() {
		data, err := io.ReadAll(io.LimitReader(pipe, excerptLimit+1))
		truncated := len(data) > excerptLimit
		if truncated {
			data = data[:excerptLimit]
			// Continue consuming so even a very noisy child can exit.
			if err == nil {
				_, err = io.Copy(io.Discard, pipe)
			}
		}
		done <- Output{Bytes: data, Truncated: truncated, Err: err}
	}()
	return done
}
