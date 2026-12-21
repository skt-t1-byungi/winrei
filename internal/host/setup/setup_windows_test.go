package setup

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows/registry"
)

func isolatedInstall(t *testing.T) (Setup, registry.Key, string) {
	t.Helper()
	// Exercise real registry semantics without touching the login Run key.
	s := Setup{filepath.Join(t.TempDir(), "한글 설치"), "Software\\WinRei-test-" + rand.Text()}
	key, existed, err := registry.CreateKey(registry.CURRENT_USER, s.runKey, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	if existed {
		key.Close()
		t.Fatal("test registry key collision")
	}
	t.Cleanup(func() {
		key.Close()
		if err := registry.DeleteKey(registry.CURRENT_USER, s.runKey); err != nil {
			t.Error(err)
		}
	})
	src := filepath.Join(t.TempDir(), "test.exe")
	if binary := os.Getenv("WINREI_TEST_INSTALLER"); binary != "" {
		src = binary
	} else if err = os.WriteFile(src, []byte("synthetic"), 0600); err != nil {
		t.Fatal(err)
	}
	return s, key, src
}

func TestPerUserInstall(t *testing.T) {
	s, key, src := isolatedInstall(t)
	var err error
	if err = key.SetStringValue(value, "unrelated"); err != nil || s.Install(src, "ko") == nil {
		t.Fatal("replaced sign-in entry")
	}
	if err = key.DeleteValue(value); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err = s.Install(src, "ko"); err != nil {
			t.Fatal(err)
		}
		if ok, language, e := s.Status(); !ok || language != "ko" || e != nil {
			t.Fatal("status", e)
		}
	}
	if got, _, err := key.GetStringValue(value); err != nil || got != s.command() {
		t.Fatal("startup registration")
	}
	if key.DeleteValue(value) != nil {
		t.Fatal("remove test registration")
	}
	if ok, _, e := s.Status(); ok || e == nil {
		t.Fatal("missing registration hidden")
	}
	if err = s.Install(src, "ko"); err != nil {
		t.Fatal("registration repair", err)
	}
	locked, e := os.Open(s.exe())
	if e != nil {
		t.Fatal(e)
	}
	if s.Uninstall() == nil {
		t.Error("removed busy app")
	}
	locked.Close()
	if ok, _, e := s.Status(); !ok || e != nil {
		t.Fatal("lost registration after failed removal")
	}
	if state, e := s.Policy().Snapshot(); e != nil || state.Paused {
		t.Fatal("changed policy after failed removal")
	}
	if s.Language("unsupported") == nil || s.Language("") != nil {
		t.Fatal("language validation or Windows default failed")
	}
	if _, lang, err := s.Status(); err != nil || lang != "" {
		t.Fatal("Windows default did not persist")
	}
	if s.Language("en") != nil || os.Remove(s.exe()) != nil || s.Install(src, "ko") != nil {
		t.Fatal("repair")
	}
	if ok, lang, e := s.Status(); !ok || lang != "en" || e != nil {
		t.Fatal("language lost")
	}
	if os.WriteFile(s.exe(), []byte("edited"), 0600) != nil || s.Uninstall() == nil || s.Install(src, "ko") == nil {
		t.Fatal("overwrote edited app")
	}
	if os.Remove(s.exe()) != nil || s.Install(src, "ko") != nil {
		t.Fatal("repair failed")
	}
	if key.SetStringValue(value, "edited") != nil || s.Uninstall() == nil {
		t.Fatal("deleted changed registration")
	}
	if got, _, err := key.GetStringValue(value); err != nil || got != "edited" {
		t.Fatal("registration changed")
	}
	other := filepath.Join(s.Dir, "keep")
	if os.WriteFile(other, []byte("user"), 0600) != nil || key.SetStringValue(value, s.command()) != nil {
		t.Fatal("setup")
	}
	if err = s.Uninstall(); err != nil {
		t.Fatal(err)
	}
	if _, e := os.Stat(s.exe()); !os.IsNotExist(e) {
		t.Fatal("app remains")
	}
	if b, err := os.ReadFile(other); err != nil || string(b) != "user" {
		t.Fatal("unrelated file lost")
	}
	if _, _, err := key.GetStringValue(value); err != registry.ErrNotExist {
		t.Fatal("owned registration remains")
	}
	if err = s.Install(src, "en"); err != nil {
		t.Fatal(err)
	}
	if state, e := s.Policy().Snapshot(); e != nil || !state.Paused {
		t.Fatal("reinstall resumed access")
	}
}

