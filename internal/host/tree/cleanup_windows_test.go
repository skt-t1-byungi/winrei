package tree

import (
	"os"
	"path/filepath"
	"testing"
)

func apply(root *os.File, changes []change) error {
	return applyBatch(root, changes, func(op func() error) error { return op() })
}

func pendingChange(t *testing.T) (*Tree, *os.File, state) {
	t.Helper()
	tree, _ := workspace(t)
	syncFiles(t, tree, file("a", "old"))
	root, err := tree.root()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	s, err := load(root)
	if err != nil {
		t.Fatal(err)
	}
	s.Pending = []change{{Name: "a", Before: s.Owned.version("a"), After: version{file("a", "new").Digest, true}}}
	if err = tree.prepare(s.Pending, map[string][]byte{"a": []byte("new")}, nil); err != nil {
		t.Fatal(err)
	}
	if err = tree.save(s); err != nil {
		t.Fatal(err)
	}
	return tree, root, s
}

func TestJournalCleanupOwnership(t *testing.T) {
	for _, phase := range []string{"rollback", "commit"} {
		for _, event := range []string{"identity", "stream", "content"} {
			t.Run(phase+"/"+event, func(t *testing.T) {
				tree, root, s := pendingChange(t)
				c := s.Pending[0]
				name, want := c.incoming(), "new"
				if phase == "commit" {
					if err := apply(root, s.Pending); err != nil {
						t.Fatal(err)
					}
					name, want = c.backup(), "old"
				}
				switch event {
				case "identity":
					// Same bytes, completely different file.
					if err := os.Rename(filepath.Join(tree.base, name), filepath.Join(tree.base, "held")); err != nil {
						t.Fatal(err)
					}
					put(t, tree.base, name, []byte(want))
				case "stream":
					name += ":private"
					want = "keep"
					put(t, tree.base, name, []byte(want))
				case "content":
					want = "edited"
					put(t, tree.base, name, []byte(want))
				}
				if phase == "commit" {
					if tree.cleanupRetired(s.Pending) == nil {
						t.Fatal("unknown backup ignored")
					}
					check(t, tree, "a", "new")
				} else {
					if tree.rollback(root, s) == nil {
						t.Fatal("unknown staging ignored")
					}
					check(t, tree, "a", "old")
				}
				got, err := os.ReadFile(filepath.Join(tree.base, name))
				if err != nil || string(got) != want {
					t.Fatal("cleanup removed unknown bytes", err)
				}
			})
		}
	}
}

func TestLegacyJournalBlocksUnsafeRecovery(t *testing.T) {
	tree, root, s := pendingChange(t)
	if err := apply(root, s.Pending); err != nil {
		t.Fatal(err)
	}
	c := &s.Pending[0]
	c.BeforeID = 0
	if err := tree.save(s); err != nil {
		t.Fatal(err)
	}
	if err := tree.Sync(nil); err == nil {
		t.Fatal("accepted unverifiable legacy backup")
	}
	check(t, tree, "a", "new")
	if b, err := os.ReadFile(filepath.Join(tree.base, c.backup())); err != nil || string(b) != "old" {
		t.Fatal("lost legacy original", err)
	}
	if _, err := tree.Dir("."); err == nil {
		t.Fatal("missing fence")
	}
}
