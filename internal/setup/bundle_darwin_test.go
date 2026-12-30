package setup

import (
	"encoding/json"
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
	if data, err := cmd.CombinedOutput(); err != nil || !strings.HasPrefix(string(data), "winrei runs your project") {
		t.Fatal(err, string(data))
	}
	t.Log("both skills and CLI linked outside image; PATH missing detected; fresh zsh with ~/.local/bin resolves help")
}

// Exercise an existing installation after moving to a different app bundle.
func TestBundleUpgradeAndUnlink(t *testing.T) {
	resources := os.Getenv("WINREI_TEST_RESOURCES")
	if resources == "" {
		t.Skip("set WINREI_TEST_RESOURCES to a mounted preview's Contents/Resources")
	}
	l := setupHome(t)
	profile := filepath.Join(l.home, ".zshrc")
	if err := os.WriteFile(profile, []byte("# user settings"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := l.install(true, true, true); err != nil {
		t.Fatal(err)
	}
	l.resources = resources
	if s := l.inspect(); s.CLIState != Update || s.CodexState != Update || s.ClaudeState != Update {
		t.Fatal("bundle difference undetected", s)
	}
	if err := l.install(true, true, true); err != nil {
		t.Fatal(err)
	}
	if s := l.inspect(); s.CLIState != Installed || s.CodexState != Installed || s.ClaudeState != Installed {
		t.Fatal("incomplete upgrade", s)
	}
	cmd := exec.Command(l.cli(), "setup", "--json")
	cmd.Dir = l.home
	cmd.Env = []string{"HOME=" + l.home, "PATH=" + filepath.Dir(l.cli()) + ":/usr/bin:/bin"}
	data, err := cmd.Output()
	var s Status
	if err != nil || json.Unmarshal(data, &s) != nil || !s.OnPath || !s.CLI || !s.Codex || !s.Claude {
		t.Fatal("upgraded CLI setup inspection", err, string(data))
	}
	unlink := exec.Command(l.cli(), "unlink", "--codex", "--json")
	unlink.Dir, unlink.Env = cmd.Dir, cmd.Env
	data, err = unlink.Output()
	if err != nil || json.Unmarshal(data, &s) != nil || s.CodexState != Missing || !s.CLI || !s.Claude {
		t.Fatal("packaged CLI failed selective unlink", err, string(data))
	}
	s, err = Uninstall(true, false, true)
	if err != nil || s.CLIState != Missing || s.CodexState != Missing || s.ClaudeState != Missing || s.OnPath {
		t.Fatal("unlink failed", s, err)
	}
	if data, err := os.ReadFile(profile); err != nil || string(data) != "# user settings" {
		t.Fatal("shell profile changed", err)
	}
	t.Log("upgraded CLI and both skills, ran packaged setup with isolated HOME, unlinked tools and preserved profile")
}

func TestBundleLink(t *testing.T) {
	resources := os.Getenv("WINREI_TEST_RESOURCES")
	if resources == "" {
		t.Skip("set WINREI_TEST_RESOURCES to a mounted preview's Contents/Resources")
	}
	l := layout{t.TempDir(), resources}
	t.Setenv("HOME", l.home)
	t.Setenv("PATH", "/usr/bin:/bin")
	run := func(args ...string) Status {
		t.Helper()
		cmd := exec.Command(filepath.Join(resources, "winrei"), append(args, "--json")...)
		cmd.Dir = l.home
		data, err := cmd.CombinedOutput()
		var s Status
		if err != nil || json.Unmarshal(data, &s) != nil || s != l.inspect() {
			t.Fatal(args, err, string(data))
		}
		return s
	}
	if s := run("setup"); s.CLIState != Missing || s.CodexState != Missing || s.ClaudeState != Missing {
		t.Fatal(s)
	}
	for range 2 {
		if s := run("link", "--cli", "--codex"); !s.CLI || s.OnPath || !s.Codex || s.Claude {
			t.Fatal(s)
		}
	}
	t.Setenv("PATH", filepath.Dir(l.cli())+":"+os.Getenv("PATH"))
	if s := run("link", "--claude"); !s.OnPath || !s.Claude || !s.Codex {
		t.Fatal(s)
	}
	run("unlink", "--codex")
	if err := exec.Command(l.cli(), "link", "--codex").Run(); err == nil {
		t.Fatal("standalone CLI accepted link")
	}
	l.expect(t, Installed, Missing, Installed)
}
