package setup

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"golang.org/x/sys/windows/registry"
)

// Use a real mapped Windows image. Only the registry location, service,
// firewall and restart queue are isolated from the machine.
func TestRemoveRunningImage(t *testing.T) {
	for _, mode := range []string{"ok", "schedule-failure", "registration-changed", "changed-image", "move-blocked"} {
		t.Run(mode, func(t *testing.T) {
			f := newUpdateFixture(t)
			f.runnable(t)
			f.runnableOld(t)
			parent := filepath.Dir(f.dir)
			workspace := filepath.Join(parent, "work.txt")
			if err := os.WriteFile(workspace, []byte("keep"), 0600); err != nil {
				t.Fatal(err)
			}
			release := hold(t, f.old.Path)
			var queued string
			var blocked *os.File
			if mode == "move-blocked" {
				var err error
				blocked, err = os.Open(f.old.Path)
				if err != nil {
					t.Fatal(err)
				}
				defer blocked.Close()
			}
			f.in.retire = func(path string) error {
				if filepath.Dir(path) != parent || !strings.HasPrefix(filepath.Base(path), "WinRei-") || filepath.Ext(path) != ".tmp" {
					t.Fatal("unsafe restart target")
				}
				if info, err := os.Stat(path); err != nil || info.Size() != 0 {
					t.Fatal("restart path was not reserved", err)
				}
				if got, err := digest(f.old.Path); err != nil || got != f.old.Digest {
					t.Fatal("moved before scheduling", err)
				}
				if mode == "schedule-failure" {
					return errors.New("restart queue unavailable")
				}
				if mode == "registration-changed" {
					if err := openApps(t, f.in.apps).SetStringValue("DisplayName", "edited"); err != nil {
						t.Fatal(err)
					}
				}
				queued = path
				return nil
			}
			if mode == "changed-image" {
				changed := f.old
				changed.Digest[0]++
				if err := f.in.removeProgram(t.Context(), changed); !errors.Is(err, service.ErrPreserved) || queued != "" {
					t.Fatal("moved changed image", err)
				}
				return
			}
			err := f.in.remove(t.Context(), f.old)
			if mode != "ok" {
				if !errors.Is(err, ErrLeftover) {
					t.Fatal("did not report remaining files", err)
				}
				if got, e := digest(f.old.Path); e != nil || got != f.old.Digest {
					t.Fatal("no retry target", e)
				}
				if _, e := installation(filepath.Join(f.dir, "Machine"), func() (bool, error) { return false, nil }); e != nil {
					t.Fatal("no retry receipt", e)
				}
				if blocked != nil {
					blocked.Close()
				}
				key := openApps(t, f.in.apps)
				if ok, e := registration(key, "UninstallString", "\""+f.old.Path+"\" --machine-remove"); e != nil || !ok {
					t.Fatal("no retry command", e)
				}
				if mode == "registration-changed" {
					if s, _, e := key.GetStringValue("DisplayName"); s != "edited" || e != nil {
						t.Fatal("edited field lost", e)
					}
					return
				}
				f.in.retire = func(path string) error { queued = path; return nil }
				err = f.in.remove(t.Context(), f.old)
			}
			if err != nil || queued == "" {
				t.Fatal(err)
			}
			if _, e := os.Stat(f.dir); !errors.Is(e, os.ErrNotExist) {
				t.Fatal("installation remained", e)
			}
			if k, e := registry.OpenKey(f.in.apps.root, f.in.apps.path, registry.READ); !errors.Is(e, registry.ErrNotExist) {
				k.Close()
				t.Fatal("stale entry", e)
			}
			if got, err := digest(queued); err != nil || got != f.old.Digest {
				t.Fatal("retired the wrong file", err)
			}
			// Reinstall before the simulated restart.
			if e := os.Mkdir(f.dir, 0700); e != nil {
				t.Fatal(e)
			}
			if e := os.WriteFile(f.old.Path, []byte("new"), 0600); e != nil {
				t.Fatal(e)
			}
			release()
			if e := discard(t.Context(), queued); e != nil {
				t.Fatal(e)
			}
			for path, want := range map[string]string{f.old.Path: "new", workspace: "keep"} {
				if got, e := os.ReadFile(path); e != nil || string(got) != want {
					t.Fatal("lost file", e)
				}
			}
		})
	}
}

func TestConfirmRemoval(t *testing.T) {
	for _, before := range []Activity{ActivityIdle, ActivityUnknown, ActivityBusy} {
		for _, after := range []Activity{ActivityIdle, ActivityUnknown, ActivityBusy} {
			for _, yes := range []bool{true, false} {
				n := 0
				asked := false
				err := confirmRemoval("dir", func() Activity {
					n++
					if n == 1 {
						return before
					}
					return after
				}, func(dir string, a Activity) bool {
					if asked || dir != "dir" || a != before {
						t.Fatal("wrong confirmation")
					}
					asked = true
					return yes
				})
				allowed := yes && before != ActivityBusy && after != ActivityBusy && !(before == ActivityIdle && after == ActivityUnknown)
				if (err == nil) != allowed || asked != (before != ActivityBusy) || (asked && !yes && (!errors.Is(err, ErrDeclined) || n != 1)) {
					t.Fatal(before, after, yes, n, err)
				}
			}
		}
	}
}

