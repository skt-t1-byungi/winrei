package tree

import (
	"crypto/sha256"
	"errors"
	"io"
	"iter"
	"os"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
)

type observation struct {
	version
	size int64
	err  error
}

func inspect(root *os.File, name string, buf *copyBuffer, total *atomic.Int64) observation {
	var size int64
	f, err := atSize(root, workPath(name), read, false, &size)
	if errors.Is(err, os.ErrNotExist) {
		return observation{}
	}
	if err != nil {
		return observation{err: err}
	}
	defer f.Close()
	// Reserve bytes before reading. All workers share one budget per pass.
	if size < 0 || total != nil && (size > v1.MaxFileSize || total.Add(size) > v1.MaxInputSize) {
		return observation{err: ErrLimit}
	}
	h := sha256.New()
	n, err := io.CopyBuffer(h, io.LimitReader(f, size+1), buf[:])
	if err == nil && n != size {
		err = errStale
	}
	return observation{version{digest(h.Sum(nil)), true}, n, err}
}

// Consume results in manifest order. Join each batch and close all read
// handles before a caller can return, start moving files or roll back.
func scanFiles(root *os.File, names []string, live, bounded bool) iter.Seq2[string, observation] {
	var total *atomic.Int64
	if bounded {
		total = new(atomic.Int64)
	}
	return scanBatch(root, names, live, total)
}

func scanBatch(root *os.File, names []string, live bool, total *atomic.Int64) iter.Seq2[string, observation] {
	return func(yield func(string, observation) bool) {
		const batchSize = 256
		if !live || len(names) < batchSize {
			buf := scratch.Get().(*copyBuffer)
			defer buf.release()
			for _, name := range names {
				if !yield(name, inspect(root, name, buf, total)) {
					return
				}
			}
			return
		}
		workers := min(4, runtime.GOMAXPROCS(0))
		var results [batchSize]observation
		for batch := range slices.Chunk(names, batchSize) {
			// A failure invalidates its suffix. Finish only earlier checks
			// so errors are still reported in manifest order.
			var end atomic.Int32
			end.Store(int32(len(batch)))
			var wg sync.WaitGroup
			for i := range workers {
				wg.Go(func() {
					buf := scratch.Get().(*copyBuffer)
					defer buf.release()
					for j := i; j < int(end.Load()); j += workers {
						results[j] = inspect(root, batch[j], buf, total)
						if results[j].err != nil {
							for n := end.Load(); int32(j) < n; n = end.Load() {
								if end.CompareAndSwap(n, int32(j)) {
									break
								}
							}
							return
						}
					}
				})
			}
			wg.Wait()
			for i, name := range batch {
				if !yield(name, results[i]) || results[i].err != nil {
					return
				}
			}
		}
	}
}
