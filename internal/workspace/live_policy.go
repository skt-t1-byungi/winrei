package workspace

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/skt-t1-byungi/winrei/internal/localfs"
)

var errGitRules = errors.New("cannot check Git ignore rules; check Git installation and repository access before syncing again")

// Keep ignore rules independent of which files happen to be eligible. In
// particular, .gitignore can itself be ignored or above the selected project.
// Never copy rule contents or absolute paths into a receipt.
type liveRules struct {
	dirs       ruleDirs
	index      *liveIndex
	top        string
	common     []string
	marks      map[string]string
	ignoreCase string
	aliases    map[string]string
	// The index and HEAD (includeIf.onbranch) can change Git eligibility
	// during an upload. Reevaluate them on a fresh scan.
	during map[string]string
}

func (r *liveRules) remember(name string) error {
	if _, ok := r.marks[name]; ok {
		return nil
	}
	mark, err := ruleStamp(name)
	if err != nil {
		return errGitRules
	}
	if mark != "" {
		r.marks[name] = mark
	}
	return nil
}

func gitRules(ctx context.Context, root string, cfg config) (rules *liveRules, err error) {
	defer func() {
		if ctx.Err() != nil {
			rules, err = nil, ctx.Err()
		}
	}()
	out, err := gitCommand(ctx, root, "rev-parse", "--path-format=absolute", "--show-toplevel", "--git-path", "info/exclude", "--git-path", "config", "--git-path", "config.worktree", "--git-path", "index", "--git-path", "HEAD").Output()
	parts := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if err != nil || len(parts) != 6 || !filepath.IsAbs(parts[0]) || !filepath.IsAbs(parts[1]) {
		return nil, errGitRules
	}
	top, err := localfs.Resolve(parts[0])
	if err != nil {
		return nil, errGitRules
	}
	info := parts[1]
	out, err = gitCommand(ctx, root, "config", "--path", "-z", "--get", "core.excludesFile").Output()
	global := strings.TrimSuffix(string(out), "\x00")
	if err != nil {
		if e, ok := errors.AsType[*exec.ExitError](err); !ok || e.ExitCode() != 1 {
			return nil, errGitRules
		}
		config := os.Getenv("XDG_CONFIG_HOME")
		if config == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return nil, err
			}
			config = filepath.Join(home, ".config")
		}
		global = filepath.Join(config, "git", "ignore")
	} else if global != "" && !filepath.IsAbs(global) {
		global = filepath.Join(top, global)
	}
	r := &liveRules{top: top, common: []string{info}, marks: map[string]string{}, during: make(map[string]string)}
	if global != "" {
		r.common = append(r.common, global)
	}
	extra, err := gitConfigFiles(ctx, root, top)
	if err != nil {
		return nil, err
	}
	// Linked worktrees resolve the index and config through a pointer.
	// A change of that pointer invalidates the recorded file locations.
	gitDir := filepath.Join(top, ".git")
	if info, err := os.Lstat(gitDir); err != nil {
		return nil, errGitRules
	} else if info.Mode().IsRegular() {
		extra = append(extra, gitDir)
	}
	// Linked worktrees can redirect info/exclude and shared config
	// without changing the project .git pointer or the per-worktree HEAD.
	extra = append(extra, filepath.Join(filepath.Dir(parts[5]), "commondir"))
	for _, name := range append(parts[2:], extra...) {
		if !filepath.IsAbs(name) {
			return nil, errGitRules
		}
		mark, err := ruleStamp(name)
		if err != nil {
			return nil, errGitRules
		}
		r.during[name] = mark
	}
	r.rememberIndex(ctx, root, parts[4])
	ignore, err := gitCommand(ctx, root, "config", "--bool", "--default=false", "--get", "core.ignoreCase").Output()
	if err != nil {
		return nil, errGitRules
	}
	r.ignoreCase = string(ignore)
	// WalkDir records visible rules by their actual directory names. Only
	// hidden rules can be missing from that walk. An index spelling must
	// never add a second entry to the selection fingerprint.
	if err := listIgnoreRules(ctx, root, cfg, true, func(name string) error {
		disk, err := diskRule(name)
		if err != nil {
			return errGitRules
		}
		if disk == "" {
			return nil
		}
		return r.remember(disk)
	}); err != nil {
		return nil, err
	}
	for dir := root; dir != top; {
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil, errGitRules
		}
		r.common = append(r.common, filepath.Join(parent, ".gitignore"))
		dir = parent
	}
	for _, name := range r.common {
		if err := r.remember(name); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// The policy and path must still be valid after snapshotting the bytes.
// A nested repository can appear between two uploads, even in a project
// with no Git metadata at launch.
func (m Manifest) readyToStage(ctx context.Context, root *os.Root, opts Options, name string) error {
	if err := m.beforeUpload(ctx, root, opts, name); err != nil {
		return err
	}
	source, err := openEdit(root, name, opts.WatchOutput)
	if err != nil {
		return err
	}
	if err := source.Close(); err != nil {
		return err
	}
	// Live inputs do not admit transient grants. Check the exact local
	// marker again after the peer has opened its upload handle.
	g := Grant{m.WorkspaceID, name}
	if slices.Contains(opts.Grants, g) {
		return CheckGrants(opts, m.WorkspaceID, []Grant{g})
	}
	return nil
}

// The project can be a subdirectory of a larger checkout. A new
// repository anywhere up to that checkout changes which rules apply.
func (m Manifest) sameRepository(root string) bool {
	var want string
	if m.rules != nil {
		want = m.rules.top
	}
	top, err := repository(root)
	return err == nil && top == want
}

func (m Manifest) checkGit(ctx context.Context, root string, paths []string) (gitSet, error) {
	if !m.sameRepository(root) {
		return nil, ErrSelectionChanged
	}
	if m.rules == nil {
		return nil, nil
	}
	query := paths
	if len(m.rules.aliases) != 0 {
		query = slices.Clone(paths)
		for i, name := range query {
			if alias := m.rules.aliases[name]; alias != "" {
				query[i] = alias
			}
		}
	}
	// Literal path lookups and rule inventories are independent reads.
	// Join both before accepting any bytes, including on cancellation.
	rules := make(chan error, 1)
	go func() { rules <- m.rules.checkIgnoreRules(ctx, root, config{Exclude: m.exclude}) }()
	git, err := listGitFiles(ctx, root, query...)
	ruleErr := <-rules
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, err
	}
	if ruleErr != nil {
		return nil, ruleErr
	}
	for name, mark := range m.rules.marks {
		if got, err := ruleStamp(name); err != nil || got != mark {
			return nil, ErrSelectionChanged
		}
	}
	return git, nil
}

