//go:build unix

package workspace_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"github.com/skt-t1-byungi/winrei/internal/workspace/workspacetest"
)

func pair(t *testing.T) (workspace.Options, *workspacetest.Host, string) {
	t.Helper()
	opts := workspace.Options{Root: t.TempDir(), DeviceID: "device", MacID: "mac"}
	id, err := workspace.ID(opts)
	if err != nil {
		t.Fatal(err)
	}
	host := workspacetest.New(t, opts.DeviceID)
	return opts, host, host.Dir(id)
}

var (
	put   = workspacetest.Write
	check = workspacetest.Check
)

func syncOK(t *testing.T, opts workspace.Options, peer workspace.Peer, writes, deletes int) workspace.Verified {
	t.Helper()
	var got workspace.Verified
	called := 0
	err := workspace.Sync(t.Context(), opts, peer, func(v workspace.Verified) error {
		called++
		got = v
		return nil
	})
	if err != nil || called != 1 || got.Sent != writes || got.Deleted != deletes || got.InputID == "" {
		t.Fatalf("run count %d evidence %+v err %v", called, got, err)
	}
	return got
}

func blocked(t *testing.T, opts workspace.Options, h workspace.Peer) error {
	t.Helper()
	err := workspace.Sync(t.Context(), opts, h, func(workspace.Verified) error { t.Fatal("unsafe launch"); return nil })
	if err == nil {
		t.Fatal("missing blocker")
	}
	return err
}

