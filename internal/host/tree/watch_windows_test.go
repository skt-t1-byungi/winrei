package tree

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unicode/utf16"

	ws "github.com/skt-t1-byungi/winrei/internal/workspace"
	"golang.org/x/sys/windows"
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
		if got := watch.Check(tr, "base"); got != want {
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
	if watch.Check(other, "base") {
		t.Fatal("root replacement")
	}
	assert(false)
	arm()
	watch.armed = time.Now().Add(-time.Minute)
	if !watch.CheckCommit(tr, "base", nil) {
		t.Fatal("age alone invalidated an in-flight update")
	}
	assert(false)
	arm()
	watch.Close()
	assert(false)
	arm()
	assert(false)
}

func TestLiveSyncWatchRecords(t *testing.T) {
	w := Watch{managed: map[string]bool{"SRC": true, "SRC/INPUT": true}}
	expected := func(b []byte, writes map[string]ws.File) bool { return w.expected(b, writes, map[string]mode{}) }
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
	w.managed["SRC"] = false
	checks := map[string]mode{}
	if !w.expected(record("src"), nil, checks) || checks["src"] != directory {
		t.Fatal("unchecked parent modification")
	}
	rename := record("src")
	binary.LittleEndian.PutUint32(rename[4:], 4)
	if expected(rename, nil) {
		t.Fatal("ignored parent rename")
	}
	if !expected(record("src/input"), writes) || !expected(record("app.log"), nil) {
		t.Fatal("rechecked update or unmanaged output")
	}
	for _, name := range []string{"SRC/Input", "src/inpu~1", "..", "src/input:other", "src/../other", "a\x00b", ""} {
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

// Keep synthetic native event names in CI diagnostics. A directory can
// also be reported modified when a file moves in or out of that directory.
func TestLiveSyncWatchNestedMoves(t *testing.T) {
	tr, dir := workspace(t)
	const parent = "한글 작업 공간"
	const name = parent + "/둘.txt"
	if err := os.Mkdir(filepath.Join(dir, parent), 0700); err != nil {
		t.Fatal(err)
	}
	put(t, dir, name, []byte("old"))
	put(t, tr.base, "incoming", []byte("new"))
	var w Watch
	defer w.Close()
	w.Begin(tr)
	w.Confirm("base", []ws.File{{Path: name}})
	if !w.Check(tr, "base") {
		t.Fatal("arm")
	}
	target := filepath.Join(dir, name)
	if err := os.Rename(target, filepath.Join(tr.base, "backup")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(tr.base, "incoming"), target); err != nil {
		t.Fatal(err)
	}
	d := w.dir
	writes := map[string]ws.File{name: {}}
	for i := range 8 {
		var n uint32
		err := windows.GetOverlappedResult(d.handle, &d.io, &n, false)
		if err == windows.ERROR_IO_INCOMPLETE && i > 0 {
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		b := d.buffer[:n]
		t.Logf("native nested records %x", b)
		if !w.expected(b, writes, map[string]mode{}) || !d.listen() {
			t.Fatal("invalidated on own move")
		}
	}
	t.Fatal("too many notifications")
}

func TestLiveSyncWatchAmbiguousEdits(t *testing.T) {
	tr, dir := workspace(t)
	f := file("backup~1", "old")
	put(t, dir, f.Name, f.Data)
	if err := tr.save(state{Owned: inventory{f.Name: f.Digest}, Sizes: map[string]int64{f.Name: 3}}); err != nil {
		t.Fatal(err)
	}
	old := describe(f.Name, f.Digest, 3)
	next := describe(f.Name, file(f.Name, "new").Digest, 3)
	if tr.ObserveChanges([]ws.File{old}, []ws.File{next}) != nil {
		t.Fatal("allowed ambiguous short name")
	}
}

func TestLiveSyncWatchImmediateError(t *testing.T) {
	// A failed rearm must clear the previous request's completion state.
	d := directoryWatch{handle: windows.InvalidHandle, issued: true}
	if d.listen() || d.issued {
		t.Fatal("an immediate registration failure left a pending read")
	}
}

// Real notifications must still resolve each output by its long name.
// A late managed edit cannot be hidden by the earlier burst.
func TestLiveSyncWindowsOutputBurst(t *testing.T) {
	tr, dir := workspace(t)
	put(t, dir, "input", []byte("old"))
	var w Watch
	defer w.Close()
	w.Begin(tr)
	w.Confirm("base", []ws.File{{Path: "input"}})
	for i := range 100 {
		put(t, dir, fmt.Sprintf("log%03d", i), []byte("out"))
	}
	if !w.Check(tr, "base") {
		t.Fatal("unrelated outputs forced full scan")
	}
	for i := range 100 {
		put(t, dir, fmt.Sprintf("log%03d", i), []byte("change"))
	}
	put(t, dir, "input", []byte("new"))
	if w.Check(tr, "base") {
		t.Fatal("missed managed edit after output burst")
	}
}

// No metadata shortcut may hide changes to an unrelated owned entry.
func TestLiveSyncExactOwnership(t *testing.T) {
	tr, _ := workspace(t)
	old := []File{file("a", "old"), file("z", "end")}
	if err := settle(tr, old, nil, false, nil); err != nil {
		t.Fatal(err)
	}
	root, err := tr.root()
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	s, err := load(root)
	if err != nil {
		t.Fatal(err)
	}
	base := []ws.File{describe("a", old[0].Digest, 3), describe("z", old[1].Digest, 3)}
	edits := []ws.File{describe("a", file("a", "new").Digest, 3)}
	v := tr.ObserveChanges(base, edits)
	if v == nil {
		t.Fatal("missing scoped inventory")
	}
	sizes := map[string]int64{"a": 3, "z": 3}
	release, err := tr.PinChanges(v, old, sizes)
	if err != nil {
		t.Fatal(err)
	}
	release()
	s.Sizes["z"] = 4
	if err := tr.save(s); err != nil {
		t.Fatal(err)
	}
	if sameLedger(root, v.ledger) || tr.ObserveChanges(base, edits) != nil {
		t.Fatal("missed equal-length journal mutation")
	}
	if release, err := tr.PinChanges(v, old, sizes); err == nil {
		release()
		t.Fatal("published after ownership drift")
	}
}
