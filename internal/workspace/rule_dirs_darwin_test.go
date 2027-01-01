package workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestLiveSyncDirectoryRules(t *testing.T) {
	opts, _ := allowanceSetup(t)
	opts.Live = true
	ctx := t.Context()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	var err error
	opts.Root, err = filepath.EvalSymlinks(opts.Root)
	must(err)
	var fs unix.Statfs_t
	must(unix.Statfs(opts.Root, &fs))
	if unix.ByteSliceToString(fs.Fstypename[:]) != "apfs" {
		t.Skip("requires APFS")
	}
	must(gitCommand(ctx, opts.Root, "init", "-q").Run())
	for i := range 72 {
		write(t, opts.Root, fmt.Sprintf("deep/sub/d%03d/src", i), "old")
	}
	write(t, opts.Root, ".gitignore", "out/\npartial/*\n!partial/key\n")
	write(t, opts.Root, "partial/other", "ignored")
	write(t, opts.Root, "partial/child/data", "ignored")
	write(t, opts.Root, "out/nested/a", "build")
	write(t, opts.Root, "deep/sub/d003/.gitignore", "x\n")
	write(t, opts.Root, "root", "old")
	dir := func(n string) string { return filepath.Join(opts.Root, n) }
	must(os.Mkdir(dir("empty"), 0700))
	run := func(t *testing.T, m Manifest, name string, fn func()) (*changeProbe, error) {
		t.Helper()
		opts.LastVerified = m.InputID
		p := &changeProbe{hook: func(step string) {
			if step == "inspect" {
				fn()
			}
		}}
		_, _, e := SyncChanges(ctx, opts, p, m, []string{name})
		return p, e
	}
	t.Run("ordinary and atomic", func(t *testing.T) {
		for _, name := range []string{"deep/sub/d012/src", "root", "deep/sub/d003/src"} {
			m := preview(t, opts)
			write(t, opts.Root, "out/nested/b", "more")
			tmp := filepath.Join(filepath.Dir(name), "temp")
			write(t, opts.Root, tmp, "new")
			must(os.Rename(dir(tmp), dir(name)))
			if !m.rules.directoriesUnchanged(ctx, opts.Root, config{}) {
				t.Fatal("unnecessary Git glob for", name)
			}
			p, err := run(t, m, name, func() {})
			if err != nil || p.commits != 1 || len(p.staged) != 1 || p.staged[0] != "new" {
				t.Fatal(name, p, err)
			}
		}
	})
	for _, tc := range []struct{ name, rule string }{
		{"sibling", "deep/sub/d010/.gitignore"},
		{"self ignored", "deep/sub/d011/.gitignore"},
		{"empty", "empty/.gitignore"},
		{"ignored contents", "partial/.gitignore"},
		{"new subtree", "deep/sub/d015/new/.gitignore"},
		{"existing", "deep/sub/d003/.gitignore"},
		{"candidate", "deep/sub/d000/.gitignore"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := preview(t, opts)
			path := dir(tc.rule)
			parent := filepath.Dir(path)
			st, _ := os.Stat(parent)
			if !m.rules.directoriesUnchanged(ctx, opts.Root, config{}) {
				t.Fatal("missing checkpoint")
			}
			write(t, opts.Root, "deep/sub/d000/src", "edit")
			p, err := run(t, m, "deep/sub/d000/src", func() {
				data := "src\n"
				if tc.name == "ignored contents" {
					data = "key\n"
				}
				if tc.name == "self ignored" {
					data = "*\n"
				}
				write(t, opts.Root, tc.rule, data)
				if st != nil {
					must(os.Chtimes(parent, st.ModTime(), st.ModTime()))
				}
			})
			if !errors.Is(err, ErrSelectionChanged) || len(p.staged) > 0 || p.commits > 0 {
				t.Fatal("rule not detected", tc.name, err, p)
			}
			must(os.Remove(path))
			if tc.name == "new subtree" {
				must(os.Remove(parent))
			}
			write(t, opts.Root, "deep/sub/d000/src", "old")
		})
	}
}
