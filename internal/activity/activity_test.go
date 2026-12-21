package activity

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"
)

func TestPrivateReceipts(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	r := Entry{RequestID: rand.Text(), DeviceID: "lab", WorkspaceID: "project", State: "unknown"}
	if err := Save(r); err != nil {
		t.Fatal(err)
	}
	r.State = "running"
	r.RunID = "run"
	if err := Save(r); err != nil {
		t.Fatal(err)
	}
	entries, e := Recent()
	if e != nil || len(entries) != 1 || entries[0].RunID != "run" {
		t.Fatal(entries, e)
	}
	dir, _ := directory()
	info, e := os.Stat(filepath.Join(dir, r.RequestID))
	if e != nil || info.Mode().Perm() != 0600 {
		t.Fatal("not private")
	}
	r.RequestID = "../other"
	if Save(r) == nil {
		t.Fatal("unsafe receipt")
	}
}

func TestConcurrentOutcomeCommit(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	entry := Entry{DeviceID: "lab", RequestID: rand.Text(), WorkspaceID: "sample", State: "submitting", InputID: "input"}
	if err := Save(entry); err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	for _, id := range []string{"first", "second"} {
		go func(e Entry) {
			e.State, e.RunID = "running", id
			results <- Save(e)
		}(entry)
	}
	a, b := <-results, <-results
	if !(a == nil && b == ErrChanged || a == ErrChanged && b == nil) {
		t.Fatal(a, b)
	}
}

func TestStaleOutcomeCannotResurrectPrunedReceipt(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	entry := Entry{DeviceID: "lab", WorkspaceID: "sample", InputID: "input", RequestID: rand.Text(), RunID: "job", State: "running"}
	if err := Save(entry); err != nil {
		t.Fatal(err)
	}
	list, err := Recent()
	if err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}
	dir, err := directory()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(dir, entry.RequestID)); err != nil {
		t.Fatal(err)
	}
	if err = Update(entry); err != ErrChanged {
		t.Fatal("unstamped update after pruning", err)
	}
	if err = Save(list[0]); err != ErrChanged {
		t.Fatal(err)
	}
}
