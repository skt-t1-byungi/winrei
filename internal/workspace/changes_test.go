//go:build unix

package workspace

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

type changeProbe struct {
	Lease
	reject  bool
	staged  []string
	commits int
	hook    func(string)
}

func (p *changeProbe) step(at string) {
	if p.hook != nil {
		p.hook(at)
	}
}

func (p *changeProbe) InspectChanges(context.Context, []File, []File) (bool, error) {
	p.step("inspect")
	return !p.reject, nil
}

func (p *changeProbe) Stage(_ context.Context, f File, r io.Reader) error {
	b, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	p.staged = append(p.staged, string(b))
	p.step("stage")
	return nil
}

func (p *changeProbe) Commit(_ context.Context, c ChangeSet) error {
	p.commits++
	p.step("commit")
	return nil
}

func TestLiveSyncChanges(t *testing.T) {
	for _, git := range []bool{false, true} {
		t.Run(fmt.Sprint("git=", git), func(t *testing.T) {
			opts, _ := allowanceSetup(t)
			opts.Live = true
			if git {
				if err := exec.Command("git", "-C", opts.Root, "init", "-q").Run(); err != nil {
					t.Fatal(err)
				}
			}
			file := "dir/calc[7].cs"
			write(t, opts.Root, file, "6 * 7")
			write(t, opts.Root, "other", "base")
			fixed := time.Unix(104, 0)
			set := func() {
				if err := os.Chtimes(filepath.Join(opts.Root, file), fixed, fixed); err != nil {
					t.Fatal(err)
				}
			}
			set()
			base := preview(t, opts)
			opts.LastVerified = base.InputID
			initial := slices.Clone(base.Files)
			write(t, opts.Root, file, "6 * 9")
			set()
			p := new(changeProbe)
			next, receipt, err := SyncChanges(t.Context(), opts, p, base, []string{file})
			if err != nil || p.commits != 1 || !slices.Equal(p.staged, []string{"6 * 9"}) || receipt.Bytes != 5 || receipt.Sent != 1 || next.InputID != preview(t, opts).InputID || receipt.InputID != next.InputID || !slices.Equal(base.Files, initial) {
				t.Fatalf("receipt %+v, probe %+v, err %v", receipt, p, err)
			}
			opts.LastVerified = next.InputID
			_, empty, err := SyncChanges(t.Context(), opts, p, next, []string{file})
			if err != nil || p.commits != 1 || empty != (Verified{}) {
				t.Fatalf("redundant event %+v %v", empty, err)
			}
		})
	}
}

func TestLiveSyncChangesSafety(t *testing.T) {
	for _, tc := range []string{"add", "delete", "duplicate", "invalid-base", "config", "ignore", "secret", "output", "parent-link", "root", "peer", "access", "revoked", "stage", "commit"} {
		t.Run(tc, func(t *testing.T) {
			opts, _ := allowanceSetup(t)
			opts.Live = true
			file := "dir/a"
			write(t, opts.Root, file, "before")
			if tc == "ignore" {
				if err := exec.Command("git", "-C", opts.Root, "init", "-q").Run(); err != nil {
					t.Fatal(err)
				}
			}
			base := preview(t, opts)
			opts.LastVerified = base.InputID
			write(t, opts.Root, file, "after!")
			paths := []string{file}
			p := new(changeProbe)
			want := ErrFullSync
			access := errors.New("denied")
			full := filepath.Join(opts.Root, file)
			must := func(e error) {
				if e != nil {
					t.Fatal(e)
				}
			}
			switch tc {
			case "add":
				paths = append(paths, "new")
			case "delete":
				must(os.Remove(full))
			case "duplicate":
				paths = append(paths, file)
			case "invalid-base":
				base.Files[0].SHA256 = ""
			case "config":
				write(t, opts.Root, "winrei.yaml", "exclude: [dir]")
				want = ErrSelectionChanged
			case "ignore":
				p.hook = func(step string) {
					if step == "inspect" {
						write(t, opts.Root, "dir/.gitignore", "a\n")
					}
				}
				want = ErrSelectionChanged
			case "secret":
				write(t, opts.Root, file, "password"+"=example")
			case "output":
				receipt := filepath.Join(t.TempDir(), "receipt")
				must(os.WriteFile(receipt, []byte("after!"), 0600))
				var e error
				opts.WatchOutput, e = os.Stat(receipt)
				must(e)
				p.hook = func(step string) {
					if step == "inspect" {
						must(os.Remove(full))
						must(os.Link(receipt, full))
					}
				}
				want = ErrWatchOutput
			case "parent-link":
				must(os.Rename(filepath.Join(opts.Root, "dir"), filepath.Join(opts.Root, "target")))
				must(os.Symlink("target", filepath.Join(opts.Root, "dir")))
			case "root":
				other := t.TempDir()
				write(t, other, file, "other!")
				opts.Root = other
				want = ErrSelectionChanged
			case "peer":
				p.reject = true
			case "revoked":
				var denied error
				opts.CheckAccess = func() error { return denied }
				p.hook = func(step string) {
					if step == "inspect" {
						denied = access
					}
				}
				want = access
			case "access":
				opts.CheckAccess = func() error { return access }
				want = access
			case "stage", "commit":
				p.hook = func(step string) {
					if step == tc {
						write(t, opts.Root, file, "newest")
					}
				}
				want = ErrSourceChanged
			}
			_, result, err := SyncChanges(t.Context(), opts, p, base, paths)
			if !errors.Is(err, want) || result != (Verified{}) || len(p.staged) != 0 && tc != "stage" && tc != "commit" || p.commits != 0 && tc != "commit" {
				t.Fatalf("probe %+v result %+v err %v want %v", p, result, err, want)
			}
		})
	}
}

