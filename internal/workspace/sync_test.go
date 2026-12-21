//go:build unix

package workspace_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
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

func put(t *testing.T, dir, name, text string) {
	t.Helper()
	file := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

func check(t *testing.T, dir, name, text string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil || string(b) != text {
		t.Fatalf("unexpected bytes at %s: %v", name, err)
	}
}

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
	c := conflict(t, opts, h)
	opts.UseMac = []workspace.Conflict{c}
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

func TestExplicitResolution(t *testing.T) {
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
	opts.UseMac = []workspace.Conflict{c}
	put(t, dir, "x", "new remote")
	blocked(t, opts, h)
	check(t, dir, "x", "new remote")
	opts.UseMac = []workspace.Conflict{conflict(t, opts, h)}
	put(t, opts.Root, "x", "new local")
	blocked(t, opts, h)
	opts.UseMac = []workspace.Conflict{conflict(t, opts, h)}
	syncOK(t, opts, h, 1, 0)
	check(t, dir, "x", "new local")
	put(t, dir, "x", "edit")
	if err := os.Remove(filepath.Join(opts.Root, "x")); err != nil {
		t.Fatal(err)
	}
	blocked(t, opts, h)
	check(t, dir, "x", "edit")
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

func TestReviewCannotOutliveSourceWhileStaging(t *testing.T) {
	for _, remove := range []bool{false, true} {
		opts, h, dir := pair(t)
		put(t, opts.Root, "a", "base")
		syncOK(t, opts, h, 1, 0)
		put(t, dir, "a", "PC edit")
		if remove {
			if err := os.Remove(filepath.Join(opts.Root, "a")); err != nil {
				t.Fatal(err)
			}
		} else {
			put(t, opts.Root, "a", "approved")
		}
		opts.UseMac = []workspace.Conflict{conflict(t, opts, h)}
		put(t, opts.Root, "z", "another change")
		mutated := false
		during := inject{h, func(l workspace.Lease) workspace.Lease {
			return fault{Lease: l, stage: func(f workspace.File, r io.Reader) io.Reader {
				if f.Path == "z" {
					put(t, opts.Root, "a", "changed")
					mutated = true
				}
				return r
			}}
		}}
		blocked(t, opts, during)
		if !mutated {
			t.Fatal("fixture did not reach mutation")
		}
		check(t, dir, "a", "PC edit")
	}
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

func TestConsumeApprovalEvenIfCancelledAfterCommit(t *testing.T) {
	opts, h, dir := pair(t)
	put(t, opts.Root, "x", "mac")
	syncOK(t, opts, h, 1, 0)
	put(t, dir, "x", "windows")
	opts.UseMac = []workspace.Conflict{conflict(t, opts, h)}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	recorded := 0
	opts.OnResolved = func() error { recorded++; return nil }
	peer := inject{h, func(l workspace.Lease) workspace.Lease { return fault{Lease: l, commit: cancel} }}
	err := workspace.Sync(ctx, opts, peer, func(workspace.Verified) error { t.Fatal("unexpected launch"); return nil })
	if err == nil || recorded != 1 {
		t.Fatal(err, recorded)
	}
	check(t, dir, "x", "mac")
}