func TestDeltaAndOwnership(t *testing.T) {
	opts, h, dir := pair(t)
	name := "folder/한 글.data"
	file := filepath.Join(opts.Root, name)
	fixed := time.Unix(10000, 0)
	var prev string
	put(t, dir, "bin/windows.exe", "cache")
	for _, s := range []string{"one\x00", "two\x00", "end\x00"} {
		put(t, opts.Root, name, s)
		if err := os.Chtimes(file, fixed, fixed); err != nil {
			t.Fatal(err)
		}
		v := syncOK(t, opts, h, 1, 0)
		if v.InputID == prev {
			t.Error("missed same-size edit")
		}
		prev = v.InputID
		check(t, dir, name, s)
		syncOK(t, opts, h, 0, 0)
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	syncOK(t, opts, h, 0, 1)
	if _, err := os.Stat(filepath.Join(dir, name)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("managed source survived retirement")
	}
	check(t, dir, "bin/windows.exe", "cache")
	put(t, opts.Root, "bin/windows.exe", "source")
	blocked(t, opts, h)
	check(t, dir, "bin/windows.exe", "cache")
}

func conflict(t *testing.T, opts workspace.Options, h workspace.Peer) workspace.Conflict {
	t.Helper()
	err := blocked(t, opts, h)
	var c *workspace.Conflict
	if !errors.As(err, &c) {
		t.Fatal(err)
	}
	return *c
}

func TestConflictAndRecovery(t *testing.T) {
	opts, h, dir := pair(t)
	put(t, opts.Root, "x", "base")
	syncOK(t, opts, h, 1, 0)
	put(t, dir, "x", "remote")
	put(t, opts.Root, "x", "local")
	c := conflict(t, opts, h)
	if err := workspace.Recover(t.Context(), opts, h, c, filepath.Join(opts.Root, "x")); !errors.Is(err, os.ErrExist) {
		t.Fatal(err)
	}
	check(t, opts.Root, "x", "local")
	out := t.TempDir()
	if err := workspace.Recover(t.Context(), opts, h, c, filepath.Join(out, "copy")); err != nil {
		t.Fatal(err)
	}
	check(t, out, "copy", "remote")
	check(t, dir, "x", "remote")
	if err := os.Remove(filepath.Join(opts.Root, "x")); err != nil {
		t.Fatal(err)
	}
	blocked(t, opts, h)
	check(t, dir, "x", "remote")
}

type inject struct {
	workspace.Peer
	wrap func(workspace.Lease) workspace.Lease
}

func (i inject) Acquire(ctx context.Context, device, id string) (workspace.Lease, error) {
	l, err := i.Peer.Acquire(ctx, device, id)
	if err != nil {
		return nil, err
	}
	return i.wrap(l), nil
}

type fault struct {
	workspace.Lease
	stage  func(workspace.File, io.Reader) io.Reader
	commit func()
}

func (f fault) Stage(ctx context.Context, file workspace.File, r io.Reader) error {
	if f.stage != nil {
		r = f.stage(file, r)
	}
	return f.Lease.Stage(ctx, file, r)
}

func (f fault) Commit(ctx context.Context, change workspace.ChangeSet) error {
	err := f.Lease.Commit(ctx, change)
	if err == nil && f.commit != nil {
		f.commit()
	}
	return err
}

func TestInterruptedTransfer(t *testing.T) {
	opts, h, dir := pair(t)
	put(t, opts.Root, "one", "a")
	put(t, opts.Root, "two", "second")
	broken := inject{h, func(l workspace.Lease) workspace.Lease {
		return fault{Lease: l, stage: func(f workspace.File, r io.Reader) io.Reader {
			if f.Path == "two" {
				return io.LimitReader(r, 1)
			}
			return r
		}}
	}}
	blocked(t, opts, broken)
	if _, err := os.Stat(filepath.Join(dir, "one")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("partial data installed")
	}
	syncOK(t, opts, h, 2, 0)
	check(t, dir, "two", "second")
}

func TestMutation(t *testing.T) {
	opts, h, dir := pair(t)
	put(t, opts.Root, "one", "a")
	put(t, opts.Root, "two", "b")
	changed := inject{h, func(l workspace.Lease) workspace.Lease {
		return fault{Lease: l, stage: func(f workspace.File, r io.Reader) io.Reader {
			if f.Path == "two" {
				t.Fatal("sent changed file")
			}
			put(t, opts.Root, "two", "password"+"=dummy")
			return r
		}}
	}}
	blocked(t, opts, changed)
	syncOK(t, opts, h, 1, 0)
	for step, d := range []string{opts.Root, dir} {
		after := inject{h, func(l workspace.Lease) workspace.Lease {
			return fault{Lease: l, commit: func() { put(t, d, "one", []string{"local edit", "remote edit"}[step]) }}
		}}
		blocked(t, opts, after)
	}
}

func TestIsolation(t *testing.T) {
	opts, h, dir := pair(t)
	put(t, opts.Root, "x", "first")
	other := opts
	other.Root = t.TempDir()
	put(t, other.Root, "x", "second")
	var calls int
	err := workspace.Sync(t.Context(), opts, h, func(v workspace.Verified) error {
		calls++
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Millisecond)
		defer cancel()
		if err := workspace.Sync(ctx, opts, h, nil); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal("competing work acquired the lease", err)
		}
		v2 := syncOK(t, other, h, 1, 0)
		if v2.WorkspaceID == v.WorkspaceID {
			t.Fatal("shared workspace")
		}
		check(t, h.Dir(v2.WorkspaceID), "x", "second")
		check(t, dir, "x", "first")
		return io.EOF
	})
	if !errors.Is(err, io.EOF) || calls != 1 {
		t.Fatalf("expected exactly one failed attempt: %v %d", err, calls)
	}
	syncOK(t, opts, h, 0, 0)
	opts.DeviceID = "wrong"
	blocked(t, opts, h)
}

func TestRemoteLink(t *testing.T) {
	opts, h, dir := pair(t)
	outside := t.TempDir()
	put(t, outside, "data", "untouched")
	put(t, opts.Root, "folder/data", "local")
	if err := os.Symlink(outside, filepath.Join(dir, "folder")); err != nil {
		t.Fatal(err)
	}
	blocked(t, opts, h)
	check(t, outside, "data", "untouched")
}

