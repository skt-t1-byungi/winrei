//go:build unix && winrei_sync

package client

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"github.com/skt-t1-byungi/winrei/internal/workspace/workspacetest"
)

func TestLiveSyncRemote(t *testing.T) {
	for _, mode := range []string{"old", "old-after-launch", "not-granted", "paused", "paired-again", "wrong-project", "lost-commit", "gui", "background"} {
		t.Run(mode, func(t *testing.T) {
			c, pc := scripted(t)
			ctx := t.Context()
			pc.old = mode == "old"
			o, err := c.Run(ctx, Options{Program: "serve", Dir: ".", Live: mode != "not-granted", GUI: mode == "gui", Background: mode != "gui"})
			if pc.old {
				if !errors.Is(err, ErrNoSync) || pc.starts != 0 || len(pc.uploads) > 0 {
					t.Fatal(o, err)
				}
				return
			}
			if err != nil || pc.starts != 1 || len(pc.uploads) != 2 {
				t.Fatal(o, err)
			}
			workspacetest.Write(t, c.Root, "한글.txt", "EDIT")
			var want error
			switch mode {
			case "old-after-launch":
				pc.old = true
				want = ErrNoSync
			case "not-granted":
				want = ErrNotLive
			case "paused":
				pc.paused = true
				want = devices.ErrPaused
			case "paired-again":
				c.Registry.(*reviewHost).device.Enrollment = "new"
				want = ErrScope
			case "wrong-project":
				c.Root = t.TempDir()
				want = ErrScope
			case "lost-commit":
				pc.dropCommit = true
				ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
				defer cancel()
				calls := 0
				err := c.Watch(ctx, o.RunID, func(r SyncResult) error {
					calls++
					if r.Sent != 0 || r.InputID == o.VerifiedInputID || r.RunID != o.RunID {
						t.Fatal("resent after lost acknowledgement", r)
					}
					cancel()
					return nil
				})
				if err != nil || calls != 1 || len(pc.uploads) != 3 || pc.starts != 1 {
					t.Fatal(calls, err)
				}
				return
			}
			r, err := c.Sync(ctx, o.RequestID)
			if want != nil {
				if !errors.Is(err, want) || len(pc.uploads) != 2 || pc.starts != 1 {
					t.Fatal(r, err)
				}
				return
			}
			if err != nil || r.Sent != 1 || r.Bytes != 4 || len(pc.uploads) != 3 || string(pc.uploads[2]) != "EDIT" || r.InputID == o.VerifiedInputID {
				t.Fatal(r, err)
			}
			again, err := c.Sync(ctx, o.RunID)
			if err != nil || again.Sent != 0 || again.Bytes != 0 || again.InputID != r.InputID || len(pc.uploads) != 3 {
				t.Fatal(again, err)
			}
			status, err := c.Status(ctx, o.RunID)
			if err != nil || pc.starts != 1 || status.VerifiedInputID != o.VerifiedInputID {
				t.Fatal("launch receipt changed", status, err)
			}
		})
	}
}

func TestLiveSyncDelta(t *testing.T) {
	for _, old := range []bool{false, true} {
		t.Run(map[bool]string{true: "older-host", false: "compact"}[old], func(t *testing.T) {
			c, pc := scripted(t)
			pc.noDelta = old
			o, err := c.Run(t.Context(), Options{Program: "serve", Dir: ".", Live: true, Background: true})
			if err != nil {
				t.Fatal(err)
			}
			before := pc.inspections
			ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
			defer cancel()
			events := 0
			err = c.Watch(ctx, o.RunID, func(r SyncResult) error {
				events++
				switch events {
				case 1:
					workspacetest.Write(t, c.Root, "한글.txt", "EDIT")
				case 2:
					if r.Bytes != 4 || r.Sent != 1 || (!old && pc.inspections != before) {
						t.Fatal("changed bytes or extra full inventory", r, pc.inspections)
					}
					workspacetest.Write(t, c.Root, "new", "extra")
				case 3:
					if r.Bytes != 5 || r.Sent != 1 || pc.inspections <= before {
						t.Fatal("addition did not inspect", r)
					}
					cancel()
				}
				return nil
			})
			if err != nil || events != 3 || pc.starts != 1 || old != (pc.deltas == 0) {
				t.Fatal(err, events, pc.starts, pc.deltas)
			}
		})
	}
}

