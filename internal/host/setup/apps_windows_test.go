package setup

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"golang.org/x/sys/windows/registry"
)

func openApps(t *testing.T, a appsEntry) registry.Key {
	t.Helper()
	if a.root != registry.CURRENT_USER {
		t.Fatal("not an isolated key")
	}
	key, err := registry.OpenKey(a.root, a.path, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { key.Close() })
	return key
}

func TestInstalledApps(t *testing.T) {
	f := newUpdateFixture(t)
	a := f.in.apps
	t.Run("values", func(t *testing.T) {
		key := openApps(t, a)
		for name, want := range map[string]string{
			"DisplayName": "WinRei Host", "Publisher": "WinRei", "DisplayVersion": displayVersion,
			"InstallLocation": f.dir, "DisplayIcon": f.old.Path,
			"UninstallString": `"` + filepath.Join(f.dir, "WinReiHost.exe") + `" --machine-remove`,
		} {
			if ok, err := registration(key, name, want); !ok || err != nil {
				t.Error(name, err)
			}
		}
		for _, name := range []string{"NoModify", "NoRepair"} {
			if n, typ, err := key.GetIntegerValue(name); n != 1 || typ != registry.DWORD || err != nil {
				t.Error(name, err)
			}
		}
	})
	if err := f.in.remove(t.Context(), f.old); err != nil {
		t.Fatal(err)
	}
	if k, err := registry.OpenKey(a.root, a.path, registry.READ); !errors.Is(err, registry.ErrNotExist) {
		k.Close()
		t.Fatal("Installed apps entry survived removal", err)
	}
}

func TestAppsUpgrade(t *testing.T) {
	for _, mode := range []string{"legacy", "short-write", "new-version", "preview", "interrupted", "repair"} {
		t.Run(mode, func(t *testing.T) {
			f := newUpdateFixture(t)
			a := f.in.apps
			machine, _ := machinePaths(f.old.Path)
			var err error
			switch mode {
			case "legacy", "short-write":
				err = errors.Join(registry.DeleteKey(a.root, a.path), os.Remove(filepath.Join(machine, appsReceipt)))
				if mode == "short-write" {
					err = errors.Join(err, os.WriteFile(filepath.Join(machine, appsReceipt+incoming), nil, 0600))
				}
			case "new-version", "preview":
				key := openApps(t, a)
				id, e := readRecord(machine, appsReceipt)
				marker := appsMarker(string(id), "0.0.0-alpha.1", f.old)
				if mode == "preview" {
					marker = string(id) + " 0.0.0-alpha.1"
				}
				err = errors.Join(e, key.SetStringValue(appsOwner, marker), key.SetStringValue("DisplayVersion", "0.0.0-alpha.1"))
			case "interrupted":
				key := openApps(t, a)
				err = errors.Join(key.DeleteValue("DisplayVersion"), key.DeleteValue("UninstallString"))
			case "repair":
				err = registry.DeleteKey(a.root, a.path)
				f.next = f.old
			}
			if err != nil {
				t.Fatal(err)
			}
			err = f.in.upgrade(t.Context(), f.old, f.next, f.source, synthetic().Account)
			if mode == "repair" && !errors.Is(err, ErrCurrent) || mode != "repair" && err != nil {
				t.Fatal(err)
			}
			key := openApps(t, a)
			if ok, err := registration(key, "UninstallString", `"`+f.old.Path+`" --machine-remove`); err != nil || !ok {
				t.Fatal("removal command missing", err)
			}
			if ok, err := registration(key, "DisplayVersion", displayVersion); err != nil || !ok {
				t.Fatal("stale version", err)
			}
		})
	}
}

