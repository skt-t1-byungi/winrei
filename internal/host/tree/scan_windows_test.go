package tree

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
)

func TestLiveSyncScan(t *testing.T) {
	tr, dir := workspace(t)
	s := state{Owned: inventory{}, Sizes: map[string]int64{}}
	var files []File
	for i := range 513 { // multiple batches and a partial tail
		name := fmt.Sprintf("input-%03d", i)
		f := file(name, name)
		put(t, dir, name, f.Data)
		s.Owned[name], s.Sizes[name] = f.Digest, int64(len(f.Data))
		files = append(files, File{Name: name, Digest: f.Digest})
	}
	if err := tr.save(s); err != nil {
		t.Fatal(err)
	}
	slices.Reverse(files)
	plain, err := tr.Observe(files, false)
	if err != nil {
		t.Fatal(err)
	}
	live, err := tr.ObserveLive(files)
	if err != nil || !slices.Equal(live.Current, plain.Current) || !slices.Equal(live.Owned, plain.Owned) {
		t.Fatal("serial and live inventory differ", err)
	}

	// Retire the last path. A same-size edit to a different batch must
	// invalidate the entire transaction before any move.
	retired, edited := files[0].Name, files[400].Name
	files = files[1:]
	delete(s.Sizes, retired)
	remove := func(view *View) error {
		batch, err := tr.StageLease(files, s.Sizes, nil)
		if err != nil {
			return err
		}
		defer batch.Close()
		if _, err := batch.Match(view, nil, false); err != nil {
			return err
		}
		return batch.Resolve()
	}
	put(t, dir, edited, []byte("input-xxx"))
	if err := remove(live); !errors.Is(err, errStale) {
		t.Fatal("missed same-size edit", err)
	}
	check(t, tr, retired, retired)
	put(t, dir, edited, []byte(edited))

	writer, err := os.OpenFile(filepath.Join(dir, edited), os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = tr.ObserveLive(files)
	writer.Close()
	if err == nil {
		t.Fatal("ignored locked file")
	}
	live, err = tr.ObserveLive(files)
	if err != nil {
		t.Fatal(err)
	}
	if err := remove(live); err != nil {
		t.Fatal(err)
	}
	after, err := tr.ObserveLive(files)
	if err != nil || !slices.Equal(after.Current, plain.Current[:len(files)]) || !slices.Equal(after.Current, after.Owned) {
		t.Fatal("retirement mismatch", err)
	}
}

func TestLiveSyncScanBudget(t *testing.T) {
	tr, dir := workspace(t)
	put(t, dir, "file", []byte("abc"))
	root, err := tr.root()
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	var total atomic.Int64
	total.Store(v1.MaxInputSize - 3)
	if got := inspect(root, "file", new(copyBuffer), &total); got.err != nil || got.size != 3 {
		t.Fatal("exact limit", got.err)
	}
	if got := inspect(root, "file", new(copyBuffer), &total); !errors.Is(got.err, ErrLimit) {
		t.Fatal("exceeded shared budget", got.err)
	}
}