func TestRecoverForeignAfterOneUseGrant(t *testing.T) {
	opts, h, dir := pair(t)
	id, err := workspace.ID(opts)
	if err != nil {
		t.Fatal(err)
	}
	put(t, dir, ".env", "PC version")
	put(t, opts.Root, ".env", "local version")
	opts.Grants = []workspace.Grant{{WorkspaceID: id, Path: ".env"}}
	c := conflict(t, opts, h)
	opts.Grants = nil
	dst := t.TempDir()
	if err := workspace.Recover(t.Context(), opts, h, c, filepath.Join(dst, "copy")); err != nil {
		t.Fatal(err)
	}
	check(t, dst, "copy", "PC version")
	check(t, dir, ".env", "PC version")
	check(t, opts.Root, ".env", "local version")
}

func TestLiveSyncPrecommit(t *testing.T) {
	opts, h, dir := pair(t)
	opts.Live = true
	put(t, opts.Root, "source", "one")
	syncOK(t, opts, h, 1, 0)
	put(t, opts.Root, "source", "two")
	peer := inject{h, func(l workspace.Lease) workspace.Lease {
		return fault{Lease: l, stage: func(f workspace.File, r io.Reader) io.Reader {
			put(t, opts.Root, "source", "end")
			return r
		}}
	}}
	if err := blocked(t, opts, peer); !errors.Is(err, workspace.ErrSourceChanged) {
		t.Fatal(err)
	}
	check(t, dir, "source", "one")
	syncOK(t, opts, h, 1, 0)
	check(t, dir, "source", "end")
	if err := os.Remove(filepath.Join(opts.Root, "source")); err != nil {
		t.Fatal(err)
	}
	blocked(t, opts, h)
	check(t, dir, "source", "end")
	put(t, opts.Root, "other", "keep")
	put(t, opts.Root, "source", "password"+"=value")
	blocked(t, opts, h)
	check(t, dir, "source", "end")
	put(t, opts.Root, "source", "end")
	put(t, opts.Root, "winrei.yaml", "exclude: [source]\n")
	blocked(t, opts, h)
	check(t, dir, "source", "end")
}

func TestLiveSyncEditorRename(t *testing.T) {
	opts, h, dir := pair(t)
	opts.Live = true
	put(t, opts.Root, "a", "old")
	put(t, opts.Root, "z.tmp", "draft")
	peer := inject{h, func(l workspace.Lease) workspace.Lease {
		return fault{Lease: l, stage: func(f workspace.File, r io.Reader) io.Reader {
			if err := os.Rename(filepath.Join(opts.Root, "z.tmp"), filepath.Join(opts.Root, "a")); err != nil {
				t.Fatal(err)
			}
			return r
		}}
	}}
	if err := blocked(t, opts, peer); !errors.Is(err, workspace.ErrSourceChanged) {
		t.Fatal(err)
	}
	syncOK(t, opts, h, 1, 0)
	check(t, dir, "a", "draft")
}

func TestLiveSyncNewExclusionDuringDelete(t *testing.T) {
	opts, h, dir := pair(t)
	opts.Live = true
	put(t, opts.Root, "file", "one")
	syncOK(t, opts, h, 1, 0)
	if err := os.Remove(filepath.Join(opts.Root, "file")); err != nil {
		t.Fatal(err)
	}
	put(t, opts.Root, "other", "second")
	peer := inject{h, func(l workspace.Lease) workspace.Lease {
		return fault{Lease: l, stage: func(f workspace.File, r io.Reader) io.Reader {
			put(t, opts.Root, "file", "password"+"=value")
			return r
		}}
	}}
	blocked(t, opts, peer)
	check(t, dir, "file", "one")
}

type changedConfig struct {
	workspace.Lease
	afterInspect func()
}

func (l changedConfig) Inspect(ctx context.Context, files []workspace.File) (workspace.Inventory, error) {
	inv, err := l.Lease.Inspect(ctx, files)
	l.afterInspect()
	return inv, err
}

