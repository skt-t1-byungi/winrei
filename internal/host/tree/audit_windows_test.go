package tree

import (
	"context"
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/host/local"
	ws "github.com/skt-t1-byungi/winrei/internal/workspace"
)

// Create a matching registry independently of the directory notification.
// Tests can change disk content *before* arming it to model a dropped event.
func auditFixture(t *testing.T, data []byte) (*Tree, string, []ws.File) {
	t.Helper()
	tr, dir := workspace(t)
	put(t, dir, "source", data)
	d := sha256.Sum256(data)
	files := []ws.File{describe("source", d, int64(len(data)))}
	if err := tr.save(state{Owned: inventory{"source": d}, Sizes: map[string]int64{"source": int64(len(data))}}); err != nil {
		t.Fatal(err)
	}
	if err := local.Write(filepath.Join(tr.base, "accepted.dat"), files); err != nil {
		t.Fatal(err)
	}
	return tr, dir, files
}

func TestLiveSyncAuditCoverage(t *testing.T) {
	tr, dir, files := auditFixture(t, []byte("mac"))
	id := ws.InputID(files)
	var w Watch
	defer w.Close()
	arm := func() {
		w.Begin(tr)
		w.Confirm(id, files)
	}
	run := func(between func()) v1.Audited {
		t.Helper()
		n := 0
		got, err := w.Audit(t.Context(), tr, 1, 3, func() error {
			n++
			if n == 2 && between != nil {
				between()
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	arm()
	w.armed = time.Now().Add(-30 * time.Second)
	if got := run(func() {
		w.armed = time.Now().Add(-36 * time.Second)
		if !w.Check(tr, id) {
			t.Fatal("active pass expired early")
		}
	}); got != (v1.Audited{StartID: id, EndID: id}) || time.Since(w.armed) > 10*time.Second {
		t.Fatal("not renewed", got)
	}
	if got := run(func() {
		w.armed = time.Now().Add(-41 * time.Second)
	}); got != (v1.Audited{}) || w.Check(tr, id) {
		t.Fatal("unbounded grace", got)
	}
	arm()
	if got := run(arm); got != (v1.Audited{}) || !w.Check(tr, id) {
		t.Fatal("old cursor adopted or invalidated replacement registration")
	}
	if got := run(func() {
		if err := tr.save(state{Owned: inventory{}}); err != nil {
			t.Fatal(err)
		}
	}); got != (v1.Audited{}) || w.Check(tr, id) {
		t.Fatal("ignored ownership change")
	}
	d := sha256.Sum256([]byte("mac"))
	if err := tr.save(state{Owned: inventory{"source": d}, Sizes: map[string]int64{"source": 3}}); err != nil {
		t.Fatal(err)
	}
	put(t, dir, "source", []byte("win"))
	arm()
	if !w.Check(tr, id) {
		t.Fatal("test expected no notification")
	}
	if got := run(nil); got != (v1.Audited{}) || w.Check(tr, id) {
		t.Fatal("ignored different bytes without notification")
	}
	check(t, tr, "source", "win")
}

func TestLiveSyncAuditLargeFile(t *testing.T) {
	data := make([]byte, auditBytes+1)
	data[len(data)-1] = 1
	tr, dir, files := auditFixture(t, data)
	id := ws.InputID(files)
	var w Watch
	defer w.Close()
	size := int64(len(data))
	for _, tc := range []struct {
		name   string
		limit  int64
		cancel bool
	}{
		{"restart", size + auditBytes, false},
		{"cancel", size, true},
		{"insufficient", size + auditBytes - 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w.Begin(tr)
			w.Confirm(id, files)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			probe := auditPoll{ctx, func() {
				if w.audit == nil || w.audit.pending == nil || w.audit.left != tc.limit-auditBytes {
					return
				}
				if w.audit.remaining != 1 {
					t.Fatal("lost partial digest")
				}
				if tc.cancel {
					cancel()
					return
				}
				resume := w.SuspendAudit()
				defer resume()
				if w.audit.pending != nil {
					t.Fatal("pin would block move")
				}
			}}
			got, err := w.Audit(probe, tr, 1, tc.limit, func() error { return nil })
			if w.audit != nil {
				t.Fatal("leaked cursor")
			}
			if tc.cancel {
				if !errors.Is(err, context.Canceled) || got != (v1.Audited{}) {
					t.Fatal(got, err)
				}
			} else if err != nil || (got.EndID == id) != (tc.limit == size+auditBytes) {
				t.Fatal("discarded read budget or stale partial digest", got, err)
			}
			f, err := os.OpenFile(filepath.Join(dir, "source"), os.O_WRONLY, 0)
			if err != nil {
				t.Fatal("pin still held", err)
			}
			f.Close()
		})
	}
}

// Run the probe outside both locks, at the pre-wait cancellation poll.
type auditPoll struct {
	context.Context
	poll func()
}

func (ctx auditPoll) Done() <-chan struct{} {
	ctx.poll()
	return ctx.Context.Done()
}

func TestLiveSyncAuditCancelledBehindWriter(t *testing.T) {
	tr, _, files := auditFixture(t, []byte("mac"))
	var w Watch
	defer w.Close()
	w.Begin(tr)
	w.Confirm(ws.InputID(files), files)
	armed := w.armed
	resume := w.SuspendAudit()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	waiting := make(chan struct{})
	probe := auditPoll{ctx, func() { close(waiting) }}
	result := make(chan error, 1)
	checks := 0
	go func() {
		_, err := w.Audit(probe, tr, 1, 3, func() error { checks++; return nil })
		result <- err
	}()
	<-waiting
	cancel()
	resume()
	if err := <-result; !errors.Is(err, context.Canceled) || checks != 0 || w.armed != armed || w.audit != nil {
		t.Fatal(err, checks, w.armed, armed)
	}
}
