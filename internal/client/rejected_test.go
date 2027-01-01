//go:build unix && winrei_sync

package client

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"github.com/skt-t1-byungi/winrei/internal/workspace/workspacetest"
)

type rejectedCommit struct {
	channel
	commits, diagnostics int
}

func (c *rejectedCommit) Call(ctx context.Context, op string, q, r any) error {
	if op == "commit" {
		c.commits++
		return sshwire.Fault("conflict")
	}
	if err := c.channel.Call(ctx, op, q, r); err != nil {
		return err
	}
	if c.commits > 0 && op == "inspect" {
		c.diagnostics++
		inv := r.(*v1.Inventory)
		inv.Current = slices.Clone(inv.Owned)
		for i, f := range inv.Current {
			if f.Path == "empty" {
				inv.Current[i].SHA256 = fmt.Sprintf("%x", sha256.Sum256([]byte("edit")))
				inv.Current[i].Size = 4
			}
		}
	}
	return nil
}

// A Windows program changes a path after the initial plan. The failed
// full commit must yield a usable review ID without another submission.
func TestLiveSyncRejectedCommitReview(t *testing.T) {
	c, pc := scripted(t)
	ctx := t.Context()
	o, e := c.Run(ctx, Options{Program: "serve", Dir: ".", Live: true, Background: true})
	if e != nil {
		t.Fatal(e)
	}
	before := len(pc.uploads)
	workspacetest.Write(t, c.Root, "empty", "new")
	var reject rejectedCommit
	c.Host = &remote{open: func(ctx context.Context, k contract.Key, caps []string) (channel, error) {
		ch, e := pc.open(ctx, k, caps)
		reject.channel = ch
		return &reject, e
	}}
	r, e := c.Sync(ctx, o.RunID)
	cs, ok := errors.AsType[SyncConflict](e)
	if !ok || r.InputID != "" || len(cs.Files) != 1 || cs.Files[0].Path != "empty" || cs.Files[0].Change() != workspace.ChangedBoth {
		t.Fatal("missing conflict", r, e)
	}
	reviewed, err := c.Conflict(ctx, cs.ID, "")
	if err != nil || reviewed.Path != "empty" || reviewed.Windows.Size != 4 || reviewed.Mac.Size != 3 || reviewed.Owned.Size != 0 {
		t.Fatal("stale versions", reviewed, err)
	}
	if pc.starts != 1 || reject.commits != 1 || reject.diagnostics != 1 || len(pc.uploads) != before+1 {
		t.Fatal("unexpected replay")
	}
}

type stalledClose struct {
	channel
	once *bool
}

func (c stalledClose) Call(ctx context.Context, op string, q, r any) error {
	if err := c.channel.Call(ctx, op, q, r); err != nil {
		return err
	}
	if op == "close" && !*c.once {
		*c.once = true
		return context.DeadlineExceeded
	}
	return nil
}

func TestLiveSyncCloseDeadline(t *testing.T) {
	c, pc := scripted(t)
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	o, err := c.Run(ctx, Options{Program: "serve", Dir: ".", Live: true, Background: true})
	if err != nil {
		t.Fatal(err)
	}
	workspacetest.Write(t, c.Root, "empty", "changed")
	before := len(pc.uploads)
	stalled := false
	c.Host = &remote{open: func(ctx context.Context, k contract.Key, caps []string) (channel, error) {
		ch, err := pc.open(ctx, k, caps)
		return stalledClose{ch, &stalled}, err
	}}
	done := errors.New("confirmed on fresh inspection")
	err = c.Watch(ctx, o.RunID, func(r SyncResult) error {
		if !stalled || r.Sent != 0 || r.Scope != "" || r.InputID == "" {
			t.Fatal("missing fresh inspection", r)
		}
		return done
	})
	if !errors.Is(err, done) || len(pc.uploads) != before+1 || pc.starts != 1 {
		t.Fatal("watch did not reconcile once", err)
	}
}
