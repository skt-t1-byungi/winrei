package workspace

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// Preserve a tracked file after a case-only rename on a case-insensitive
// volume. A different, ignored file on a case-sensitive disk must stay out.
type gitSet map[string][]string

func (g gitSet) add(name string) {
	// Normalize only the lookup key. Literal Git pathspecs need the
	// original case and Unicode composition, even on a folding volume.
	key := strings.ToUpper(norm.NFC.String(name))
	if !slices.Contains(g[key], name) {
		g[key] = append(g[key], name)
	}
}

func (g gitSet) contains(root *os.Root, name string) bool {
	return g.spelling(root, name) != ""
}

func (g gitSet) spelling(root *os.Root, name string) string {
	nfc := norm.NFC.String(name)
	choices := g[strings.ToUpper(nfc)]
	for _, s := range choices {
		if s == name {
			return s
		}
		// Strip the directory lookup marker before Lstat so a symlink
		// cannot turn into its target through a trailing slash.
		a, err := root.Lstat(strings.TrimSuffix(s, "/"))
		b, e := root.Lstat(strings.TrimSuffix(name, "/"))
		if e == nil && err == nil && os.SameFile(a, b) {
			return s
		}
	}
	return ""
}

func repository(root string) (string, error) {
	for dir := root; ; dir = filepath.Dir(dir) {
		info, err := os.Lstat(filepath.Join(dir, ".git"))
		if err == nil {
			if !info.IsDir() && !info.Mode().IsRegular() {
				return "", errors.New("unsafe Git metadata path")
			}
			return dir, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		if dir == filepath.Dir(dir) {
			return "", nil
		}
	}
}

// gitFiles returns nil for a non-repository. Query the index without changing
// it, invoking fsmonitor hooks or asking Git to read/convert working bytes.
func gitFiles(ctx context.Context, root string, paths ...string) (gitSet, error) {
	if top, err := repository(root); err != nil || top == "" {
		return nil, err
	}
	return listGitFiles(ctx, root, paths...)
}

func listGitFiles(ctx context.Context, root string, paths ...string) (gitSet, error) {
	args := []string{"ls-files", "-t", "-z", "--cached", "--others", "--exclude-standard", "--"}
	if len(paths) == 0 {
		args = append(args, ".")
	}
	for _, name := range paths {
		args = append(args, ":(literal)"+name)
	}
	cmd := gitCommand(ctx, root, args...)
	data, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("cannot resolve Git source set; check Git installation and repository access")
	}
	files := make(gitSet)
	for entry := range bytes.SplitSeq(data, []byte{0}) {
		if len(entry) == 0 {
			continue
		}
		if len(entry) < 3 || (entry[0] != '?' && entry[0] != 'H') {
			return nil, errors.New("resolve sparse or unmerged Git entries before transfer")
		}
		name := string(entry[2:])
		if strings.HasSuffix(name, "/") {
			return nil, errors.New("nested Git project requires an explicit project root")
		}
		files.add(name)
		// A tracked descendant permits directory traversal only. If its
		// parent is now an ignored regular file, never select that file.
		for p := path.Dir(name); p != "."; p = path.Dir(p) {
			files.add(p + "/")
		}
	}
	return files, nil
}

func gitCommand(ctx context.Context, root string, args ...string) *exec.Cmd {
	flags := []string{"--no-optional-locks", "-c", "core.fsmonitor=false", "-c", "core.untrackedCache=false"}
	cmd := exec.CommandContext(ctx, "git", append(flags, args...)...)
	cmd.Dir = root
	for _, s := range os.Environ() {
		if !strings.HasPrefix(s, "GIT_") {
			cmd.Env = append(cmd.Env, s)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_TERMINAL_PROMPT=0", "GIT_NO_LAZY_FETCH=1")
	return cmd
}
