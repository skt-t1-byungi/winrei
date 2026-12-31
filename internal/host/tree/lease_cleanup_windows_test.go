package tree

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Model a process exit between publishing individual incoming files. A
// volatile handle closes on exit. Only previously published stages remain.
func TestPartiallyPublishedStages(t *testing.T) {
	tr, _ := workspace(t)
	syncFiles(t, tr, file("a", "old"))
	a, b := file("a", "next"), file("b", "data")
	a.Data, b.Data = nil, nil
	batch, err := tr.StageLease([]File{a, b}, map[string]int64{"a": 4, "b": 4}, map[string]io.Reader{"a": strings.NewReader("next"), "b": strings.NewReader("data")})
	if err != nil {
		t.Fatal(err)
	}
	defer batch.Close()
	release, err := batch.PinReplacement()
	if err != nil {
		t.Fatal(err)
	}
	release()
	root, err := tr.root()
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	s, err := load(root)
	if err != nil {
		t.Fatal(err)
	}
	s.Phase = "incoming"
	s.Pending = []change{{Name: "a", Before: s.Owned.version("a"), After: version{a.Digest, true}}, {Name: "b", After: version{b.Digest, true}}}
	if err := tr.prepare(s.Pending, nil, batch.staged); err != nil {
		t.Fatal(err)
	}
	if err := tr.save(s); err != nil {
		t.Fatal(err)
	}
	if err := publishStages(s.Pending[:1]); err != nil {
		t.Fatal(err)
	}
	if err := s.Pending[1].pin.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := tr.Observe(nil, false); err == nil {
		t.Fatal("mutated during reservation")
	}
	if _, err := tr.Observe(nil, true); err != nil {
		t.Fatal(err)
	}
	for _, c := range s.Pending {
		if _, err := os.Stat(filepath.Join(tr.base, c.incoming())); !os.IsNotExist(err) {
			t.Fatal("retained private stage", err)
		}
	}
	check(t, tr, "a", "old")
	if _, err := tr.Read("b"); !os.IsNotExist(err) {
		t.Fatal("created live file", err)
	}
}

func TestResumeVerifiedCleanup(t *testing.T) {
	for _, phase := range []string{"incoming", "retired"} {
		for _, event := range []string{"pending", "already-clean", "identity", "stream", "content"} {
			t.Run(phase+"/"+event, func(t *testing.T) {
				tr, root, s := pendingChange(t)
				c := s.Pending[0]
				name, live, private := c.incoming(), "old", "new"
				if phase == "retired" {
					if err := apply(root, s.Pending); err != nil {
						t.Fatal(err)
					}
					s.Owned["a"] = c.After.Digest
					name, live, private = c.backup(), "new", "old"
				}
				s.Phase = phase
				if err := tr.save(s); err != nil {
					t.Fatal(err)
				}
				path := filepath.Join(tr.base, name)
				switch event {
				case "already-clean":
					if err := os.Remove(path); err != nil {
						t.Fatal(err)
					}
				case "identity":
					if err := os.Rename(path, path+".held"); err != nil {
						t.Fatal(err)
					}
					put(t, tr.base, name, []byte(private))
				case "stream":
					path += ":note"
					private = "preserve"
					put(t, tr.base, name+":note", []byte(private))
				case "content":
					private = "changed"
					put(t, tr.base, name, []byte(private))
				}
				_, err := tr.Observe(nil, true)
				check(t, tr, "a", live)
				if event == "pending" || event == "already-clean" {
					if err != nil {
						t.Fatal(err)
					}
					if _, err := os.Stat(path); !os.IsNotExist(err) {
						t.Fatal("retained backup", err)
					}
					if _, err := tr.Dir("."); err != nil {
						t.Fatal("still fenced", err)
					}
					return
				}
				if err == nil {
					t.Fatal("accepted substituted file")
				}
				if _, err := tr.Dir("."); err == nil {
					t.Fatal("dropped uncertain journal")
				}
				if b, err := os.ReadFile(path); err != nil || string(b) != private {
					t.Fatal("deleted unknown bytes", err)
				}
			})
		}
	}
}

func TestLostLeaveAfterOwnershipSave(t *testing.T) {
	tr, _ := workspace(t)
	syncFiles(t, tr, file("a", "old"))
	f := file("a", "next")
	f.Data = nil
	batch, err := tr.StageLease([]File{f}, map[string]int64{"a": 4}, map[string]io.Reader{"a": strings.NewReader("next")})
	if err != nil {
		t.Fatal(err)
	}
	defer batch.Close()
	view, err := tr.Observe([]File{f}, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := view.ReleaseReads(); err != nil {
		t.Fatal(err)
	}
	if _, err := batch.Match(view, nil, false); err != nil {
		t.Fatal(err)
	}
	replies := 0
	err = batch.ResolveAdmitted(func(op func() error) error {
		if err := op(); err != nil {
			t.Fatal(err)
		}
		replies++
		if replies == 2 {
			return io.ErrClosedPipe
		}
		return nil
	})
	if err == nil || replies != 2 {
		t.Fatal("missing failed acknowledgement", err)
	}
	check(t, tr, "a", "next")
	syncFiles(t, tr, file("a", "last"))
	check(t, tr, "a", "last")
}

func TestLiveSyncCleanupBoundaries(t *testing.T) {
	for _, phase := range []string{"", "incoming", "apply", "retired"} {
		t.Run(phase, func(t *testing.T) {
			tr, root, s := pendingChange(t)
			s.Phase = phase
			name, live, private := s.Pending[0].incoming(), "old", "new"
			if phase == "retired" {
				if err := apply(root, s.Pending); err != nil {
					t.Fatal(err)
				}
				s.Owned["a"] = s.Pending[0].After.Digest
				name, live, private = s.Pending[0].backup(), "new", "foreign"
				put(t, tr.base, name, []byte(private))
			}
			if err := tr.save(s); err != nil {
				t.Fatal(err)
			}
			if _, err := tr.ObserveLive(nil); err == nil {
				t.Fatal("unsafe live journal recovery")
			}
			check(t, tr, "a", live)
			if b, err := os.ReadFile(filepath.Join(tr.base, name)); err != nil || string(b) != private {
				t.Fatal("changed private file", err)
			}
			if _, err := tr.Dir("."); err == nil {
				t.Fatal("dropped pending journal")
			}
		})
	}
}
