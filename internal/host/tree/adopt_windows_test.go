package tree

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// settle commits files as a lease does. The user chose the version in files
// for every path in useMac. later runs between the review and the commit.
func settle(tr *Tree, files []File, useMac []string, adopt bool, later func()) (err error) {
	sizes := map[string]int64{}
	want := make([]File, len(files))
	for i, f := range files {
		sizes[f.Name], want[i] = int64(len(f.Data)), File{Name: f.Name, Digest: f.Digest}
	}
	view, err := tr.Observe(want, true)
	if err != nil {
		return err
	}
	streams := map[string]io.Reader{}
	for _, f := range files {
		if view.current.version(f.Name) != (version{f.Digest, true}) {
			streams[f.Name] = bytes.NewReader(f.Data)
		}
	}
	batch, err := tr.StageLease(want, sizes, streams)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, batch.Close()) }()
	approved, err := batch.Match(view, useMac, adopt)
	if err != nil {
		return err
	}
	if later != nil {
		later()
	}
	if err = batch.Resolve(approved...); err != nil {
		return err
	}
	release, err := tr.Pin(want, sizes)
	if err == nil {
		release()
	}
	return err
}

// settled checks that no transaction or private copy is left behind.
func settled(t *testing.T, tr *Tree) {
	t.Helper()
	if _, err := tr.Dir("."); err != nil {
		t.Fatal("left a pending update", err)
	}
	for _, pattern := range []string{"*.new", "*.old"} {
		if left, err := filepath.Glob(filepath.Join(tr.base, pattern)); err != nil || len(left) != 0 {
			t.Fatal("left private copies", left, err)
		}
	}
}

func stat(t *testing.T, path string) os.FileInfo {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	return info
}

func TestAdoptReplacesOnlyTheChosenFile(t *testing.T) {
	tr, dir := workspace(t)
	for _, name := range []string{"a", "b", "other"} {
		put(t, dir, name, []byte("pc "+name))
	}
	mac := []File{file("a", "mac a"), file("b", "mac b")}
	for _, refused := range []struct {
		useMac []string
		adopt  bool
	}{
		{nil, true}, {[]string{"a"}, true}, {[]string{"a", "b"}, false}, {[]string{"a", "b", "other"}, true},
	} {
		if err := settle(tr, mac, refused.useMac, refused.adopt, nil); err == nil {
			t.Fatal("replaced without a choice for each file", refused)
		}
		for _, name := range []string{"a", "b", "other"} {
			check(t, tr, name, "pc "+name)
		}
		settled(t, tr)
	}
	if err := settle(tr, mac, []string{"a", "b"}, true, nil); err != nil {
		t.Fatal(err)
	}
	check(t, tr, "a", "mac a")
	check(t, tr, "b", "mac b")
	settled(t, tr)
	// Both now belong to WinRei. The third file still does not.
	if err := settle(tr, nil, nil, false, nil); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a", "b"} {
		if _, err := tr.Read(name); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("not adopted", name, err)
		}
	}
	check(t, tr, "other", "pc other")
}

// The Mac took the PC version, so both sides are equal. Nothing is written.
func TestKeepingThePCVersion(t *testing.T) {
	for _, sent := range []bool{false, true} {
		tr, dir := workspace(t)
		if sent {
			if err := settle(tr, []File{file("a", "old")}, nil, false, nil); err != nil {
				t.Fatal(err)
			}
		}
		path := filepath.Join(dir, "a")
		put(t, dir, "a", []byte("pc"))
		if err := os.Chmod(path, 0400); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(path, 0600)
		before := stat(t, path)
		files := []File{file("a", "pc")}
		if settle(tr, files, nil, true, nil) == nil || !sent && settle(tr, files, []string{"a"}, false, nil) == nil {
			t.Fatal("accepted without a choice", sent)
		}
		// Only a file that was never sent needs the capability.
		if err := settle(tr, files, []string{"a"}, !sent, nil); err != nil {
			t.Fatal(sent, err)
		}
		if after := stat(t, path); !os.SameFile(before, after) || !after.ModTime().Equal(before.ModTime()) {
			t.Fatal("rewrote the file that stays", sent)
		}
		if err := settle(tr, files, nil, false, nil); err != nil {
			t.Fatal("next run still conflicts", sent, err)
		}
		settled(t, tr)
	}
}

