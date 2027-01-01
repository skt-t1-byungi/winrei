//go:build unix && winrei_sync

package client

import (
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/workspace/workspacetest"
)

func TestLiveSyncOutputBurst(t *testing.T) {
	c, pc := scripted(t)
	workspacetest.Write(t, c.Root, ".build/out", "x")
	if err := exec.Command("git", "-C", c.Root, "init", "-q").Run(); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	o, err := c.Run(ctx, Options{Program: "serve", Dir: ".", Live: true, Background: true})
	if err != nil {
		t.Fatal(err)
	}
	j, err := c.syncTarget(o.RunID)
	if err != nil {
		t.Fatal(err)
	}
	var w watchBase
	if _, err = c.sync(ctx, j, &w, nil); err != nil {
		t.Fatal(err)
	}
	var flood strings.Builder
	for i := range 400 {
		fmt.Fprintf(&flood, "/root/.build/o%d\x00", i)
	}
	events := flood.String()
	for _, extra := range []string{"", ".git/index.lock", ".git/index", "src/.git/index.lock", ".git/config", ".gitignore", "winrei.yaml", "../invalid"} {
		t.Run("event="+extra, func(t *testing.T) {
			w.poll = func(flush bool) watchEvents {
				raw := events
				if extra != "" {
					raw += "/root/" + extra + "\x00"
				}
				if !flush {
					raw += "/root/empty\x00"
				}
				return watchPaths("/root", raw)
			}
			b := w.candidates(ctx, c.Root, false)
			if extra != "" && extra != ".git/index.lock" {
				if !b.full && !slices.Contains(b.paths, extra) {
					t.Fatal("discarded ambiguous event", extra)
				}
				return
			}
			if b.full || !slices.Equal(b.paths, []string{"empty"}) {
				t.Fatal("output displaced edit", b.full, len(b.paths))
			}
			workspacetest.Write(t, c.Root, "empty", "edited"+extra)
			before := len(pc.uploads)
			r, err := c.sync(ctx, j, &w, b.paths)
			if err != nil || r.Scope != "changes" || r.Sent != 1 || len(pc.uploads) != before+1 {
				t.Fatal("restaged", r, err)
			}
		})
	}
}
