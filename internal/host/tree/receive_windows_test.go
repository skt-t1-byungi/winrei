package tree

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
)

// Generate input without retaining a payload-sized backing array.
type fill byte

func (v fill) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = byte(v)
	}
	return len(p), nil
}

func filled(t testing.TB, size int64, v fill) File {
	t.Helper()
	h := sha256.New()
	if _, err := io.CopyN(h, v, size); err != nil {
		t.Fatal(err)
	}
	return File{Name: "large.bin", Digest: digest(h.Sum(nil))}
}

func install(t testing.TB, tr *Tree, files []File, sizes map[string]int64, streams map[string]io.Reader) {
	t.Helper()
	batch, err := tr.Stage(files, sizes, streams)
	if err != nil {
		t.Fatal(err)
	}
	err = batch.Resolve()
	if e := errors.Join(err, batch.Close()); e != nil {
		t.Fatal(e)
	}
	release, err := tr.Pin(files, sizes)
	if err != nil {
		t.Fatal(err)
	}
	release()
}

func TestIncrementalStream(t *testing.T) {
	tr, dir := workspace(t)
	const size = 16 << 20
	large := filled(t, size, 0x81)
	notes := file("notes", "old")
	empty := file("empty", "")
	empty.Data = nil
	files := []File{large, notes, empty}
	sizes := map[string]int64{large.Name: size, notes.Name: 3, empty.Name: 0}
	install(t, tr, files, sizes, map[string]io.Reader{
		large.Name: io.LimitReader(fill(0x81), size),
		empty.Name: strings.NewReader(""),
	})
	path := filepath.Join(dir, large.Name)
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	files[1] = file("notes", "new")
	files[1].Data = nil
	install(t, tr, files, sizes, map[string]io.Reader{"notes": iotest.OneByteReader(strings.NewReader("new"))})
	after, err := os.Stat(path)
	if err != nil || !os.SameFile(before, after) {
		t.Fatal("replaced unchanged file", err)
	}
	check(t, tr, "notes", "new")
	check(t, tr, "empty", "")

	// Simulate a local edit of the same length while the transfer is pending.
	files[1] = file("notes", "mac")
	files[1].Data = nil
	batch, err := tr.Stage(files, sizes, map[string]io.Reader{"notes": strings.NewReader("mac")})
	if err != nil {
		t.Fatal(err)
	}
	put(t, dir, "notes", []byte("win"))
	var conflict *Conflict
	if err := batch.Resolve(); !errors.As(err, &conflict) || conflict.Name != "notes" {
		t.Fatal("missed Windows edit", err)
	}
	if err := batch.Close(); err != nil {
		t.Fatal(err)
	}
	check(t, tr, "notes", "win")
}

func TestInvalidStreams(t *testing.T) {
	tr, _ := workspace(t)
	a := file("a", "a")
	b := file("b", "")
	b.Data = nil
	sizes := map[string]int64{"a": 1, "b": 0}
	broken := errors.New("read failure")
	for name, streams := range map[string]map[string]io.Reader{
		"nil":            {"b": nil},
		"unexpected":     {"extra": strings.NewReader("")},
		"duplicate":      {"a": strings.NewReader("a")},
		"empty-overflow": {"b": strings.NewReader("b")},
		"failure":        {"b": iotest.ErrReader(broken)},
	} {
		t.Run(name, func(t *testing.T) {
			if batch, err := tr.Stage([]File{a, b}, sizes, streams); err == nil {
				batch.Close()
				t.Fatal("invalid stream accepted")
			} else if name == "failure" && !errors.Is(err, broken) {
				t.Fatal("lost read failure", err)
			}
		})
	}
}

func TestStagedRollback(t *testing.T) {
	tr, dir := workspace(t)
	syncFiles(t, tr, file("a", "old"), file("b", "old"))
	a, b := file("a", "new"), file("b", "new")
	a.Data, b.Data = nil, nil
	batch, err := tr.Stage([]File{a, b}, map[string]int64{"a": 3, "b": 3}, map[string]io.Reader{
		"a": strings.NewReader("new"), "b": strings.NewReader("new"),
	})
	if err != nil {
		t.Fatal(err)
	}
	// The second file fails its final handle check after the first swap.
	put(t, tr.base, batch.staged["b"].incoming(), []byte("bad"))
	if err := batch.Resolve(); !errors.Is(err, errStale) {
		t.Fatal("accepted mutated staging", err)
	}
	if err := batch.Close(); err != nil {
		t.Fatal(err)
	}
	check(t, tr, "a", "old")
	check(t, tr, "b", "old")
	if path, err := tr.Dir("."); err != nil || path != dir {
		t.Fatal("did not reconcile", err)
	}
}

