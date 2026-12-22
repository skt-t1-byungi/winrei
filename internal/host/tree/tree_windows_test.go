package tree

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func workspace(t *testing.T) (*Tree, string) {
	t.Helper()
	tree, err := Open(filepath.Join(t.TempDir(), "실험 공간"))
	if err != nil {
		t.Fatal(err)
	}
	dir, err := tree.Dir(".")
	if err != nil {
		t.Fatal(err)
	}
	return tree, dir
}

func put(t *testing.T, dir, name string, data []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestScopedRead(t *testing.T) {
	tree, dir := workspace(t)
	data := []byte{'a', 0, 0xfe}
	put(t, dir, "둘 .bin", data)
	got, err := tree.Read("둘 .bin")
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("got %x %v", got, err)
	}
	for _, name := range []string{"../state", "C:bad", `\bad`, "missing", ".", "둘 .bin:stream", "둘 .bin.", "둘 .BIN"} {
		if _, err := tree.Read(name); err == nil {
			t.Fatalf("unexpected read %q", name)
		}
	}
	if _, err := tree.Dir("../"); err == nil {
		t.Fatal("traversal")
	}
}

func file(name, data string) File { return File{name, sha256.Sum256([]byte(data)), []byte(data)} }

// Sync and Resolve apply inline files in one step, without private staging or
// recorded sizes. The Host always stages first.
func (t *Tree) Sync(files []File) error { return t.Resolve(files) }

func (t *Tree) Resolve(files []File, approved ...Conflict) error {
	return (&Transfer{tree: t, files: files}).Resolve(approved...)
}

func syncFiles(t *testing.T, tree *Tree, files ...File) {
	t.Helper()
	if err := tree.Sync(files); err != nil {
		t.Fatal(err)
	}
}

func check(t *testing.T, tree *Tree, name, data string) {
	t.Helper()
	got, err := tree.Read(name)
	if err != nil || string(got) != data {
		t.Fatalf("%q got %x err %v", name, got, err)
	}
}

func TestRoundTrip(t *testing.T) {
	tree, dir := workspace(t)
	source := file("작업 공간/둘.txt", "abc")
	empty := file("빈 파일", "")
	syncFiles(t, tree, source, empty)
	check(t, tree, source.Name, "abc")
	check(t, tree, empty.Name, "")
	put(t, dir, "cache", []byte("generated"))
	other, _ := workspace(t)
	syncFiles(t, other, file(source.Name, "xyz"))
	check(t, tree, source.Name, "abc")
	source.Data = nil
	syncFiles(t, tree, source, empty)
	for _, data := range []string{"def", "ghi"} {
		syncFiles(t, tree, file(source.Name, data))
		check(t, tree, source.Name, data)
	}
	if _, err := tree.Read(empty.Name); err == nil {
		t.Fatal("retired file present")
	}
	check(t, tree, "cache", "generated")
	check(t, other, source.Name, "xyz")
}

func TestPreflight(t *testing.T) {
	tree, _ := workspace(t)
	initial := file("first", "a")
	syncFiles(t, tree, initial)
	for _, name := range []string{"", ".", "/x", "../x", "d/../y", "a//b", "x:stream", "nul", "CON.txt", "COM¹.c", "com1 .a", "lpt9", "x.", "x ", "a?/b", string([]byte{0xff}), "a*/b", strings.Repeat("a", 256), "FIRST", "first/sub", "first"} {
		if tree.Sync([]File{file("first", "b"), file(name, "y")}) == nil {
			t.Errorf("accepted %q", name)
		}
		check(t, tree, "first", "a")
	}
	for _, files := range [][]File{
		{file("새/a", ""), file("새", "")},
		{file("e\u0301/a", ""), file("é/b", "")},
		{file("UI/a", ""), file("ui/b", "")},
		{file("first", "b"), {Name: "둘", Digest: file("둘", "two").Digest, Data: []byte("tw")}},
		{file("first", "b"), {Name: "둘", Digest: file("둘", "two").Digest}},
	} {
		if tree.Sync(files) == nil {
			t.Fatalf("accepted invalid files %+v", files)
		}
		check(t, tree, "first", "a")
	}
}

