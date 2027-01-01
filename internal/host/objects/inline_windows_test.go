package objects

import (
	"bytes"
	"errors"
	"io"
	"os"
	"testing"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
)

func TestInlinePrivateUpload(t *testing.T) {
	dir := t.TempDir()
	s := New(dir, allow, nil)
	defer s.Reset()
	c := connect(t, s)
	reset := func() {
		t.Helper()
		if err := s.Reset(); err != nil {
			t.Fatal(err)
		}
		if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
			t.Fatal("private file left behind", err)
		}
	}
	other := file("other", nil)
	for _, data := range [][]byte{nil, bytes.Repeat([]byte{0xff}, v1.MaxInline)} {
		f := file("name", data)
		if err := s.Inline(f, data); err != nil {
			t.Fatal(err)
		}
		expectStatus(t, c, open, openBody("/objects/"+s.inline.slot.Token, 2, 0), denied)
		if _, err := s.Upload(other); err == nil {
			t.Fatal("mixed uploads")
		}
		if err := s.Inline(other, nil); err == nil {
			t.Fatal("second inline")
		}
		uploads, err := s.TakeUploads()
		if err != nil || len(uploads) != 1 {
			t.Fatal("unexpected upload", err)
		}
		b, err := io.ReadAll(uploads[f.Path])
		if err != nil || !bytes.Equal(data, b) {
			t.Fatal("changed content", err)
		}
		reset()
	}
	if _, err := s.Upload(other); err != nil {
		t.Fatal(err)
	}
	if err := s.Inline(file("name", nil), nil); err == nil {
		t.Fatal("inline after SFTP")
	}
	reset()
	bad := bytes.Repeat([]byte{'x'}, v1.MaxInline+1)
	if err := s.Inline(file("name", bad), bad); err == nil {
		t.Fatal("oversized")
	}
	if err := s.Inline(file("name", []byte("Q")), []byte("X")); err == nil {
		t.Fatal("changed digest")
	}
	if _, err := s.TakeUploads(); err == nil {
		t.Fatal("lent bad upload")
	}
	reset()
	deniedErr := errors.New("revoked")
	for i := 1; i <= 3; i++ {
		calls := 0
		// Use a fresh store so the authorization callback is immutable
		// for the lifetime of each possible SFTP channel.
		blocked := New(dir, func() error {
			calls++
			if calls == i {
				return deniedErr
			}
			return nil
		}, nil)
		if err := blocked.Inline(file("name", []byte("x")), []byte("x")); !errors.Is(err, deniedErr) {
			t.Fatal("lost access", i, err)
		}
		if err := blocked.Reset(); err != nil {
			t.Fatal(err)
		}
	}
	reset()
}
