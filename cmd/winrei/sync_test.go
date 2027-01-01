//go:build winrei_sync

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/client"
	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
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

func TestLiveSyncExternalIgnores(t *testing.T) {
	for _, mode := range []string{"parent", "info", "excluded", "global", "hidden", "case", "alias", "hidden-alias"} {
		t.Run(mode, func(t *testing.T) {
			r := newRig(t)
			top := r.root
			if err := exec.Command("git", "init", "-q", top).Run(); err != nil {
				t.Fatal(err)
			}
			name := filepath.Join(top, ".gitignore")
			switch mode {
			case "parent":
				r.root = filepath.Join(top, "sub")
				r.cli.Root = r.root
			case "info":
				name = filepath.Join(top, ".git", "info", "exclude")
			case "excluded":
				r.source("winrei.yaml", "exclude: [.gitignore]\n")
			case "alias", "hidden-alias":
				name = filepath.Join(top, "sub", ".GITIGNORE")
				r.source("sub/local-only.txt", "private")
			case "hidden":
				r.source(".git/info/exclude", ".gitignore\n")
				name = filepath.Join(top, "sub", ".gitignore")
				r.source("sub/local-only.txt", "private")
			case "case":
				if err := exec.Command("git", "-C", top, "config", "core.ignoreCase", "true").Run(); err != nil {
					t.Fatal(err)
				}
			case "global":
				name = filepath.Join(t.TempDir(), "global")
				if err := exec.Command("git", "-C", top, "config", "core.excludesFile", name).Run(); err != nil {
					t.Fatal(err)
				}
			}
			if mode != "hidden" && mode != "alias" && mode != "hidden-alias" {
				r.source("local-only.txt", "private")
			}
			r.source("keep.txt", "keep")
			pattern := "local-only.txt\n"
			if mode == "hidden-alias" {
				pattern = "*\n"
			}
			if mode == "case" {
				pattern = "LOCAL-ONLY.TXT\n"
			}
			if err := os.WriteFile(name, []byte(pattern), 0600); err != nil {
				t.Fatal(err)
			}
			if mode == "alias" || mode == "hidden-alias" {
				if _, err := os.Stat(filepath.Join(top, "sub", ".gitignore")); errors.Is(err, os.ErrNotExist) {
					t.Skip("case-sensitive file system")
				}
				if err := exec.Command("git", "-C", top, "check-ignore", "-q", "sub/local-only.txt").Run(); err != nil {
					t.Fatal(err)
				}
			}
			r.call(0, "run", "--live", "--background", "--", "serve")
			if mode == "case" {
				if err := exec.Command("git", "-C", top, "config", "core.ignoreCase", "false").Run(); err != nil {
					t.Fatal(err)
				}
			} else if err := os.Remove(name); err != nil {
				t.Fatal(err)
			}
			if _, err := r.cli.Sync(t.Context(), "job-1"); !errors.Is(err, workspace.ErrSelectionChanged) {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(r.copy(), "local-only.txt")); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("previously ignored file sent", err)
			}
			if _, err := os.Stat(filepath.Join(r.copy(), "sub/local-only.txt")); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("nested ignored file sent", err)
			}
		})
	}
}

