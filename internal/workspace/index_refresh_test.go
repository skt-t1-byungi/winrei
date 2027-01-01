//go:build unix

package workspace

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// git status is allowed to replace the index when only its stat cache
// changes. This is distinct from staging, forgetting or renaming a path.
func TestLiveSyncGitStatusRefresh(t *testing.T) {
	t.Setenv("GIT_OPTIONAL_LOCKS", "1")
	opts, _ := allowanceSetup(t)
	opts.Live = true
	run := func(args ...string) {
		t.Helper()
		c := exec.Command("git", args...)
		c.Dir = opts.Root
		if b, e := c.CombinedOutput(); e != nil {
			t.Fatal(e, string(b))
		}
	}
	run("init", "-q")
	write(t, opts.Root, "ignored", "old")
	write(t, opts.Root, "stable", "fixed")
	write(t, opts.Root, ".gitignore", "ignored\n")
	run("add", "-f", "ignored", "stable")
	base := preview(t, opts)
	opts.LastVerified = base.InputID
	index := filepath.Join(opts.Root, ".git", "index")
	name := filepath.Join(opts.Root, "stable")
	mark, _ := ruleStamp(index)
	changeStat := func(n int64) {
		ts := time.Unix(n, 0)
		if err := os.Chtimes(name, ts, ts); err != nil {
			t.Fatal(err)
		}
		run("status", "--porcelain", "-uno")
		next, e := ruleStamp(index)
		if e != nil || next == mark {
			t.Fatal("no index refresh", e)
		}
		mark = next
	}
	changeStat(1000)
	if events := base.WatchCandidates(t.Context(), opts.Root, []string{".git/index"}); len(events) != 0 {
		t.Fatal("metadata refresh forced full scan", events)
	}
	write(t, opts.Root, "ignored", "new")
	p := &changeProbe{hook: func(step string) {
		if step == "inspect" {
			changeStat(2000)
		}
	}}
	next, r, err := SyncChanges(t.Context(), opts, p, base, []string{"ignored"})
	if err != nil || p.commits != 1 || len(p.staged) != 1 || r.Sent != 1 {
		t.Fatal("stat refresh interrupted save", err)
	}
	opts.LastVerified = next.InputID
	run("update-index", "--force-remove", "--", "ignored")
	write(t, opts.Root, "ignored", "untracked")
	if events := next.WatchCandidates(t.Context(), opts.Root, []string{".git/index"}); len(events) != 1 {
		t.Fatal("lost index mutation", events)
	}
	p = new(changeProbe)
	_, _, err = SyncChanges(t.Context(), opts, p, next, []string{"ignored"})
	if !errors.Is(err, ErrSourceChanged) || len(p.staged) != 0 || p.commits != 0 {
		t.Fatal("index mutation did not stop upload", err)
	}
}

// Change membership between the listing and its return. A no-op sync
// cannot publish a checkpoint that would discard the new index event.
func TestLiveSyncIndexChangesWhileListing(t *testing.T) {
	opts, _ := allowanceSetup(t)
	opts.Live = true
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	write(t, opts.Root, ".gitignore", "target\n")
	write(t, opts.Root, "target", "new")
	for _, args := range [][]string{{"init", "-q"}, {"add", ".gitignore"}} {
		c := exec.Command(real, args...)
		c.Dir = opts.Root
		if b, err := c.CombinedOutput(); err != nil {
			t.Fatal(err, string(b))
		}
	}
	bin := t.TempDir()
	t.Setenv("REAL_GIT", real)
	t.Setenv("LISTED", filepath.Join(bin, "listed"))
	wrapper := `#!/bin/sh
set -eu
"$REAL_GIT" "$@"
case "$*" in
  *"ls-files -t -z --cached --others --exclude-standard -- .")
    "$REAL_GIT" add -f target
    touch "$LISTED"
    ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(wrapper), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	_, err = Preview(t.Context(), opts)
	if _, e := os.Stat(os.Getenv("LISTED")); e != nil {
		t.Fatal(e)
	}
	if !errors.Is(err, ErrSourceChanged) {
		t.Fatal("accepted membership from the previous index", err)
	}
}
