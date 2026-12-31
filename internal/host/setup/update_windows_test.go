package setup

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"golang.org/x/sys/windows"
)

// updateControls fails chosen calls and can stand in for a power loss.
type updateControls struct {
	fakeControls
	before func(step string) error
	alive  *bool
}

func (f updateControls) Running() (bool, error) { return *f.alive, nil }

func (f updateControls) Start(context.Context) error {
	*f.log = append(*f.log, "start")
	err := f.before("start")
	*f.alive = err == nil
	return err
}

func (f updateControls) Stop(context.Context) error {
	*f.log = append(*f.log, "stop")
	err := f.before("stop")
	if err == nil {
		*f.alive = false
	}
	return err
}

type updateFixture struct {
	in        installer
	dir       string
	source    string
	old, next service.Installation
	log       []string
	alive     bool
	before    func(string) error
}

func newUpdateFixture(t *testing.T) *updateFixture {
	t.Helper()
	f := &updateFixture{dir: filepath.Join(t.TempDir(), "WinRei"), before: func(string) error { return nil }}
	first, old := syntheticImage(t, "first image")
	source, next := syntheticImage(t, "second image")
	path := filepath.Join(f.dir, "WinReiHost.exe")
	f.source, f.old, f.next = source, service.Installation{Path: path, Digest: old}, service.Installation{Path: path, Digest: next}
	f.in = syntheticInstaller(t, f.dir, func(service.Installation) controls {
		return updateControls{fakeControls{log: &f.log, dir: f.dir}, func(s string) error { return f.before(s) }, &f.alive}
	})
	f.in.run = func(context.Context, string) (int, error) {
		f.log = append(f.log, "firewall")
		return 0, nil
	}
	if err := f.in.install(t.Context(), syntheticPlan(f.dir, old), first); err != nil {
		t.Fatal(err)
	}
	f.log = nil
	return f
}

// state reports which version is installed and fails if the program and the
// receipt disagree.
func (f *updateFixture) state(t *testing.T) service.Installation {
	t.Helper()
	have, err := digest(f.old.Path)
	if err != nil {
		t.Fatal(err)
	}
	m, err := loadMachine(filepath.Join(f.dir, "Machine"))
	if err != nil || m.Digest != have {
		t.Fatal("receipt does not match the program", err)
	}
	return service.Installation{Path: f.old.Path, Digest: have}
}

func (f *updateFixture) ledger(t *testing.T) []byte {
	t.Helper()
	var all bytes.Buffer
	for _, name := range []string{selectionFile, filepath.Join("Ledger", "access.dat"), filepath.Join("Ledger", "access.lock"), filepath.Join("Ledger", "records.lock")} {
		b, err := os.ReadFile(filepath.Join(f.dir, "Machine", name))
		if err != nil {
			t.Fatal(err)
		}
		all.Write(b)
	}
	return all.Bytes()
}

func security(t *testing.T, name string) string {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(name, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	return sd.String()
}

func leftovers(t *testing.T, dir string) (names []string) {
	t.Helper()
	for _, d := range []string{dir, filepath.Join(dir, "Machine")} {
		entries, err := os.ReadDir(d)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), incoming) || strings.HasSuffix(e.Name(), previous) || strings.Contains(e.Name(), aside[0]) {
				names = append(names, e.Name())
			}
		}
	}
	return names
}

