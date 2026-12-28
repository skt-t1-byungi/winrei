package setup

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"golang.org/x/sys/windows/registry"
)

func loginKey(t *testing.T, l loginEntry) registry.Key {
	t.Helper()
	if l.root != registry.CURRENT_USER {
		t.Fatal("not an isolated key")
	}
	key, err := registry.OpenKey(l.root, l.path, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { key.Close() })
	return key
}

func TestLoginOwnership(t *testing.T) {
	f := newUpdateFixture(t)
	key := loginKey(t, f.in.login)
	want := loginCommand(f.old.Path, synthetic().Account)
	if ok, err := registration(key, loginValue, want); !ok || err != nil {
		t.Fatal("missing registration", err)
	}
	if err := key.SetStringValue(loginValue, "user edit"); err != nil {
		t.Fatal(err)
	}
	err := f.in.upgrade(t.Context(), f.old, f.next, f.source, synthetic().Account)
	if !errors.Is(err, ErrLoginConflict) || !errors.Is(err, service.ErrPreserved) || len(f.log) != 0 || f.state(t) != f.old {
		t.Fatal("changed installation", err, f.log)
	}
	if err := key.SetExpandStringValue(loginValue, want); err != nil {
		t.Fatal(err)
	}
	if err := f.in.login.check(f.old.Path, synthetic().Account); !errors.Is(err, ErrLoginConflict) {
		t.Fatal("accepted a different registry type", err)
	}
	if err := key.SetStringValue(loginValue, "user edit"); err != nil {
		t.Fatal("changed installation", err, f.log)
	}
	if err := f.in.remove(t.Context(), f.old); !errors.Is(err, service.ErrPreserved) {
		t.Fatal("modified startup entry not reported", err)
	}
	if v, _, err := key.GetStringValue(loginValue); err != nil || v != "user edit" {
		t.Fatal("overwrote user edit", err)
	}
	if err := key.SetStringValue(loginValue, want); err != nil {
		t.Fatal(err)
	}
	if err := f.in.remove(t.Context(), f.old); err != nil {
		t.Fatal(err)
	}
	if _, _, err := key.GetStringValue(loginValue); !errors.Is(err, registry.ErrNotExist) {
		t.Fatal("owned registration survived", err)
	}
}

func TestLegacyLoginMigration(t *testing.T) {
	for _, mode := range []string{"ok", "failed-start", "unowned", "interrupted", "repair"} {
		t.Run(mode, func(t *testing.T) {
			f := newUpdateFixture(t)
			key := loginKey(t, f.in.login)
			kept := f.ledger(t)
			dir, _ := machinePaths(f.old.Path)
			account := synthetic().Account
			want := loginCommand(f.old.Path, account)
			if mode != "unowned" {
				if err := key.DeleteValue(loginValue); err != nil {
					t.Fatal(err)
				}
			}
			if mode != "interrupted" && mode != "repair" {
				if err := os.Remove(filepath.Join(dir, loginReceipt)); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "failed-start" {
				f.before = func(step string) error {
					if step == "start" {
						f.before = func(string) error { return nil }
						return errors.New("new service failed")
					}
					return nil
				}
			}
			if mode == "repair" {
				f.next = f.old
			}
			err := f.in.upgrade(t.Context(), f.old, f.next, f.source, account)
			if !bytes.Equal(kept, f.ledger(t)) {
				t.Fatal("changed the account, pairing or pause ledger")
			}
			has, e := registration(key, loginValue, want)
			if e != nil {
				t.Fatal(e)
			}
			switch mode {
			case "unowned":
				if !errors.Is(err, service.ErrPreserved) || !has || len(f.log) != 0 {
					t.Fatal("adopted matching foreign entry", err, f.log)
				}
			case "failed-start":
				if !errors.Is(err, ErrRestored) || has || f.state(t) != f.old || slices.Contains(f.log, "automatic") {
					t.Fatal("changed legacy startup on rollback", err, f.log)
				}
			default:
				if mode == "repair" && !errors.Is(err, ErrCurrent) || mode != "repair" && err != nil ||
					!has || f.state(t) != f.next || !slices.Contains(f.log, "automatic") {
					t.Fatal("migration", err, f.log)
				}
			}
		})
	}
}
