//go:build unix && winrei_sync

package client

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/devices"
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