func TestUpdate(t *testing.T) {
	broken := errors.New("synthetic")
	for _, mode := range []string{"ok", "stop", "start", "restart", "source", "same", "changed", "running"} {
		t.Run(mode, func(t *testing.T) {
			f := newUpdateFixture(t)
			kept := f.ledger(t)
			receipt := filepath.Join(f.dir, "Machine", stageReceipt)
			image, record := security(t, f.old.Path), security(t, receipt)
			want, log := f.old, []string{"stop", "start"}
			var outcome error
			starts := 0
			switch mode {
			case "ok":
				want = f.next
			case "stop":
				// Someone changed the service, so it was never stopped.
				f.before = func(string) error { return broken }
				outcome, log = ErrKept, []string{"stop"}
			case "start":
				f.before = func(s string) error {
					if s == "start" {
						if starts++; starts == 1 {
							return broken
						}
					}
					return nil
				}
				outcome, log = ErrRestored, []string{"stop", "start", "stop", "start"}
			case "restart":
				f.before = func(s string) error {
					if s == "start" {
						return broken
					}
					return nil
				}
				outcome, log = ErrHalfway, []string{"stop", "start", "stop", "start"}
			case "source":
				f.next.Digest[0]++
				outcome, log = ErrChanged, nil
			case "same":
				f.next = f.old
				outcome, log = ErrCurrent, nil
			case "changed":
				if err := os.WriteFile(f.old.Path, []byte("someone else"), 0600); err != nil {
					t.Fatal(err)
				}
				outcome, log = ErrChanged, nil
			case "running":
				// A closing program shares its image for deletion only.
				h, err := windows.CreateFile(windows.StringToUTF16Ptr(f.old.Path), windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, 0, 0)
				if err != nil {
					t.Fatal(err)
				}
				defer windows.CloseHandle(h)
				want = f.next
			}
			err := f.in.update(t.Context(), f.old, f.next, f.source)
			if outcome == nil && err != nil || !errors.Is(err, outcome) || outcome != nil && outcome != ErrCurrent && stepOf(err) == 0 {
				t.Fatal(err)
			}
			if !slices.Equal(f.log, log) || f.alive != (mode != "restart") {
				t.Fatal(f.log, f.alive)
			}
			if !bytes.Equal(kept, f.ledger(t)) {
				t.Fatal("the update touched the ledger or the selection")
			}
			if mode == "changed" {
				if b, _ := os.ReadFile(f.old.Path); string(b) != "someone else" {
					t.Fatal("replaced an unknown program")
				}
				return
			}
			if got := f.state(t); got != want {
				t.Fatal("wrong version")
			}
			if security(t, f.old.Path) != image || security(t, receipt) != record {
				t.Fatal("permissions differ from a new installation")
			}
			// A failed way back keeps the program that gave way for the next try.
			if left := leftovers(t, f.dir); len(left) != 0 && mode != "running" && mode != "restart" {
				t.Fatal("left", left)
			}
		})
	}
}

// TestHeldImage is a program, not a test, when hold starts it.
func TestHeldImage(t *testing.T) {
	if os.Getenv("WINREI_TEST_HOLD") == "1" {
		io.Copy(io.Discard, os.Stdin)
	}
}

// hold runs the program at path until release, like a service that has
// reported its end but still has its image mapped.
func hold(t *testing.T, path string) (release func()) {
	t.Helper()
	cmd := exec.Command(path, "-test.run=^TestHeldImage$")
	cmd.Env = append(os.Environ(), "WINREI_TEST_HOLD=1")
	in, err := cmd.StdinPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		t.Fatal(err)
	}
	release = sync.OnceFunc(func() { in.Close(); cmd.Wait() })
	t.Cleanup(release)
	return release
}

// runnable replaces the new version with a program that Windows can run.
func (f *updateFixture) runnable(t *testing.T) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	f.source = exe
	if f.next.Digest, err = digest(exe); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateRestoresOverHeldImage(t *testing.T) {
	f := newUpdateFixture(t)
	f.runnable(t)
	starts := 0
	f.before = func(s string) error {
		if s == "start" {
			if starts++; starts == 1 {
				hold(t, f.old.Path)
				return service.ErrStart
			}
		}
		return nil
	}
	if err := f.in.update(t.Context(), f.old, f.next, f.source); !errors.Is(err, ErrRestored) || errors.Is(err, ErrHalfway) {
		t.Fatal(err)
	}
	if f.state(t) != f.old || starts != 2 || !f.alive {
		t.Fatal("previous version is not back", starts)
	}
}

