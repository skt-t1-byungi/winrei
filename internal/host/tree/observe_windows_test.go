package tree

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func BenchmarkJournalReadback(b *testing.B) {
	base := b.TempDir()
	tr, err := Open(base)
	if err != nil {
		b.Fatal(err)
	}
	s := state{Owned: inventory{}, Sizes: map[string]int64{}}
	for i := range 1024 {
		name := fmt.Sprintf("file-%04d", i)
		s.Owned[name] = sha256.Sum256(nil)
		s.Sizes[name] = 0
	}
	if err := tr.save(s); err != nil {
		b.Fatal(err)
	}
	const target = "file-0900"
	if err := os.WriteFile(filepath.Join(base, "work", target), nil, 0600); err != nil {
		b.Fatal(err)
	}
	view, err := tr.Observe(nil, false)
	if err != nil {
		b.Fatal(err)
	}
	defer view.ReleaseReads()
	for _, run := range []struct {
		name     string
		reviewed *View
	}{{"reload", nil}, {"pinned", view}} {
		b.Run(run.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				f, file, err := tr.OpenRead(target, run.reviewed)
				if err != nil {
					b.Fatal(err)
				}
				if f.Close() != nil || !view.Has(file) {
					b.Fatal("invalid readback")
				}
			}
		})
	}
}
