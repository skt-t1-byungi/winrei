package tree

import (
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
	started time.Time
	startID string
	files   []ws.File
	next    int
	left    int64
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
	return w.moves.Unlock
}

// Audit reads the whole live input, without snapshots or journal recovery.
// The caller serializes audits per job and checks authorization between
// batches. A miss must be reconciled on the ordinary writer path.
func (w *Watch) Audit(t *Tree, files int, bytes int64, check func() error) (v1.Audited, error) {
	a := &audit{left: min(bytes, v1.MaxInputSize)}
	defer func() {
		w.mu.Lock()
		if w.audit == a {
			w.audit = nil
		}
		w.mu.Unlock()
	}()
	for {
		if err := check(); err != nil {
			return v1.Audited{}, err
		}
		result, more, err := w.step(t, a, files, bytes)
		if !more {
			return result, err
		}
	}
}

func (w *Watch) step(t *Tree, a *audit, files int, bytes int64) (v1.Audited, bool, error) {
	w.moves.RLock()
	defer w.moves.RUnlock()
	// Close also takes this mutex. No open handles survive a batch or the
	// job's workspace lock, and an observed miss is invalidated atomically.
	w.mu.Lock()
	defer w.mu.Unlock()
	var miss v1.Audited
	if w.dir == nil || w.input == "" || w.audit != nil && w.audit != a || a.startID != "" && w.audit != a {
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

// Cap a turn by bytes as well as file count. A single larger file needs
// ordinary reconciliation. Reject an oversized disk version before hashing
// it, and debit the aggregate budget even across intervening replacements.
func (a *audit) batch(t *Tree) bool {
	const limit = 8 << 20
	names := make([]string, 0, 256)
	var size int64
	for _, f := range a.files[a.next:] {
		if len(names) == cap(names) || f.Size > limit-size {
			break
		}
		size += f.Size
		names = append(names, f.Path)
	}
	if len(names) == 0 || size > a.left {
		return false
	}
	a.left -= size
	root, err := t.root()
	if err != nil {
		return false
	}
	defer root.Close()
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