func TestLiveSyncSelectionBeforeStage(t *testing.T) {
	opts, h, _ := pair(t)
	opts.Live = true
	put(t, opts.Root, "a", "content")
	peer := inject{h, func(l workspace.Lease) workspace.Lease {
		return changedConfig{fault{Lease: l, stage: func(f workspace.File, r io.Reader) io.Reader {
			t.Fatal("staged after exclusion")
			return r
		}}, func() { put(t, opts.Root, "winrei.yaml", "exclude: [a]\n") }}
	}}
	if err := blocked(t, opts, peer); !errors.Is(err, workspace.ErrSelectionChanged) {
		t.Fatal(err)
	}
}

func TestLiveSyncIdleStillChecksWindows(t *testing.T) {
	opts, h, dir := pair(t)
	opts.Live = true
	put(t, opts.Root, "file", "one")
	opts.LastVerified = syncOK(t, opts, h, 1, 0).InputID
	peer := inject{h, func(l workspace.Lease) workspace.Lease {
		return fault{Lease: l, commit: func() { t.Fatal("redundant commit") }}
	}}
	if err := workspace.Sync(t.Context(), opts, peer, func(workspace.Verified) error { t.Fatal("duplicate event"); return nil }); err != nil {
		t.Fatal(err)
	}
	put(t, dir, "file", "edit")
	conflict(t, opts, h)
	check(t, dir, "file", "edit")
}

func TestLiveSyncGitSelectionBeforeStage(t *testing.T) {
	opts, h, _ := pair(t)
	opts.Live = true
	if err := exec.Command("git", "init", "-q", opts.Root).Run(); err != nil {
		t.Fatal(err)
	}
	put(t, opts.Root, "a", "content")
	peer := inject{h, func(l workspace.Lease) workspace.Lease {
		return changedConfig{fault{Lease: l, stage: func(f workspace.File, r io.Reader) io.Reader {
			t.Fatal("staged after Git ignored this path")
			return r
		}}, func() { put(t, opts.Root, ".gitignore", "a\n") }}
	}}
	if err := blocked(t, opts, peer); !errors.Is(err, workspace.ErrSourceChanged) {
		t.Fatal(err)
	}
}

func TestLiveSyncExclusionBetweenUploads(t *testing.T) {
	opts, h, _ := pair(t)
	opts.Live = true
	put(t, opts.Root, "a", "first")
	put(t, opts.Root, "b", "second")
	peer := inject{h, func(l workspace.Lease) workspace.Lease {
		return fault{Lease: l, stage: func(f workspace.File, r io.Reader) io.Reader {
			if f.Path != "a" {
				t.Fatal("staged after exclusion", f.Path)
			}
			put(t, opts.Root, "winrei.yaml", "exclude: [b]\n")
			return r
		}}
	}}
	if err := blocked(t, opts, peer); !errors.Is(err, workspace.ErrSelectionChanged) {
		t.Fatal(err)
	}
}

func TestLiveSyncRepositoryChangeDuringInspect(t *testing.T) {
	for _, change := range []string{"init", "config", "index"} {
		t.Run(change, func(t *testing.T) {
			opts, h, _ := pair(t)
			opts.Live = true
			git := func(args ...string) {
				t.Helper()
				if err := exec.Command("git", append([]string{"-C", opts.Root}, args...)...).Run(); err != nil {
					t.Fatal(err)
				}
			}
			put(t, opts.Root, "a", "private")
			if change != "init" {
				git("init", "-q")
			}
			if change == "index" {
				put(t, opts.Root, ".git/info/exclude", "a\n")
				git("add", "-f", "a")
			}
			global := t.TempDir()
			put(t, global, "ignored", "a\n")
			peer := inject{h, func(l workspace.Lease) workspace.Lease {
				return changedConfig{fault{Lease: l, stage: func(f workspace.File, r io.Reader) io.Reader {
					t.Fatal("uploaded after Git changed", f.Path)
					return r
				}}, func() {
					switch change {
					case "init":
						git("init", "-q")
						put(t, opts.Root, ".gitignore", "a\n")
					case "config":
						git("config", "core.excludesFile", filepath.Join(global, "ignored"))
					case "index":
						git("rm", "-q", "--cached", "a")
					}
				}}
			}}
			if err := blocked(t, opts, peer); !errors.Is(err, workspace.ErrSelectionChanged) && !errors.Is(err, workspace.ErrSourceChanged) {
				t.Fatal(err)
			}
		})
	}
}

