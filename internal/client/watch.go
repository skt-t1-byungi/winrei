package client

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"golang.org/x/text/unicode/norm"
)

// Notifications select candidates, never bytes or deletion instructions.
// Preserve spelling exactly. Ambiguous events require normal reconciliation.
type watchEvents struct {
	full  bool
	paths []string
}

// Native queues include build products. Bound raw names independently of
// the wire limit, which counts only candidates left after filtering.
const maxWatchEvents = 4096

func watchPaths(root, events string) watchEvents {
	var batch watchEvents
	seen := make(map[string]bool)
	for events != "" {
		name, rest, ok := strings.Cut(events, "\x00")
		if !ok {
			return watchEvents{full: true}
		}
		events = rest
		name, ok = strings.CutPrefix(name, root+"/")
		if !ok || name == "." || !utf8.ValidString(name) || !fs.ValidPath(strings.TrimSuffix(name, "/")) || strings.Contains(name, "\\") {
			return watchEvents{full: true}
		}
		// Git status can take the index lock without ever updating the
		// index. Only this exact scratch file is inert. A published index,
		// nested repository, or directory still forces re-evaluation.
		if name == ".git/index.lock" {
			continue
		}
		if !seen[name] {
			if len(seen) == maxWatchEvents {
				return watchEvents{full: true}
			}
			seen[name] = true
			batch.paths = append(batch.paths, name)
		}
	}
	return batch
}

// A directory notification outside a known excluded subtree can cover
// arbitrarily many inputs, even if the directory no longer exists.
func (w *watchBase) candidates(ctx context.Context, root string, flush bool) watchEvents {
	b := w.poll(flush)
	if !b.full && len(b.paths) != 0 {
		b.paths = w.manifest.WatchCandidates(ctx, root, b.paths)
		if len(b.paths) > v1.MaxUpdates {
			return watchEvents{full: true}
		}
		for _, event := range b.paths {
			if strings.HasSuffix(event, "/") {
				return watchEvents{full: true}
			}
		}
	}
	return b.withoutTransient(root, w.manifest)
}

// An editor can rename a temporary file over its target. FSEvents then
// names both. Discard only a vanished, previously unknown file. Never
// suppress a managed deletion, a policy change or a possible disk alias.
func (b watchEvents) withoutTransient(root string, m workspace.Manifest) watchEvents {
	if b.full || len(b.paths) == 0 {
		return b
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return watchEvents{full: true}
	}
	defer dir.Close()
	var missing map[string]bool
	kept := b.paths[:0]
	key := func(name string) string { return strings.ToUpper(norm.NFC.String(name)) }
	for _, name := range b.paths {
		if _, err := dir.Lstat(name); err == nil {
			kept = append(kept, name)
			continue
		} else if !errors.Is(err, fs.ErrNotExist) {
			return watchEvents{full: true}
		}
		lower := strings.ToLower(name)
		if lower == "winrei.yaml" || path.Base(lower) == ".gitignore" || strings.Contains("/"+lower+"/", "/.git/") {
			return watchEvents{full: true}
		}
		if missing == nil {
			missing = make(map[string]bool)
		}
		missing[key(name)] = true
	}
	if len(missing) == 0 {
		return b
	}
	for _, f := range m.Files {
		if missing[key(f.Path)] {
			return watchEvents{full: true}
		}
	}
	for _, f := range m.Excluded {
		if missing[key(f.Path)] {
			return watchEvents{full: true}
		}
	}
	b.paths = kept
	return b
}

// Before committing, drain changes generated during staging. An edit outside
// this batch can change selection (for example a newly sensitive sibling).
// ErrSourceChanged discards these hints and forces a fresh full inspection.
// Edited paths are themselves rehashed again after the commit.
func (w *watchBase) checkPending(ctx context.Context, root string, paths []string) error {
	if w.poll == nil {
		return nil
	}
	b := w.candidates(ctx, root, true)
	if b.full || slices.ContainsFunc(b.paths, func(name string) bool { return !slices.Contains(paths, name) }) {
		return workspace.ErrSourceChanged
	}
	return nil
}