func TestLiveSyncOutput(t *testing.T) {
	r := newRig(t)
	r.call(0, "run", "--live", "--background", "--", "serve")
	for _, args := range [][]string{{"status", "--json", "job-1"}, {"jobs", "--json"}} {
		out, _ := r.call(0, args...)
		if !strings.Contains(out, `"live":true`) || strings.Contains(out, "liveSelection") {
			t.Fatal(out)
		}
	}
	out, err := os.Create(filepath.Join(r.root, "watch.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if code := execute(ctx, []string{"sync", "--watch", "--json", "job-1"}, nil, out, io.Discard, r.cli); code != 1 || ctx.Err() != nil {
		t.Fatal("recursive output loop", code)
	}
	if _, err := os.Stat(filepath.Join(r.copy(), "watch.jsonl")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("sent watcher output", err)
	}
}

func TestLiveSyncFreshLaunchAfterExclusion(t *testing.T) {
	r := newRig(t)
	r.call(7, "run", "--", "serve")
	r.source("winrei.yaml", "exclude: [source.txt]\n")
	r.call(0, "run", "--live", "--background", "--", "serve")
	if _, err := os.Stat(filepath.Join(r.copy(), "source.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}

func TestLiveSyncRemembered(t *testing.T) {
	r := newRig(t)
	r.source("local.txt", "password"+"=synthetic")
	r.call(0, "allow", "--target", "lab", "local.txt")
	r.call(0, "run", "--live", "--background", "--", "serve")
	r.source("local.txt", "public")
	r.call(0, "sync", "job-1")
	workspacetest.Check(t, r.copy(), "local.txt", "public")
	r.source("local.txt", "password"+"=updated")
	r.call(0, "sync", "job-1")
	if err := os.Remove(filepath.Join(r.root, "local.txt")); err != nil {
		t.Fatal(err)
	}
	r.call(0, "sync", "job-1")
	if _, err := os.Stat(filepath.Join(r.copy(), "local.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	r.call(0, "forget", "--target", "lab", "local.txt")
	if _, err := r.cli.Sync(t.Context(), "job-1"); !errors.Is(err, workspace.ErrSelectionChanged) {
		t.Fatal(err)
	}
}

func TestLiveSyncEmptyGlobalExclusion(t *testing.T) {
	r := newRig(t)
	for _, args := range [][]string{{"init", "-q"}, {"config", "core.excludesFile", ""}} {
		if err := exec.Command("git", append([]string{"-C", r.root}, args...)...).Run(); err != nil {
			t.Fatal(err)
		}
	}
	r.call(0, "run", "--live", "--background", "--", "serve")
	r.source("new.txt", "edited")
	r.call(0, "sync", "job-1")
	workspacetest.Check(t, r.copy(), "new.txt", "edited")
}

func TestLiveSyncWatchRenameWithAllowance(t *testing.T) {
	t.Run("ordinary", func(t *testing.T) { watchRename(t, false) })
	t.Run("git", func(t *testing.T) { watchRename(t, true) })
}

func watchRename(t *testing.T, repo bool) {
	r := newRig(t)
	if repo {
		if err := exec.Command("git", "init", "-q", r.root).Run(); err != nil {
			t.Fatal(err)
		}
	}
	r.source(".env", "synthetic")
	r.call(0, "allow", "--target", "lab", ".env")
	r.call(0, "run", "--live", "--background", "--", "serve")
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	done := make(chan error, 1)
	events := 0
	err := r.cli.Watch(ctx, "job-1", func(result client.SyncResult) error {
		events++
		if events == 1 {
			go func() {
				tmp := filepath.Join(r.root, "save.tmp")
				dst := filepath.Join(r.root, "source.txt")
				end := time.Now().Add(400 * time.Millisecond)
				for time.Now().Before(end) && ctx.Err() == nil {
					if err := os.WriteFile(tmp, []byte("saving"), 0600); err != nil {
						done <- err
						return
					}
					if err := os.Rename(tmp, dst); err != nil {
						done <- err
						return
					}
					time.Sleep(time.Millisecond)
				}
				done <- os.WriteFile(dst, []byte("finished"), 0600)
			}()
		} else if data, e := os.ReadFile(filepath.Join(r.copy(), "source.txt")); e == nil && string(data) == "finished" {
			cancel()
		}
		return nil
	})
	if events > 0 {
		if writeErr := <-done; writeErr != nil {
			t.Fatal(writeErr)
		}
	}
	if err != nil || events < 2 {
		t.Fatal(err, events)
	}
	workspacetest.Check(t, r.copy(), "source.txt", "finished")
	workspacetest.Check(t, r.copy(), ".env", "synthetic")
}

func TestLiveSyncIgnoredCache(t *testing.T) {
	r := newRig(t)
	if err := exec.Command("git", "init", "-q", r.root).Run(); err != nil {
		t.Fatal(err)
	}
	r.source(".gitignore", ".cache-test/\n")
	r.call(0, "run", "--live", "--background", "--", "serve")
	r.source(".pytest_cache/.gitignore", "*\n")
	r.source(".cache-test/nested/.gitignore", "*\n")
	r.source("source.txt", "edited")
	r.call(0, "sync", "job-1")
	workspacetest.Check(t, r.copy(), "source.txt", "edited")
}

func TestLiveSyncGitSubdirectory(t *testing.T) {
	r := newRig(t)
	if err := exec.Command("git", "init", "-q", r.root).Run(); err != nil {
		t.Fatal(err)
	}
	r.source("Example/한글/source.txt", "first")
	r.root = filepath.Join(r.root, "Example", "한글")
	alias := filepath.Join(r.cli.Root, "example", "한글")
	if _, err := os.Stat(alias); err == nil {
		r.root = alias
	}
	r.cli.Root = r.root
	r.call(0, "run", "--live", "--background", "--", "serve")
	r.source("source.txt", "edited")
	r.call(0, "sync", "job-1")
	workspacetest.Check(t, r.copy(), "source.txt", "edited")
}

func TestLiveSyncLastUntrackedFileInDirectory(t *testing.T) {
	r := newRig(t)
	if err := exec.Command("git", "init", "-q", r.root).Run(); err != nil {
		t.Fatal(err)
	}
	r.source(".gitignore", "*.tmp\n")
	r.source("sub/file", "old")
	r.source("empty/file", "old")
	r.source("sub/ignored.tmp", "skip")
	r.call(0, "run", "--live", "--background", "--", "serve")
	for _, name := range []string{"sub/file", "empty/file"} {
		if err := os.Remove(filepath.Join(r.root, name)); err != nil {
			t.Fatal(err)
		}
	}
	r.source("source.txt", "edited")
	result, err := r.cli.Sync(t.Context(), "job-1")
	if err != nil || result.Deleted != 2 || result.Sent != 1 {
		t.Fatal(result, err)
	}
	workspacetest.Check(t, r.copy(), "source.txt", "edited")
	for _, name := range []string{"sub/file", "empty/file", "sub/ignored.tmp"} {
		if _, err := os.Stat(filepath.Join(r.copy(), name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatal(name, err)
		}
	}
}

type changingSource struct {
	*fake
	attempts int
}

func (h *changingSource) AcquireSync(context.Context, v1.Target) (workspace.Lease, error) {
	h.attempts++
	return nil, workspace.ErrSourceChanged
}

func TestLiveSyncUnstableSource(t *testing.T) {
	r := newRig(t)
	r.call(0, "run", "--live", "--background", "--", "serve")
	host := &changingSource{fake: r.f}
	r.cli.Host = host
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	err := r.cli.Watch(ctx, "job-1", func(client.SyncResult) error { t.Fatal("false verification"); return nil })
	if !errors.Is(err, client.ErrUnstableSource) || ctx.Err() != nil || host.attempts != 9 || len(r.f.starts) != 1 || r.f.cancelled {
		t.Fatal(err, host.attempts)
	}
}

type refusedSync struct {
	*fake
	err error
}

func (h refusedSync) AcquireSync(context.Context, v1.Target) (workspace.Lease, error) {
	return nil, h.err
}

func TestLiveSyncAccess(t *testing.T) {
	for _, tt := range []struct {
		fault error
		code  string
	}{
		{sshwire.Fault("paused"), "paused"},
		{sshwire.Fault("denied"), "denied"},
		{devices.ErrPaused, "paused"},
		{devices.ErrDenied, "denied"},
	} {
		r := newRig(t)
		r.call(0, "run", "--live", "--background", "--", "serve")
		r.cli.Host = refusedSync{r.f, tt.fault}
		out, _ := r.call(1, "sync", "--watch", "--json", "job-1")
		var msg struct{ Error, Message string }
		if json.Unmarshal([]byte(out), &msg) != nil || msg.Error != tt.code || !strings.Contains(msg.Message, "winrei status job-1") || !strings.Contains(msg.Message, "run --live") || len(r.f.starts) != 1 {
			t.Fatal(tt.fault, out)
		}
	}
}

func TestLiveSyncLocalKey(t *testing.T) {
	r := newRig(t)
	r.call(0, "run", "--live", "--background", "--", "serve")
	r.cli.Host = refusedSync{r.f, fmt.Errorf("opening channel: %w", devices.ErrNoKey)}
	out, _ := r.call(1, "sync", "--json", "job-1")
	var msg struct{ Error, Message string }
	if json.Unmarshal([]byte(out), &msg) != nil || msg.Error != "denied" || !strings.Contains(msg.Message, "cannot use its key") || strings.Contains(msg.Message, "denied the update") || len(r.f.starts) != 1 {
		t.Fatal(out)
	}
}

func TestLiveSyncWatchOutput(t *testing.T) {
	r := newRig(t)
	r.call(0, "run", "--live", "--background", "--", "serve")
	log, err := os.CreateTemp(t.TempDir(), "watch")
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	if err := os.Link(log.Name(), filepath.Join(r.root, "also-output")); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	code := execute(ctx, []string{"sync", "--watch", "--json", "job-1"}, strings.NewReader(""), log, io.Discard, r.cli)
	data, err := os.ReadFile(log.Name())
	if err != nil || code != 1 || !strings.Contains(string(data), `"error":"watch-output"`) || len(r.f.starts) != 1 {
		t.Fatal(err, code, string(data))
	}
	if _, err := os.Stat(filepath.Join(r.copy(), "also-output")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}
