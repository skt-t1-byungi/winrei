package tree

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	stdhash "hash"
	"io"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/host/local"
	ws "github.com/skt-t1-byungi/winrei/internal/workspace"
)

// One cursor belongs to one uninterrupted registration. A full Begin,
// invalidation or job exit drops the pointer even if the input ID is reused.
type audit struct {
	started   time.Time
	startID   string
	files     []ws.File
	next      int
	left      int64
	pending   *os.File
	partial   stdhash.Hash
	remaining int64
}

// An already admitted pass can cross the 35-second admission deadline.
// Never extend it indefinitely by admitting or restarting more passes.
func (w *Watch) fresh() bool {
	age := time.Since(w.armed)
	return age < 35*time.Second || w.audit != nil && age < 40*time.Second
}

// SuspendAudit lets a waiting writer run before the next batch. Drain and
// release all non-share-delete handles before the first move. Do not resume
// until verification, ownership publication and Advance (or invalidation).
func (w *Watch) SuspendAudit() func() {
	w.moves.Lock()
	w.mu.Lock()
	if w.audit != nil && !w.audit.discard() {
		w.reset()
	}
	w.mu.Unlock()
	return w.moves.Unlock
}

// Audit reads the whole live input, without snapshots or journal recovery.
// The caller serializes audits per job and checks authorization between
// batches. A miss must be reconciled on the ordinary writer path.
func (w *Watch) Audit(ctx context.Context, t *Tree, files int, bytes int64, check func() error) (v1.Audited, error) {
	a := &audit{left: min(bytes, v1.MaxInputSize)}
	defer func() {
		w.mu.Lock()
		if w.audit == a {
			if !a.discard() {
				w.reset()
			}
			w.audit = nil
		}
		w.mu.Unlock()
	}()
	for {
		select {
		case <-ctx.Done():
			return v1.Audited{}, ctx.Err()
		default:
		}
		result, more, err := w.step(ctx, t, a, files, bytes, check)
		if !more {
			return result, err
		}
	}
}

func (w *Watch) step(ctx context.Context, t *Tree, a *audit, files int, bytes int64, check func() error) (v1.Audited, bool, error) {
	w.moves.RLock()
	defer w.moves.RUnlock()
	// Waiting for publication can outlive the authorization that admitted
	// this request. Check it again after the wait, outside the watch mutex.
	var miss v1.Audited
	if err := ctx.Err(); err != nil {
		return miss, false, err
	}
	if err := check(); err != nil {
		return miss, false, err
	}
	// Close also takes this mutex. No read pins survive job exit and a
	// discrepancy invalidates the registration before a writer can proceed.
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return miss, false, err
	}
	if w.dir == nil || w.input == "" || a.startID != "" && w.audit != a {
		return miss, false, nil
	}
	if !w.fresh() || !w.clean(t, nil) {
		w.reset()
		return miss, false, nil
	}
	switch {
	case a.startID == "":
		a.started, a.startID = time.Now(), w.input
		w.audit = a
		var err error
		a.files, err = w.records(t, files, bytes)
		if a.files == nil {
			w.reset()
			return miss, false, err
		}
	case a.next < len(a.files):
		if !a.batch(t) {
			w.reset()
			return miss, false, nil
		}
	default:
		current, err := w.records(t, files, bytes)
		if current == nil || !w.fresh() || !w.clean(t, nil) {
			w.reset()
			return miss, false, err
		}
		if err := ctx.Err(); err != nil {
			return miss, false, err
		}
		w.armed = a.started
		w.audit = nil
		return v1.Audited{StartID: a.startID, EndID: w.input}, false, nil
	}
	return miss, true, nil
}

// Compare the actual ownership and accepted records at both boundaries.
// Only a pinned, committed replacement can advance the ID between them.
func (w *Watch) records(t *Tree, files int, bytes int64) ([]ws.File, error) {
	var base []ws.File
	if local.Read(filepath.Join(t.base, "accepted.dat"), &base) != nil || len(base) == 0 || v1.CheckManifest(base, w.input) != nil {
		return nil, nil
	}
	if len(base) > files {
		return nil, ErrLimit
	}
	for _, f := range base {
		if f.Size > bytes {
			return nil, ErrLimit
		}
		bytes -= f.Size
	}
	root, err := t.root()
	if err != nil {
		return nil, nil
	}
	defer root.Close()
	s, err := load(root)
	if err != nil || !s.matches(base) {
		return nil, nil
	}
	return base, nil
}

const auditBytes = 8 << 20

// Cap a turn by bytes and file count. Reject an oversized disk batch
// before hashing it. Debit the same budget across intervening commits.
func (a *audit) batch(t *Tree) bool {
	root, err := t.root()
	if err != nil {
		return false
	}
	defer root.Close()
	if f := a.files[a.next]; f.Size > auditBytes {
		return a.large(root, f)
	}
	names := make([]string, 0, 256)
	var size int64
	for _, f := range a.files[a.next:] {
		if len(names) == cap(names) || f.Size > auditBytes-size {
			break
		}
		size += f.Size
		names = append(names, f.Path)
	}
	if len(names) == 0 || size > a.left {
		return false
	}
	a.left -= size
	var total atomic.Int64
	total.Store(v1.MaxInputSize - size)
	for name, got := range scanBatch(root, names, true, &total) {
		if got.err != nil || !got.Present || describe(name, got.Digest, got.size) != a.files[a.next] {
			return false
		}
		a.next++
	}
	return true
}

// A large file must be hashed through one unbroken read handle. Never
// splice together two versions. Release the pin before a waiting commit,
// on cancellation or on watch reset. Restart any interrupted hash from
// byte zero and count even discarded reads towards the pass limit.
func (a *audit) large(root *os.File, f ws.File) bool {
	if a.pending == nil {
		if f.Size > a.left {
			return false
		}
		var err error
		a.pending, err = atSize(root, workPath(f.Path), read, false, &a.remaining)
		if err != nil || a.remaining != f.Size {
			return false
		}
		a.partial = sha256.New()
	}
	size := min(a.remaining, int64(auditBytes))
	n, err := copyBytes(a.partial, io.LimitReader(a.pending, size))
	if err != nil || n != size {
		return false
	}
	a.left -= n
	a.remaining -= n
	if a.remaining == 0 {
		if hex.EncodeToString(a.partial.Sum(nil)) != f.SHA256 || !a.discard() {
			return false
		}
		a.next++
	}
	return true
}

func (a *audit) discard() bool {
	if a.pending == nil {
		return true
	}
	err := a.pending.Close()
	a.pending, a.partial = nil, nil
	return err == nil
}
