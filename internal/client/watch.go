package client

import (
	"io/fs"
	"strings"
	"unicode/utf8"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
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
