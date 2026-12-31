package client

import (
	"io/fs"
	"slices"
	"strings"
	"unicode/utf8"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

// Notifications select candidates, never bytes or deletion instructions.
// Preserve spelling exactly. Ambiguous events require normal reconciliation.
type watchEvents struct {
	full  bool
	paths []string
}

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
		if !ok || name == "." || !utf8.ValidString(name) || !fs.ValidPath(name) || strings.Contains(name, "\\") {
			return watchEvents{full: true}
		}
		if !seen[name] {
			if len(seen) == v1.MaxUpdates {
				return watchEvents{full: true}
			}
			seen[name] = true
			batch.paths = append(batch.paths, name)
		}
	}
	return batch
}

// Before committing, drain changes generated during staging. An edit outside
// this batch can change selection (for example a newly sensitive sibling).
// ErrSourceChanged discards these hints and forces a fresh full inspection.
// Edited paths are themselves rehashed again after the commit.
func (w *watchBase) checkPending(paths []string) error {
	if w.poll == nil {
		return nil
	}
	b := w.poll(true)
	if b.full || slices.ContainsFunc(b.paths, func(name string) bool { return !slices.Contains(paths, name) }) {
		return workspace.ErrSourceChanged
	}
	return nil
}
