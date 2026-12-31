// Package process runs individual foreground commands for the Windows Host.
package process

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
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
	LogLimit     = 4 << 20  // the same for a retained log
	drainTimeout = 2 * time.Second
)

// Reasons for no launch. Windows refused the program for any other error.
var (
	ErrBatch    = errors.New("batch scripts require an explicit interpreter")
	ErrNotFound = errors.New("program not found")
)

// Output is raw, potentially sensitive and not necessarily UTF-8. Bytes hold
// the start of the stream and End its last bytes after that, each up to the
// same limit. Output in between is lost. Err means capture failed, even if the
// process returned an exit code.
type Output struct {
	Bytes, End []byte
	Err        error
}

// Result is local to the Host. Only a non-nil State proves an exit code.
type Result struct {
	State          *os.ProcessState
	Elapsed        time.Duration
	Stdout, Stderr Output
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

// Start launches one authorized command in an absolute working directory under
// the caller's identity. It never adds a shell or retries. A nil Child means no
// launch. The caller must arrange exactly one Wait followed by WaitFamily even
// when the initiating client disconnects.
//
// beforeResume runs after job assignment, immediately before the suspended
// child can edit its inputs. On refusal discard only that suspended child.
// The caller releases its verification handles even on early failure.
func Start(dir, program string, retain bool, beforeResume func() error, args ...string) (*Child, error) {
	if !filepath.IsAbs(dir) {
		return nil, errors.New("working directory must be absolute")
	}
	path, err := executable(dir, program)
	if err != nil {
		return nil, fmt.Errorf("resolve executable: %w", err)
	}
	cmd := exec.Command(path, args...)
	cmd.Dir, cmd.Env = dir, environment()
	// The worker has no console. A new one would open a terminal window,
	// which can also outlive the command. Windows of the program itself
	// are not affected.
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_SUSPENDED | windows.CREATE_NO_WINDOW}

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

	// Record the targets while the new process is still suspended.
	image, cwd := fileIdentity(path), fileIdentity(dir)
	group, err := track(cmd.Process, beforeResume)
	if err != nil {
		cmd.Process.Kill()
		cmd.Wait()
		return nil, err
	}
	limit := excerptLimit
	if retain {
		limit = LogLimit
	}
	return &Child{family: group, cmd: cmd, program: program, image: image, cwd: cwd,
		start: start, out: out, errOut: errOut, stdout: capture(out, limit), stderr: capture(errOut, limit)}, nil
}

// environment is that of the Host, with the build servers of .NET turned off.
// They stay after a build to speed up the next one, and here that keeps the job
// and its workspace busy. Other builds of the same account share them, so they
// must neither run in this job nor be ended with it. A value set on the PC wins.
func environment() []string {
	env := os.Environ()
	for _, v := range [][2]string{{"MSBUILDDISABLENODEREUSE", "1"}, {"UseSharedCompilation", "false"}} {
		if _, set := os.LookupEnv(v[0]); !set {
			env = append(env, v[0]+"="+v[1])
		}
	}
	return env
}

// Wait returns the direct exit. Wait and capture errors accompany the available
// evidence. A nonzero exit alone is a completed command, not an error.
func (c *Child) Wait() (*Result, error) {
	defer c.out.Close()
	defer c.errOut.Close()
	err := c.cmd.Wait()
	result := &Result{State: c.cmd.ProcessState, Elapsed: time.Since(c.start)}
	if _, exited := err.(*exec.ExitError); exited {
		err = nil
	}

	// A descendant may keep a write handle open after the direct child exits.
	// Bound only the drain, never the command's lifetime.
	timer := time.AfterFunc(drainTimeout, func() {
		c.out.Close()
		c.errOut.Close()
	})
	defer timer.Stop()
	result.Stdout, result.Stderr = <-c.stdout, <-c.stderr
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
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(path) {
		return "", errors.New("executable resolved to a relative path")
	}
	// Windows can ignore trailing dots and spaces when opening a file.
	switch strings.ToLower(filepath.Ext(strings.TrimRight(path, ". "))) {
	case ".bat", ".cmd":
		return "", ErrBatch
	}
	return path, nil
}

func capture(pipe io.Reader, limit int) <-chan Output {
	done := make(chan Output, 1)
	go func() {
		k := keeper{limit: limit}
		// Consume everything so even a very noisy child can exit.
		_, err := io.Copy(&k, pipe)
		done <- Output{Bytes: k.start, End: k.end[max(0, len(k.end)-limit):], Err: err}
	}()
	return done
}

// keeper holds the first limit bytes and at least the last limit bytes after
// them. It drops older bytes only once per limit, so that a noisy child does
// not wait for a copy on every write.
type keeper struct {
	limit      int
	start, end []byte
}

func (k *keeper) Write(p []byte) (int, error) {
	n := min(len(p), k.limit-len(k.start))
	k.start = append(k.start, p[:n]...)
	k.end = append(k.end, p[n:]...)
	if old := len(k.end) - k.limit; old >= k.limit {
		k.end = append(k.end[:0], k.end[old:]...)
	}
	return len(p), nil
}
