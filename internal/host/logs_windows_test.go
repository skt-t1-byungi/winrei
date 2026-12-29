package host

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	"github.com/skt-t1-byungi/winrei/internal/host/local"
)

func TestLogRotationOwnership(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "logs")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := func(id string) string { return filepath.Join(dir, id+".log") }
	old := time.Unix(1100000000, 0)
	other := []string{"private", rand.Text(), rand.Text()}
	for i, id := range other {
		if err := os.WriteFile(path(id), []byte("foreign"), 0600); err != nil {
			t.Fatal(err)
		}
		stamp := old
		if i == 2 {
			stamp = time.Now()
		}
		if err := os.Chtimes(path(id), stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	var ids []string
	logs := Logs{Stdout: Log{Stream: contract.Stream{Bytes: []byte("output")}}}
	for i := range 10 {
		id := rand.Text()
		if err := saveLogs(base, id, logs); err != nil {
			t.Fatal(err)
		}
		stamp := old.Add(time.Duration(i+1) * time.Second)
		if err := os.Chtimes(path(id), stamp, stamp); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	for _, id := range ids[:2] {
		if _, err := os.Lstat(path(id)); !os.IsNotExist(err) {
			t.Error("old log was not evicted", err)
		}
	}
	for _, id := range ids[2:] {
		var got Logs
		if err := local.Read(path(id), &got); err != nil || string(got.Stdout.Bytes) != "output" {
			t.Error("missing recent log", err)
		}
	}
	for _, id := range other {
		if b, err := os.ReadFile(path(id)); err != nil || string(b) != "foreign" {
			t.Error("foreign log removed", err)
		}
	}
	if err := saveLogs(base, other[1], logs); err == nil {
		t.Error("overwrote an existing log")
	}
}

func TestLogRotationIgnoresModifiedRecords(t *testing.T) {
	base := t.TempDir()
	path := func() string { return filepath.Join(base, "logs", rand.Text()+".log") }
	dir := filepath.Join(base, "logs")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	edited := path()
	if err := local.Write(edited, Logs{}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(edited+":review", []byte("user"), 0600); err != nil {
		t.Fatal(err)
	}
	// Even a genuine encrypted record copied to a lookalike path isn't ours.
	copyPath := path()
	data, err := os.ReadFile(edited)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(copyPath, data, 0600); err != nil {
		t.Fatal(err)
	}
	linked := path()
	if err := local.Write(linked, Logs{}); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(linked, filepath.Join(base, "other")); err != nil {
		t.Fatal(err)
	}
	directory := path()
	if err := os.Mkdir(directory, 0700); err != nil {
		t.Fatal(err)
	}
	for range 10 {
		if err := saveLogs(base, rand.Text(), Logs{}); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := os.ReadFile(edited + ":review"); err != nil || string(got) != "user" {
		t.Error("lost alternate stream", err)
	}
	for _, p := range []string{linked, copyPath, directory} {
		if _, err := os.Lstat(p); err != nil {
			t.Error("lost foreign entry", err)
		}
	}
}
