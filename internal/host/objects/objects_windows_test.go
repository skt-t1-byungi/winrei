package objects

import (
	"bytes"
	"crypto/sha256"

	"fmt"
	"io"
	"net"
	"os"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/host/objects/objtest"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

func file(name string, b []byte) workspace.File {
	return workspace.File{Path: name, Size: int64(len(b)), SHA256: fmt.Sprintf("%x", sha256.Sum256(b))}
}
func allow() error { return nil }

func connect(t *testing.T, s *Store) *objtest.Client {
	t.Helper()
	client, server := net.Pipe()
	done := make(chan error, 1)
	go func() { done <- s.Serve(server) }()
	client.SetDeadline(time.Now().Add(8 * time.Second))
	t.Cleanup(func() {
		client.Close()
		if err := <-done; err != nil {
			t.Error("subsystem", err)
		}
	})
	return objtest.New(t, client)
}

func TestObjectsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s := New(dir, allow, nil)
	defer s.Reset()
	c := connect(t, s)
	files := map[string][]byte{"first.bin": {0x61, 0, 0xfe}, "둘.txt": []byte("two"), "empty": {}, "large": bytes.Repeat([]byte("data"), 32769)}
	for name, b := range files {
		slot, err := s.Upload(file(name, b))
		if err != nil {
			t.Fatal("upload", err)
		}
		if slot.Verify(bytes.NewReader(b)) != nil {
			t.Fatal("invalid slot")
		}
		if _, err = s.Upload(file(name, b)); err == nil {
			t.Fatal("duplicate slot")
		}
		c.Upload(slot.Token, b)
	}
	streams, err := s.TakeUploads()
	if err != nil || len(streams) != len(files) {
		t.Fatal("upload set", err)
	}
	if _, err = s.TakeUploads(); err == nil {
		t.Fatal("consumed twice")
	}
	for name, b := range files {
		slot, err := s.Download(file(name, b), io.NopCloser(streams[name]))
		if err != nil {
			t.Fatal(err)
		}
		if got := c.Download(slot.Token); !bytes.Equal(got, b) {
			t.Fatal("changed bytes")
		}
		if err := s.Next(); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Reset(); err != nil {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal("private file left behind")
	}
}
