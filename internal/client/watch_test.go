//go:build unix && winrei_sync

package client

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"github.com/skt-t1-byungi/winrei/internal/workspace/workspacetest"
)

func TestLiveSyncPaths(t *testing.T) {
	raw := "/root/sub/a\x00/root/sub/a\x00/root/file\x00"
	if b := watchPaths("/root", raw); b.full || !slices.Equal(b.paths, []string{"sub/a", "file"}) {
		t.Fatal(b)
	}
	var flood strings.Builder
	for i := range 257 {
		fmt.Fprintf(&flood, "/root/file%d\x00", i)
	}
	w := watchBase{poll: func(bool) watchEvents { return watchPaths("/root", raw+flood.String()) }}
	if b := w.candidates(t.Context(), "/root", false); !b.full || len(b.paths) > 0 {
		t.Fatal("more than 256 candidates", b)
	}
	for i := 257; i <= maxWatchEvents; i++ {
		fmt.Fprintf(&flood, "/root/file%d\x00", i)
	}
	for _, bad := range []string{flood.String(), "/root/a", "/root2/a\x00", "/root/.\x00", "/root/a/../b\x00", "/root/\xff\x00", "/root/a\\b\x00"} {
		if b := watchPaths("/root", raw+bad); !b.full || len(b.paths) > 0 {
			t.Fatal("ignored questionable event", b)
		}
	}
}

func TestLiveSyncChangeScope(t *testing.T) {
	for _, mode := range []string{"apply", "declined", "older-peer", "expired", "lost-ack", "fault", "unchanged", "addition", "missed-event"} {
		t.Run(mode, func(t *testing.T) {
			ctx := t.Context()
			c, pc := scripted(t)
			pc.noChanges = mode == "older-peer"
			o, err := c.Run(ctx, Options{Program: "serve", Dir: ".", Live: true, Background: true})
			if err != nil {
				t.Fatal(err)
			}
			job, err := c.syncTarget(o.RunID)
			if err != nil {
				t.Fatal(err)
			}
			var w watchBase
			first, err := c.sync(ctx, job, &w, nil)
			if err != nil || first.Scope != "" || first.InputID == "" || w.manifest.InputID != first.InputID || pc.changeCalls != 0 {
				t.Fatal(first, err)
			}
			path := "empty"
			if mode == "addition" {
				path = "new.txt"
			}
			if mode != "unchanged" {
				workspacetest.Write(t, c.Root, path, "1234")
			}
			if mode == "expired" {
				w.fullAfter = time.Now().Add(-time.Second)
			}
			if mode == "missed-event" {
				workspacetest.Write(t, c.Root, "한글.txt", "also changed")
			}
			if mode == "fault" {
				pc.changeErr = context.DeadlineExceeded
			}
			pc.dropCommit = mode == "lost-ack"
			pc.declineChanges = mode == "declined"
			deadline := w.fullAfter
			before := len(pc.uploads)
			r, err := c.sync(ctx, job, &w, []string{path})
			switch mode {
			case "lost-ack", "fault":
				want, n := error(sshwire.ErrConnection), 1
				if mode == "fault" {
					want, n = context.DeadlineExceeded, 0
				}
				if !errors.Is(err, want) || len(pc.uploads) != before+n || w.manifest.InputID != first.InputID || r.InputID != "" {
					t.Fatal("uncertain write replay or false receipt", err, r)
				}
				if mode == "lost-ack" {
					fresh, err := c.sync(ctx, job, &watchBase{}, nil)
					if err != nil || fresh.Sent != 0 || fresh.Scope != "" || fresh.InputID == first.InputID || len(pc.uploads) != before+1 {
						t.Fatal(fresh, err)
					}
				}
				return
			case "unchanged":
				if r.InputID != "" || err != nil || deadline != w.fullAfter || pc.changeCalls != 0 {
					t.Fatal(r, err)
				}
				return
			case "apply", "missed-event":
				if pc.changeCalls != 1 || r.Scope != "changes" || !slices.Equal(r.Paths, []string{path}) || w.fullAfter != deadline {
					t.Fatal("not scoped", pc.changeCalls, r)
				}
			default:
				if r.Scope != "" || len(r.Paths) > 0 || !w.fullAfter.After(deadline) {
					t.Fatal("not a full inspection", r)
				}
			}
			if err != nil || w.manifest.InputID != r.InputID || r.Sent != 1 || r.Bytes != 4 || pc.starts != 1 {
				t.Fatal(r, err)
			}
			if mode == "missed-event" {
				// An independent checkpoint must pick up a missed second edit.
				next, err := c.Sync(ctx, o.RunID)
				if err != nil || next.InputID == r.InputID || next.Scope != "" || next.Sent != 1 || pc.starts != 1 {
					t.Fatal(next, err)
				}
			}
		})
	}
}

func TestLiveSyncEventDuringUpload(t *testing.T) {
	for _, ev := range []watchEvents{{full: true}, {paths: []string{"한글.txt"}}, {paths: []string{"empty"}}} {
		c, pc := scripted(t)
		ctx := t.Context()
		o, err := c.Run(ctx, Options{Program: "serve", Dir: ".", Live: true, Background: true})
		if err != nil {
			t.Fatal(err)
		}
		job, err := c.syncTarget(o.RunID)
		if err != nil {
			t.Fatal(err)
		}
		var w watchBase
		first, err := c.sync(ctx, job, &w, nil)
		if err != nil {
			t.Fatal(err)
		}
		w.poll = func(flush bool) watchEvents {
			if !flush {
				t.Fatal("events not flushed")
			}
			return ev
		}
		workspacetest.Write(t, c.Root, "empty", "change")
		result, err := c.sync(ctx, job, &w, []string{"empty"})
		if slices.Contains(ev.paths, "empty") {
			if err != nil || result.Scope != "changes" {
				t.Fatal(result, err)
			}
		} else if !errors.Is(err, workspace.ErrSourceChanged) || result.InputID != "" || workspace.InputID(pc.input) != first.InputID {
			t.Fatal("committed despite invalidation", err, result)
		}
	}
}