func TestLiveSyncDeltaAttachment(t *testing.T) {
	for _, mode := range []string{"stale", "fault"} {
		t.Run(mode, func(t *testing.T) {
			c, pc := scripted(t)
			o, err := c.Run(t.Context(), Options{Program: "serve", Dir: ".", Live: true, Background: true})
			if err != nil {
				t.Fatal(err)
			}
			before := pc.inspections
			// A first sync has no previous watch checkpoint. The Mac has
			// already changed since launch, so the Host must request a full list.
			workspacetest.Write(t, c.Root, "한글.txt", "EDIT")
			if mode == "fault" {
				pc.deltaErr = context.DeadlineExceeded
			}
			r, err := c.Sync(t.Context(), o.RunID)
			if mode == "fault" {
				if !errors.Is(err, pc.deltaErr) || pc.deltas != 1 || pc.inspections != before || len(pc.uploads) != 2 {
					t.Fatal("replayed failed inspection", err, pc.deltas, pc.inspections, len(pc.uploads))
				}
			} else if err != nil || pc.inspections != before+1 || pc.deltas != 2 || r.Bytes != 4 || r.Sent != 1 {
				t.Fatal("expected full fallback then compact verification", r, err, pc.deltas, pc.inspections)
			}
		})
	}
}

func TestLiveSyncRememberedSave(t *testing.T) {
	c, pc := scripted(t)
	c.Target = "lab"
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	workspacetest.Write(t, c.Root, ".env", "one")
	if err := c.Permission(ctx, ".env", true); err != nil {
		t.Fatal(err)
	}
	o, err := c.Run(ctx, Options{Program: "serve", Dir: ".", Live: true, Background: true})
	if err != nil || o.Sent != 3 {
		t.Fatal(o, err)
	}
	if err := os.Remove(filepath.Join(c.Root, ".env")); err != nil {
		t.Fatal(err)
	}
	// The first grant scan misses the file. Restore it before the leased scan.
	reservations := 0
	pc.onSync = func() {
		reservations++
		if reservations == 1 {
			workspacetest.Write(t, c.Root, ".env", "two")
		}
	}
	events := 0
	err = c.Watch(ctx, o.RunID, func(r SyncResult) error {
		events++
		if r.Sent != 1 || r.Deleted != 0 || r.Bytes != 3 {
			t.Fatal(r)
		}
		cancel()
		return nil
	})
	if err != nil || reservations != 2 || events != 1 || len(pc.uploads) != 4 || string(pc.uploads[3]) != "two" || pc.starts != 1 {
		t.Fatal(err, reservations, events, len(pc.uploads), pc.starts)
	}
}

func TestLiveSyncWatchOutputAddedAfterAttach(t *testing.T) {
	c, pc := scripted(t)
	log, err := os.CreateTemp(t.TempDir(), "receipts")
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	o, err := c.Run(t.Context(), Options{Program: "serve", Dir: ".", Live: true, Background: true})
	if err != nil {
		t.Fatal(err)
	}
	c.WatchOutput, err = log.Stat()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
	defer cancel()
	events := 0
	err = c.Watch(ctx, o.RunID, func(r SyncResult) error {
		events++
		return os.Link(log.Name(), filepath.Join(c.Root, "linked"))
	})
	if !errors.Is(err, workspace.ErrWatchOutput) || events != 1 || len(pc.uploads) != 2 || pc.starts != 1 {
		t.Fatal(err, events, len(pc.uploads), pc.starts)
	}
}
