//go:build unix && winrei_sync

package client

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"github.com/skt-t1-byungi/winrei/internal/workspace/workspacetest"
)

// Keep this connection independent of the scripted writer. In particular,
// nothing reads the writer's mutable input from another goroutine.
type auditChannel struct {
	channel
	started chan v1.Target
	finish  chan v1.Audited
	closed  chan struct{}
}

func (a *auditChannel) Call(ctx context.Context, op string, req, res any) error {
	switch op {
	case "status":
		*res.(*v1.Status) = v1.Status{Access: "allowed"}
		return nil
	case "audit":
		a.started <- req.(*v1.Audit).Target
		select {
		case <-ctx.Done():
			return ctx.Err()
		case r, ok := <-a.finish:
			if !ok {
				return sshwire.ErrConnection
			}
			*res.(*v1.Audited) = r
			return nil
		}
	}
	return errors.New("unexpected operation on audit channel")
}

func (a *auditChannel) Close() error { close(a.closed); return nil }

func TestLiveSyncAuditOverlap(t *testing.T) {
	for _, mode := range []string{"overlap", "missed", "unsupported", "lost", "miss", "cancel", "full"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			c, pc := scripted(t)
			o, err := c.Run(ctx, Options{Program: "serve", Dir: ".", Live: true, Background: true})
			if err != nil {
				t.Fatal(err)
			}
			job, err := c.syncTarget(o.RunID)
			if err != nil {
				t.Fatal(err)
			}
			ac := &auditChannel{started: make(chan v1.Target, 1), finish: make(chan v1.Audited, 1), closed: make(chan struct{})}
			c.Host = &remote{open: func(ctx context.Context, k contract.Key, caps []string) (channel, error) {
				if !slices.Contains(caps, v1.AuditCapability) {
					return pc.open(ctx, k, caps)
				}
				if mode == "unsupported" {
					return nil, sshwire.Fault("unsupported")
				}
				return ac, nil
			}}
			var w watchBase
			defer w.stopAudit()
			var edits []string
			w.poll = func(bool) watchEvents { b := watchEvents{paths: edits}; edits = nil; return b }
			first, err := c.sync(ctx, job, &w, nil)
			if err != nil || w.poll == nil {
				t.Fatal("lost watcher", err)
			}
			w.fullAfter = time.Now().Add(-time.Second)
			if mode == "missed" {
				workspacetest.Write(t, c.Root, "empty", "missed")
			}
			if mode == "unsupported" {
				paths, err := w.wait(ctx, c, job, c.Root)
				if err != nil || paths != nil || w.audit != nil {
					t.Fatal(paths, err)
				}
				return
			}
			w.beginAudit(ctx, c, job)
			a := w.audit
			select {
			case q := <-ac.started:
				if q.Key != pc.result.Key || q.RunID != o.RunID {
					t.Fatal(q)
				}
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			switch mode {
			case "cancel", "full":
				if mode == "cancel" {
					w.stopAudit()
				} else {
					workspacetest.Write(t, c.Root, "new", "created")
					r, err := c.sync(ctx, job, &w, []string{"new"})
					if err != nil || r.Scope != "" || r.Sent != 1 {
						t.Fatal(r, err)
					}
				}
				select {
				case <-ac.closed:
				default:
					t.Fatal("worker not joined")
				}
				if w.audit != nil || a.pc.StartID != "" {
					t.Fatal("stale audit survived")
				}
				return
			case "overlap":
				for _, s := range []string{"first", "second", ""} {
					workspacetest.Write(t, c.Root, "empty", s)
					edits = []string{"empty"}
					paths, err := w.wait(ctx, c, job, c.Root)
					if err != nil || !slices.Equal(paths, []string{"empty"}) {
						t.Fatal("save waited for audit", paths, err)
					}
					r, err := c.sync(ctx, job, &w, paths)
					if err != nil || r.Scope != "changes" || r.Sent != 1 || r.InputID != workspace.InputID(pc.input) || w.audit != a {
						t.Fatal(r, err)
					}
				}
				if len(a.history) != 4 || w.manifest.InputID != first.InputID {
					t.Fatal("lost version during ABA")
				}
				ac.finish <- v1.Audited{StartID: a.history[1], EndID: a.history[2]}
			case "missed":
				ac.finish <- v1.Audited{StartID: first.InputID, EndID: first.InputID}
			case "miss":
				ac.finish <- v1.Audited{}
			case "lost":
				close(ac.finish)
			}
			<-a.done
			if mode == "overlap" {
				// The next event and a stale preview are re-read together.
				workspacetest.Write(t, c.Root, "empty", "newest")
				edits = []string{"empty"}
			}
			paths, err := w.wait(ctx, c, job, c.Root)
			if err != nil || w.audit != nil {
				t.Fatal(err)
			}
			if mode == "miss" || mode == "lost" {
				if paths != nil || w.fullAfter.After(time.Now()) {
					t.Fatal("failed audit extended coverage")
				}
				return
			}
			if !slices.Equal(paths, []string{"empty"}) || w.fullAfter != a.started.Add(auditInterval) {
				t.Fatal(paths, w.fullAfter)
			}
			r, err := c.sync(ctx, job, &w, paths)
			if err != nil || r.Scope != "changes" || r.Sent != 1 || pc.starts != 1 {
				t.Fatal(r, err)
			}
			want := "newest"
			if mode == "missed" {
				want = "missed"
			}
			if string(pc.uploads[len(pc.uploads)-1]) != want {
				t.Fatal("stale audit content published")
			}
		})
	}
}

func TestLiveSyncAuditCoverage(t *testing.T) {
	m := workspace.Manifest{SelectionID: "rules", WorkspaceID: "work", InputID: "end", Files: []workspace.File{{Path: "file"}}}
	a := watchAudit{mac: m, pc: v1.Audited{StartID: "start", EndID: "end"}, history: []string{"start", "end"}}
	if b := a.compare(m); b.full || len(b.paths) != 0 {
		t.Fatal("idle audit should not emit")
	}
	for _, change := range []func(*watchAudit){
		func(a *watchAudit) { a.pc.StartID = "end"; a.pc.EndID = "start" },
		func(a *watchAudit) { a.pc.EndID = "foreign" },
		func(a *watchAudit) { a.history = append(a.history, "newer") },
		func(a *watchAudit) { a.mac.WorkspaceID = "another" },
		func(a *watchAudit) { a.mac.SelectionID = "changed" },
		func(a *watchAudit) { a.mac.Files = nil },
		func(a *watchAudit) { a.mac.Files = []workspace.File{{Path: "FILE"}} },
	} {
		bad := a
		change(&bad)
		if !bad.compare(m).full {
			t.Fatal("accepted ambiguous audit", bad)
		}
	}
}

func TestLiveSyncAuditRecheckedAfterPreview(t *testing.T) {
	a := watchAudit{mac: workspace.Manifest{Files: []workspace.File{{Path: "changed"}, {Path: "missed"}}},
		pc: v1.Audited{StartID: "base", EndID: "next"}, history: []string{"base"}, read: make(chan struct{})}
	m := workspace.Manifest{InputID: "next", Files: []workspace.File{{Path: "changed", Size: 1}, {Path: "missed", Size: 2}}}
	if a.afterRead() {
		t.Fatal("preview still running")
	}
	a.advance("other", []string{"missed"}, a.afterRead())
	close(a.read)
	a.advance("next", []string{"changed"}, a.afterRead())
	if b := a.compare(m); b.full || !slices.Equal(b.paths, []string{"missed"}) {
		t.Fatal("stale observation or missed edit", b)
	}
}