// Whatever a failed update leaves, the same command, with a program that now
// works or still fails, ends with one complete version and a running service.
func TestUpdateRepeatedAfterHalfway(t *testing.T) {
	for _, stuck := range []string{"stop", "receipt", "aside", "copy", "start"} {
		for _, then := range []string{"works", "fails"} {
			t.Run(stuck+"/"+then, func(t *testing.T) {
				t.Parallel()
				f := newUpdateFixture(t)
				f.runnable(t)
				receipt := filepath.Join(f.dir, "Machine", stageReceipt)
				release := func() {}
				// block refuses to share name, like another program using it.
				block := func(name string) {
					h, err := windows.CreateFile(windows.StringToUTF16Ptr(name), windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, 0, 0)
					if err != nil {
						t.Fatal(err)
					}
					release = sync.OnceFunc(func() { windows.CloseHandle(h) })
					t.Cleanup(release)
				}
				var starts, stops int
				f.before = func(s string) error {
					if s == "start" {
						if starts++; starts > 1 && stuck != "start" {
							t.Error("started too early")
						}
						hold(t, f.old.Path)
						return service.ErrStart
					}
					if stops++; stops == 2 {
						switch stuck {
						case "stop":
							return errors.New("synthetic")
						case "receipt":
							block(receipt)
						case "aside":
							block(f.old.Path)
						case "copy":
							block(f.old.Path + previous)
						}
					}
					return nil
				}
				if stuck == "start" {
					f.runnableOld(t)
				}
				if err := f.in.update(t.Context(), f.old, f.next, f.source); !errors.Is(err, ErrHalfway) {
					t.Fatal(err)
				}
				release()
				if f.alive {
					t.Fatal("claimed a running service")
				}
				recorded, err := readRecord(filepath.Join(f.dir, "Machine"), stageReceipt)
				if err != nil {
					t.Fatal(err)
				}
				now := service.Installation{Path: f.old.Path, Digest: [32]byte(recorded)}
				if _, e := os.Lstat(now.Path); !errors.Is(e, os.ErrNotExist) {
					if err := checkInstalledImage(now); err != nil {
						t.Fatal("unable to remove after interrupted rollback", err)
					}
				}
				f.before = func(s string) error {
					if s == "start" && then == "fails" {
						if have, err := digest(f.old.Path); err != nil || have == f.next.Digest {
							return errors.Join(service.ErrStart, err)
						}
					}
					return nil
				}
				err = f.in.update(t.Context(), now, f.next, f.source)
				want := f.next
				if then == "fails" {
					want = f.old
					if !errors.Is(err, ErrRestored) {
						t.Fatal(err)
					}
				} else if err != nil && !errors.Is(err, ErrCurrent) {
					t.Fatal(err)
				}
				if f.state(t) != want || !f.alive {
					t.Fatal("wrong version or no service", err)
				}
			})
		}
	}
}

// runnableOld makes the installed version runnable too, with its own digest.
func (f *updateFixture) runnableOld(t *testing.T) {
	t.Helper()
	b, err := os.ReadFile(f.source)
	if err != nil {
		t.Fatal(err)
	}
	b = append(b, 0) // Windows ignores data after the last section
	if err = os.WriteFile(f.old.Path, b, 0600); err != nil {
		t.Fatal(err)
	}
	if f.old.Digest, err = digest(f.old.Path); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(f.dir, "Machine", stageReceipt), f.old.Digest[:], 0600); err != nil {
		t.Fatal(err)
	}
}

// The installed version may simply be stopped, as after a restart.
func TestUpdateToInstalledVersion(t *testing.T) {
	for _, mode := range []string{"running", "stopped", "broken"} {
		t.Run(mode, func(t *testing.T) {
			f := newUpdateFixture(t)
			f.alive = mode == "running"
			want, log := ErrCurrent, []string{"start"}
			switch mode {
			case "running":
				log = nil
			case "broken":
				f.before = func(string) error { return service.ErrStart }
				want = ErrIdle
			}
			if err := f.in.update(t.Context(), f.old, f.old, f.source); !errors.Is(err, want) || !slices.Equal(f.log, log) {
				t.Fatal(err, f.log)
			}
			if f.state(t) != f.old || f.alive != (mode != "broken") {
				t.Fatal("wrong state")
			}
		})
	}
}

