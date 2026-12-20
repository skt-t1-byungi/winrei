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
