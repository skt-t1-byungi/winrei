//go:build unix

package workspace

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func write(t *testing.T, root, name, contents string) {
	t.Helper()
	file := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
}

func preview(t *testing.T, opts Options) Manifest {
	t.Helper()
	m, err := Preview(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func checkFiles(t *testing.T, m Manifest, want ...string) {
	t.Helper()
	got := slices.Sorted(maps.Keys(Index(m.Files)))
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("got %q want %q; excluded %v", got, want, m.Excluded)
	}
}

func TestGit(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) []byte {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return out
	}
	git("init", "--quiet")
	write(t, dir, "pkg/tracked.txt", "index bytes")
	write(t, dir, "pkg/.env", "test")
	write(t, dir, "pkg/config", "API_KEY"+"=synthetic")
	git("add", ".")
	write(t, dir, ".gitignore", "*.txt\n")
	write(t, dir, "pkg/tracked.txt", "working tree")
	write(t, dir, "pkg/ignored.txt", "ignore")
	write(t, dir, "pkg/new file", "new")
	write(t, dir, "outside", "outside")
	before, err := os.ReadFile(filepath.Join(dir, ".git", "index"))
	if err != nil {
		t.Fatal(err)
	}
	opts := Options{Root: filepath.Join(dir, "pkg")}
	t.Setenv("GIT_DIR", filepath.Join(dir, "bogus"))
	m := preview(t, opts)
	checkFiles(t, m, "tracked.txt", "new file")
	if Index(m.Files)["tracked.txt"].Size != int64(len("working tree")) {
		t.Fatal("read the wrong bytes")
	}
	if len(m.Excluded) != 3 {
		t.Errorf("wrong exclusion count %v", m.Excluded)
	}
	after, err := os.ReadFile(filepath.Join(dir, ".git", "index"))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("modified index")
	}
}

func TestPolicy(t *testing.T) {
	opts := Options{Root: t.TempDir(), MacID: "mac", DeviceID: "a", Exclude: []string{"local"}}
	write(t, opts.Root, "winrei.yaml", "architecture: x64\nexclude: [tmp/, '*.log']\n")
	for _, name := range []string{"local", "build/readme", "bin/src", "tmp/file", "a.log", "node_modules/react", "디렉터리/one two", ".ssh/config", ".env.local", "id_rsa", "dev.key", "key.bin", "password.cfg", ".DS_Store", "src/.winrei-ABC"} {
		data := "bytes"
		if name == "key.bin" {
			data = strings.Repeat("x", 32766) + "-----BEGIN OPENSSH " + "PRIVATE KEY-----"
		}
		if name == "password.cfg" {
			data = `{"password"` + `:"sample"}`
		}
		write(t, opts.Root, name, data)
	}
	m := preview(t, opts)
	if m.Architecture != "x64" {
		t.Fatal("missing project hint")
	}
	if len(m.Files) != 4 {
		t.Errorf("files %v exclusions %v", m.Files, m.Excluded)
	}
	for _, name := range []string{"bin/src", "build/readme", "winrei.yaml"} {
		if _, ok := Index(m.Files)[name]; !ok {
			t.Errorf("missing %q", name)
		}
	}
	for _, name := range []string{".env.local", "id_rsa", "dev.key", "key.bin", ".ssh/config", "tmp/file"} {
		opts.Grants = append(opts.Grants, Grant{m.WorkspaceID, name})
	}
	permitted := preview(t, opts)
	if len(permitted.Files) != 5 || Index(permitted.Files)[".env.local"].Path == "" {
		t.Errorf("grant leak or missing input %v", permitted.Files)
	}
	opts.DeviceID = "b"
	if migrated := preview(t, opts); migrated.WorkspaceID == m.WorkspaceID || !reflect.DeepEqual(migrated.Files, m.Files) {
		t.Fatal("grant carried to another device")
	}
	opts.DeviceID = "a"
	opts.MacID = "other"
	if len(preview(t, opts).Files) != 4 {
		t.Fatal("grant carried to another Mac")
	}
}

func TestConfigFailsClosed(t *testing.T) {
	opts := Options{Root: t.TempDir()}
	for _, body := range []string{"device: sensitive-value", "run: something", "architecture: arm64\n---\nrun: false", "exclude: [../secrets]", "exclude: [sensitive-value\n", "exclude: ['[']", "architecture: unknown"} {
		write(t, opts.Root, "winrei.yaml", body)
		if _, err := Preview(t.Context(), opts); err == nil || strings.Contains(err.Error(), "sensitive-value") {
			t.Errorf("unsafe config response: %v", err)
		}
	}
}

func TestNames(t *testing.T) {
	for _, p := range []string{"../src", "a/../b", "a\\b", "a:b", "a/NUL.txt", "conin$", "COM¹.doc", "PRN .cfg", "tail.", "tail ", "a\tb", strings.Repeat("🟡", 128)} {
		if (names{}).add(p) == nil {
			t.Errorf("allowed %q", p)
		}
	}
	for _, pair := range [][2]string{{"Dir/a", "dir/b"}, {"a", "A"}, {"é", "e\u0301"}} {
		n := names{}
		if n.add(pair[0]) != nil || n.add(pair[1]) == nil {
			t.Errorf("missed collision %q", pair)
		}
	}
}

