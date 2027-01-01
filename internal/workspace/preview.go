// Package workspace selects and verifies the Mac working tree. All source
// paths are slash-separated and relative to an explicitly chosen directory.
package workspace

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// Options is supplied by the trusted client. Only exclusions and desired
// architecture can come from project configuration. A grant may be transient
// or saved by the caller in local user settings.
type Options struct {
	Root, MacID, DeviceID string
	WatchOutput           fs.FileInfo // never send the file receiving watch receipts
	Exclude               []string
	Grants                []Grant
	CheckAccess           func() error
	CheckInput            func(Manifest) error
	Replacing             bool
	GrantLive             bool   // initial launch under a normal exclusive lease
	Live                  bool   // protect the running copy during automatic updates
	LastVerified          string // only the watch that verified this exact live input can skip a no-op
}

func (opts Options) livePolicy() bool { return opts.Live || opts.GrantLive }

func (opts Options) checkAccess() error {
	if opts.CheckAccess == nil {
		return nil
	}
	return opts.CheckAccess()
}

type Grant struct{ WorkspaceID, Path string }
type Exclusion struct{ Path, Reason string }
type File struct {
	Path, SHA256 string
	Size         int64
}
type Manifest struct {
	// SelectionID stays on this Mac. A running job cannot silently inherit
	// new exclusions, a different repository mode or broader permissions.
	SelectionID                        string `json:"-"`
	exclude                            []string
	outputs                            map[string]string
	markers                            []string
	rules                              *liveRules
	WorkspaceID, InputID, Architecture string
	Files                              []File
	Excluded                           []Exclusion
}

// Withheld lists the files that were left out because they look sensitive.
// Ignored, generated and explicitly excluded ones are no surprise.
func (m Manifest) Withheld() []string {
	var paths []string
	for _, x := range m.Excluded {
		if x.Reason == sensitive || x.Reason == authentication {
			paths = append(paths, x.Path)
		}
	}
	return paths
}

// Preview has no peer or state-store side effects. Omitting both identities
// requests an unprivileged preview, for which no exceptions are valid.
func Preview(ctx context.Context, opts Options) (Manifest, error) {
	source, err := project(opts.Root)
	if err != nil {
		return Manifest{}, err
	}
	root, err := os.OpenRoot(source)
	if err != nil {
		return Manifest{}, err
	}
	defer root.Close()
	return scan(ctx, root, opts)
}

