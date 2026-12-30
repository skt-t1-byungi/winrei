package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAlpha(t *testing.T) {
	for _, s := range []string{"v0.1.0", "v0.1.0-alpha.0", "v0.1.0-alpha.01", "v0.1.0-alpha.1\n", "v0.1.0-alpha.1/../", "v0.1.0-alpha.1;exit"} {
		if alpha.MatchString(s) {
			t.Errorf("accepted %q", s)
		}
	}
}

func TestPages(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "public")
	const tag = "v0.1.0-alpha.2"
	if err := render("../../site", dst, tag); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"index.html", "ko/index.html", "install.md"} {
		raw, err := os.ReadFile(filepath.Join(dst, name))
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		for _, file := range []string{"WinRei.dmg", "WinRei-Setup.exe", "NOTICES.txt", "SHA256SUMS"} {
			if !strings.Contains(text, repo+"/releases/download/"+tag+"/"+file) {
				t.Errorf("%s missing %s", name, file)
			}
		}
		for _, bad := range []string{"No download", "source code only", "소스 코드로만", "CONTRIBUTING.md#", "/blob/main/", "<!-- distribution", "locally built"} {
			if strings.Contains(text, bad) {
				t.Errorf("stale %s in %s", bad, name)
			}
		}
		if !strings.Contains(text, "unsigned") && !strings.Contains(text, "서명되지") {
			t.Errorf("missing unsigned warning in %s", name)
		}
	}
	for _, file := range []string{"README.md", "fonts/build.py", ".git"} {
		if _, err := os.Stat(filepath.Join(dst, file)); !os.IsNotExist(err) {
			t.Errorf("unexpected %s", file)
		}
	}
}
