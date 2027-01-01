package tree

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	ws "github.com/skt-t1-byungi/winrei/internal/workspace"
)

// The first 32 move handles are closed before the second batch is
// admitted. Exercise the actual competing write at that boundary.
func TestLiveSyncConflictBetweenBatches(t *testing.T) {
	for _, mode := range []string{"scoped", "full", "read-only", "attribute", "link", "stream", "directory", "renamed", "deleted", "created", "retired", "late-retire", "publication", "busy-reader", "busy-writer", "refused", "ordinary"} {
		t.Run(mode, func(t *testing.T) {
			tr, dir := workspace(t)
			var old, next []File
			const target = "a"
			for i := range 33 {
				name := fmt.Sprintf("z%02d", i)
				if i == 0 {
					name = target
				}
				if i > 0 || mode != "created" {
					old = append(old, file(name, "old"))
				}
				if i > 0 || mode != "retired" && mode != "late-retire" {
					next = append(next, file(name, "new"))
				}
			}
			if err := settle(tr, old, nil, false, nil); err != nil {
				t.Fatal(err)
			}
			var proposed []File
			var edits []ws.File
			sizes := make(map[string]int64)
			streams := make(map[string]io.Reader)
			for _, f := range next {
				sizes[f.Name] = int64(len(f.Data))
				streams[f.Name] = bytes.NewReader(f.Data)
				edits = append(edits, describe(f.Name, f.Digest, sizes[f.Name]))
				proposed = append(proposed, File{Name: f.Name, Digest: f.Digest})
			}
			view, err := tr.ObserveLive(proposed)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "scoped" {
				view = tr.ObserveChanges(view.Owned, edits)
				if view == nil {
					t.Fatal("missing scoped observation")
				}
			} else if mode == "ordinary" {
				view, err = tr.Observe(proposed, true)
				if err != nil {
					t.Fatal(err)
				}
			}
			batch, err := tr.StageLease(proposed, sizes, streams)
			if err != nil {
				t.Fatal(err)
			}
			defer batch.Close()
			if _, err = batch.Match(view, nil, false); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, target)
			admits, raceAt := 0, 2
			if mode == "late-retire" || mode == "publication" {
				raceAt = 3
			}
			err = batch.ResolveAdmitted(func(op func() error) error {
				admits++
				if admits == raceAt {
					switch mode {
					case "busy-reader", "busy-writer":
						flags := os.O_RDONLY
						if mode == "busy-writer" {
							flags = os.O_WRONLY
						}
						f, e := os.OpenFile(path, flags, 0)
						if e != nil {
							t.Fatal(e)
						}
						if mode == "busy-writer" {
							if _, e := f.WriteString("win"); e != nil {
								f.Close()
								t.Fatal(e)
							}
						}
						time.AfterFunc(120*time.Millisecond, func() { f.Close() })
						return io.ErrClosedPipe
					case "publication":
						if e := os.WriteFile(path, []byte("win"), 0600); !errors.Is(e, windows.ERROR_SHARING_VIOLATION) {
							t.Fatalf("publication allowed a writer: %v", e)
						}
						// Refusal must release the pins before rolling back.
						return io.ErrClosedPipe
					case "attribute":
						if e := os.Chmod(path, 0400); e != nil {
							t.Fatal(e)
						}
						t.Cleanup(func() { os.Chmod(path, 0600) })
						return io.ErrClosedPipe
					case "link":
						if e := os.Link(path, filepath.Join(dir, "twin")); e != nil {
							t.Fatal(e)
						}
						return io.ErrClosedPipe
					case "stream":
						if e := os.WriteFile(path+":extra", []byte("keep"), 0600); e != nil {
							t.Fatal(e)
						}
						return io.ErrClosedPipe
					case "directory":
						if e := os.Remove(path); e != nil {
							t.Fatal(e)
						}
						if e := os.Mkdir(path, 0700); e != nil {
							t.Fatal(e)
						}
						put(t, path, "sentinel", []byte("win"))
						return io.ErrClosedPipe
					case "deleted":
						if e := os.Remove(path); e != nil {
							t.Fatal(e)
						}
					case "renamed":
						put(t, dir, "tmp", []byte("win"))
						if e := os.Rename(filepath.Join(dir, "tmp"), path); e != nil {
							t.Fatal(e)
						}
					default:
						put(t, dir, target, []byte("win"))
					}
					if mode == "read-only" {
						if e := os.Chmod(path, 0400); e != nil {
							t.Fatal(e)
						}
					}
					if mode == "refused" {
						return io.ErrClosedPipe
					}
				}
				return op()
			})
			if mode == "read-only" {
				if e := os.Chmod(path, 0600); e != nil {
					t.Fatal(e)
				}
			}
			if err == nil || admits != raceAt {
				t.Fatal("accepted raced commit", err, admits)
			}
			if err := batch.Close(); err != nil {
				t.Fatal(err)
			}
			settled(t, tr)
			for _, f := range old {
				if f.Name == target {
					continue
				}
				check(t, tr, f.Name, "old")
			}
			if mode == "attribute" || mode == "link" || mode == "stream" || mode == "directory" {
				copies, e := filepath.Glob(filepath.Join(tr.base, "recovered", "*", target))
				if e != nil || len(copies) != 1 {
					t.Fatal("missing recovery copy", copies, e)
				}
				if b, e := os.ReadFile(copies[0]); e != nil || string(b) != "old" {
					t.Fatal("lost original", e)
				}
				if mode == "directory" {
					if b, e := os.ReadFile(filepath.Join(path, "sentinel")); e != nil || string(b) != "win" {
						t.Fatal("lost PC directory", e)
					}
					if _, e := tr.ObserveLive(proposed); e == nil {
						t.Fatal("accepted directory as an input")
					}
					return
				}
				if b, e := os.ReadFile(path); e != nil || string(b) != "new" {
					t.Fatal("lost installed path", e)
				}
				if mode == "attribute" {
					if st, e := os.Stat(path); e != nil || st.Mode().Perm()&0200 != 0 {
						t.Fatal("lost read-only bit", e)
					}
				} else {
					if _, e := tr.ObserveLive(proposed); e == nil {
						t.Fatal("accepted unsafe path")
					}
					other, want := path+":extra", "keep"
					if mode == "link" {
						other, want = filepath.Join(dir, "twin"), "new"
					}
					if b, e := os.ReadFile(other); e != nil || string(b) != want {
						t.Fatal("lost PC metadata", e)
					}
				}
				return
			}
			// The live diagnostic pass must retain the original ownership and
			// make the conflict discoverable, including a missing PC version.
			current, err := tr.ObserveLive(proposed)
			if err != nil {
				t.Fatal(err)
			}
			if current.owned.version(target) != view.owned.version(target) {
				t.Fatal("changed ownership")
			}
			if mode == "publication" || mode == "busy-reader" {
				check(t, tr, target, "old")
				return
			}
			if mode == "deleted" {
				if current.current.version(target).Present {
					t.Fatal("undid Windows deletion")
				}
			} else {
				check(t, tr, target, "win")
				r, _, err := tr.OpenRead(target, nil)
				if err != nil {
					t.Fatal(err)
				}
				got, err := io.ReadAll(r)
				r.Close()
				if err != nil || string(got) != "win" {
					t.Fatal("lost Windows version", err)
				}
			}
			var conflict *Conflict
			if err = settle(tr, next, nil, false, nil); !errors.As(err, &conflict) || conflict.Name != target {
				t.Fatal("missing review", err)
			}
			if err = settle(tr, next, []string{target}, mode == "created", nil); err != nil {
				t.Fatal("could not settle", err)
			}
			settled(t, tr)
			if mode != "retired" && mode != "late-retire" {
				check(t, tr, target, "new")
			}
			copies, err := filepath.Glob(filepath.Join(tr.base, "recovered", "*", target))
			if err != nil {
				t.Fatal(err)
			}
			if mode == "created" {
				if len(copies) != 0 {
					t.Fatal("unowned backup")
				}
			} else {
				if len(copies) != 1 {
					t.Fatal("missing preimage", copies)
				}
				if b, e := os.ReadFile(copies[0]); e != nil || string(b) != "old" {
					t.Fatal("lost preimage", e)
				}
			}
		})
	}
}