// Only the Mac side is timed. Remote methods accept the proposal in memory.
func BenchmarkLiveSyncChanges(b *testing.B) {
	for _, git := range []bool{false, true} {
		b.Run(fmt.Sprintf("git=%t", git), func(b *testing.B) {
			benchmarkChanges(b, git)
		})
	}
}
func benchmarkChanges(b *testing.B, git bool) {
	opts := Options{Live: true, Root: b.TempDir(), DeviceID: "pc", MacID: "mac"}
	if git {
		if err := exec.Command("git", "-C", opts.Root, "init", "-q").Run(); err != nil {
			b.Fatal(err)
		}
	}
	for i := range 10000 {
		if err := os.WriteFile(filepath.Join(opts.Root, fmt.Sprint(i)), []byte("first"), 0600); err != nil {
			b.Fatal(err)
		}
	}
	base, err := Preview(b.Context(), opts)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	version := 0
	for b.Loop() {
		version++
		opts.LastVerified = base.InputID
		if err := os.WriteFile(filepath.Join(opts.Root, "123"), []byte(fmt.Sprintf("%05d", version)), 0600); err != nil {
			b.Fatal(err)
		}
		var v Verified
		base, v, err = SyncChanges(b.Context(), opts, new(changeProbe), base, []string{"123"})
		if err != nil || v.Sent != 1 {
			b.Fatalf("sent %d, %v", v.Sent, err)
		}
	}
}

func TestLiveSyncNewIgnoreRuleInSibling(t *testing.T) {
	for _, pattern := range []string{"b", "*"} {
		t.Run(pattern, func(t *testing.T) {
			opts, _ := allowanceSetup(t)
			opts.Live = true
			if err := exec.Command("git", "-C", opts.Root, "init", "-q").Run(); err != nil {
				t.Fatal(err)
			}
			write(t, opts.Root, "dir/a", "one")
			write(t, opts.Root, "sub/b", "keep")
			m := preview(t, opts)
			opts.LastVerified = m.InputID
			write(t, opts.Root, "dir/a", "two")
			p := &changeProbe{hook: func(step string) {
				if step == "inspect" {
					write(t, opts.Root, "sub/.gitignore", pattern+"\n")
				}
			}}
			_, _, err := SyncChanges(t.Context(), opts, p, m, []string{"dir/a"})
			if !errors.Is(err, ErrSelectionChanged) || len(p.staged) > 0 || p.commits > 0 {
				t.Fatalf("selection changed before stage: %v, stage %d commit %d", err, len(p.staged), p.commits)
			}
		})
	}
}

func TestLiveSyncIgnoreRuleSpelling(t *testing.T) {
	for _, tc := range []struct{ name, index, disk string }{
		{"case-only", "Source", "source"},
		{"NFD", "한", "\u1112\u1161\u11ab"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts, _ := allowanceSetup(t)
			opts.Live = true
			git := func(args ...string) {
				t.Helper()
				if out, err := gitCommand(t.Context(), opts.Root, args...).CombinedOutput(); err != nil {
					t.Fatalf("git %v: %v %s", args, err, out)
				}
			}
			git("init", "-q")
			write(t, opts.Root, tc.index+"/.gitignore", "ignored\n")
			git("add", "--", tc.index+"/.gitignore")
			old, current := filepath.Join(opts.Root, tc.index), filepath.Join(opts.Root, tc.disk)
			if _, err := os.Stat(current); errors.Is(err, os.ErrNotExist) {
				t.Skip("filesystem treats these spellings as distinct")
			}
			if err := os.Rename(old, current); err != nil {
				t.Fatal(err)
			}
			write(t, opts.Root, "edit", "one")
			base := preview(t, opts)
			checkFiles(t, base, "edit", tc.disk+"/.gitignore")
			opts.LastVerified = base.InputID
			write(t, opts.Root, "edit", "two")
			p := new(changeProbe)
			next, result, err := SyncChanges(t.Context(), opts, p, base, []string{"edit"})
			if err != nil || p.commits != 1 || result.Sent != 1 || !slices.Equal(p.staged, []string{"two"}) {
				t.Fatalf("unchanged rule blocked edit: %v, probe %+v", err, p)
			}

			// The alias must not hide a real rule change during inspection.
			opts.LastVerified = next.InputID
			write(t, opts.Root, "edit", "three")
			p = &changeProbe{hook: func(step string) {
				if step == "inspect" {
					write(t, opts.Root, tc.disk+"/.gitignore", "other\n")
				}
			}}
			_, _, err = SyncChanges(t.Context(), opts, p, next, []string{"edit"})
			if !errors.Is(err, ErrSelectionChanged) || len(p.staged) != 0 || p.commits != 0 {
				t.Fatalf("missed rule change: %v, probe %+v", err, p)
			}
		})
	}
}

