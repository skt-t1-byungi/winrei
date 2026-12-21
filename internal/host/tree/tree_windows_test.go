package tree

import (
	"bytes"
	"os"
	"path/filepath"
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
