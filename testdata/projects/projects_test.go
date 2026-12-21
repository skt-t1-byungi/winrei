// Exercise the CLI on disposable copies. No pairing or Host is required.
package projects_test

import (
	"bytes"
	"crypto/sha256"
	"debug/pe"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

func build(t *testing.T, dir, dest string, windows bool, flags ...string) {
	t.Helper()
	cmd := exec.Command("go", append([]string{"build", "-o", dest}, flags...)...)
	cmd.Dir = dir
	if windows {
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=windows", "GOARCH=amd64")
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build %s: %v\n%s", dest, err, out)
	}
}

func TestProjects(t *testing.T) {
	cli := filepath.Join(t.TempDir(), "winrei")
	build(t, "../..", cli, false, "-mod=readonly", "./cmd/winrei")
	for _, tc := range []struct {
		name, source string
		files        int
	}{
		{"console", "main.go", 1},
		{"dialog", "main_windows.go", 1},
		{"wpf", "Program.cs", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tmp := t.TempDir()
			root := filepath.Join(tmp, "작업 공간")
			if err := os.CopyFS(root, os.DirFS(tc.name)); err != nil {
				t.Fatal(err)
			}
			first := preview(t, cli, root, tc.files)
			edit(t, filepath.Join(root, tc.source), tc.name)
			second := preview(t, cli, root, tc.files)
			if first == second || preview(t, cli, root, tc.files) != second {
				t.Fatal("same-size edit must change the input ID once")
			}
			if tc.name == "wpf" {
				project, err := os.ReadFile(filepath.Join(root, "WindowSample.csproj"))
				if err != nil {
					t.Fatal(err)
				}
				var cfg struct {
					WPF bool `xml:"PropertyGroup>UseWPF"`
				}
				if err := xml.Unmarshal(project, &cfg); err != nil || !cfg.WPF {
					t.Fatalf("invalid WPF project: %v", err)
				}
				t.Log("WPF source and project XML checked, requires Windows for build and capture")
				return
			}
			if tc.name == "console" {
				bin := filepath.Join(tmp, "console")
				build(t, root, bin, false, tc.source)
				checkConsole(t, bin)
			}
			checkWindowsBuild(t, root, tc.name, tc.source)
		})
	}
}

func checkConsole(t *testing.T, bin string) {
	t.Helper()
	for _, code := range []int{0, 7} {
		args := []string{"한 글", "", `"quoted"`}
		wantErr := ""
		if code == 7 {
			args = append([]string{"--fail"}, args...)
			wantErr = "expected failure\n"
		}
		cmd := exec.Command(bin, args...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != code ||
			string(out) != fmt.Sprintf("console-B %q\n", args) || stderr.String() != wantErr {
			t.Fatalf("expected exit %d, got %v stdout %q stderr %q", code, err, out, stderr.String())
		}
	}
}

func preview(t *testing.T, cli, root string, files int) string {
	t.Helper()
	out, err := exec.Command(cli, "preview", "--project", root, "--json").Output()
	if err != nil {
		t.Fatalf("preview: %v %s", err, out)
	}
	var m workspace.Manifest
	if err := json.Unmarshal(out, &m); err != nil || len(m.Files) != files || len(m.Excluded) != 0 || m.InputID == "" {
		t.Fatalf("manifest: %v %s", err, out)
	}
	for _, f := range m.Files {
		data, err := os.ReadFile(filepath.Join(root, f.Path))
		if err != nil || f.SHA256 != fmt.Sprintf("%x", sha256.Sum256(data)) {
			t.Fatalf("bad digest for %q: %v", f.Path, err)
		}
	}
	return m.InputID
}

func edit(t *testing.T, src, name string) {
	t.Helper()
	info, err := os.Stat(src)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	edited := bytes.Replace(data, []byte(name+"-A"), []byte(name+"-B"), 1)
	if err := os.WriteFile(src, edited, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(src, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
}

func checkWindowsBuild(t *testing.T, root, name, source string) {
	t.Helper()
	exe := filepath.Join(t.TempDir(), name+".exe")
	flags := []string{source}
	subsystem := pe.IMAGE_SUBSYSTEM_WINDOWS_CUI
	if name == "dialog" {
		flags = append([]string{"-ldflags=-H=windowsgui"}, flags...)
		subsystem = pe.IMAGE_SUBSYSTEM_WINDOWS_GUI
	}
	build(t, root, exe, true, flags...)
	f, err := pe.Open(exe)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	header, ok := f.OptionalHeader.(*pe.OptionalHeader64)
	if !ok || f.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || int(header.Subsystem) != subsystem {
		t.Fatal("unexpected Windows architecture or subsystem")
	}
}