func TestLiveSyncExternalConfigDuringUpload(t *testing.T) {
	for _, mode := range []string{"global", "include", "branch"} {
		t.Run(mode, func(t *testing.T) {
			workspacetest.Home(t)
			opts, h, _ := pair(t)
			opts.Live = true
			home := os.Getenv("HOME")
			name := filepath.Join(home, ".gitconfig")
			if mode == "include" {
				put(t, home, ".gitconfig", "[include]\n path = settings\n")
				name = filepath.Join(home, "settings")
			}
			if err := exec.Command("git", "init", "-q", "-b", "dev", opts.Root).Run(); err != nil {
				t.Fatal(err)
			}
			put(t, home, "ignore", "b\n")
			if mode == "branch" {
				put(t, home, ".gitconfig", "[includeIf \"onbranch:restricted\"]\n path = settings\n")
				if err := exec.Command("git", "config", "--file", filepath.Join(home, "settings"), "core.excludesFile", filepath.Join(home, "ignore")).Run(); err != nil {
					t.Fatal(err)
				}
			}
			put(t, opts.Root, "a", "first")
			put(t, opts.Root, "b", "private")
			peer := inject{h, func(l workspace.Lease) workspace.Lease {
				return fault{Lease: l, stage: func(f workspace.File, r io.Reader) io.Reader {
					if f.Path != "a" {
						t.Fatal("staged after external configuration changed", f.Path)
					}
					change := exec.Command("git", "config", "--file", name, "core.excludesFile", filepath.Join(home, "ignore"))
					if mode == "branch" {
						change = exec.Command("git", "-C", opts.Root, "symbolic-ref", "HEAD", "refs/heads/restricted")
					}
					if err := change.Run(); err != nil {
						t.Fatal(err)
					}
					if err := exec.Command("git", "-C", opts.Root, "check-ignore", "-q", "b").Run(); err != nil {
						t.Fatal("expected b to be ignored", err)
					}
					return r
				}}
			}}
			if err := blocked(t, opts, peer); !errors.Is(err, workspace.ErrSourceChanged) {
				t.Fatal(err)
			}
		})
	}
}

func TestLiveSyncUntrackedRenameDuringInspect(t *testing.T) {
	opts, h, dir := pair(t)
	opts.Live = true
	if err := exec.Command("git", "init", "-q", opts.Root).Run(); err != nil {
		t.Fatal(err)
	}
	put(t, opts.Root, "save.tmp", "edit")
	peer := inject{h, func(l workspace.Lease) workspace.Lease {
		return changedConfig{l, func() {
			if err := os.Rename(filepath.Join(opts.Root, "save.tmp"), filepath.Join(opts.Root, "source")); err != nil {
				t.Fatal(err)
			}
		}}
	}}
	if err := blocked(t, opts, peer); !errors.Is(err, workspace.ErrSourceChanged) {
		t.Fatal(err)
	}
	syncOK(t, opts, h, 1, 0)
	check(t, dir, "source", "edit")
}

func TestLiveSyncTypeChangeDuringUpload(t *testing.T) {
	for _, name := range []string{"b", "b/nested"} {
		t.Run(name, func(t *testing.T) {
			opts, h, dir := pair(t)
			opts.Live = true
			put(t, opts.Root, "a", "one")
			put(t, opts.Root, name, "two")
			syncOK(t, opts, h, 2, 0)
			put(t, opts.Root, "a", "new")
			put(t, opts.Root, name, "new")
			peer := inject{h, func(l workspace.Lease) workspace.Lease {
				return fault{Lease: l, stage: func(f workspace.File, r io.Reader) io.Reader {
					if f.Path != "a" {
						t.Fatal("staged changed type", f.Path)
					}
					src := filepath.Join(opts.Root, "b")
					if err := os.Rename(src, filepath.Join(opts.Root, "former")); err != nil {
						t.Fatal(err)
					}
					if name == "b" {
						put(t, opts.Root, "b/nested", "directory")
					} else {
						put(t, opts.Root, "b", "file")
					}
					return r
				}}
			}}
			if err := blocked(t, opts, peer); !errors.Is(err, workspace.ErrSourceChanged) {
				t.Fatal(err)
			}
			check(t, dir, "a", "one")
			check(t, dir, name, "two")
		})
	}
}

