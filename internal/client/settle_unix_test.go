//go:build unix

package client

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"github.com/skt-t1-byungi/winrei/internal/workspace/workspacetest"
)

// A program can save a file while the undo copies the version before it. The
// copy waits for a reader here, so the save always happens at that moment.
func TestSavedDuringTheUndo(t *testing.T) {
	c, _, r := everyConflict(t)
	h := c.Registry.(*reviewHost)
	t.Setenv("TMPDIR", t.TempDir())
	saved := make(chan error, 1)
	h.event = func(op string) {
		if op != "commit" {
			return
		}
		h.refuse = true
		i := slices.IndexFunc(r.Conflicts, func(f workspace.Conflict) bool { return f.Path == "pc 삭제.txt" })
		old, err := filepath.Glob(filepath.Join(os.TempDir(), "winrei-settle-*", "old", strconv.Itoa(i)))
		if err != nil || len(old) != 1 {
			t.Error("no copy of the old version", old, err)
			return
		}
		if err := errors.Join(os.Remove(old[0]), syscall.Mkfifo(old[0], 0600)); err != nil {
			t.Error(err)
			return
		}
		go func() {
			f, err := os.OpenFile(old[0], os.O_WRONLY, 0) // returns once the undo reads it
			if err == nil {
				err = errors.Join(os.WriteFile(filepath.Join(c.Root, "pc 삭제.txt"), []byte("saved by the program"), 0600), f.Close())
			}
			saved <- err
		}()
	}
	if err := c.Settle(t.Context(), r.RequestID, []Side{KeepPC, KeepPC, KeepPC, KeepPC, KeepMac, KeepPC}); !errors.Is(err, ErrNotApplied) {
		t.Fatal(err)
	}
	select {
	case err := <-saved:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the undo did not read the old version")
	}
	workspacetest.Check(t, c.Root, "pc 삭제.txt", "saved by the program")
}