func TestLiveSyncTrackedRuleUnderFile(t *testing.T) {
	opts, _ := allowanceSetup(t)
	opts.GrantLive = true
	if err := gitCommand(t.Context(), opts.Root, "init", "-q").Run(); err != nil {
		t.Fatal(err)
	}
	write(t, opts.Root, "a/.gitignore", "ignored\n")
	if err := gitCommand(t.Context(), opts.Root, "add", "a/.gitignore").Run(); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(opts.Root, "a")); err != nil {
		t.Fatal(err)
	}
	write(t, opts.Root, "a", "now a file")
	write(t, opts.Root, "edit", "one")
	base := preview(t, opts)
	checkFiles(t, base, "a", "edit")
	opts.GrantLive, opts.Live, opts.LastVerified = false, true, base.InputID
	write(t, opts.Root, "edit", "two")
	p := new(changeProbe)
	if _, _, err := SyncChanges(t.Context(), opts, p, base, []string{"edit"}); err != nil || p.commits != 1 {
		t.Fatalf("stale index rule blocked edit: %v, probe %+v", err, p)
	}

	// The stale index entry permits walking a directory only. It cannot
	// make a newly ignored file at the same path eligible for transfer.
	write(t, opts.Root, ".gitignore", "/a\n")
	checkFiles(t, preview(t, opts), ".gitignore", "edit")
}