func TestConflict(t *testing.T) {
	tree, dir := workspace(t)
	syncFiles(t, tree, file("a", "old"))
	put(t, dir, "a", []byte("new"))
	files := []File{file("a", "mac")}
	var c *Conflict
	if !errors.As(tree.Sync(files), &c) || c.Name != "a" {
		t.Fatal("expected conflict")
	}
	if tree.Sync(nil) == nil {
		t.Fatal("retired edited file")
	}
	check(t, tree, "a", "new")
	if tree.Resolve([]File{file("a", "mac2")}, *c) == nil {
		t.Fatal("approved different source")
	}
	other, dir2 := workspace(t)
	syncFiles(t, other, file("a", "old"))
	put(t, dir2, "a", []byte("new"))
	if other.Resolve(files, *c) == nil {
		t.Fatal("approval crossed workspaces")
	}
	put(t, dir, "a", []byte("newer"))
	if tree.Resolve(files, *c) == nil {
		t.Fatal("approved different edit")
	}
	check(t, tree, "a", "newer")
	if !errors.As(tree.Sync(files), &c) {
		t.Fatal("missing second conflict")
	}
	if err := tree.Resolve(files, *c); err != nil {
		t.Fatal(err)
	}
	check(t, tree, "a", "mac")
	put(t, dir, "foreign", []byte("matches"))
	files = append(files, file("foreign", "matches"))
	if !errors.As(tree.Sync(files), &c) || tree.Resolve(files, *c) == nil {
		t.Fatal("acquired unowned path")
	}
	check(t, tree, "foreign", "matches")
}

func TestReparseAndHardLink(t *testing.T) {
	tree, dir := workspace(t)
	external := t.TempDir()
	put(t, external, "value", []byte("external"))
	if err := os.Link(filepath.Join(external, "value"), filepath.Join(dir, "alias")); err != nil {
		t.Fatal(err)
	}
	junction := filepath.Join(dir, "link")
	if err := exec.Command("cmd.exe", "/d", "/c", "mklink", "/J", junction, external).Run(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"link/value", "alias"} {
		if _, err := tree.Read(name); err == nil {
			t.Fatalf("read %q", name)
		}
		if err := tree.Sync([]File{file(name, "bad")}); err == nil {
			t.Fatalf("sync %q", name)
		}
	}
	if _, err := tree.Dir("link"); err == nil {
		t.Fatal("junction accepted")
	}
	if tree.Sync([]File{file("link/write", "bad")}) == nil {
		t.Fatal("created outside")
	}
	if _, err := os.Stat(filepath.Join(external, "write")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected write: %v", err)
	}
}

// Interrupt after the first verified swap, before committing ownership.
// A successor must reconcile without repeating a command or guessing bytes.
func interrupt(t *testing.T, tree *Tree) {
	t.Helper()
	root, err := tree.root()
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	s, err := load(root)
	if err != nil {
		t.Fatal(err)
	}
	s.Pending = []change{
		{Name: "a", Before: s.Owned.version("a"), After: version{file("a", "v2").Digest, true}},
		{Name: "b", Before: s.Owned.version("b")},
	}
	if err = tree.prepare(s.Pending, map[string][]byte{"a": []byte("v2")}, nil); err != nil {
		t.Fatal(err)
	}
	if err = tree.save(s); err != nil {
		t.Fatal(err)
	}
	if err = apply(root, s.Pending[:1]); err != nil {
		t.Fatal(err)
	}
}

