//go:build winrei_sync

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/client"
	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"github.com/skt-t1-byungi/winrei/internal/workspace/workspacetest"
)

func (f *fake) AcquireSync(ctx context.Context, t v1.Target) (workspace.Lease, error) {
	r := f.cases[t.Key.RequestID]
	if r.Key != t.Key || t.RunID != r.RunID || r.State != contract.Running {
		return nil, client.ErrScope
	}
	return f.Acquire(ctx, t.Key.DeviceID, t.Key.WorkspaceID)
}

func TestLiveSync(t *testing.T) {
	r := newRig(t)
	r.call(0, "run", "--live", "--background", "--", "serve")
	r.source("source.txt", "same")
	out, _ := r.call(0, "sync", "--json", "job-1")
	var got client.SyncResult
	if json.Unmarshal([]byte(out), &got) != nil || got.Sent != 1 || got.Bytes != 4 || got.RunID != "job-1" || got.InputID == r.f.starts[0].InputID || len(r.f.starts) != 1 {
		t.Fatal(out)
	}
	workspacetest.Check(t, r.copy(), "source.txt", "same")
}

func TestLiveSyncFlags(t *testing.T) {
	r := newRig(t)
	for _, args := range [][]string{
		{"exec", "--live", "--background", "--", "serve"},
		{"run", "--live", "--", "serve"},
		{"run", "--live", "--background", "--project", "/absent", "--project", r.root, "--", "serve"},
		{"run", "--live", "--background", "--target", "other", "--target", "lab", "--", "serve"},
		{"run", "--allow-once", ".env", "--gui", "--live", "--", "serve"},
		{"run", "--live", "--background", "--exclude", "x", "--", "serve"},
		{"sync", "--watch"}, {"sync", "--target=", "job-1"}, {"sync", "--target", "a", "--target", "b", "job-1"},
		{"sync", "job-1", "--watch"}, {"sync", "--allow-once", "a", "job-1"},
	} {
		r.call(2, args...)
	}
	if len(r.f.starts) != 0 {
		t.Fatal("bad launch")
	}
	r.call(0, "run", "--gui", "--", "serve")
	r.call(1, "sync", "job-1")
	if len(r.f.starts) != 1 {
		t.Fatal("unexpected relaunch")
	}
}

func TestLiveSyncConflict(t *testing.T) {
	r := newRig(t)
	r.call(0, "run", "--gui", "--live", "--", "serve")
	r.remote("source.txt", "pc")
	r.remote("extra", "foreign")
	r.source("source.txt", "mac")
	r.source("extra", "new")
	out, _ := r.call(1, "sync", "--watch", "--json", "job-1")
	var conflict struct {
		Request, State string
		Files          []changed
	}
	if err := json.Unmarshal([]byte(out), &conflict); err != nil || conflict.State != "conflict" || len(conflict.Files) != 2 || conflict.Request == r.f.starts[0].RequestID {
		t.Fatal(out)
	}
	r.call(0, "conflict", conflict.Request)
	workspacetest.Check(t, r.copy(), "source.txt", "pc")
	workspacetest.Check(t, r.copy(), "extra", "foreign")
	workspacetest.Check(t, r.root, "source.txt", "mac")
	if len(r.f.starts) != 1 || r.f.cancelled {
		t.Fatal("running job interrupted")
	}
}

func TestLiveSyncWatch(t *testing.T) {
	r := newRig(t)
	r.call(0, "run", "--gui", "--live", "--", "serve")
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	count := 0
	err := r.cli.Watch(ctx, "job-1", func(result client.SyncResult) error {
		count++
		switch count {
		case 1:
			if result.Sent != 0 {
				t.Fatal(result)
			}
			for i := range 50 {
				r.source("source.txt", fmt.Sprintf("%04d", i))
			}
		case 2:
			if result.Sent != 1 || result.Bytes != 4 {
				t.Fatal(result)
			}
			workspacetest.Check(t, r.copy(), "source.txt", "0049")
			cancel()
		default:
			t.Fatal("extra event")
		}
		return nil
	})
	if err != nil || count != 2 || len(r.f.starts) != 1 || r.f.cancelled {
		t.Fatal(err, count)
	}
	r.source("source.txt", "stop")
	workspacetest.Check(t, r.copy(), "source.txt", "0049")
}

func TestLiveSyncSelection(t *testing.T) {
	for _, name := range []string{"winrei.yaml", ".gitignore"} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			if name == ".gitignore" {
				cmd := exec.Command("git", "init", "-q", r.root)
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatal(err, string(out))
				}
				r.source(name, "local-only.txt\n")
			} else {
				r.source(name, "exclude: [local-only.txt]\n")
			}
			r.source("local-only.txt", "private")
			r.call(0, "run", "--live", "--background", "--", "serve")
			if err := os.Remove(filepath.Join(r.root, name)); err != nil {
				t.Fatal(err)
			}
			if _, err := r.cli.Sync(t.Context(), "job-1"); !errors.Is(err, workspace.ErrSelectionChanged) {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(r.copy(), "local-only.txt")); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("excluded file sent", err)
			}
		})
	}
}