func TestAdoptRefusesUnsafeFiles(t *testing.T) {
	open := func(access, share uint32) func(*testing.T, string) {
		return func(t *testing.T, path string) {
			h, err := windows.CreateFile(windows.StringToUTF16Ptr(path), access, share, nil, windows.OPEN_EXISTING, 0, 0)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { windows.CloseHandle(h) })
		}
	}
	const all = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE
	for name, tc := range map[string]struct {
		event func(*testing.T, string)
		want  string
		late  bool // an ordinary choice if it happens before the review
	}{
		"edited":  {func(t *testing.T, path string) { put(t, "", path, []byte("newer")) }, "newer", true},
		"deleted": {func(t *testing.T, path string) { os.Remove(path) }, "", true},
		"read-only": {func(t *testing.T, path string) {
			if err := os.Chmod(path, 0400); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.Chmod(path, 0600) })
		}, "pc", false},
		"open for writing":    {open(windows.GENERIC_WRITE, all), "pc", false},
		"open without delete": {open(windows.GENERIC_READ, windows.FILE_SHARE_READ), "pc", false},
		"alternate stream":    {func(t *testing.T, path string) { put(t, "", path+":note", []byte("keep")) }, "pc", false},
		"hard link": {func(t *testing.T, path string) {
			if err := os.Link(path, filepath.Join(t.TempDir(), "second")); err != nil {
				t.Fatal(err)
			}
		}, "pc", false},
		"other case": {func(t *testing.T, path string) {
			if err := os.Rename(path, filepath.Join(filepath.Dir(path), "TARGET")); err != nil {
				t.Fatal(err)
			}
		}, "pc", false},
		"junction": {func(t *testing.T, path string) {
			elsewhere := filepath.Join(t.TempDir(), "elsewhere")
			if err := os.Rename(filepath.Dir(path), elsewhere); err != nil {
				t.Fatal(err)
			}
			if out, err := exec.Command("cmd.exe", "/d", "/c", "mklink", "/J", filepath.Dir(path), elsewhere).CombinedOutput(); err != nil {
				t.Fatal(string(out), err)
			}
		}, "pc", false},
	} {
		for _, late := range []bool{false, true} {
			if tc.late && !late {
				continue
			}
			t.Run(name, func(t *testing.T) {
				tr, dir := workspace(t)
				// The first file is replaced before the refusal and must come back.
				syncFiles(t, tr, file("a", "old"))
				if err := os.Mkdir(filepath.Join(dir, "sub"), 0700); err != nil {
					t.Fatal(err)
				}
				path := filepath.Join(dir, "sub", "target")
				put(t, "", path, []byte("pc"))
				event := func() { tc.event(t, path) }
				if !late {
					event()
					event = nil
				}
				if settle(tr, []File{file("a", "new"), file("sub/target", "mac")}, []string{"sub/target"}, true, event) == nil {
					t.Fatal("replaced", late)
				}
				check(t, tr, "a", "old")
				f, err := windows.Open(path, windows.O_RDONLY, 0)
				if tc.want == "" {
					if err == nil {
						t.Fatal("came back")
					}
				} else if err != nil {
					t.Fatal("lost the PC version", err)
				} else {
					b := make([]byte, 16)
					n, err := windows.Read(f, b)
					windows.CloseHandle(f)
					if err != nil || string(b[:n]) != tc.want {
						t.Fatalf("changed the PC version: %q %v", b[:n], err)
					}
				}
				settled(t, tr)
			})
		}
	}
}

// A Host that ends in the middle gives a file that it did not own back, or
// keeps the replacement once that is committed. It never leaves a mixture.
func TestInterruptedAdoption(t *testing.T) {
	for step, want := range map[string]string{"staged": "pc", "moved away": "pc", "replaced": "pc", "committed": "mac"} {
		t.Run(step, func(t *testing.T) {
			tr, dir := workspace(t)
			put(t, dir, "a", []byte("pc"))
			before := stat(t, filepath.Join(dir, "a"))
			root, err := tr.root()
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			s := state{Owned: inventory{}, Phase: "apply", Pending: []change{{Name: "a", Before: version{file("a", "pc").Digest, true}, After: version{file("a", "mac").Digest, true}}}}
			if err := tr.prepare(s.Pending, map[string][]byte{"a": []byte("mac")}, nil); err != nil {
				t.Fatal(err)
			}
			c := s.Pending[0]
			switch step {
			case "moved away":
				err = relocate(root, workPath("a"), c.backup(), c.Before.Digest, c.BeforeID)
			case "replaced", "committed":
				err = apply(root, s.Pending)
			}
			if err != nil {
				t.Fatal(err)
			}
			if step == "committed" {
				s.Owned, s.Phase = inventory{"a": c.After.Digest}, "retired"
			}
			if err := tr.save(s); err != nil {
				t.Fatal(err)
			}
			next, err := Open(tr.base)
			if err != nil {
				t.Fatal(err)
			}
			view, err := next.Observe([]File{{Name: "a", Digest: c.After.Digest}}, true)
			if err != nil {
				t.Fatal(err)
			}
			check(t, next, "a", want)
			if owned := view.owned.version("a").Present; owned != (want == "mac") {
				t.Fatal("wrong owner", owned)
			}
			if want == "pc" && !os.SameFile(before, stat(t, filepath.Join(dir, "a"))) {
				t.Fatal("another file came back")
			}
			settled(t, next)
		})
	}
}
