package setup

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBundleInstall(t *testing.T) {
	resources := os.Getenv("WINREI_TEST_RESOURCES")
	if resources == "" {
		t.Skip("set WINREI_TEST_RESOURCES to a mounted preview's Contents/Resources")
	}
	l := layout{t.TempDir(), resources}
	t.Setenv("HOME", l.home)
	t.Setenv("PATH", "/usr/bin:/bin")
	if err := l.install(true, true, true); err != nil {
		t.Fatal(err)
	}
	if s := l.inspect(); !s.CLI || s.OnPath || !s.Claude || !s.Codex {
		t.Fatal(s)
	}
	for _, target := range []string{l.cli(), l.skill(".claude"), l.skill(".agents")} {
		resolved, e := filepath.EvalSymlinks(target)
		base, err := filepath.EvalSymlinks(l.base())
		if err != nil || e != nil || !strings.HasPrefix(resolved, base+string(filepath.Separator)) {
			t.Fatal("link outside user installation", target, err, e)
		}
	}
	t.Setenv("PATH", filepath.Dir(l.cli())+":"+os.Getenv("PATH"))
	if !l.inspect().OnPath {
		t.Fatal("unresolved after PATH change")
	}
	cmd := exec.Command("/bin/zsh", "-f", "-c", "winrei help")
	cmd.Dir = l.home
	if data, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(data), "Mac development preview") {
		t.Fatal(err, string(data))
	}
	t.Log("both skills and CLI linked outside image; PATH missing detected; fresh zsh with ~/.local/bin resolves help")
}