func TestRemovalRecovery(t *testing.T) {
	s, key, src := isolatedInstall(t)
	if err := s.Install(src, "en"); err != nil {
		t.Fatal(err)
	}
	before, err := s.Policy().Snapshot()
	if err != nil {
		t.Fatal(err)
	}

	// Fail policy persistence after the ownership checks. Both the installed
	// executable and its registration must survive.
	policy, err := os.Open(filepath.Join(s.Policy().Dir, "access.dat"))
	if err != nil {
		t.Fatal(err)
	}
	err = s.Uninstall()
	policy.Close()
	if err == nil {
		t.Fatal("removed without pausing")
	}
	if ok, _, err := s.Status(); !ok || err != nil {
		t.Fatal("partial removal", err)
	}
	if state, err := s.Policy().Snapshot(); err != nil || state.Device != before.Device || state.Paused {
		t.Fatal("changed policy on failed pause")
	}

	// Interrupt only final receipt cleanup. A repair must preserve both
	// identity and pause, and a second interrupted cleanup must be retryable.
	interrupt := func() {
		t.Helper()
		receipt, err := os.Open(s.receipt())
		if err != nil {
			t.Fatal(err)
		}
		err = s.Uninstall()
		receipt.Close()
		if err == nil {
			t.Fatal("expected receipt cleanup failure")
		}
		if _, err := os.Lstat(s.exe()); !os.IsNotExist(err) {
			t.Fatal("image remains", err)
		}
		if _, _, err := key.GetStringValue(value); err != registry.ErrNotExist {
			t.Fatal("registration remains")
		}
	}
	interrupt()
	if err := s.Install(src, "ko"); err != nil {
		t.Fatal(err)
	}
	if ok, lang, err := s.Status(); !ok || err != nil || lang != "en" {
		t.Fatal("failed repair", err)
	}
	if state, err := s.Policy().Snapshot(); err != nil || state.Device != before.Device || !state.Paused {
		t.Fatal("repair reset policy")
	}
	interrupt()
	for range 2 {
		if err := s.Uninstall(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPreserveModifiedEntries(t *testing.T) {
	s, key, src := isolatedInstall(t)
	if err := s.Install(src, "ko"); err != nil {
		t.Fatal(err)
	}
	if err := key.SetExpandStringValue(value, s.command()); err != nil {
		t.Fatal(err)
	}
	if s.Install(src, "en") == nil || s.Uninstall() == nil {
		t.Fatal("accepted a different registry type")
	}
	if got, typ, err := key.GetStringValue(value); err != nil || typ != registry.EXPAND_SZ || got != s.command() {
		t.Fatal("registration changed")
	}
	if err := key.SetStringValue(value, s.command()); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(s.exe(), 0400); err != nil {
		t.Fatal(err)
	}
	if s.Uninstall() == nil {
		t.Fatal("removed read-only file")
	}
	if fi, err := os.Stat(s.exe()); err != nil || fi.Mode().Perm()&0200 != 0 {
		t.Fatal("read-only flag cleared")
	}
	if err := os.Chmod(s.exe(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(s.exe(), filepath.Join(s.Dir, "keep.exe")); err != nil {
		t.Fatal(err)
	}
	if s.Uninstall() == nil {
		t.Fatal("removed linked image")
	}
	if ok, _, err := s.Status(); !ok || err != nil {
		t.Fatal("lost registration", err)
	}
}

func TestInspectDoesNotClaimDirectory(t *testing.T) {
	s := Setup{Dir: t.TempDir()}
	if ok, _, err := s.Status(); ok || err != nil {
		t.Fatal("status", err)
	}
	if err := s.Uninstall(); err != nil {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(s.Dir); err != nil || len(entries) != 0 {
		t.Fatal("created setup files while probing")
	}
}

func TestRepairRequiresReceiptAndOriginalBuild(t *testing.T) {
	s, k, src := isolatedInstall(t)
	if _, ok := s.Repairable(src); ok || s.Repair(src) == nil {
		t.Fatal("repair installed fresh copy")
	}
	if s.Install(src, "ko") != nil || k.DeleteValue(value) != nil {
		t.Fatal("setup")
	}
	if lang, ok := s.Repairable(src); !ok || lang != "ko" {
		t.Fatal("missing registration not repairable")
	}
	if k.SetStringValue(value, "other") != nil {
		t.Fatal("fixture")
	}
	if _, ok := s.Repairable(src); ok || s.Repair(src) == nil {
		t.Fatal("unrelated registration")
	}
	if k.DeleteValue(value) != nil || s.Repair(src) != nil {
		t.Fatal("registration repair")
	}
	if _, ok := s.Repairable(src); ok {
		t.Fatal("offered redundant repair")
	}
	if err := os.Remove(s.exe()); err != nil {
		t.Fatal(err)
	}
	wrong := filepath.Join(t.TempDir(), "other.exe")
	if err := os.WriteFile(wrong, []byte("other"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Repairable(wrong); ok || s.Repair(wrong) == nil {
		t.Fatal("different build")
	}
	if _, ok := s.Repairable(src); !ok || s.Repair(src) != nil {
		t.Fatal("binary repair")
	}
	if ok, lang, e := s.Status(); !ok || lang != "ko" || e != nil {
		t.Fatal("settings lost")
	}
}

func TestRemovalPreservesImageStream(t *testing.T) {
	s, key, src := isolatedInstall(t)
	if err := s.Install(src, "ko"); err != nil {
		t.Fatal(err)
	}
	stream := s.exe() + ":review"
	if err := os.WriteFile(stream, []byte("private note"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.Uninstall(); err != ErrConflict {
		t.Errorf("uninstall with additional stream returned %v", err)
	}
	if got, err := os.ReadFile(stream); err != nil || string(got) != "private note" {
		t.Fatal("lost user's alternate data stream", err)
	}
	if ok, err := s.registration(key); !ok || err != nil {
		t.Fatal("lost registration", err)
	}
	if state, err := s.Policy().Snapshot(); err != nil || state.Paused {
		t.Fatal("changed policy")
	}
	if err := os.Remove(stream); err != nil {
		t.Fatal(err)
	}
	if err := s.Uninstall(); err != nil {
		t.Fatal("uninstall after cleanup", err)
	}
}
