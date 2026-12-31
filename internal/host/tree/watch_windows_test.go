package tree

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unicode/utf16"

	ws "github.com/skt-t1-byungi/winrei/internal/workspace"
)

func TestLiveSyncWatch(t *testing.T) {
	tr, dir := workspace(t)
	path := "src/input"
	if err := os.Mkdir(filepath.Join(dir, "src"), 0700); err != nil {
		t.Fatal(err)
	}
	put(t, dir, path, []byte("old"))
	var watch Watch
	defer watch.Close()
	assert := func(want bool) {
		t.Helper()
		if got := watch.Check(tr, "base", nil); got != want {
			t.Fatalf("watch clean = %v, want %v", got, want)
		}
	}
	arm := func() {
		t.Helper()
		watch.Begin(tr)
		watch.Confirm("base", []ws.File{{Path: path}})
	}
	assert(false)
	arm()
	assert(true)
	put(t, dir, "app.log", []byte("output"))
	assert(true)
	// An apparent new output can alias a managed file. Even if the OS
	// reports only the new name, the link must invalidate the fast path.
	link := filepath.Join(dir, "output")
	if err := os.Link(filepath.Join(dir, path), link); err != nil {
		t.Fatal(err)
	}
	assert(false)
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	arm()
	put(t, dir, path, []byte("new"))
	assert(false)
	assert(false)
	arm()
	if err := os.Rename(filepath.Join(dir, "src"), filepath.Join(dir, "old")); err != nil {
		t.Fatal(err)
	}
	assert(false)
	arm()
	// A second root must not inherit a clean notification stream.
	other, _ := workspace(t)
	if watch.Check(other, "base", nil) {
		t.Fatal("root replacement")
	}
	assert(false)
	arm()
	watch.armed = time.Now().Add(-time.Minute)
	assert(false)
	arm()
	watch.Close()
	assert(false)
	arm()
	assert(false)
}

func TestLiveSyncWatchRecords(t *testing.T) {
	w := Watch{managed: map[string]bool{"SRC": true, "SRC/INPUT": true}}
	expected := func(b []byte, writes map[string]ws.File) bool { return w.expected(b, writes, map[string]bool{}) }
	writes := map[string]ws.File{"src/input": {}}
	record := func(name string) []byte {
		u := utf16.Encode([]rune(name))
		b := make([]byte, 12+2*len(u))
		binary.LittleEndian.PutUint32(b[4:], 3)
		binary.LittleEndian.PutUint32(b[8:], uint32(len(b)-12))
		for i, v := range u {
			binary.LittleEndian.PutUint16(b[12+2*i:], v)
		}
		return b
	}
	if !expected(record("src/input"), writes) || !expected(record("app.log"), nil) {
		t.Fatal("rechecked update or unmanaged output")
	}
	for _, name := range []string{"src", "SRC/Input", "src/inpu~1", "..", "src/input:other", "src/../other", "a\x00b", ""} {
		if expected(record(name), writes) {
			t.Fatalf("ignored %q", name)
		}
	}
	// ReadDirectoryChangesW can successfully complete with zero bytes
	// after overflow. A truncated record, invalid length, malformed offset
	// or a later unexpected entry must have the same conservative result.
	b := record("app.logx")
	for i := range len(b) {
		if expected(b[:i], writes) {
			t.Fatal("truncation", i)
		}
	}
	for _, offset := range []uint32{1, 12, 28, 0xfffffffc} {
		binary.LittleEndian.PutUint32(b, offset)
		if expected(b, writes) {
			t.Fatal("offset", offset)
		}
	}
	binary.LittleEndian.PutUint32(b, uint32(len(b)))
	if expected(append(b, record("src/input")...), nil) {
		t.Fatal("ignored second record")
	}
}