func TestAppsPreserveConflicts(t *testing.T) {
	for _, mode := range []string{"unowned", "foreign", "command", "type", "version", "flag", "extra", "subkey"} {
		t.Run(mode, func(t *testing.T) {
			f := newUpdateFixture(t)
			a := f.in.apps
			key := openApps(t, a)
			var err error
			switch mode {
			case "unowned":
				err = os.Remove(filepath.Join(f.dir, "Machine", appsReceipt))
			case "foreign":
				err = key.SetStringValue(appsOwner, "another installation")
			case "command":
				err = key.SetStringValue("UninstallString", "something else")
			case "type":
				err = key.SetExpandStringValue("UninstallString", `"`+f.old.Path+`" --machine-remove`)
			case "version":
				err = key.SetStringValue("DisplayVersion", "edited")
			case "flag":
				err = key.SetQWordValue("NoRepair", 1)
			case "extra":
				err = key.SetStringValue("note", "mine")
			case "subkey":
				k, _, e := registry.CreateKey(key, "mine", registry.READ)
				if e != nil {
					t.Fatal(e)
				}
				k.Close()
				t.Cleanup(func() { registry.DeleteKey(key, "mine") })
			}
			if err != nil {
				t.Fatal(err)
			}
			err = f.in.upgrade(t.Context(), f.old, f.next, f.source, synthetic().Account)
			if !errors.Is(err, service.ErrPreserved) || len(f.log) != 0 || f.state(t) != f.old {
				t.Fatal("upgrade changed a conflicting installation", err, f.log)
			}
			if err := a.remove(f.old.Path); !errors.Is(err, service.ErrPreserved) {
				t.Fatal("removed a conflicting entry", err)
			}
			openApps(t, a)
		})
	}
}

func TestAppsInterruptedKeyCreation(t *testing.T) {
	for _, mode := range []string{"resume", "remove", "public-empty"} {
		t.Run(mode, func(t *testing.T) {
			f := newUpdateFixture(t)
			a := f.in.apps
			dir, _ := machinePaths(f.old.Path)
			id, err := appsID(dir)
			if err != nil || id == "" {
				t.Fatal("missing installation ID", err)
			}
			if err = registry.DeleteKey(a.root, a.path); err != nil {
				t.Fatal(err)
			}
			path := a.path + "-" + id
			if mode == "public-empty" {
				path = a.path
			}
			key, _, err := registry.CreateKey(a.root, path, registry.WRITE)
			if err != nil {
				t.Fatal(err)
			}
			key.Close()
			defer registry.DeleteKey(a.root, path)
			switch mode {
			case "public-empty":
				if !errors.Is(a.register(f.old, f.in.owner), service.ErrPreserved) || !errors.Is(a.remove(f.old.Path), service.ErrPreserved) {
					t.Fatal("adopted empty public key")
				}
				openApps(t, a)
				return
			case "resume":
				if err := a.register(f.old, f.in.owner); err != nil {
					t.Fatal(err)
				}
				openApps(t, a)
			case "remove":
				if err := a.remove(f.old.Path); err != nil {
					t.Fatal(err)
				}
			}
			if key, err := registry.OpenKey(a.root, path, registry.READ); !errors.Is(err, registry.ErrNotExist) {
				key.Close()
				t.Fatal("staging key still present", err)
			}
		})
	}
}

// Best-effort cleanup may leave a mapped backup even after a completed
// upgrade. It must never downgrade a confirmed installation on a later start.
func TestResumeWithStaleBackup(t *testing.T) {
	f := newUpdateFixture(t)
	a := f.in.apps
	machine, _ := machinePaths(f.old.Path)
	if err := errors.Join(registry.DeleteKey(a.root, a.path), os.Remove(filepath.Join(machine, appsReceipt))); err != nil {
		t.Fatal(err)
	}
	legacy, err := os.ReadFile(f.old.Path)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.in.upgrade(t.Context(), f.old, f.next, f.source, synthetic().Account); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.old.Path+previous, legacy, 0600); err != nil {
		t.Fatal(err)
	}
	f.alive = false
	starts := 0
	f.before = func(op string) error {
		if op == "start" {
			starts++
			if starts == 1 {
				return service.ErrStart
			}
		}
		return nil
	}
	err = f.in.upgrade(t.Context(), f.next, f.next, f.source, synthetic().Account)
	if !errors.Is(err, ErrIdle) || f.state(t) != f.next || starts != 1 {
		t.Fatal("reverted an already published version", err)
	}
	if ok, err := registration(openApps(t, a), "UninstallString", `"`+f.next.Path+`" --machine-remove`); err != nil || !ok {
		t.Fatal("lost removal command", err)
	}
}