func TestInstalledImageAdditionalData(t *testing.T) {
	f := newUpdateFixture(t)
	path := f.old.Path + ":notes"
	if err := os.WriteFile(path, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(checkInstalledImage(f.old), service.ErrPreserved) {
		t.Fatal("accepted additional data")
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "keep" {
		t.Fatal("changed file", err)
	}
}

// Neither a backup alone nor a pending receipt alone proves that a changed
// program belongs to an interrupted update.
func TestRemovalNeedsBothImages(t *testing.T) {
	for _, mismatch := range []string{"backup", "pending"} {
		t.Run(mismatch, func(t *testing.T) {
			f := newUpdateFixture(t)
			_, receipt := machinePaths(f.old.Path)
			if err := os.Rename(f.old.Path, f.old.Path+previous); err != nil {
				t.Fatal(err)
			}
			if err := deploy(f.source, f.next, imageFileACL(f.in.owner)); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(receipt+incoming, f.next.Digest[:], 0600); err != nil {
				t.Fatal(err)
			}
			path := f.old.Path + previous
			if mismatch == "pending" {
				path = receipt + incoming
			}
			if err := os.WriteFile(path, []byte("changed"), 0600); err != nil {
				t.Fatal(err)
			}
			if !errors.Is(checkInstalledImage(f.old), service.ErrPreserved) {
				t.Fatal("accepted changed " + mismatch)
			}
		})
	}
}

// Older rollback code consumed the pending receipt before trying to move
// the newer EXE aside. Only an external setup may recover that exact state.
func TestLegacyRollbackRemoval(t *testing.T) {
	for _, mode := range []string{"legacy", "failed-retry", "edited", "collision", "bad-backup", "new-install", "pending", "extra-stream"} {
		t.Run(mode, func(t *testing.T) {
			f := newUpdateFixture(t)
			root, receipt := machinePaths(f.old.Path)
			a := f.in.apps
			if mode != "new-install" {
				if err := errors.Join(registry.DeleteKey(a.root, a.path), os.Remove(filepath.Join(root, appsReceipt))); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Rename(f.old.Path, f.old.Path+previous); err != nil {
				t.Fatal(err)
			}
			if err := deploy(f.source, f.next, imageFileACL(f.in.owner)); err != nil {
				t.Fatal(err)
			}
			if mode == "failed-retry" {
				// A legacy rollback left the old receipt and backup but no
				// record of the replacement. Retry with a third version.
				src, hash := syntheticImage(t, "third version")
				held, err := os.Open(f.old.Path) // withhold delete sharing
				if err != nil {
					t.Fatal(err)
				}
				err = f.in.update(t.Context(), f.old, service.Installation{Path: f.old.Path, Digest: hash}, src)
				held.Close()
				if !errors.Is(err, ErrHalfway) {
					t.Fatal("expected a blocked retry", err)
				}
				have, e := readRecord(root, stageReceipt+incoming)
				if e != nil || len(have) != len(hash) || [32]byte(have) != hash {
					t.Fatal("missing retry receipt", e)
				}
			}
			special := map[string]string{"bad-backup": f.old.Path + previous, "pending": receipt + incoming, "extra-stream": f.old.Path + ":notes"}
			if path := special[mode]; path != "" {
				if err := os.WriteFile(path, []byte("keep"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if !errors.Is(checkInstalledImage(f.old), service.ErrPreserved) {
				t.Fatal("unverified self-removal")
			}
			if mode == "edited" {
				if err := os.WriteFile(f.old.Path, []byte("user change"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			before, err := digest(f.old.Path)
			if err != nil {
				t.Fatal(err)
			}
			dest, err := removalBackup(f.old, true)
			if mode == "bad-backup" || mode == "new-install" || mode == "pending" || mode == "extra-stream" {
				if !errors.Is(err, service.ErrPreserved) {
					t.Fatal("unverified removal", err)
				}
				return
			}
			if err != nil {
				t.Fatal("legacy uninstall blocked", err)
			}
			if filepath.Dir(dest) != filepath.Dir(f.dir) || filepath.Ext(dest) != ".bak" {
				t.Fatal("unsafe backup")
			}
			f.in.keepImage = dest
			if mode == "collision" {
				if err := os.WriteFile(dest, []byte("mine"), 0600); err != nil {
					t.Fatal(err)
				}
				if err := f.in.remove(t.Context(), f.old); !errors.Is(err, ErrLeftover) {
					t.Fatal("overwrote backup", err)
				}
				if b, e := os.ReadFile(dest); e != nil || string(b) != "mine" {
					t.Fatal("lost other file", e)
				}
				if got, e := digest(f.old.Path); e != nil || got != before {
					t.Fatal("lost image", e)
				}
				return
			}
			if err := f.in.remove(t.Context(), f.old); err != nil {
				t.Fatal(err)
			}
			if got, e := digest(dest); e != nil || got != before {
				t.Fatal("lost unverified file", e)
			}
			if _, err := os.Lstat(f.dir); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("files remain", err)
			}
		})
	}
}