func TestLiveSyncIgnoredRememberedFile(t *testing.T) {
	workspacetest.Home(t)
	opts, h, dir := pair(t)
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", opts.Root}, args...)...).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	git("init", "-q")
	put(t, opts.Root, ".gitignore", ".env\n")
	put(t, opts.Root, ".env", "one")
	git("add", "-f", ".env")
	if err := workspace.Remember(t.Context(), opts, ".env", true); err != nil {
		t.Fatal(err)
	}
	refresh := func(want int) {
		var err error
		opts.Grants, err = workspace.Remembered(t.Context(), opts)
		if err != nil || len(opts.Grants) != want {
			t.Fatal(err, opts.Grants)
		}
	}
	opts.Live = true
	refresh(1)
	syncOK(t, opts, h, 2, 0)
	git("rm", "-q", "--cached", ".env")
	refresh(0)
	if err := blocked(t, opts, h); !strings.Contains(err.Error(), ".env") || !strings.Contains(err.Error(), "is now excluded") {
		t.Fatal(err)
	}
	check(t, dir, ".env", "one")
}

func TestLiveSyncIgnoredParent(t *testing.T) {
	workspacetest.Home(t)
	opts, h, dir := pair(t)
	opts.Live = true
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", opts.Root}, args...)...).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	git("init", "-q")
	put(t, opts.Root, ".gitignore", "sub\n")
	put(t, opts.Root, "sub/f", "owned")
	git("add", "-f", "sub/f")
	syncOK(t, opts, h, 2, 0)
	git("rm", "-q", "--cached", "sub/f")
	for _, name := range []string{"sub/f", "sub"} {
		if err := os.Remove(filepath.Join(opts.Root, name)); err != nil {
			t.Fatal(err)
		}
	}
	put(t, opts.Root, "sub", "ignored file")
	syncOK(t, opts, h, 0, 1)
	if _, err := os.Stat(filepath.Join(dir, "sub/f")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("missing child not retired", err)
	}
	check(t, opts.Root, "sub", "ignored file")
}

func TestLiveSyncOutputLinkedBeforeStage(t *testing.T) {
	opts, h, dir := pair(t)
	opts.Live = true
	// Identical bytes alone would pass the staged fingerprint check.
	log := filepath.Join(t.TempDir(), "output")
	if err := os.WriteFile(log, []byte("same"), 0600); err != nil {
		t.Fatal(err)
	}
	var err error
	opts.WatchOutput, err = os.Stat(log)
	if err != nil {
		t.Fatal(err)
	}
	put(t, opts.Root, "a", "same")
	peer := inject{h, func(l workspace.Lease) workspace.Lease {
		return changedConfig{fault{Lease: l, stage: func(f workspace.File, r io.Reader) io.Reader {
			t.Fatal("staged an alias of the watch output")
			return r
		}}, func() {
			name := filepath.Join(opts.Root, "a")
			if err := os.Remove(name); err != nil {
				t.Fatal(err)
			}
			if err := os.Link(log, name); err != nil {
				t.Fatal(err)
			}
		}}
	}}
	if err := blocked(t, opts, peer); !errors.Is(err, workspace.ErrWatchOutput) {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "a")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}