// Power can go at any step. The same command, a later one or removal must
// be able to continue from what is on disk.
func TestUpdateInterrupted(t *testing.T) {
	for _, step := range []string{"prepared", "moved", "placed", "recorded"} {
		for _, then := range []string{"again", "restore", "remove"} {
			t.Run(step+"/"+then, func(t *testing.T) {
				f := newUpdateFixture(t)
				machine := filepath.Join(f.dir, "Machine")
				receipt := filepath.Join(machine, stageReceipt)
				sid, err := f.in.identity()
				if err != nil {
					t.Fatal(err)
				}
				err = errors.Join(deploy(f.source, service.Installation{Path: f.old.Path + incoming, Digest: f.next.Digest}, imageFileACL(f.in.owner)),
					writeRecord(machine, stageReceipt+incoming, f.next.Digest[:], recordACL(f.in.owner, sid)))
				at := slices.Index([]string{"prepared", "moved", "placed", "recorded"}, step)
				for i, move := range [][2]string{{f.old.Path, f.old.Path + previous}, {f.old.Path + incoming, f.old.Path}, {receipt + incoming, receipt}} {
					if i < at {
						err = errors.Join(err, replace(t.Context(), move[0], move[1]))
					}
				}
				if err != nil {
					t.Fatal(err)
				}
				digest, err := readRecord(machine, stageReceipt)
				if err != nil {
					t.Fatal(err)
				}
				recorded := service.Installation{Path: f.old.Path, Digest: [32]byte(digest)}
				switch then {
				case "again":
					err := f.in.update(t.Context(), recorded, f.next, f.source)
					if step == "recorded" && !errors.Is(err, ErrCurrent) || step != "recorded" && err != nil {
						t.Fatal(err)
					}
					if f.state(t) != f.next {
						t.Fatal("not updated")
					}
				case "restore":
					if step == "recorded" {
						// The new receipt was committed, but the machine lost
						// power before SCM confirmed the first launch.
						f.alive = false
					}
					fail := true
					f.before = func(s string) error {
						if s == "start" && fail {
							fail = false
							return errors.New("synthetic")
						}
						return nil
					}
					if err := f.in.update(t.Context(), recorded, f.next, f.source); !errors.Is(err, ErrRestored) {
						t.Fatal(err)
					}
					if f.state(t) != f.old || !f.alive {
						t.Fatal("not restored")
					}
				case "remove":
					if step != "moved" {
						if err := checkInstalledImage(recorded); err != nil {
							t.Fatal("removal preflight", err)
						}
					}
					if step == "placed" {
						// A scanner may deny reads but still allow deletion.
						h, err := windows.CreateFile(windows.StringToUTF16Ptr(receipt+incoming), windows.GENERIC_READ, windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, 0, 0)
						if err != nil {
							t.Fatal(err)
						}
						err = f.in.update(t.Context(), recorded, f.next, f.source+".missing")
						windows.CloseHandle(h)
						if !errors.Is(err, service.ErrPreserved) || checkInstalledImage(recorded) != nil {
							t.Fatal("discarded unreadable evidence", err)
						}
						for range 2 {
							if err := f.in.update(t.Context(), recorded, f.next, f.source+".missing"); err == nil {
								t.Fatal("expected update failure")
							}
							if err := checkInstalledImage(recorded); err != nil {
								t.Fatal("lost evidence on a failed update retry", err)
							}
						}
						f.in.retire = func(string) error { return errors.New("queue unavailable") }
						if err := f.in.remove(t.Context(), recorded); !errors.Is(err, ErrLeftover) {
							t.Fatal("expected failed retirement", err)
						}
						if err := checkInstalledImage(recorded); err != nil {
							t.Fatal("lost evidence for retry", err)
						}
						f.in.retire = func(string) error { return nil }
					}
					if err := f.in.remove(t.Context(), recorded); err != nil {
						t.Fatal(err)
					}
					if _, err := os.Lstat(f.dir); !errors.Is(err, os.ErrNotExist) {
						t.Fatal("files stay", err)
					}
				}
			})
		}
	}
}

func TestUpdateLock(t *testing.T) {
	f := newUpdateFixture(t)
	root, _ := machinePaths(f.old.Path)
	first, err := lockUpdate(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { first.Close() })
	if second, err := lockUpdate(root); !errors.Is(err, ErrUpdating) {
		if second != nil {
			second.Close()
		}
		t.Fatal("second update was not refused", err)
	}
	// The service must still be able to read selection.dat during restart.
	if f.state(t) != f.old {
		t.Fatal("selection or receipt changed")
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	next, err := lockUpdate(root)
	if err != nil {
		t.Fatal("lock survived close", err)
	}
	next.Close()
}
