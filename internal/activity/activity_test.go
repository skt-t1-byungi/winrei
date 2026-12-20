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