// Simulate a writer re-opening after the failed move, before the
// diagnostic read. A known change must not depend on a second open.
func TestLiveSyncRollbackReopenedWriter(t *testing.T) {
	tr, dir := workspace(t)
	root, err := tr.root()
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	c := change{Name: "a"}
	put(t, dir, c.Name, []byte("win"))
	writer, err := os.OpenFile(filepath.Join(dir, c.Name), os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	for _, cause := range []error{errStale, windows.STATUS_REPARSE_POINT_ENCOUNTERED, windows.STATUS_STOPPED_ON_SYMLINK} {
		if edited, err := c.edited(root, cause); !edited || err != nil {
			t.Fatalf("lost prior change %v: %v", cause, err)
		}
	}
	if edited, err := c.edited(root, windows.STATUS_ACCESS_DENIED); edited || !errors.Is(err, windows.STATUS_SHARING_VIOLATION) {
		t.Fatal("lost transient lock", edited, err)
	}
}

// Resume an apply journal written before this fix. Stop the first rollback
// on a later path and restart the Host before the second attempt.
func TestLiveSyncInterruptedRollback(t *testing.T) {
	for _, retire := range []bool{false, true} {
		t.Run(fmt.Sprintf("retire=%v", retire), func(t *testing.T) {
			for _, mode := range []string{"resume", "collision", "edited-archive", "replaced-archive", "missing-archive", "blocked-journal", "replaced-backup"} {
				t.Run(mode, func(t *testing.T) {
					tr, dir := workspace(t)
					must := func(err error) {
						t.Helper()
						if err != nil {
							t.Fatal(err)
						}
					}
					const a = "dir/a"
					old := []File{file(a, "old"), file("other", "old"), file("third", "old")}
					must(settle(tr, old, nil, false, nil))
					root, err := tr.root()
					must(err)
					defer root.Close()
					s, err := load(root)
					must(err)
					s.Phase = "apply"
					for _, f := range old {
						s.Pending = append(s.Pending, change{Name: f.Name, Before: s.Owned.version(f.Name), After: version{file(f.Name, "new").Digest, true}})
					}
					if retire {
						s.Pending[0].After = version{}
					}
					must(tr.prepare(s.Pending, map[string][]byte{a: []byte("new"), "other": []byte("new"), "third": []byte("new")}, nil))
					must(tr.save(s))
					must(apply(root, s.Pending))
					put(t, dir, a, []byte("win"))
					saved := filepath.Join(tr.base, s.Pending[0].recovered())
					original := filepath.Join(tr.base, s.Pending[0].backup())
					other := filepath.Join(tr.base, s.Pending[1].backup())
					if mode == "blocked-journal" {
						// Deny replacement of the ownership file during the
						// first undo, then retry with the same in-memory state.
						held, e := at(root, "ownership.json", read, false)
						must(e)
						e = tr.undo(root, s, 0)
						must(held.Close())
						if e == nil || s.Pending[0].Recover {
							t.Fatal("accepted unpublished recovery intent", e)
						}
						if got, e := os.ReadFile(original); e != nil || string(got) != "old" {
							t.Fatal("moved original before journal publication", e)
						}
						must(tr.undo(root, s, 0))
						disk, e := load(root)
						must(e)
						if !disk.Pending[0].Recover {
							t.Fatal("retry moved original without publishing recovery intent")
						}
					}
					if mode == "collision" {
						must(os.MkdirAll(filepath.Dir(saved), 0700))
						put(t, "", saved, []byte("foreign"))
					}
					if mode == "replaced-backup" {
						must(os.Rename(original, original+".keep"))
						put(t, "", original, []byte("old"))
					}
					must(os.Rename(other, other+".keep"))
					if _, err = tr.ObserveLive(old); !errors.Is(err, errPending) {
						t.Fatal("live reader bypassed apply fence", err)
					}
					if _, err = tr.Observe(old, true); err == nil {
						t.Fatal("ignored missing backup")
					}
					check(t, tr, a, "win")
					check(t, tr, "other", "new")
					check(t, tr, "third", "old")
					if mode == "collision" || mode == "replaced-backup" {
						if got, e := os.ReadFile(original); e != nil || string(got) != "old" {
							t.Fatal("moved unexpected backup", e)
						}
						if mode == "collision" {
							if got, e := os.ReadFile(saved); e != nil || string(got) != "foreign" {
								t.Fatal("overwrote unrelated data", e)
							}
						}
						return
					}
					if got, e := os.ReadFile(saved); e != nil || string(got) != "old" {
						t.Fatal("missing original", e)
					}
					must(os.Rename(other+".keep", other))
					put(t, dir, a, []byte("later"))
					switch mode {
					case "edited-archive":
						put(t, "", saved, []byte("bad"))
					case "replaced-archive":
						must(os.Rename(saved, saved+".keep"))
						put(t, "", saved, []byte("old"))
					case "missing-archive", "blocked-journal":
						must(os.Rename(saved, saved+".keep"))
					}
					reopened, err := Open(tr.base)
					must(err)
					v, err := reopened.Observe(old, true)
					check(t, reopened, a, "later")
					if mode != "resume" {
						if err == nil {
							t.Fatal("lost protection after archive substitution")
						}
						if _, err = reopened.Dir("."); !errors.Is(err, errPending) {
							t.Fatal("dropped recovery fence", err)
						}
						return
					}
					must(err)
					if v.current.version(a).Digest != file(a, "later").Digest || v.owned.version(a) != s.Owned.version(a) {
						t.Fatal("conflict lost")
					}
					settled(t, reopened)
					check(t, reopened, "other", "old")
				})
			}
		})
	}
}
