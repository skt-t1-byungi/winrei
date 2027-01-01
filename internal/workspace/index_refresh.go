package workspace

import (
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"sync/atomic"

	"github.com/skt-t1-byungi/winrei/internal/localfs"
)

// Git status can republish an index just to refresh cached filesystem
// metadata. Only accept that change if Git still reports the exact staged
// names, modes, object IDs, stages and tracking flags from the checkpoint.
// Never use the digest as proof of a working file or ignore rule.
type liveIndex struct {
	name      string
	entries   [sha256.Size]byte
	refreshed atomic.Pointer[string]
}

func stagedEntries(ctx context.Context, root string) ([sha256.Size]byte, error) {
	h := sha256.New()
	cmd := gitCommand(ctx, root, "ls-files", "--cached", "-v", "--stage", "-z", "--full-name", "--", ".")
	cmd.Stdout = h
	err := cmd.Run()
	return [sha256.Size]byte(h.Sum(nil)), err
}

func (r *liveRules) rememberIndex(ctx context.Context, root, name string) {
	if r.during[name] == "" {
		return
	}
	entries, err := stagedEntries(ctx, root)
	if err != nil {
		return
	}
	if mark, e := ruleStamp(name); e == nil && mark == r.during[name] {
		r.index = &liveIndex{name: name, entries: entries}
	}
}

func (r *liveRules) indexMatches(ctx context.Context, root, name, mark string) bool {
	idx := r.index
	if idx == nil || idx.name != name || mark == "" {
		return false
	}
	if cached := idx.refreshed.Load(); cached != nil && *cached == mark {
		return true
	}
	if r.during[name] == mark {
		return true
	}
	info, e := os.Lstat(name)
	if e != nil || !info.Mode().IsRegular() {
		return false
	}
	entries, err := stagedEntries(ctx, root)
	if err != nil || entries != idx.entries {
		return false
	}
	after, e := ruleStamp(name)
	if e != nil || mark != after {
		return false
	}
	idx.refreshed.Store(&mark)
	return true
}

func (m Manifest) unchangedIndex(ctx context.Context, root string) bool {
	if m.rules == nil {
		return false
	}
	root, err := localfs.Resolve(root)
	if err != nil || m.rules.top != root {
		return false
	}
	name := filepath.Join(root, ".git", "index")
	mark, err := ruleStamp(name)
	return err == nil && m.rules.indexMatches(ctx, root, name, mark)
}