func TestLiveSyncScopedCommitConflict(t *testing.T) {
	for _, failures := range []int{1, 2} {
		c, pc := scripted(t)
		ctx := t.Context()
		o, err := c.Run(ctx, Options{Program: "serve", Dir: ".", Live: true, Background: true})
		if err != nil {
			t.Fatal(err)
		}
		job, err := c.syncTarget(o.RunID)
		if err != nil {
			t.Fatal(err)
		}
		var w watchBase
		if _, err := c.sync(ctx, job, &w, nil); err != nil {
			t.Fatal(err)
		}
		workspacetest.Write(t, c.Root, "empty", "change")
		before, uploads, commits := pc.inspections, len(pc.uploads), pc.commits
		pc.conflictCommits = failures
		r, err := c.sync(ctx, job, &w, []string{"empty"})
		// A second refusal adds exactly one diagnostic read, never
		// another upload or commit.
		if pc.changeCalls != 1 || pc.inspections != before+failures || pc.starts != 1 || pc.conflictCommits != 0 ||
			len(pc.uploads) != uploads+2 || pc.commits != commits+2 {
			t.Fatal("did not bound fresh inspection", err)
		}
		if failures == 1 {
			if err != nil || r.InputID == "" || r.Scope != "" || r.Sent != 1 {
				t.Fatal("no fresh receipt", r, err)
			}
		} else if !errors.Is(err, sshwire.Fault("conflict")) || r.InputID != "" {
			t.Fatal("second failure masked", r, err)
		}
	}
}

func TestLiveSyncTransientEvents(t *testing.T) {
	c, _ := scripted(t)
	w := watchBase{manifest: workspace.Manifest{Files: []workspace.File{{Path: "empty"}, {Path: "dir/관리"}}, Excluded: []workspace.Exclusion{{Path: "omitted"}}}}
	b := watchEvents{paths: []string{"tmp", "empty"}}.withoutTransient(c.Root, w.manifest)
	if b.full || !slices.Equal(b.paths, []string{"empty"}) {
		t.Fatal(b)
	}
	for _, name := range []string{"dir/관리", "DIR/관리", "omitted", ".git/index", ".gitignore", "winrei.yaml", "empty/child"} {
		if !(watchEvents{paths: []string{name}}).withoutTransient(c.Root, w.manifest).full {
			t.Fatal("discarded", name)
		}
	}
	w.poll = func(bool) watchEvents { return watchEvents{paths: []string{"temp"}} }
	if err := w.checkPending(t.Context(), c.Root, []string{"empty"}); err != nil {
		t.Fatal(err)
	}
	workspacetest.Write(t, c.Root, "temp", "actual addition")
	if err := w.checkPending(t.Context(), c.Root, []string{"empty"}); !errors.Is(err, workspace.ErrSourceChanged) {
		t.Fatal("new input missed", err)
	}
}

func TestLiveSyncDeferKnownOutputs(t *testing.T) {
	c, pc := scripted(t)
	ctx := t.Context()
	workspacetest.Write(t, c.Root, ".build/out", "old")
	o, err := c.Run(ctx, Options{Program: "serve", Dir: ".", Live: true, Background: true})
	if err != nil {
		t.Fatal(err)
	}
	job, err := c.syncTarget(o.RunID)
	if err != nil {
		t.Fatal(err)
	}
	var w watchBase
	if _, err = c.sync(ctx, job, &w, nil); err != nil {
		t.Fatal(err)
	}
	workspacetest.Write(t, c.Root, "empty", "new")
	workspacetest.Write(t, c.Root, ".build/out", "new")
	w.poll = func(flush bool) watchEvents {
		events := "/project/.build/out\x00/project/.build/objects/\x00"
		if !flush {
			events += "/project/empty\x00"
		}
		return watchPaths("/project", events)
	}
	b := w.candidates(ctx, c.Root, false)
	if b.full || !slices.Equal(b.paths, []string{"empty"}) {
		t.Fatal("unrelated output", b)
	}
	before := pc.inspections
	r, err := c.sync(ctx, job, &w, b.paths)
	if err != nil || r.Scope != "changes" || r.Sent != 1 || pc.inspections != before {
		t.Fatal(r, err)
	}
	for _, event := range []string{"dir/", ".build/.gitignore", ".build/.git/config", "winrei.yaml", ".build/../unsafe"} {
		w.poll = func(bool) watchEvents { return watchPaths("/project", "/project/"+event+"\x00") }
		if err := w.checkPending(ctx, c.Root, []string{"empty"}); !errors.Is(err, workspace.ErrSourceChanged) {
			t.Fatal("missed", event, err)
		}
	}
}

func TestLiveSyncOverdueRest(t *testing.T) {
	start := time.Now()
	for _, elapsed := range []time.Duration{time.Second, 29 * time.Second, 30 * time.Second, time.Minute} {
		finished := start.Add(elapsed)
		got := nextAudit(start, finished)
		if !got.After(finished) || got.After(finished.Add(auditInterval)) || elapsed < auditInterval && got != start.Add(auditInterval) {
			t.Fatal(elapsed, got.Sub(finished))
		}
	}
}