func TestLiveSyncIgnoreRuleIndexCase(t *testing.T) {
	opts, _ := allowanceSetup(t)
	opts.Live = true
	git := func(args ...string) {
		t.Helper()
		if out, err := gitCommand(t.Context(), opts.Root, args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	git("init", "-q")
	write(t, opts.Root, "Source/.gitignore", "ignored\n")
	git("add", "--", "Source/.gitignore")
	dir := filepath.Join(opts.Root, "source")
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		t.Skip("case-sensitive volume")
	}
	if err := os.Rename(filepath.Join(opts.Root, "Source"), dir); err != nil {
		t.Fatal(err)
	}
	write(t, opts.Root, "edit", "one")
	base := preview(t, opts)
	git("rm", "-q", "--cached", "--", "Source/.gitignore")
	git("add", "--", "source/.gitignore")
	next := preview(t, opts)
	if base.InputID != next.InputID || base.SelectionID != next.SelectionID {
		t.Fatal("index-only spelling change invalidated live grant")
	}
	opts.LastVerified = base.InputID
	write(t, opts.Root, "edit", "two")
	p := new(changeProbe)
	if _, _, err := SyncChanges(t.Context(), opts, p, base, []string{"edit"}); !errors.Is(err, ErrSourceChanged) || len(p.staged) > 0 {
		t.Fatalf("index change must trigger a fresh scan: %v, probe %+v", err, p)
	}
	if _, _, err := SyncChanges(t.Context(), opts, p, next, []string{"edit"}); err != nil || p.commits != 1 {
		t.Fatalf("fresh scan blocked edit: %v, probe %+v", err, p)
	}
}

func TestLiveSyncIgnoreRuleHardLinks(t *testing.T) {
	opts, _ := allowanceSetup(t)
	opts.Live = true
	if err := gitCommand(t.Context(), opts.Root, "init", "-q").Run(); err != nil {
		t.Fatal(err)
	}
	write(t, opts.Root, "edit", "one")
	write(t, opts.Root, "first/.gitignore", "ignored\n")
	second := filepath.Join(opts.Root, "second")
	if err := os.Mkdir(second, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(filepath.Join(opts.Root, "first/.gitignore"), filepath.Join(second, ".gitignore")); err != nil {
		t.Fatal(err)
	}
	base := preview(t, opts)
	// Moving the containing directory preserves the shared file's stamp.
	// Its rules now apply to a different part of the tree.
	if err := os.Rename(second, filepath.Join(opts.Root, "third")); err != nil {
		t.Fatal(err)
	}
	if base.SelectionID == preview(t, opts).SelectionID {
		t.Fatal("lost the second rule's scope")
	}
	opts.LastVerified = base.InputID
	write(t, opts.Root, "edit", "two")
	p := new(changeProbe)
	if _, _, err := SyncChanges(t.Context(), opts, p, base, []string{"edit"}); !errors.Is(err, ErrSelectionChanged) || len(p.staged) != 0 || p.commits != 0 {
		t.Fatalf("missed hard-linked rule move: %v, probe %+v", err, p)
	}
}

func TestLiveSyncWatchCandidates(t *testing.T) {
	opts, _ := allowanceSetup(t)
	opts.Live = true
	opts.Exclude = []string{"output"}
	if err := exec.Command("git", "-C", opts.Root, "init", "-q").Run(); err != nil {
		t.Fatal(err)
	}
	write(t, opts.Root, ".gitignore", "*.log\n")
	for _, name := range []string{"tracked", "app.log", "logs/old.log", "output/a", ".env", ".build/temp"} {
		write(t, opts.Root, name, "before")
	}
	m, err := Preview(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	// Git reports logs as a pruned directory when all its files are ignored.
	write(t, opts.Root, "logs/new.log", "after")
	events := []string{"app.log", "logs/new.log", "logs/", "output/", "output/another", ".build/out/", ".build/out/main", "tracked", ".env", ".git/index", "output/.gitignore", "winrei.yaml"}
	expected := events[7:]
	if got := m.WatchCandidates(t.Context(), opts.Root, events); !slices.Equal(got, expected) {
		t.Fatal(got)
	}
	// An eligible addition below a formerly pruned directory cannot be dropped.
	write(t, opts.Root, "logs/source", "input")
	for _, name := range []string{"logs/source", "logs/", "unknown", ".build", ".BUILD/out", "/out"} {
		if len(m.WatchCandidates(t.Context(), opts.Root, []string{name})) == 0 {
			t.Fatal("discarded", name)
		}
	}
	if err := exec.Command("git", "-C", opts.Root, "add", "-f", "--", "app.log").Run(); err != nil {
		t.Fatal(err)
	}
	if len(m.WatchCandidates(t.Context(), opts.Root, []string{"app.log"})) != 1 {
		t.Fatal("stale Git exclusion")
	}
}

func TestLiveSyncTrackedEditIndexSpelling(t *testing.T) {
	for _, tc := range []struct{ index, disk string }{
		{"hello.cs", "Hello.cs"},
		{"Source/Entry.cs", "source/Entry.cs"},
		{"RÉ.cs", "ré.cs"},
		{"DE\u0301.cs", "dé.cs"},
	} {
		t.Run(tc.disk, func(t *testing.T) {
			opts, _ := allowanceSetup(t)
			opts.Live = true
			git := func(args ...string) {
				t.Helper()
				if out, err := gitCommand(t.Context(), opts.Root, args...).CombinedOutput(); err != nil {
					t.Fatal(err, string(out))
				}
			}
			git("init", "-q")
			git("config", "core.precomposeUnicode", "false")
			write(t, opts.Root, tc.index, "one")
			write(t, opts.Root, ".git/info/exclude", "*.cs\n")
			git("add", "-f", "--", tc.index)
			old, current := filepath.Join(opts.Root, tc.index), filepath.Join(opts.Root, tc.disk)
			if _, err := os.Stat(current); errors.Is(err, os.ErrNotExist) {
				t.Skip("case-sensitive volume")
			}
			if filepath.Dir(old) != filepath.Dir(current) {
				old, current = filepath.Dir(old), filepath.Dir(current)
			}
			if err := os.Rename(old, current); err != nil {
				t.Fatal(err)
			}
			base := preview(t, opts)
			checkFiles(t, base, tc.disk)
			for _, text := range []string{"two", "three"} {
				opts.LastVerified = base.InputID
				write(t, opts.Root, tc.disk, text)
				p := new(changeProbe)
				next, v, err := SyncChanges(t.Context(), opts, p, base, []string{tc.disk})
				if err != nil || v.Sent != 1 || p.commits != 1 || !slices.Equal(p.staged, []string{text}) || v.InputID != preview(t, opts).InputID {
					t.Fatalf("scoped edit: %v, probe %+v", err, p)
				}
				base = next
			}
			git("update-index", "--force-remove", "--", tc.index)
			opts.LastVerified = base.InputID
			write(t, opts.Root, tc.disk, "now ignored")
			p := new(changeProbe)
			if _, _, err := SyncChanges(t.Context(), opts, p, base, []string{tc.disk}); err == nil || len(p.staged) != 0 || p.commits != 0 {
				t.Fatal("index spelling bypassed exclusion", err, p)
			}
		})
	}
}
