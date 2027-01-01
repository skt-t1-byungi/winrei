package workspace

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"

	"golang.org/x/sys/unix"
)

// A Git glob visits even completely unchanged directories. On APFS keep
// the directory names from the last full walk. This can only replace
// discovery of new rule names. Existing rules, the index and each
// candidate still get their own checks, even when no notification arrived.
type ruleDirs struct {
	entries  []ruleDir
	known    map[string]bool
	pruned   []string
	device   int32
	disabled bool
}

type ruleDir struct {
	name  string
	stamp *syscall.Stat_t
}

func (d *ruleDirs) remember(root *os.Root, name string, pruned bool) {
	if d.disabled {
		return
	}
	if name == "." {
		var fs unix.Statfs_t
		if unix.Statfs(root.Name(), &fs) != nil || unix.ByteSliceToString(fs.Fstypename[:]) != "apfs" {
			d.disabled = true
			return
		}
		d.known = make(map[string]bool)
	}
	info, err := root.Lstat(name)
	if err != nil || !info.IsDir() || len(d.entries) >= 65536 {
		*d = ruleDirs{disabled: true}
		return
	}
	st := info.Sys().(*syscall.Stat_t)
	if name == "." {
		d.device = st.Dev
	}
	if st.Dev != d.device {
		*d = ruleDirs{disabled: true}
		return
	}
	entry := ruleDir{name: name}
	// Git may have pruned an empty directory. It was never walked,
	// so always check for new children in that case.
	if pruned {
		d.pruned = append(d.pruned, name)
	} else {
		entry.stamp = st
	}
	d.entries = append(d.entries, entry)
	d.known[name] = true
}

// Git can prune a whole build tree or simply report no inputs in
// an empty directory. Only skip the former, on a fresh Git answer.
// A failed query grants no exclusions.
func ignoredDirs(ctx context.Context, base string, names []string) map[string]bool {
	if len(names) == 0 {
		return nil
	}
	cmd := gitCommand(ctx, base, "check-ignore", "--stdin", "-z")
	var input bytes.Buffer
	for _, name := range names {
		// Keep leading colons literal. A trailing slash can make out/*
		// match out/ even though out itself is not ignored.
		input.WriteString("./")
		input.WriteString(name)
		input.WriteByte(0)
	}
	cmd.Stdin = &input
	data, err := cmd.Output()
	if err != nil {
		return nil
	}
	ignored := make(map[string]bool)
	for name := range bytes.SplitSeq(data, []byte{0}) {
		if len(name) > 2 && bytes.HasPrefix(name, []byte("./")) {
			ignored[string(name[2:])] = true
		}
	}
	return ignored
}

func (r *liveRules) directoriesUnchanged(ctx context.Context, base string, cfg config) bool {
	d := &r.dirs
	// Keep the ordinary Git path for small or incomplete inventories.
	if d.disabled || len(d.entries) < 64 {
		return false
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return false
	}
	defer root.Close()
	ignored := ignoredDirs(ctx, base, d.pruned)
	var next atomic.Uint64
	var uncertain atomic.Bool
	var wg sync.WaitGroup
	for range min(8, runtime.GOMAXPROCS(0)) {
		wg.Go(func() {
			// Adjacent entries often share a deep parent. Reuse its
			// handle only within this check and revalidate the binding.
			parent := scanDir{root: root}
			defer func() {
				if parent.finish() != nil {
					uncertain.Store(true)
				}
			}()
			for !uncertain.Load() {
				i := next.Add(1) - 1
				if i >= uint64(len(d.entries)) {
					return
				}
				entry := d.entries[i]
				if entry.stamp == nil && ignored[entry.name] {
					continue
				}
				if ctx.Err() != nil || !r.coversDir(ctx, &parent, entry, cfg) {
					uncertain.Store(true)
					return
				}
			}
		})
	}
	wg.Wait()
	return !uncertain.Load()
}

func (r *liveRules) coversDir(ctx context.Context, parent *scanDir, d ruleDir, cfg config) bool {
	root := parent.root
	dir, leaf, err := parent.selectFile(d.name)
	if err != nil {
		return false
	}
	info, err := dir.Lstat(leaf)
	if err != nil || !info.IsDir() {
		return false
	}
	now := info.Sys().(*syscall.Stat_t)
	if old := d.stamp; old != nil {
		if old.Dev != now.Dev || old.Ino != now.Ino {
			return false
		}
		// In-place file writes do not alter directory entries. Rule
		// contents are checked separately against liveRules.marks.
		if old.Ctimespec == now.Ctimespec && old.Mtimespec == now.Mtimespec {
			return true
		}
	}
	// A rename by an editor changes the parent. Recheck just its names.
	// A new subtree, alias or uncertain listing requires both Git views.
	f, err := root.Open(d.name)
	if err != nil {
		return false
	}
	defer f.Close()
	if opened, err := f.Stat(); err != nil || !os.SameFile(info, opened) {
		return false
	}
	var nested []string
	for range 256 {
		if ctx.Err() != nil {
			return false
		}
		children, err := f.ReadDir(256)
		for _, child := range children {
			if child.IsDir() {
				name := filepath.Join(d.name, child.Name())
				if !r.dirs.known[name] && cfg.exclude(name, true, false) == "" {
					if d.stamp != nil || len(nested) >= 256 {
						return false
					}
					nested = append(nested, name)
				}
			} else if !child.Type().IsRegular() || strings.EqualFold(child.Name(), ".gitignore") && r.marks[filepath.Join(root.Name(), d.name, ".gitignore")] == "" {
				return false
			}
		}
		if err != nil {
			if err != io.EOF {
				return false
			}
			// A pattern such as out/* can ignore child directories while
			// leaving the parent eligible to gain an active .gitignore.
			ignored := ignoredDirs(ctx, root.Name(), nested)
			for _, name := range nested {
				if !ignored[name] {
					return false
				}
			}
			return true
		}
	}
	return false
}