func (r *liveRules) checkMetadata(ctx context.Context, root string) error {
	for name, previous := range r.during {
		if mark, err := ruleStamp(name); err != nil || mark != previous && !r.indexMatches(ctx, root, name, mark) {
			return ErrSourceChanged
		}
	}
	return nil
}

func (m Manifest) beforeUpload(ctx context.Context, root *os.Root, opts Options, path string) error {
	cfg, err := readConfig(root, opts.Exclude)
	if err != nil {
		return err
	}
	if !slices.Equal(cfg.Exclude, m.exclude) || cfg.Architecture != m.Architecture {
		return ErrSelectionChanged
	}
	if !m.sameRepository(root.Name()) {
		return ErrSelectionChanged
	}
	if m.rules == nil {
		return nil
	}
	if err := m.rules.checkMetadata(ctx, root.Name()); err != nil {
		return err
	}
	check := func(name string) bool {
		mark, err := ruleStamp(name)
		return err == nil && m.rules.marks[name] == mark
	}
	for _, name := range m.rules.common {
		if !check(name) {
			return ErrSelectionChanged
		}
	}
	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		if !check(filepath.Join(root.Name(), dir, ".gitignore")) {
			return ErrSelectionChanged
		}
		if dir == "." {
			return nil
		}
	}
}