func TestLiveSyncNestedGitBetweenUploads(t *testing.T) {
	for _, launch := range []bool{false, true} {
		for _, outer := range []bool{false, true} {
			for _, rule := range []string{".gitignore", ".git/info/exclude"} {
				t.Run(fmt.Sprintf("launch=%t/outer=%t/%s", launch, outer, rule), func(t *testing.T) {
					workspacetest.Home(t)
					opts, h, dir := pair(t)
					opts.GrantLive, opts.Live = launch, !launch
					git := func(base string, args ...string) {
						t.Helper()
						if out, err := exec.Command("git", append([]string{"-C", base}, args...)...).CombinedOutput(); err != nil {
							t.Fatal(err, string(out))
						}
					}
					if outer {
						git(opts.Root, "init", "-q")
					}
					put(t, opts.Root, "a", "first")
					put(t, opts.Root, "src/sub/b", "must stay local")
					staged := 0
					peer := inject{h, func(l workspace.Lease) workspace.Lease {
						return fault{Lease: l, stage: func(f workspace.File, r io.Reader) io.Reader {
							staged++
							if f.Path != "a" {
								t.Fatal("staged nested repository input", f.Path)
							}
							nested := filepath.Join(opts.Root, "src")
							git(nested, "init", "-q")
							put(t, nested, rule, "sub/b\n")
							git(nested, "check-ignore", "-q", "sub/b")
							return r
						}}
					}}
					err := blocked(t, opts, peer)
					if !errors.Is(err, workspace.ErrSelectionChanged) || staged != 1 {
						t.Fatal(err, staged)
					}
					if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
						t.Fatal("unexpected remote commit", err, entries)
					}
				})
			}
		}
	}
}

// A selected subdirectory can acquire a closer repository without
// changing any path in the outer repository's ignore configuration.
func TestLiveSyncNewGitRootDuringUpload(t *testing.T) {
	workspacetest.Home(t)
	opts, h, _ := pair(t)
	opts.Live = true
	if err := exec.Command("git", "init", "-q", opts.Root).Run(); err != nil {
		t.Fatal(err)
	}
	opts.Root = filepath.Join(opts.Root, "project")
	put(t, opts.Root, "a", "first")
	put(t, opts.Root, "b", "second")
	peer := inject{h, func(l workspace.Lease) workspace.Lease {
		return fault{Lease: l, stage: func(f workspace.File, r io.Reader) io.Reader {
			if f.Path != "a" {
				t.Fatal("staged after repository switch", f.Path)
			}
			if err := exec.Command("git", "init", "-q", opts.Root).Run(); err != nil {
				t.Fatal(err)
			}
			put(t, opts.Root, ".git/info/exclude", "b\n")
			return r
		}}
	}}
	if err := blocked(t, opts, peer); !errors.Is(err, workspace.ErrSelectionChanged) {
		t.Fatal(err)
	}
}

func TestLiveSyncWorktreeRedirect(t *testing.T) {
	workspacetest.Home(t)
	for _, launch := range []bool{true, false} {
		opts, h, _ := pair(t)
		opts.GrantLive = launch
		opts.Live = !launch
		main, other := t.TempDir(), t.TempDir()
		git := func(root string, args ...string) string {
			c := exec.Command("git", args...)
			c.Dir = root
			b, e := c.CombinedOutput()
			if e != nil {
				t.Fatal(args, e, string(b))
			}
			return strings.TrimSpace(string(b))
		}
		git(main, "init", "-q")
		git(main, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-qm", "test", "--allow-empty")
		git(main, "worktree", "add", "-q", "--detach", opts.Root)
		git(other, "init", "-q")
		put(t, other, ".git/info/exclude", "b\n")
		dir := git(opts.Root, "rev-parse", "--absolute-git-dir")
		put(t, opts.Root, "a", "one")
		put(t, opts.Root, "b", "two")
		var sent []string
		peer := inject{h, func(l workspace.Lease) workspace.Lease {
			return fault{Lease: l, stage: func(f workspace.File, r io.Reader) io.Reader {
				sent = append(sent, f.Path)
				if f.Path == "a" {
					put(t, dir, "commondir", filepath.Join(other, ".git")+"\n")
					git(opts.Root, "check-ignore", "-q", "b")
				}
				return r
			}}
		}}
		e := workspace.Sync(t.Context(), opts, peer, nil)
		if len(sent) != 1 || sent[0] != "a" || e == nil {
			t.Fatalf("launch=%v sent=%v err=%v", launch, sent, e)
		}
	}
}
