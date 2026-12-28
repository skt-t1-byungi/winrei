package process

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
	"unsafe"

	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"golang.org/x/sys/windows"
)

// innerJob moves this process into a job that lets children leave.
func innerJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		return 0, err
	}
	return job, windows.AssignProcessToJobObject(job, windows.CurrentProcess())
}

func inside(process windows.Handle, job windows.Handle) (in bool, err error) {
	var result int32
	if ok, _, e := windows.NewLazySystemDLL("kernel32.dll").NewProc("IsProcessInJob").Call(uintptr(process), uintptr(job), uintptr(unsafe.Pointer(&result))); ok == 0 {
		return false, e
	}
	return result != 0, nil
}

func TestBreakawayChild(t *testing.T) {
	if len(os.Args) != 5 || os.Args[2] != "--" {
		return
	}
	mode, dir := os.Args[3], os.Args[4]
	if mode == "left" {
		// Wait until the test has looked at this process.
		if os.WriteFile(filepath.Join(dir, "pid.tmp"), []byte(strconv.Itoa(os.Getpid())), 0600) != nil || os.Rename(filepath.Join(dir, "pid.tmp"), filepath.Join(dir, "pid")) != nil {
			os.Exit(90)
		}
		for range 500 {
			if _, err := os.Stat(filepath.Join(dir, "release")); err == nil {
				os.Exit(0)
			}
			time.Sleep(20 * time.Millisecond)
		}
		os.Exit(91)
	}
	var job windows.Handle
	var err error
	if mode != "direct" {
		if job, err = innerJob(); err != nil {
			fmt.Print(err)
			os.Exit(92)
		}
	}
	err = service.StartOutsideJob(os.Args[0], "-test.run=^TestBreakawayChild$", "--", "left", dir)
	switch {
	case errors.Is(err, windows.ERROR_ACCESS_DENIED):
		os.Exit(5)
	case err != nil:
		fmt.Print(err)
		os.Exit(93)
	}
	if mode == "allowed" {
		h := started(t, dir)
		stayed := within(t, h, job)
		os.WriteFile(filepath.Join(dir, "release"), nil, 0600)
		windows.WaitForSingleObject(h, 5000)
		if stayed || !within(t, windows.CurrentProcess(), job) {
			os.Exit(94)
		}
	}
	os.Exit(0)
}

// A command from a Mac can't leave its job, not even through a job of its
// own that would allow it. So the program it starts still sees a job.
func TestCommandCannotLeaveJob(t *testing.T) {
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Run("direct", func(t *testing.T) {
		dir := t.TempDir()
		c, err := Start(dir, path, false, nil, "-test.run=^TestBreakawayChild$", "--", "direct", dir)
		if err != nil {
			t.Fatal(err)
		}
		out, err := c.Wait()
		if err != nil || out.State.ExitCode() != 5 {
			t.Fatal("not refused", out.State.ExitCode(), string(out.Stdout.Bytes), err)
		}
		if err := c.WaitFamily(nil); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("nested", func(t *testing.T) {
		dir := t.TempDir()
		c, err := Start(dir, path, false, nil, "-test.run=^TestBreakawayChild$", "--", "nested", dir)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			os.WriteFile(filepath.Join(dir, "release"), nil, 0600)
			c.WaitFamily(nil)
		}()
		if out, err := c.Wait(); err != nil || out.State.ExitCode() != 0 {
			t.Fatal("inner job", out.State.ExitCode(), string(out.Stdout.Bytes), err)
		}
		if h := started(t, dir); !within(t, h, windows.Handle(c.family)) {
			t.Fatal("left the command job")
		}
	})
	// The same call does leave a job that allows it.
	t.Run("allowed", func(t *testing.T) {
		if out, err := exec.Command(path, "-test.run=^TestBreakawayChild$", "--", "allowed", t.TempDir()).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	})
}

func started(t *testing.T, dir string) windows.Handle {
	t.Helper()
	for until := time.Now().Add(5 * time.Second); time.Now().Before(until); time.Sleep(10 * time.Millisecond) {
		b, err := os.ReadFile(filepath.Join(dir, "pid"))
		if err != nil {
			continue
		}
		id, err := strconv.ParseUint(string(b), 10, 32)
		if err != nil {
			t.Fatal(err)
		}
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, uint32(id))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { windows.CloseHandle(h) })
		return h
	}
	t.Fatal("child not started")
	return 0
}

func within(t *testing.T, process, job windows.Handle) bool {
	t.Helper()
	in, err := inside(process, job)
	if err != nil {
		t.Fatal(err)
	}
	return in
}
