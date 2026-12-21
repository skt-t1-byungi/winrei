package setup

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows/registry"
)

func TestPerUserInstall(t *testing.T) {
	// Exercise real registry semantics without touching the login Run key.
	s := Setup{filepath.Join(t.TempDir(), "한글 설치"), "Software\\WinRei-test-" + rand.Text()}
	defer registry.DeleteKey(registry.CURRENT_USER, s.runKey)
	key, _, err := registry.CreateKey(registry.CURRENT_USER, s.runKey, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	defer key.Close()
	src := filepath.Join(t.TempDir(), "test.exe")
	if binary := os.Getenv("WINREI_TEST_INSTALLER"); binary != "" {
		src = binary
	} else if err = os.WriteFile(src, []byte("synthetic"), 0600); err != nil {
		t.Fatal(err)
	}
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
