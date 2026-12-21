//go:build unix

package workspace

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"testing"
)

func allowanceSetup(t *testing.T) (Options, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	return Options{Root: t.TempDir(), MacID: "pair-1", DeviceID: "a"}, filepath.Join(dir, "WinRei")
}

func TestRemember(t *testing.T) {
	opts, base := allowanceSetup(t)
	write(t, opts.Root, ".env", "synthetic")
	id, err := ID(opts)
	if err != nil {
		t.Fatal(err)
	}
	check := func(o Options, want ...Grant) {
		t.Helper()
		got, err := Remembered(t.Context(), o)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("got %v err %v, want %v", got, err, want)
		}
	}
	check(opts)
	if _, err := os.Stat(base); !os.IsNotExist(err) {
		t.Fatal("read created settings")
	}
	for range 2 {
		if err := Remember(t.Context(), opts, ".env", true); err != nil {
			t.Fatal(err)
		}
	}
	check(opts, Grant{id, ".env"})
	fi, err := os.Lstat(filepath.Join(base, "allowances", id, marker(id, ".env")))
	if err != nil || fi.Size() != 0 || fi.Mode().Perm() != 0600 {
		t.Fatal("expected empty private marker", err)
	}
	other := opts
	other.DeviceID = "b"
	check(other)
	other = opts
	other.MacID = "pair-2"
	check(other)
	other = opts
	other.Root = t.TempDir()
	write(t, other.Root, ".env", "test")
	check(other)
	other = opts
	other.Exclude = []string{".env"}
	check(other)
	write(t, opts.Root, ".env", "-----BEGIN "+"PRIVATE KEY-----")
	check(opts)
	if err := os.Remove(filepath.Join(opts.Root, ".env")); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := Remember(t.Context(), opts, ".env", false); err != nil {
			t.Fatal(err)
		}
	}
	write(t, opts.Root, ".env", "test")
	check(opts)
}

func TestRejectBroadAllowances(t *testing.T) {
	opts, base := allowanceSetup(t)
	for _, name := range []string{".env", ".ssh/.env", "excluded/.env", "id_rsa", "private.key", "normal", "ignored.env"} {
		write(t, opts.Root, name, "data")
	}
	write(t, opts.Root, ".gitignore", "ignored.env\n")
	cmd := exec.Command("git", "init", "-q", opts.Root)
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	write(t, opts.Root, ".env-key", "-----BEGIN "+"PRIVATE KEY-----")
	write(t, opts.Root, "winrei.yaml", "exclude: [excluded]")
	if err := os.Symlink(".env", filepath.Join(opts.Root, ".env-link")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"", "*", "[.]env", "../.env", "/.env", "a\\b", ".ssh/.env", "excluded/.env", "id_rsa", "private.key", ".env-key", ".env-link", "normal", "ignored.env", ".git/config"} {
		if err := Remember(t.Context(), opts, name, true); err == nil {
			t.Errorf("allowed %q", name)
		}
	}
	noID := opts
	noID.DeviceID = ""
	if err := Remember(t.Context(), noID, ".env", true); err == nil {
		t.Fatal("unscoped grant")
	}
	if err := os.MkdirAll(filepath.Dir(base), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), base); err != nil {
		t.Fatal(err)
	}
	if err := Remember(t.Context(), opts, ".env", true); err == nil {
		t.Fatal("followed linked store")
	}
}

func TestConcurrentAllowances(t *testing.T) {
	opts, _ := allowanceSetup(t)
	paths := []string{".env", ".env.dev", ".env.test", "nested/.env"}
	for _, p := range paths {
		write(t, opts.Root, p, "test")
	}
	var group sync.WaitGroup
	for _, p := range paths {
		group.Go(func() {
			if err := Remember(t.Context(), opts, p, true); err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()
	if got, err := Remembered(t.Context(), opts); err != nil || len(got) != len(paths) {
		t.Fatalf("lost concurrent grant: %v %v", got, err)
	}
}

func TestRememberCancelled(t *testing.T) {
	opts, _ := allowanceSetup(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := Remember(ctx, opts, ".env", true); err != context.Canceled {
		t.Fatal(err)
	}
	if _, err := Remembered(ctx, opts); err != context.Canceled {
		t.Fatal(err)
	}
}
