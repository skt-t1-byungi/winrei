//go:build unix

package client

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/contract"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"github.com/skt-t1-byungi/winrei/internal/workspace/workspacetest"
)

type tree map[string]string

func files(t *testing.T, dir string) tree {
	t.Helper()
	found := tree{}
	err := filepath.WalkDir(dir, func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, name)
		if !d.Type().IsRegular() {
			found[rel] = d.Type().String()
			return nil
		}
		b, err := os.ReadFile(name)
		found[rel] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func remove(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.Remove(filepath.Join(dir, name)); err != nil {
		t.Fatal(err)
	}
}

// everyConflict prepares one file per kind of conflict. Each version that a
// side holds is a text of its own.
func everyConflict(t *testing.T) (c Client, pc string, r activity.Entry) {
	c, pc = reviewPair(t)
	for _, name := range []string{"both.txt", "pc 삭제.txt", "src/mac gone.txt"} {
		workspacetest.Write(t, c.Root, name, "base "+name)
	}
	syncFiles(t, c)
	workspacetest.Write(t, pc, "a", "a on the PC")
	workspacetest.Write(t, c.Root, "both.txt", "both on the Mac")
	workspacetest.Write(t, pc, "both.txt", "both on the PC\x00")
	remove(t, pc, "pc 삭제.txt")
	workspacetest.Write(t, c.Root, "pc 삭제.txt", "edited on the Mac")
	remove(t, c.Root, "src/mac gone.txt")
	remove(t, c.Root, "src")
	workspacetest.Write(t, pc, "src/mac gone.txt", "edited on the PC")
	workspacetest.Write(t, c.Root, "unsent/new.txt", "new on the Mac")
	workspacetest.Write(t, pc, "unsent/new.txt", "new on the PC")
	workspacetest.Write(t, c.Root, "unsent/same.txt", "same")
	workspacetest.Write(t, pc, "unsent/same.txt", "same")
	// Neither side of these is a matter of choice.
	workspacetest.Write(t, c.Root, "b", "Mac edit, not sent yet")
	workspacetest.Write(t, c.Root, "other", "same edit")
	workspacetest.Write(t, pc, "other", "same edit")
	workspacetest.Write(t, pc, "build.log", "made on the PC")
	r = findConflicts(t, c, 6)
	var changes []workspace.Change
	for _, f := range r.Conflicts {
		changes = append(changes, f.Change())
	}
	if want := []workspace.Change{workspace.ChangedPC, workspace.ChangedBoth, workspace.DeletedPC, workspace.DeletedMac, workspace.Unsent, workspace.Unsent}; !slices.Equal(changes, want) {
		t.Fatal(changes)
	}
	return c, pc, r
}

// settled gives the files on both sides and the replaced ones for a choice.
func settled(mac, pc tree, conflicts []workspace.Conflict, sides []Side) (macAfter, pcAfter, trash tree) {
	macAfter, pcAfter, trash = maps.Clone(mac), maps.Clone(pc), tree{}
	for i, f := range conflicts {
		from, to, lost := mac, pcAfter, "PC/"
		if sides[i] == KeepPC {
			from, to, lost = pc, macAfter, "Mac/"
		}
		was, had := to[f.Path]
		next, stays := from[f.Path]
		if had && !(stays && was == next) {
			trash[lost+f.Path] = was
		}
		delete(to, f.Path)
		if stays {
			to[f.Path] = next
		}
	}
	return macAfter, pcAfter, trash
}

func receipt(t *testing.T, id string) activity.Entry {
	t.Helper()
	list, err := activity.Recent()
	i := slices.IndexFunc(list, func(e activity.Entry) bool { return e.RequestID == id })
	if err != nil || i < 0 {
		t.Fatal(list, err)
	}
	return list[i]
}

func TestSettleEveryCombination(t *testing.T) {
	const n = 6
	for _, bits := range []int{0b000000, 0b111111, 0b010101, 0b101010, 0b001110} {
		sides := make([]Side, n)
		for i := range sides {
			sides[i] = KeepMac
			if bits>>i&1 == 1 {
				sides[i] = KeepPC
			}
		}
		t.Run(fmt.Sprintf("%06b", bits), func(t *testing.T) {
			c, pc, r := everyConflict(t)
			h := c.Registry.(*reviewHost)
			mac, windows, trash := settled(files(t, c.Root), files(t, pc), r.Conflicts, sides)
			if err := c.Settle(t.Context(), r.RequestID, sides); err != nil {
				t.Fatal(err)
			}
			if got := files(t, c.Root); !maps.Equal(got, mac) {
				t.Fatalf("Mac\n%q\nwant\n%q", got, mac)
			}
			if got := files(t, pc); !maps.Equal(got, windows) {
				t.Fatalf("PC\n%q\nwant\n%q", got, windows)
			}
			e := receipt(t, r.RequestID)
			folders, err := os.ReadDir(h.bin)
			if err != nil || len(folders) != 1 {
				t.Fatal("not one folder", folders, err)
			}
			folder := filepath.Join(h.bin, folders[0].Name())
			if got := files(t, folder); !maps.Equal(got, trash) || e.Trash != folder {
				t.Fatalf("Trash %s\n%q\nwant\n%q", e.Trash, got, trash)
			}
			var usedPC []string
			for i, f := range r.Conflicts {
				if sides[i] == KeepPC {
					usedPC = append(usedPC, f.Path)
				}
			}
			if e.State != "resolved" || len(e.Resolved) != n || !slices.Equal(e.UsedPC, usedPC) {
				t.Fatal(e)
			}
			if err := c.Settle(t.Context(), r.RequestID, sides); !errors.Is(err, ErrConflictChanged) {
				t.Fatal("applied twice", err)
			}
			// The next run has no question and changes only what it always would.
			syncFiles(t, c)
			windows["b"] = "Mac edit, not sent yet"
			if got := files(t, c.Root); !maps.Equal(got, mac) {
				t.Fatalf("next run changed the Mac: %q", got)
			}
			if got := files(t, pc); !maps.Equal(got, windows) {
				t.Fatalf("next run\n%q\nwant\n%q", got, windows)
			}
		})
	}
}

func TestSettleKeepsPermissions(t *testing.T) {
	c, pc := reviewPair(t)
	for name, mode := range map[string]os.FileMode{"a": 0750, "b": 0440} {
		if err := os.Chmod(filepath.Join(c.Root, name), mode); err != nil {
			t.Fatal(err)
		}
		workspacetest.Write(t, pc, name, "PC")
	}
	check := func() {
		t.Helper()
		for name, mode := range map[string]os.FileMode{"a": 0750, "b": 0440} {
			if info, err := os.Stat(filepath.Join(c.Root, name)); err != nil || info.Mode() != mode {
				t.Fatal(name, info.Mode(), err)
			}
		}
	}
	id := findConflicts(t, c, 2).RequestID
	h := c.Registry.(*reviewHost)
	h.event = func(op string) {
		if op == "commit" {
			check()
			workspacetest.Check(t, c.Root, "b", "PC")
			workspacetest.Write(t, pc, "b", "edited again")
		}
	}
	if err := c.Settle(t.Context(), id, []Side{KeepPC, KeepPC}); err != ErrConflictChanged {
		t.Fatal(err)
	}
	check() // also after undoing
	workspacetest.Check(t, c.Root, "a", "initial")
	workspacetest.Check(t, c.Root, "b", "initial")
}

// Nothing disappears, so there is nothing to put into the Trash.
func TestSettleWithoutLoss(t *testing.T) {
	c, pc := reviewPair(t)
	workspacetest.Write(t, c.Root, "same", "same")
	workspacetest.Write(t, pc, "same", "same")
	remove(t, pc, "a")
	workspacetest.Write(t, c.Root, "b", "Mac")
	workspacetest.Write(t, pc, "b", "PC")
	remove(t, c.Root, "b")
	c.Trash = nil
	r := findConflicts(t, c, 3)
	if err := c.Settle(t.Context(), r.RequestID, []Side{KeepMac, KeepPC, KeepPC}); err != nil {
		t.Fatal(err)
	}
	workspacetest.Check(t, pc, "a", "initial")
	workspacetest.Check(t, c.Root, "b", "PC")
	if e := receipt(t, r.RequestID); e.Trash != "" || e.State != "resolved" {
		t.Fatal(e)
	}
	syncFiles(t, c)
}

func TestSettleOtherReceipts(t *testing.T) {
	c, pc := reviewPair(t)
	workspacetest.Write(t, pc, "a", "PC")
	first := findConflicts(t, c, 1)
	workspacetest.Write(t, pc, "b", "PC")
	second, err := c.Run(t.Context(), Options{Program: "test", Dir: "."})
	if err == nil {
		t.Fatal("no conflict")
	}
	// The first receipt no longer covers every file.
	err = c.Settle(t.Context(), first.RequestID, []Side{KeepMac})
	if !errors.Is(err, ErrReviewIncomplete) || !errors.Is(err, ErrConflictChanged) {
		t.Fatal(err)
	}
	workspacetest.Check(t, pc, "a", "PC")
	if err := c.Settle(t.Context(), second.RequestID, []Side{KeepPC, KeepMac}); err != nil {
		t.Fatal(err)
	}
	e, trash := receipt(t, first.RequestID), receipt(t, second.RequestID).Trash
	if e.State != "resolved" || !slices.Equal(e.UsedPC, []string{"a"}) || trash == "" || e.Trash != trash {
		t.Fatal("the same decision is still open elsewhere", e)
	}
}

// refused requires that both sides and the Trash are as before.
func refused(t *testing.T, c Client, pc, id string, sides ...Side) error {
	t.Helper()
	mac, windows, trash, before := files(t, c.Root), files(t, pc), files(t, c.Registry.(*reviewHost).bin), receipt(t, id)
	err := c.Settle(t.Context(), id, sides)
	if err == nil {
		t.Fatal("accepted")
	}
	if got := files(t, c.Root); !maps.Equal(got, mac) {
		t.Fatalf("Mac changed: %q %v", got, err)
	}
	if got := files(t, pc); !maps.Equal(got, windows) {
		t.Fatalf("PC changed: %q %v", got, err)
	}
	if got := files(t, c.Registry.(*reviewHost).bin); !maps.Equal(got, trash) {
		t.Fatalf("useless copies in the Trash: %q %v", got, err)
	}
	if e := receipt(t, id); e.State != before.State || e.Trash != before.Trash || len(e.Resolved) != len(before.Resolved) {
		t.Fatal("receipt changed", e)
	}
	return err
}

func TestSettleRefusals(t *testing.T) {
	t.Run("choices", func(t *testing.T) {
		c, pc := reviewPair(t)
		workspacetest.Write(t, pc, "a", "PC")
		workspacetest.Write(t, pc, "b", "PC")
		id := findConflicts(t, c, 2).RequestID
		c.Registry.(*reviewHost).event = func(op string) { t.Fatal("asked the PC", op) }
		for _, sides := range [][]Side{nil, {KeepMac}, {KeepMac, ""}, {"", KeepPC}, {KeepMac, "Mac"}, {KeepPC, KeepPC, KeepPC}} {
			if err := refused(t, c, pc, id, sides...); err != ErrScope {
				t.Fatal(sides, err)
			}
		}
		if err := c.Settle(t.Context(), "another", []Side{KeepMac, KeepMac}); err != ErrScope {
			t.Fatal(err)
		}
	})
	t.Run("changed", func(t *testing.T) {
		for _, side := range []Side{KeepMac, KeepPC} {
			for _, at := range []string{"before", "stage", "read", "trash"} {
				for _, where := range []string{"Mac", "PC", "both"} {
					if at == "stage" && side == KeepPC {
						continue
					}
					t.Run(string(side)+" "+at+" "+where, func(t *testing.T) {
						c, pc := reviewPair(t)
						h := c.Registry.(*reviewHost)
						workspacetest.Write(t, pc, "a", "PC")
						id := findConflicts(t, c, 1).RequestID
						edit := func(op string) {
							if op != at {
								return
							}
							if where != "PC" {
								workspacetest.Write(t, c.Root, "a", "newer on the Mac")
							}
							if where != "Mac" {
								workspacetest.Write(t, pc, "a", "newer on the PC")
							}
						}
						h.event = edit
						h.trash = func(string) error { edit("trash"); return nil }
						edit("before")
						if err := c.Settle(t.Context(), id, []Side{side}); err == nil {
							t.Fatal("replaced a newer version")
						} else if (where == "Mac" || at == "before") && !errors.Is(err, ErrConflictChanged) {
							t.Fatal(err)
						}
						if where != "PC" {
							workspacetest.Check(t, c.Root, "a", "newer on the Mac")
						}
						if where != "Mac" {
							workspacetest.Check(t, pc, "a", "newer on the PC")
						}
					})
				}
			}
		}
	})
	t.Run("folder and file", func(t *testing.T) {
		c, pc := reviewPair(t)
		workspacetest.Write(t, c.Root, "dir/x", "initial")
		syncFiles(t, c)
		workspacetest.Write(t, pc, "a", "PC")
		workspacetest.Write(t, pc, "dir/x", "PC")
		remove(t, c.Root, "dir/x")
		id := findConflicts(t, c, 2).RequestID
		remove(t, c.Root, "dir")
		workspacetest.Write(t, c.Root, "dir", "now a file")
		if err := refused(t, c, pc, id, KeepMac, KeepPC); !errors.Is(err, ErrConflictChanged) {
			t.Fatal(err)
		}
		remove(t, c.Root, "dir")
		remove(t, c.Root, "a")
		workspacetest.Write(t, c.Root, "a/file", "now a folder")
		for _, side := range []Side{KeepMac, KeepPC} {
			if err := refused(t, c, pc, id, side, KeepPC); !errors.Is(err, ErrConflictChanged) {
				t.Fatal(err)
			}
		}
	})
	t.Run("old Host", func(t *testing.T) {
		c, pc := reviewPair(t)
		c.Registry.(*reviewHost).old = true
		workspacetest.Write(t, pc, "a", "PC")
		id := findConflicts(t, c, 1).RequestID
		if err := c.Settle(t.Context(), id, []Side{KeepPC}); err != nil {
			t.Fatal("needs no new capability", err)
		}
		workspacetest.Write(t, pc, "b", "PC")
		workspacetest.Write(t, pc, "new", "PC")
		workspacetest.Write(t, c.Root, "new", "Mac")
		o, _ := c.Run(t.Context(), Options{Program: "test", Dir: "."})
		for _, side := range []Side{KeepMac, KeepPC} {
			if err := refused(t, c, pc, o.RequestID, KeepMac, side); !errors.Is(err, ErrNoAdopt) {
				t.Fatal(err)
			}
		}
	})
	t.Run("Trash", func(t *testing.T) {
		for _, side := range []Side{KeepMac, KeepPC} {
			c, pc := reviewPair(t)
			h := c.Registry.(*reviewHost)
			workspacetest.Write(t, pc, "a", "PC")
			id := findConflicts(t, c, 1).RequestID
			h.event = func(op string) {
				if op == "commit" {
					t.Fatal("went on without the Trash")
				}
			}
			full := errors.New("disk full")
			h.trash = func(string) error { return full }
			if err := refused(t, c, pc, id, side); !errors.Is(err, ErrTrash) || !errors.Is(err, full) {
				t.Fatal(err)
			}
			c.Trash = nil
			if err := refused(t, c, pc, id, side); !errors.Is(err, ErrTrash) {
				t.Fatal(err)
			}
		}
	})
}

// The PC version must be one that a later run would send back.
func TestSettleRefusesWhatIsNeverSent(t *testing.T) {
	const secret = "password" + "=synthetic"
	for _, tc := range []struct {
		name, path, pc, reason string
		mac                    func(*testing.T, Client)
		allow                  bool
	}{
		{name: "sensitive content", path: "a", pc: secret, reason: "sensitive input"},
		{name: "private key", path: "a", pc: "-----BEGIN " + "PRIVATE KEY-----", reason: "authentication material", allow: true},
		{name: "allowed", path: "a", pc: secret, allow: true},
		{name: "excluded file", path: "a", pc: "PC", reason: "explicit exclusion", mac: func(t *testing.T, c Client) {
			workspacetest.Write(t, c.Root, "winrei.yaml", "exclude: [a]\n")
		}},
		{name: "excluded path", path: "a", pc: "PC", reason: "explicit exclusion", mac: func(t *testing.T, c Client) {
			workspacetest.Write(t, c.Root, "winrei.yaml", "exclude: [a]\n")
			remove(t, c.Root, "a")
		}},
		{name: "link", path: "dir/x", pc: "PC", reason: "explicit exclusion", mac: func(t *testing.T, c Client) {
			link(t, c.Root, "x")
		}},
		{name: "link without the file", path: "dir/x", pc: "PC", reason: "changed", mac: func(t *testing.T, c Client) {
			link(t, c.Root, "y")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, pc := reviewPair(t)
			workspacetest.Write(t, c.Root, "dir/x", "initial")
			syncFiles(t, c)
			if tc.mac != nil {
				tc.mac(t, c)
			}
			workspacetest.Write(t, pc, tc.path, tc.pc)
			if tc.allow {
				workspacetest.Write(t, c.Root, tc.path, "Mac_"+secret)
				if err := c.Permission(t.Context(), tc.path, true); err != nil {
					t.Fatal(err)
				}
			}
			r := findConflicts(t, c, 1)
			if tc.reason == "" {
				if err := c.Settle(t.Context(), r.RequestID, []Side{KeepPC}); err != nil {
					t.Fatal(err)
				}
				workspacetest.Check(t, c.Root, tc.path, tc.pc)
				syncFiles(t, c)
				return
			}
			err := refused(t, c, pc, r.RequestID, KeepPC)
			if tc.reason == "changed" {
				if err != ErrConflictChanged {
					t.Fatal(err)
				}
			} else if refusal, ok := errors.AsType[Refused](err); !ok || refusal.Path != tc.path || refusal.Reason != tc.reason || strings.Contains(err.Error(), "synthetic") {
				t.Fatal(err)
			}
			// The other side can always be chosen.
			if err := c.Settle(t.Context(), r.RequestID, []Side{KeepMac}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// A file that one run was allowed to send can be settled for that run, and
// nothing else becomes allowed.
func TestSettleWhatWasAllowedOnce(t *testing.T) {
	const secret = "password" + "=synthetic"
	for _, side := range []Side{KeepMac, KeepPC} {
		c, pc := reviewPair(t)
		workspacetest.Write(t, c.Root, ".env", "MAC_"+secret)
		workspacetest.Write(t, pc, ".env", "PC_"+secret)
		run := Options{Program: "test", Dir: ".", Allow: []string{".env"}}
		if _, err := c.Run(t.Context(), run); err == nil {
			t.Fatal("no conflict")
		}
		list, err := activity.Recent()
		if err != nil || len(list) != 1 || !slices.Equal(list[0].Once, run.Allow) {
			t.Fatal(list, err)
		}
		if _, err := c.Review(t.Context(), list[0].RequestID, 0); err != nil {
			t.Fatal(err)
		}
		if err := c.Settle(t.Context(), list[0].RequestID, []Side{side}); err != nil {
			t.Fatal(side, err)
		}
		want := map[Side]string{KeepMac: "MAC_", KeepPC: "PC_"}[side] + secret
		workspacetest.Check(t, c.Root, ".env", want)
		workspacetest.Check(t, pc, ".env", want)
		opts, _, err := c.scope()
		if err != nil {
			t.Fatal(err)
		}
		if grants, err := workspace.Remembered(t.Context(), opts); err != nil || len(grants) != 0 {
			t.Fatal(grants, err)
		}
	}
}

func link(t *testing.T, root, file string) {
	workspacetest.Write(t, root, "winrei.yaml", "exclude: [dir, elsewhere]\n")
	remove(t, root, "dir/x")
	remove(t, root, "dir")
	workspacetest.Write(t, root, "elsewhere/"+file, "another file")
	if err := os.Symlink("elsewhere", filepath.Join(root, "dir")); err != nil {
		t.Fatal(err)
	}
}

func TestSettleUndo(t *testing.T) {
	prepare := func(t *testing.T) (c Client, h *reviewHost, pc string, r activity.Entry, sides []Side) {
		c, pc, r = everyConflict(t)
		return c, c.Registry.(*reviewHost), pc, r, []Side{KeepPC, KeepPC, KeepPC, KeepPC, KeepMac, KeepPC}
	}
	same := func(t *testing.T, name, dir string, want tree) {
		t.Helper()
		if got := files(t, dir); !maps.Equal(got, want) {
			t.Fatalf("%s\n%q\nwant\n%q", name, got, want)
		}
	}
	t.Run("PC refuses", func(t *testing.T) {
		c, h, pc, r, sides := prepare(t)
		mac, windows := files(t, c.Root), files(t, pc)
		h.event = func(op string) {
			if op == "commit" {
				h.refuse = true
			}
		}
		err := c.Settle(t.Context(), r.RequestID, sides)
		if !errors.Is(err, ErrNotApplied) || !errors.Is(err, sshwire.Fault("conflict")) {
			t.Fatal(err)
		}
		same(t, "Mac", c.Root, mac)
		same(t, "PC", pc, windows)
		if e := receipt(t, r.RequestID); e.State != "conflict" || e.Trash == "" {
			t.Fatal(e)
		}
		h.event, h.refuse = nil, false
		if err := c.Settle(t.Context(), r.RequestID, sides); err != nil {
			t.Fatal("cannot try again", err)
		}
	})
	t.Run("answer lost", func(t *testing.T) {
		for _, lost := range []error{sshwire.ErrConnection, sshwire.Fault("paused"), sshwire.Fault("unavailable")} {
			c, h, pc, r, sides := prepare(t)
			mac, windows, _ := settled(files(t, c.Root), files(t, pc), r.Conflicts, sides)
			h.reply = func(op string) error {
				if op == "commit" {
					return lost
				}
				return nil
			}
			if err := c.Settle(t.Context(), r.RequestID, sides); err != nil {
				t.Fatal("applied, but reported", err)
			}
			same(t, "Mac", c.Root, mac)
			same(t, "PC", pc, windows)
			if e := receipt(t, r.RequestID); e.State != "resolved" {
				t.Fatal(e)
			}
		}
	})
	t.Run("release lost", func(t *testing.T) {
		c, h, _, r, sides := prepare(t)
		h.release = sshwire.ErrConnection
		if err := c.Settle(t.Context(), r.RequestID, sides); err != nil {
			t.Fatal(err)
		}
	})
	for _, applied := range []bool{false, true} {
		t.Run(fmt.Sprint("PC gone, applied ", applied), func(t *testing.T) {
			c, h, pc, r, sides := prepare(t)
			macBefore, pcBefore := files(t, c.Root), files(t, pc)
			mac, windows, trash := settled(macBefore, pcBefore, r.Conflicts, sides)
			gone := false
			c.Host = &remote{open: func(ctx context.Context, k contract.Key, caps []string) (channel, error) {
				if gone {
					return nil, devices.ErrOffline
				}
				conn, err := h.open(ctx, k, caps)
				return vanishing{conn, applied, &gone}, err
			}}
			synctest.Test(t, func(t *testing.T) {
				if err := c.Settle(t.Context(), r.RequestID, sides); !errors.Is(err, ErrUnconfirmed) {
					t.Fatal(err)
				}
			})
			same(t, "Mac", c.Root, mac)
			if !applied {
				windows = pcBefore
			}
			same(t, "PC", pc, windows)
			if e := receipt(t, r.RequestID); e.State != "conflict" || !maps.Equal(files(t, e.Trash), trash) {
				t.Fatal("where are the files?", e)
			}
		})
	}
	t.Run("record unclear", func(t *testing.T) {
		c, h, pc, r, sides := prepare(t)
		mac, _, _ := settled(files(t, c.Root), files(t, pc), r.Conflicts, sides)
		h.reply = func(op string) error {
			if op == "commit" {
				workspacetest.Write(t, pc, "a", "edited right after")
				return sshwire.ErrConnection
			}
			return nil
		}
		if err := c.Settle(t.Context(), r.RequestID, sides); !errors.Is(err, ErrUnconfirmed) {
			t.Fatal(err)
		}
		same(t, "Mac", c.Root, mac)
		workspacetest.Check(t, pc, "a", "edited right after")
	})
	t.Run("edited on the Mac meanwhile", func(t *testing.T) {
		c, h, _, r, sides := prepare(t)
		mac := files(t, c.Root)
		h.event = func(op string) {
			if op == "commit" {
				workspacetest.Write(t, c.Root, "both.txt", "edited meanwhile")
				workspacetest.Write(t, c.Root, "pc 삭제.txt", "created meanwhile")
				h.refuse = true
			}
		}
		err := c.Settle(t.Context(), r.RequestID, sides)
		left, ok := errors.AsType[NotRestored](err)
		if !ok || !slices.Equal(left.Paths, []string{"both.txt", "pc 삭제.txt"}) || !errors.Is(err, ErrNotApplied) {
			t.Fatal(err)
		}
		mac["both.txt"], mac["pc 삭제.txt"] = "edited meanwhile", "created meanwhile"
		same(t, "Mac", c.Root, mac)
		if trash := files(t, receipt(t, r.RequestID).Trash); trash["Mac/both.txt"] != "both on the Mac" || trash["Mac/pc 삭제.txt"] != "edited on the Mac" {
			t.Fatal(trash)
		}
	})
	t.Run("saved on the Mac during the undo", func(t *testing.T) {
		c, h, _, r, sides := prepare(t)
		saved := make(chan error, 1)
		h.event = func(op string) {
			if op != "commit" {
				return
			}
			h.refuse = true
			go func() { // a program that reacts to a new file, first the copy of this one
				for t.Context().Err() == nil {
					list, err := os.ReadDir(c.Root)
					if err != nil || slices.ContainsFunc(list, func(e os.DirEntry) bool { return strings.HasPrefix(e.Name(), ".winrei-") }) {
						saved <- errors.Join(err, os.WriteFile(filepath.Join(c.Root, "pc 삭제.txt"), []byte("saved by the program"), 0600))
						return
					}
				}
			}()
		}
		if err := c.Settle(t.Context(), r.RequestID, sides); !errors.Is(err, ErrNotApplied) {
			t.Fatal(err)
		}
		if err := <-saved; err != nil {
			t.Fatal(err)
		}
		workspacetest.Check(t, c.Root, "pc 삭제.txt", "saved by the program")
	})
	t.Run("Mac file cannot be replaced", func(t *testing.T) {
		c, h, pc, r, sides := prepare(t)
		mac, windows := files(t, c.Root), files(t, pc)
		h.trash = func(string) error {
			workspacetest.Write(t, c.Root, "src/mac gone.txt", "just saved")
			return nil
		}
		h.event = func(op string) {
			if op == "commit" {
				t.Fatal("went on with half of the files")
			}
		}
		if err := c.Settle(t.Context(), r.RequestID, sides); err != ErrConflictChanged {
			t.Fatal(err)
		}
		mac["src/mac gone.txt"] = "just saved"
		same(t, "Mac", c.Root, mac)
		same(t, "PC", pc, windows)
	})
	t.Run("caller gives up", func(t *testing.T) {
		for _, refuse := range []bool{false, true} {
			c, h, pc, r, sides := prepare(t)
			mac, windows := files(t, c.Root), files(t, pc)
			if !refuse {
				mac, windows, _ = settled(mac, windows, r.Conflicts, sides)
			}
			ctx, cancel := context.WithCancel(t.Context())
			h.event = func(op string) {
				if op == "commit" {
					cancel()
					h.refuse = refuse
				}
			}
			if err := c.Settle(ctx, r.RequestID, sides); (err != nil) != refuse {
				t.Fatal(err)
			}
			same(t, "Mac", c.Root, mac)
			same(t, "PC", pc, windows)
		}
	})
}

// vanishing loses the PC for good before or after it applied a commit.
type vanishing struct {
	channel
	applied bool
	gone    *bool
}

func (v vanishing) Call(ctx context.Context, op string, q, r any) (err error) {
	if !*v.gone && (op != "commit" || v.applied) {
		err = v.channel.Call(ctx, op, q, r)
	}
	*v.gone = *v.gone || op == "commit"
	if *v.gone {
		return sshwire.ErrConnection
	}
	return err
}

// Interrupt Settle at every request and at the Trash, once by an error and
// once by a crash. No version may be lost at any point, and the user must be
// able to continue.
func TestSettleInterruptedAnywhere(t *testing.T) {
	type crash struct{}
	sides := []Side{KeepPC, KeepPC, KeepMac, KeepPC, KeepPC, KeepMac}
	run := func(t *testing.T, stop int, how string) (interrupted bool) {
		steps := 0
		c, pc, r := everyConflict(t)
		h := c.Registry.(*reviewHost)
		mac, windows := files(t, c.Root), files(t, pc)
		point := func() error {
			steps++
			if steps-1 != stop {
				return nil
			}
			if how == "crash" {
				panic(crash{})
			}
			return sshwire.ErrConnection
		}
		h.event = func(string) {
			if how == "crash" {
				point()
			}
		}
		h.reply = func(string) error { return point() }
		h.trash = func(string) error { return point() }
		err := func() (err error) {
			defer func() {
				if p := recover(); p != nil {
					if _, ok := p.(crash); !ok {
						panic(p)
					}
					err = errors.New("crashed")
					for _, conn := range h.conns {
						conn.Close()
					}
				}
			}()
			return c.Settle(t.Context(), r.RequestID, sides)
		}()
		interrupted = steps > stop
		h.event, h.reply, h.trash = nil, nil, nil
		macAfter, pcAfter, _ := settled(mac, windows, r.Conflicts, sides)
		macNow, pcNow := files(t, c.Root), files(t, pc)
		switch {
		case err == nil:
			if !maps.Equal(macNow, macAfter) || !maps.Equal(pcNow, pcAfter) {
				t.Fatalf("incomplete at %d\n%q\n%q", stop, macNow, pcNow)
			}
		case how == "error" && (!maps.Equal(macNow, mac) || !maps.Equal(pcNow, windows)):
			t.Fatalf("not undone at %d: %v\n%q\n%q", stop, err, macNow, pcNow)
		}
		kept := map[string]bool{}
		for _, place := range []tree{macNow, pcNow, files(t, h.bin)} {
			for _, text := range place {
				kept[text] = true
			}
		}
		for _, before := range []tree{mac, windows} {
			for name, text := range before {
				if !kept[text] {
					t.Fatalf("lost %q of %s at %d", text, name, stop)
				}
			}
		}
		// Continue with whatever the next run reports.
		opts, _, err := c.scope()
		if err != nil {
			t.Fatal(err)
		}
		var conflicts workspace.Conflicts
		if err := workspace.Sync(t.Context(), opts, c.Host, nil); err != nil && !errors.As(err, &conflicts) {
			t.Fatal(err)
		}
		if len(conflicts) > 0 {
			o, _ := c.Run(t.Context(), Options{Program: "test", Dir: "."})
			again := make([]Side, len(conflicts))
			for i, f := range conflicts {
				again[i] = sides[slices.IndexFunc(r.Conflicts, func(x workspace.Conflict) bool { return x.Path == f.Path })]
			}
			if err := c.Settle(t.Context(), o.RequestID, again); err != nil {
				t.Fatalf("stuck at %d: %v", stop, err)
			}
			syncFiles(t, c)
		}
		macNow, pcNow = files(t, c.Root), files(t, pc)
		pcAfter["b"] = macAfter["b"] // an ordinary edit
		if !maps.Equal(macNow, macAfter) || !maps.Equal(pcNow, pcAfter) {
			t.Fatalf("wrong end at %d\n%q\n%q", stop, macNow, pcNow)
		}
		return interrupted
	}
	for _, how := range []string{"error", "crash"} {
		t.Run(how, func(t *testing.T) {
			for n, more := 0, true; more; n++ {
				more = false
				t.Run(fmt.Sprint(n), func(t *testing.T) { more = run(t, n, how) })
			}
		})
	}
}