// Git can change its ignore source between two uploads. Observe metadata
// for the usual config paths and their includes, even missing ones. Read
// only include paths, never the values of unrelated Git settings.
func gitConfigFiles(ctx context.Context, root, top string) ([]string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	config := os.Getenv("XDG_CONFIG_HOME")
	if config == "" {
		config = filepath.Join(home, ".config")
	}
	paths := []string{filepath.Join(home, ".gitconfig"), filepath.Join(config, "git", "config"), "/etc/gitconfig"}
	out, err := gitCommand(ctx, root, "config", "-z", "--includes", "--show-origin", "--path", "--get-regexp", `^include(if\..*)?\.path$`).Output()
	if err != nil {
		if e, ok := errors.AsType[*exec.ExitError](err); ok && e.ExitCode() == 1 {
			return paths, nil
		}
		return nil, errGitRules
	}
	for len(out) > 0 {
		src, rest, ok := bytes.Cut(out, []byte{0})
		field, next, end := bytes.Cut(rest, []byte{0})
		_, value, found := bytes.Cut(field, []byte{'\n'})
		if !ok || !end || !found || !bytes.HasPrefix(src, []byte("file:")) {
			return nil, errGitRules
		}
		base := string(src[len("file:"):])
		if !filepath.IsAbs(base) {
			base = filepath.Join(top, base)
		}
		name := string(value)
		if !filepath.IsAbs(name) {
			name = filepath.Join(filepath.Dir(base), name)
		}
		paths = append(paths, base, name)
		out = next
	}
	return paths, nil
}

// Git may retain an old case or report NFC for a decomposed directory.
// Resolve the containing directory because hard links in different
// directories govern different paths. The index may also retain a rule
// below a directory that has since been replaced by a regular file.
func diskRule(name string) (string, error) {
	mark, err := ruleStamp(name)
	if errors.Is(err, syscall.ENOTDIR) || err == nil && mark == "" {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(name)
	actual, err := localfs.Resolve(dir)
	if err != nil {
		return "", err
	}
	// An ancestor symlink can resolve to an existing rule in another
	// subtree. Only accept spelling differences between real directories.
	for a, b := dir, actual; a != b; a, b = filepath.Dir(a), filepath.Dir(b) {
		info, err := os.Lstat(a)
		if err != nil || !info.IsDir() || a == filepath.Dir(a) || b == filepath.Dir(b) {
			return "", ErrSelectionChanged
		}
	}
	return filepath.Join(actual, ".gitignore"), nil
}

// Query rule names separately from candidate files. A rule may exclude
// itself or be introduced in a sibling with no other visible files.
func (r *liveRules) checkIgnoreRules(ctx context.Context, root string, cfg config) error {
	if r.directoriesUnchanged(ctx, root, cfg) {
		return nil
	}
	visit := func(name string) error {
		if _, known := r.marks[name]; known {
			return nil
		}
		disk, err := diskRule(name)
		if err != nil || disk != "" && r.marks[disk] == "" {
			return ErrSelectionChanged
		}
		return nil
	}
	// Without a complete directory checkpoint, use both Git views. Neither updates
	// the index or the immutable rule snapshot. Join both before
	// proceeding, including on failure or cancellation.
	ignored := make(chan error, 1)
	go func() { ignored <- listIgnoreRules(ctx, root, cfg, true, visit) }()
	visible := listIgnoreRules(ctx, root, cfg, false, visit)
	if err := <-ignored; err != nil {
		return err
	}
	return visible
}

func listIgnoreRules(ctx context.Context, root string, cfg config, hidden bool, visit func(string) error) error {
	args := []string{"ls-files", "-z", "--others", "--exclude-standard"}
	if hidden {
		// Collapse ignored subtrees, whose own rules are inert.
		args = append(args, "--ignored", "--directory")
	} else {
		args = append(args, "--cached")
	}
	names, err := gitCommand(ctx, root, append(args, "--", ":(glob,icase)**/.gitignore")...).Output()
	if err != nil {
		return errGitRules
	}
hiddenRules:
	for name := range bytes.SplitSeq(names, []byte{0}) {
		if len(name) == 0 || name[len(name)-1] == '/' {
			continue
		}
		// Some tools create a cache whose own .gitignore hides its
		// contents. Rules under a pruned directory cannot select input.
		for parent := path.Dir(string(name)); parent != "."; parent = path.Dir(parent) {
			if cfg.exclude(parent, true, false) != "" {
				continue hiddenRules
			}
		}
		if err := visit(filepath.Join(root, path.Dir(string(name)), ".gitignore")); err != nil {
			return err
		}
	}
	return nil
}
