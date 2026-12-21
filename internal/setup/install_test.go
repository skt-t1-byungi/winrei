package setup

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInstall(t *testing.T) {
	l := layout{t.TempDir(), t.TempDir()}
	t.Setenv("PATH", filepath.Dir(l.cli()))
	write := func(name, data string) {
		t.Helper()
		if e := os.MkdirAll(filepath.Dir(name), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(name, []byte(data), 0700); e != nil {
			t.Fatal(e)
		}
	}
	write(filepath.Join(l.resources, "winrei"), "cli")
	write(filepath.Join(l.resources, "skill/SKILL.md"), "guide")
	if err := l.install(true, true, false); err != nil {
		t.Fatal(err)
	}
	if st := l.inspect(); !st.OnPath || !st.Codex || st.Claude {
		t.Fatal(st)
	}
	if e := os.Chmod(l.cli(), 0600); e != nil {
		t.Fatal(e)
	}
	if err := l.install(true, false, false); err != nil || !l.inspect().OnPath {
		t.Fatal("permission repair", err)
	}
	target, _ := os.Readlink(l.skill(".agents"))
	if e := os.Remove(filepath.Join(target, "SKILL.md")); e != nil {
		t.Fatal(e)
	}
	if err := l.install(true, true, true); err != nil {
		t.Fatal(err)
	}
	one, _ := os.Readlink(l.skill(".agents"))
	two, _ := os.Readlink(l.skill(".claude"))
	if one != two || !l.inspect().Claude || !l.inspect().Codex {
		t.Fatal("skill repair")
	}
	write(filepath.Join(l.resources, "winrei"), "upgrade")
	if err := l.install(true, false, false); err != nil {
		t.Fatal(err)
	}
	if b, e := os.ReadFile(l.cli()); e != nil || string(b) != "upgrade" {
		t.Fatal("upgrade")
	}
}
func TestPreservesConflict(t *testing.T) {
	l := layout{t.TempDir(), t.TempDir()}
	for _, path := range []string{l.cli(), l.skill(".agents"), l.skill(".claude")} {
		if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.Symlink("other", path); e != nil {
			t.Fatal(e)
		}
		if l.install(true, true, true) == nil {
			t.Fatal("accepted foreign link")
		}
		if target, _ := os.Readlink(path); target != "other" {
			t.Fatal("changed link")
		}
		os.Remove(path)
	}
}

func setupHome(t *testing.T) layout {
	t.Helper()
	l := layout{t.TempDir(), t.TempDir()}
	t.Setenv("HOME", l.home)
	t.Setenv("PATH", filepath.Dir(l.cli()))
	if err := os.Mkdir(filepath.Join(l.resources, "skill"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"winrei", "skill/SKILL.md"} {
		if err := os.WriteFile(filepath.Join(l.resources, name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return l
}

func TestComponentStates(t *testing.T) {
	l := setupHome(t)
	if s := l.inspect(); s.CLIState != Missing || s.CodexState != Missing || s.ClaudeState != Missing {
		t.Fatal(s)
	}
	if err := l.install(true, true, true); err != nil {
		t.Fatal(err)
	}
	if s := l.inspect(); s.CLIState != Installed || s.CodexState != Installed || s.ClaudeState != Installed || !s.OnPath {
		t.Fatal(s)
	}
	t.Setenv("PATH", t.TempDir())
	if s := l.inspect(); s.CLIState != Installed || s.OnPath {
		t.Fatal("PATH absence should not trigger repair", s)
	}
	if err := os.Chmod(l.cli(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(l.skill(".agents"), "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	if s := l.inspect(); s.CLIState != Repair || s.CodexState != Repair || s.ClaudeState != Repair || s.CLI || s.Codex || s.Claude {
		t.Fatal(s)
	}
	if err := l.install(true, true, false); err != nil {
		t.Fatal(err)
	}
	if s := l.inspect(); s.CLIState != Installed || s.CodexState != Installed || s.ClaudeState != Installed {
		t.Fatal(s)
	}
	for _, name := range []string{"winrei", "skill/SKILL.md"} {
		if err := os.WriteFile(filepath.Join(l.resources, name), []byte("new "+name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if s := l.inspect(); s.CLIState != Update || s.CodexState != Update || s.ClaudeState != Update || !s.CLI || !s.Codex || !s.Claude {
		t.Fatal(s)
	}
	if s, err := Inspect(); err != nil || s.CLIState != Installed || s.CodexState != Installed || s.ClaudeState != Installed {
		t.Fatal("standalone inspection", s, err)
	}
	if err := l.install(false, true, false); err != nil {
		t.Fatal(err)
	}
	if s := l.inspect(); s.CLIState != Update || s.CodexState != Installed || s.ClaudeState != Update {
		t.Fatal("replaced an unselected entry", s)
	}
}

func TestBlockedEntries(t *testing.T) {
	l := setupHome(t)
	if err := l.install(true, true, false); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(l.skill(".claude"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{l.cli(), filepath.Join(l.skill(".agents"), "SKILL.md")} {
		if err := os.WriteFile(path, []byte("local edit"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if s := l.inspect(); s.CLIState != Blocked || s.CodexState != Blocked || s.ClaudeState != Blocked {
		t.Fatal(s)
	}
	// An update must not silently unlink an edited version.
	if err := os.WriteFile(filepath.Join(l.resources, "winrei"), []byte("upgrade"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := l.install(true, false, false); err == nil {
		t.Fatal("replaced edited CLI")
	}
	if data, err := os.ReadFile(l.cli()); err != nil || string(data) != "local edit" {
		t.Fatal("lost edit", err)
	}
}

func TestCommandConflict(t *testing.T) {
	l := setupHome(t)
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "winrei"), []byte("other"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", other)
	if s := l.inspect(); s.CLIState != Blocked || s.CLI || s.OnPath {
		t.Fatal(s)
	}
	if err := l.install(true, false, false); err == nil {
		t.Fatal("ignored command shadowing")
	}
	if err := l.install(false, true, true); err != nil {
		t.Fatal("unselected CLI conflict blocked skills", err)
	}
}

func TestConcurrentInstallation(t *testing.T) {
	l := setupHome(t)
	errs := make(chan error, 6)
	for range cap(errs) {
		go func() { errs <- l.install(true, true, true) }()
	}
	for range cap(errs) {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
	if s := l.inspect(); s.CLIState != Installed || s.CodexState != Installed || s.ClaudeState != Installed {
		t.Fatal(s)
	}
}

func TestRejectRedirectedPayload(t *testing.T) {
	l := setupHome(t)
	if err := l.install(false, true, false); err != nil {
		t.Fatal(err)
	}
	link := l.skill(".agents")
	target, err := os.Readlink(link)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(target, target+".old"); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, target); err != nil {
		t.Fatal(err)
	}
	if l.inspect().CodexState != Blocked || l.install(false, true, false) == nil {
		t.Fatal("accepted redirected directory")
	}
	if _, err := os.Stat(filepath.Join(outside, "SKILL.md")); !os.IsNotExist(err) {
		t.Fatal("wrote through symlink")
	}
}

func TestInstalledCommandShadowed(t *testing.T) {
	l := setupHome(t)
	if err := l.install(true, false, false); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "winrei"), []byte("other"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", other+string(os.PathListSeparator)+filepath.Dir(l.cli()))
	if s := l.inspect(); s.CLIState != Blocked || s.CLI || s.OnPath {
		t.Fatal(s)
	}
	if err := l.install(true, false, false); err == nil {
		t.Fatal("ignored command shadowing")
	}
	t.Setenv("PATH", filepath.Dir(l.cli()))
	if s := l.inspect(); s.CLIState != Installed || !s.CLI || !s.OnPath {
		t.Fatal(s)
	}
	t.Setenv("PATH", other+string(os.PathListSeparator)+filepath.Dir(l.cli()))
	if _, err := Uninstall(true, false, false); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(other, "winrei")); err != nil || string(b) != "other" {
		t.Fatal("foreign tool changed")
	}
	if _, err := os.Lstat(l.cli()); !os.IsNotExist(err) {
		t.Fatal("managed link remains", err)
	}

}

func TestHardlinkCannotChangeOriginalPermissions(t *testing.T) {
	l := setupHome(t)
	if err := l.install(true, false, false); err != nil {
		t.Fatal(err)
	}
	dest, err := os.Readlink(l.cli())
	if err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(t.TempDir(), "original")
	if err := os.WriteFile(original, []byte("winrei"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(dest); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(original, dest); err != nil {
		t.Fatal(err)
	}
	if st := l.inspect(); st.CLIState != Blocked || st.CLI || st.OnPath {
		t.Fatal(st)
	}
	if err := l.install(true, false, false); err == nil {
		t.Fatal("accepted hardlinked repair")
	}
	// A hardlink can appear between preflight and publication.
	if err := publish(dest, []byte("winrei"), true); err == nil {
		t.Fatal("changed hardlinked permissions")
	}
	if info, err := os.Stat(original); err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("original changed", err)
	}
}

func TestDisallowRedirectedParents(t *testing.T) {
	for _, parent := range []string{".local", ".agents", ".claude", "Library"} {
		t.Run(parent, func(t *testing.T) {
			l := setupHome(t)
			outside := t.TempDir()
			if err := os.Symlink(outside, filepath.Join(l.home, parent)); err != nil {
				t.Fatal(err)
			}
			if err := l.install(true, true, true); err == nil {
				t.Fatal("accepted redirected parent")
			}
			if files, err := os.ReadDir(outside); err != nil || len(files) > 0 {
				t.Fatal("created files through symlink", err)
			}
		})
	}
}

func TestIncompleteBundleDoesNotActivateUpgrade(t *testing.T) {
	l := setupHome(t)
	if err := l.install(true, true, true); err != nil {
		t.Fatal(err)
	}
	before, err := os.Readlink(l.cli())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(l.resources, "winrei"), []byte("upgrade"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(l.resources, "skill/SKILL.md")); err != nil {
		t.Fatal(err)
	}
	if err := l.install(true, true, true); err == nil {
		t.Fatal("accepted an incomplete bundle")
	}
	if after, err := os.Readlink(l.cli()); err != nil || after != before {
		t.Fatal("activated a partial upgrade", after, err)
	}
}

func TestUninstallSelectedLinks(t *testing.T) {
	l := setupHome(t)
	if err := l.install(true, true, true); err != nil {
		t.Fatal(err)
	}
	if _, err := Uninstall(false, false, false); err == nil {
		t.Fatal("missing selection")
	}
	for range 2 {
		s, err := Uninstall(false, true, false)
		if err != nil || !s.CLI || !s.OnPath || s.CodexState != Missing || !s.Claude {
			t.Fatal(s, err)
		}
	}
	if err := os.Remove(filepath.Join(l.skill(".claude"), "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	if s, err := Uninstall(true, false, true); err != nil || s.CLIState != Missing || s.ClaudeState != Missing {
		t.Fatal("dangling managed link", s, err)
	}
}

func TestUninstallPreservesConflicts(t *testing.T) {
	l := setupHome(t)
	if err := l.install(true, true, false); err != nil {
		t.Fatal(err)
	}
	foreign := l.skill(".claude")
	if err := os.MkdirAll(filepath.Dir(foreign), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("foreign", foreign); err != nil {
		t.Fatal(err)
	}
	if s, err := Uninstall(true, true, true); err == nil || !s.CLI || !s.Codex {
		t.Fatal("ignored a conflict or unlinked another entry", s, err)
	}
	if got, err := os.Readlink(foreign); err != nil || got != "foreign" {
		t.Fatal(got, err)
	}
	if err := os.WriteFile(l.cli(), []byte("user edit"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Uninstall(true, false, false); err == nil {
		t.Fatal("unlinked an edited file")
	}
	if got, err := os.ReadFile(l.cli()); err != nil || string(got) != "user edit" {
		t.Fatal(string(got), err)
	}
	if s, err := Uninstall(false, true, false); err != nil || s.CodexState != Missing {
		t.Fatal("unselected conflict", s, err)
	}
}

func TestUninstallRejectsRedirectedParent(t *testing.T) {
	l := setupHome(t)
	if err := l.install(false, true, false); err != nil {
		t.Fatal(err)
	}
	parent := filepath.Dir(l.skill(".agents"))
	relocated := filepath.Join(t.TempDir(), "skills")
	if err := os.Rename(parent, relocated); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(relocated, parent); err != nil {
		t.Fatal(err)
	}
	if _, err := Uninstall(false, true, false); err == nil {
		t.Fatal("accepted a redirected parent")
	}
	if _, err := os.Readlink(filepath.Join(relocated, "winrei")); err != nil {
		t.Fatal("removed a redirected link", err)
	}
}
