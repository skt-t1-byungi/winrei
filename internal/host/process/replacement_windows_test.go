package process

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestReplacementRejectsReboundPaths(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "work")
	path := filepath.Join(root, "app.exe")
	const program = `..\app.exe`
	for _, target := range []string{dir, path} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("sample"), 0600); err != nil {
			t.Fatal(err)
		}
		child := Child{cmd: &exec.Cmd{Path: path, Dir: dir}, program: program, image: fileIdentity(path), cwd: fileIdentity(dir)}
		if !child.MatchesLaunch(dir, program) || child.MatchesLaunch(dir, path) {
			t.Fatal("expected an exact program match")
		}
		if err := os.Rename(target, target+".previous"); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("sample"), 0600); err != nil {
			t.Fatal(err)
		}
		if child.MatchesLaunch(dir, program) {
			t.Fatalf("accepted a different %s at the original path", filepath.Base(target))
		}
	}
}