func scan(ctx context.Context, root *os.Root, opts Options) (Manifest, error) {
	var m Manifest
	opened, err := root.Stat(".")
	if err != nil {
		return Manifest{}, err
	}
	current, err := os.Stat(root.Name())
	if err != nil || !os.SameFile(opened, current) {
		return Manifest{}, errors.New("project directory changed before scan")
	}
	if opts.MacID != "" || opts.DeviceID != "" {
		m.WorkspaceID, err = identity(root.Name(), opts.MacID, opts.DeviceID)
		if err != nil {
			return Manifest{}, err
		}
	}
	cfg, err := readConfig(root, opts.Exclude)
	if err != nil {
		return Manifest{}, err
	}
	m.Architecture = cfg.Architecture
	top, err := repository(root.Name())
	if err != nil {
		return Manifest{}, err
	}
	var git gitSet
	if top != "" {
		// Bracket the membership listing with the same index checkpoint
		// used to filter later status refreshes. A no-op scan may have
		// no upload or second scan to catch a concurrent git add.
		if opts.livePolicy() {
			m.rules, err = gitRules(ctx, root.Name(), cfg)
			if err != nil {
				return Manifest{}, err
			}
		}
		git, err = listGitFiles(ctx, root.Name())
		if err != nil {
			return Manifest{}, err
		}
		if m.rules != nil {
			if err = m.rules.checkMetadata(ctx, root.Name()); err != nil {
				return Manifest{}, err
			}
		}
	}
	// Keep filesystem order independent of worker completion. Validate names
	// and exclusions before opening any source payload.
	type entry struct {
		file      File
		reason    string
		permitted bool
		err       error
	}
	var entries []entry
	seen := names{}
	err = fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			if opts.Live && name != "." {
				return sourceReadError(err)
			}
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if name == "." {
			if m.rules != nil {
				m.rules.dirs.remember(root, name, false)
			}
			return nil
		}
		if path.Base(name) == ".git" && name != ".git" {
			return fmt.Errorf("exclude the nested repository %q or select it as a separate project", path.Dir(name))
		}
		// Use Git's lookup spelling so aliases on case-insensitive volumes
		// match the per-upload check. A different file on a case-sensitive
		// volume cannot act as an ignore rule.
		if m.rules != nil && strings.EqualFold(path.Base(name), ".gitignore") {
			if err := m.rules.remember(filepath.Join(root.Name(), path.Dir(name), ".gitignore")); err != nil {
				return err
			}
		}
		permitted := m.WorkspaceID != "" && slices.Contains(opts.Grants, Grant{m.WorkspaceID, name})
		reason := cfg.exclude(name, d.IsDir(), permitted)
		if reason == "" && git != nil {
			spelling := git.spelling(root, name)
			if spelling == "" && !(d.IsDir() && git.contains(root, name+"/")) {
				reason = gitIgnored
			} else if m.rules != nil && !d.IsDir() && spelling != name {
				// Preserve Git's spelling for literal path queries. A later
				// scoped check still has to match the same file on disk.
				if m.rules.aliases == nil {
					m.rules.aliases = make(map[string]string)
				}
				m.rules.aliases[name] = spelling
			}
		}
		if m.rules != nil && d.IsDir() && (reason == "" || reason == gitIgnored) {
			m.rules.dirs.remember(root, name, reason == gitIgnored)
		}
		if reason == "" {
			if err := seen.add(name); err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			if !d.Type().IsRegular() {
				return fmt.Errorf("exclude unsupported link or special file %q before transfer", name)
			}
		}
		entries = append(entries, entry{file: File{Path: name}, reason: reason, permitted: permitted})
		if d.IsDir() {
			return fs.SkipDir
		}
		return nil
	})
	if err != nil {
		return Manifest{}, err
	}
	// Bound open descriptors and scratch memory even on large machines.
	var wg sync.WaitGroup
	var next atomic.Uint64
	workerErrors := make([]error, min(runtime.GOMAXPROCS(0), 8, len(entries)))
	for worker := range workerErrors {
		wg.Go(func() {
			buf := make([]byte, 32<<10)
			var check detector
			dir := scanDir{root: root}
			defer func() { workerErrors[worker] = dir.finish() }()
			for ctx.Err() == nil {
				i := next.Add(1) - 1
				if i >= uint64(len(entries)) {
					return
				}
				item := &entries[i]
				if item.reason != "" {
					continue
				}
				check = detector{tail: check.tail[:0], folded: check.folded[:0]}
				parent, name := root, item.file.Path
				if opts.Live {
					parent, name, item.err = dir.selectFile(item.file.Path)
					if item.err != nil {
						return
					}
				}
				file, err := fingerprintExcept(ctx, parent, name, &check, buf, opts.WatchOutput)
				file.Path = item.file.Path
				item.file, item.err = file, err
				if item.err != nil {
					return
				}
				switch {
				case check.private:
					item.reason = authentication
				case check.sensitive && !item.permitted:
					item.reason = sensitive
				}
			}
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return Manifest{}, err
	}
	for _, err := range workerErrors {
		if err != nil {
			return Manifest{}, err
		}
	}
	for _, item := range entries {
		if item.err != nil {
			if opts.Live {
				return Manifest{}, sourceReadError(item.err)
			}
			return Manifest{}, item.err
		}
		if item.reason != "" {
			m.Excluded = append(m.Excluded, Exclusion{item.file.Path, item.reason})
			if opts.Live {
				switch item.reason {
				case generatedOutput, explicitlyExcluded, gitIgnored, platformMetadata:
					if m.outputs == nil {
						m.outputs = make(map[string]string)
					}
					m.outputs[item.file.Path] = item.reason
				}
			}
		} else {
			m.Files = append(m.Files, item.file)
		}
	}
	m.InputID = InputID(m.Files)
	if opts.livePolicy() {
		markers, err := permissionMarkers(opts, m.WorkspaceID)
		if err != nil {
			return Manifest{}, err
		}
		m.exclude, m.markers = cfg.Exclude, markers
		selection := sha256.New()
		fmt.Fprintf(selection, "%t %q %q %q\n", git != nil, cfg.Architecture, cfg.Exclude, markers)
		if m.rules != nil {
			fmt.Fprintf(selection, "%q %q %q", m.rules.common, m.rules.marks, m.rules.ignoreCase)
		}
		m.SelectionID = fmt.Sprintf("%x", selection.Sum(nil))
	}
	return m, nil
}

// InputID identifies ordered manifest contents independently of mtimes.
func InputID(files []File) string {
	h := sha256.New()
	var line []byte
	for _, file := range files {
		line = strconv.AppendQuote(line[:0], file.Path)
		line = strconv.AppendInt(append(line, ' '), file.Size, 10)
		line = append(append(line, ' '), file.SHA256...)
		h.Write(append(line, '\n'))
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

var ErrWatchOutput = errors.New("watch output is a selected input")

func openRegular(root *os.Root, name string) (*os.File, error) {
	return openExcept(root, name, nil)
}

func openExcept(root *os.Root, name string, output fs.FileInfo) (*os.File, error) {
	before, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() {
		return nil, fmt.Errorf("%w %q", errNotRegular, name)
	}
	if output != nil && os.SameFile(output, before) {
		return nil, ErrWatchOutput
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	after, err := f.Stat()
	if err != nil || !os.SameFile(before, after) {
		f.Close()
		return nil, ErrSourceChanged
	}
	return f, nil
}

type cancellable struct {
	ctx context.Context
	io.Reader
}

func (r cancellable) Read(b []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(b)
}

// A nil buf allocates one for this file.
func fingerprint(ctx context.Context, root *os.Root, name string, copyTo io.Writer, buf []byte) (File, error) {
	return fingerprintExcept(ctx, root, name, copyTo, buf, nil)
}

func fingerprintExcept(ctx context.Context, root *os.Root, name string, copyTo io.Writer, buf []byte, output fs.FileInfo) (File, error) {
	src, err := openExcept(root, name, output)
	if err != nil {
		return File{}, err
	}
	defer src.Close()
	return fingerprintOpen(ctx, src, name, copyTo, buf)
}

func fingerprintOpen(ctx context.Context, src *os.File, name string, copyTo io.Writer, buf []byte) (File, error) {
	h := sha256.New()
	size, err := io.CopyBuffer(io.MultiWriter(h, copyTo), cancellable{ctx, src}, buf)
	if err != nil {
		return File{}, err
	}
	return File{name, fmt.Sprintf("%x", h.Sum(nil)), size}, nil
}