func TestReconcileAfterInterruption(t *testing.T) {
	for _, edit := range []bool{false, true} {
		tree, dir := workspace(t)
		old := []File{file("a", "v1"), file("b", "v1")}
		syncFiles(t, tree, old...)
		interrupt(t, tree)
		if edit {
			put(t, dir, "a", []byte("Windows edit"))
		}
		next, err := Open(tree.base)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = next.Dir("."); !errors.Is(err, errPending) {
			t.Fatalf("mixed tree allowed %v", err)
		}
		if edit {
			if next.Sync(old) == nil {
				t.Fatal("rolled back over edit")
			}
			check(t, next, "a", "Windows edit")
			check(t, next, "b", "v1")
			continue
		}
		for i := range old {
			old[i].Data = nil
		}
		syncFiles(t, next, old...)
		check(t, next, "a", "v1")
		check(t, next, "b", "v1")
		if _, err = next.Dir("."); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCompetingWriter(t *testing.T) {
	tree, dir := workspace(t)
	syncFiles(t, tree, file("a", "old"), file("b", "old"))
	f, err := os.OpenFile(filepath.Join(dir, "b"), os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if tree.Sync([]File{file("a", "new"), file("b", "new")}) == nil {
		t.Fatal("ignored writer")
	}
	f.Close()
	check(t, tree, "a", "old")
	check(t, tree, "b", "old")
}

func TestCorruptOwnership(t *testing.T) {
	tree, _ := workspace(t)
	syncFiles(t, tree, file("a", "old"))
	put(t, tree.base, "ownership.json", []byte("{"))
	if tree.Sync(nil) == nil {
		t.Fatal("accepted corrupt ownership")
	}
	check(t, tree, "a", "old")
}

func TestPermissionFailureRestoresEarlierFile(t *testing.T) {
	tree, dir := workspace(t)
	syncFiles(t, tree, file("a", "old"), file("b", "old"))
	b := filepath.Join(dir, "b")
	if err := os.Chmod(b, 0400); err != nil {
		t.Fatal(err)
	}
	if tree.Sync([]File{file("a", "new"), file("b", "new")}) == nil {
		t.Fatal("modified read-only file")
	}
	check(t, tree, "a", "old")
	check(t, tree, "b", "old")
	if err := os.Chmod(b, 0600); err != nil {
		t.Fatal(err)
	}
	syncFiles(t, tree, file("a", "new"), file("b", "new"))
	check(t, tree, "a", "new")
	check(t, tree, "b", "new")
}

func TestForeignArrivalBeforeInstall(t *testing.T) {
	tree, dir := workspace(t)
	root, err := tree.root()
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	s := state{Owned: inventory{}, Pending: []change{{Name: "target", After: version{file("target", "wanted").Digest, true}}}}
	if err = tree.prepare(s.Pending, map[string][]byte{"target": []byte("wanted")}, nil); err != nil {
		t.Fatal(err)
	}
	if err = tree.save(s); err != nil {
		t.Fatal(err)
	}
	put(t, dir, "target", []byte("local"))
	if apply(root, s.Pending) == nil {
		t.Fatal("overwrote concurrent arrival")
	}
	if err = tree.rollback(root, s); err != nil {
		t.Fatal(err)
	}
	check(t, tree, "target", "local")
}

func TestStagedPayloadChanged(t *testing.T) {
	tree, _ := workspace(t)
	changes := []change{{Name: "a", After: version{file("a", "complete").Digest, true}}}
	if !errors.Is(tree.prepare(changes, map[string][]byte{"a": []byte("partial")}, nil), errIncomplete) {
		t.Fatal("accepted partial staging")
	}
	if _, err := tree.Read("a"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected file: %v", err)
	}
}

func TestPreserveWindowsStream(t *testing.T) {
	tree, dir := workspace(t)
	syncFiles(t, tree, file("source", "mac"))
	put(t, dir, "source:review", []byte("private note"))
	if tree.Sync(nil) == nil {
		t.Fatal("retired file with an extra stream")
	}
	got, err := os.ReadFile(filepath.Join(dir, "source:review"))
	if err != nil || string(got) != "private note" {
		t.Fatal("lost Windows stream")
	}
}