func TestBoundaries(t *testing.T) {
	for _, name := range []string{"", string(os.PathSeparator), filepath.Join(t.TempDir(), ".ssh")} {
		if _, err := Preview(t.Context(), Options{Root: name}); err == nil {
			t.Errorf("allowed broad or missing project %q", name)
		}
	}
	for _, name := range []string{"src", "winrei.yaml"} {
		dir := t.TempDir()
		if err := os.Symlink(t.TempDir(), filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
		if _, err := Preview(t.Context(), Options{Root: dir}); err == nil {
			t.Errorf("accepted link %q", name)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Preview(ctx, Options{Root: t.TempDir()}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestCheckoutReplaced(t *testing.T) {
	opts := Options{Root: filepath.Join(t.TempDir(), "work"), MacID: "a", DeviceID: "x"}
	write(t, opts.Root, ".env", "first")
	m := preview(t, opts)
	opts.Grants = []Grant{{m.WorkspaceID, ".env"}}
	checkFiles(t, preview(t, opts), ".env")
	if err := os.Rename(opts.Root, opts.Root+"-old"); err != nil {
		t.Fatal(err)
	}
	write(t, opts.Root, ".env", "second")
	checkFiles(t, preview(t, opts))
	write(t, opts.Root, "nested/.git/config", "repo")
	if _, err := Preview(t.Context(), opts); err == nil {
		t.Fatal("automatically included another repository")
	}
	opts.Exclude = []string{"nested"}
	checkFiles(t, preview(t, opts))
}

func TestCaseAndCredentialBoundaries(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "project")
	write(t, root, "settings.txt", "DATABASE_URL=postgres://"+"demo:dummy"+"@example.invalid/sample")
	write(t, root, "log.txt", "Authorization: "+"Bearer dummy")
	write(t, root, "settings.yaml", "password"+":\n  synthetic\n")
	write(t, root, "data.json", "{\"token\""+":\n  \"synthetic\"}")
	write(t, root, "code.go", "token := readFromEnvironment()")
	opts := Options{Root: root, MacID: "mac", DeviceID: "pc"}
	m := preview(t, opts)
	checkFiles(t, m, "code.go")
	opts.Root = filepath.Join(dir, "PROJECT")
	if _, e := os.Stat(opts.Root); e != nil {
		t.Skip("case-sensitive filesystem")
	}
	if id, e := ID(opts); e != nil || id != m.WorkspaceID {
		t.Fatal("case alias changed workspace", e)
	}
}

func TestIndexCaseOnlyRename(t *testing.T) {
	root := t.TempDir()
	for _, args := range [][]string{{"init", "--quiet"}, {"add", "Entry.go"}} {
		write(t, root, "Entry.go", "package example")
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if err := cmd.Run(); err != nil {
			t.Fatal(err)
		}
	}
	if e := os.Rename(filepath.Join(root, "Entry.go"), filepath.Join(root, "entry.go")); e != nil {
		t.Fatal(e)
	}
	checkFiles(t, preview(t, Options{Root: root}), "entry.go")
}

func TestParallelScanOrderAndIsolation(t *testing.T) {
	opts := Options{Root: t.TempDir()}
	for i := range 32 {
		dir := fmt.Sprintf("%02d/", i)
		// A match straddles the read boundary. Neither partial tokens nor a
		// positive decision can carry over to the next file on the same worker.
		write(t, opts.Root, dir+"a", strings.Repeat(" ", 32765)+"token"+"=dummy")
		write(t, opts.Root, dir+"b", "token")
		write(t, opts.Root, dir+"c", "=dummy")
		write(t, opts.Root, dir+"d.key", "excluded by name")
		write(t, opts.Root, dir+"e", "")
	}
	var want Manifest
	for i := range 5 {
		m := preview(t, opts)
		if len(m.Files) != 96 || len(m.Excluded) != 64 {
			t.Fatalf("unexpected counts %d/%d", len(m.Files), len(m.Excluded))
		}
		for j := range 32 {
			dir := fmt.Sprintf("%02d/", j)
			if m.Excluded[j*2] != (Exclusion{dir + "a", "sensitive input"}) || m.Excluded[j*2+1].Path != dir+"d.key" {
				t.Fatalf("wrong exclusions for %s", dir)
			}
		}
		if i > 0 && !reflect.DeepEqual(m, want) {
			t.Fatal("worker completion order changed manifest")
		}
		want = m
	}
}

func TestSplitCredentials(t *testing.T) {
	opts := Options{Root: t.TempDir()}
	prefix := strings.Repeat(" ", (32<<10)-268)
	write(t, opts.Root, "url", prefix+"https://"+strings.Repeat("가", 80)+":"+strings.Repeat("x", 30)+"@sample.invalid")
	write(t, opts.Root, "header", prefix+"Authorization: Bearer"+strings.Repeat(" ", 64<<10)+"X")
	write(t, opts.Root, "empty", prefix+"Authorization: Bearer"+strings.Repeat(" ", 64<<10))
	checkFiles(t, preview(t, opts), "empty")
}

func TestDetectorPrefilter(t *testing.T) {
	for _, text := range []string{"passWord: x", "authorization: Bearer value", "ſecret=1", "API_KEY=x", "token: yes", "passwd=q", "private-key=q", "accessKey=x", "https://a:b@x", "var x = 0"} {
		b := []byte(text)
		want := secretAssignment.Match(b) || credentialURL.Match(b)
		for i := 0; i <= len(b); i++ {
			var d detector
			d.Write(b[:i])
			d.Write(b[i:])
			if want != d.sensitive {
				t.Fatalf("split %d in %q", i, text)
			}
		}
	}
}

func TestOrderedInputCompatibility(t *testing.T) {
	files := []File{{"a\t\n\"가界/Σ", strings.Repeat("a", 64), 0}, {"b\\x", strings.Repeat("b", 64), 8 << 30}}
	h := sha256.New()
	for _, f := range files {
		fmt.Fprintf(h, "%q %d %s\n", f.Path, f.Size, f.SHA256)
	}
	if InputID(files) != fmt.Sprintf("%x", h.Sum(nil)) {
		t.Fatal("input format changed")
	}
}

func TestLiveSyncGitCancellation(t *testing.T) {
	root := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := gitRules(ctx, root, config{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := gitRules(t.Context(), root, config{}); err == nil || errors.Is(err, ErrSelectionChanged) {
		t.Fatal("unavailable Git was reported as changed rules", err)
	}
}

func TestLiveSyncScanDirectory(t *testing.T) {
	for _, replacement := range []string{"directory", "symlink", "removed", "stable"} {
		t.Run(replacement, func(t *testing.T) {
			top := t.TempDir()
			write(t, top, "dir/file", "initial")
			root, err := os.OpenRoot(top)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			s := scanDir{root: root}
			defer s.finish()
			dir, name, err := s.selectFile("dir/file")
			if err != nil || name != "file" || dir == root {
				t.Fatal(name, err)
			}
			if d, _, err := s.selectFile("dir/next"); err != nil || d != dir {
				t.Fatal("parent not reused", err)
			}
			if replacement == "stable" {
				if d, n, err := s.selectFile("top"); err != nil || d != root || n != "top" {
					t.Fatal(d, n, err)
				}
				return
			}
			old := filepath.Join(top, "dir")
			if err := os.Rename(old, old+"-away"); err != nil {
				t.Fatal(err)
			}
			switch replacement {
			case "directory":
				write(t, top, "dir/file", "initial")
			case "symlink":
				if err := os.Symlink("dir-away", old); err != nil {
					t.Fatal(err)
				}
			}
			if err := s.finish(); !errors.Is(err, ErrSourceChanged) {
				t.Fatal("accepted detached directory", err)
			}
		})
	}
}

func TestLiveSyncTypeChange(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "was-folder", "file")
	if err := os.Mkdir(filepath.Join(dir, "was-file"), 0700); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	scan := scanDir{root: root}
	defer scan.finish()
	if _, _, err := scan.selectFile("was-folder/file"); !errors.Is(sourceReadError(err), ErrSourceChanged) {
		t.Fatalf("parent changed type: %v", err)
	}
	if _, err := openRegular(root, "was-file"); !errors.Is(sourceReadError(err), ErrSourceChanged) {
		t.Fatalf("file changed type: %v", err)
	}
	if !errors.Is(sourceReadError(os.ErrPermission), os.ErrPermission) {
		t.Fatal("permission failure must stay terminal")
	}
}

func TestLiveSyncSecondSaveDuringConfirmation(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	opts := Options{Root: t.TempDir(), MacID: "mac", DeviceID: "pc", Live: true}
	ctx := t.Context()
	write(t, opts.Root, ".env", "first")
	if err := Remember(ctx, opts, ".env", true); err != nil {
		t.Fatal(err)
	}
	// The preparation missed a save. The leased scan withheld the file.
	m, err := Preview(ctx, opts)
	if err != nil || excluded(m, ".env") != sensitive {
		t.Fatal(err, m.Excluded)
	}
	source, err := project(opts.Root)
	if err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(source)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := os.Remove(filepath.Join(opts.Root, ".env")); err != nil {
		t.Fatal(err)
	}
	if err := checkRetired(ctx, root, opts, m, []string{".env"}); !errors.Is(err, ErrSourceChanged) {
		t.Fatal(err)
	}
	write(t, opts.Root, ".env", "-----BEGIN "+"PRIVATE KEY-----")
	if err := checkRetired(ctx, root, opts, m, []string{".env"}); err == nil || errors.Is(err, ErrSourceChanged) {
		t.Fatal("independent exclusion must stop", err)
	}
}