// Measure staging, durable replacement and the final admission pin together.
// Unchanged iterations send zero bytes but still inspect and pin the file.
func BenchmarkReceive(b *testing.B) {
	for _, size := range []int64{256 << 10, 32 << 20} {
		for _, kind := range []string{"changed", "unchanged"} {
			b.Run(fmt.Sprintf("%dKiB/%s", size>>10, kind), func(b *testing.B) {
				tr, err := Open(b.TempDir())
				if err != nil {
					b.Fatal(err)
				}
				variants := []File{filled(b, size, 0), filled(b, size, 1)}
				sizes := map[string]int64{"large.bin": size}
				install(b, tr, variants[:1], sizes, map[string]io.Reader{"large.bin": io.LimitReader(fill(0), size)})
				var streams map[string]io.Reader
				i := 0
				var sent int64
				b.ReportAllocs()
				for b.Loop() {
					var source *io.LimitedReader
					if kind == "changed" {
						i = 1 - i
						source = &io.LimitedReader{R: fill(i), N: size}
						streams = map[string]io.Reader{"large.bin": source}
					}
					install(b, tr, variants[i:i+1], sizes, streams)
					if source != nil {
						sent += size - source.N
					}
				}
				b.ReportMetric(float64(sent)/float64(b.N), "sent-B/op")
			})
		}
	}
}

// Check runs the whole replacement preflight and keeps nothing pinned.
func (tr *Transfer) Check(approved ...Conflict) error {
	release, err := tr.PinReplacement(approved...)
	if err == nil {
		release()
	}
	return err
}

func TestReplacementPreflightDoesNotRetireProtectedFiles(t *testing.T) {
	for _, mode := range []string{"read-only", "extra-stream"} {
		t.Run(mode, func(t *testing.T) {
			tree, dir := workspace(t)
			syncFiles(t, tree, file("source", "old"))
			if mode == "read-only" {
				path := filepath.Join(dir, "source")
				if err := os.Chmod(path, 0400); err != nil {
					t.Fatal(err)
				}
				defer os.Chmod(path, 0600)
			} else {
				put(t, dir, "source:note", []byte("keep"))
			}
			tr, err := tree.Stage([]File{file("source", "new")}, map[string]int64{"source": 3}, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer tr.Close()
			if tr.Check() == nil {
				t.Fatal("unsafe replacement allowed")
			}
			check(t, tree, "source", "old")
		})
	}
}

func TestReviewRejectsChangedStaging(t *testing.T) {
	for _, event := range []string{"content", "identity", "stream"} {
		t.Run(event, func(t *testing.T) {
			tr, dir := workspace(t)
			syncFiles(t, tr, file("a", "old"))
			a := file("a", "new")
			a.Data = nil
			stage, err := tr.Stage([]File{a}, map[string]int64{"a": 3}, map[string]io.Reader{"a": strings.NewReader("new")})
			if err != nil {
				t.Fatal(err)
			}
			release, err := stage.PinReplacement()
			if err != nil {
				t.Fatal("valid staging rejected", err)
			}
			name := stage.staged["a"].incoming()
			if err := os.WriteFile(filepath.Join(tr.base, name), []byte("bad"), 0600); err == nil {
				release()
				t.Fatal("staged bytes writable during graceful close")
			}
			release()
			switch event {
			case "identity":
				if err = os.Rename(filepath.Join(tr.base, name), filepath.Join(tr.base, "earlier")); err != nil {
					t.Fatal(err)
				}
				put(t, tr.base, name, []byte("new"))
			case "content":
				put(t, tr.base, name, []byte("bad"))
			case "stream":
				put(t, tr.base, name+":note", []byte("keep"))
			}
			if err = stage.Check(); err == nil {
				t.Fatal("would close an app before discovering invalid staging")
			}
			err = stage.Close()
			if event != "content" {
				if err == nil {
					t.Fatal("silently removed unowned staging")
				}
				if _, e := os.Stat(filepath.Join(tr.base, name)); e != nil {
					t.Fatal("lost foreign entry", e)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			check(t, tr, "a", "old")
			if path, err := tr.Dir("."); err != nil || path != dir {
				t.Fatal("modified live workspace")
			}
		})
	}
}
