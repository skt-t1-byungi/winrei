package objects

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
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

func expectStatus(t *testing.T, c *objtest.Client, kind byte, p []byte, want uint32) {
	t.Helper()
	k, b := c.Do(kind, p)
	if k != status || len(b) != 12 || big.Uint32(b) != want || !bytes.Equal(b[4:], make([]byte, 8)) {
		t.Fatalf("request %d: got %d %x want status %d", kind, k, b, want)
	}
}
func openBody(path string, mode, attrs uint32) []byte {
	return big.AppendUint32(big.AppendUint32(objtest.String([]byte(path)), mode), attrs)
}
func writeBody(h []byte, offset uint64, chunk string) []byte {
	return append(big.AppendUint64(h, offset), objtest.String([]byte(chunk))...)
}
func readBody(h []byte, offset uint64) []byte {
	return big.AppendUint32(big.AppendUint64(h, offset), 32768)
}

func TestOnlyScopedObjectOperations(t *testing.T) {
	s := New(t.TempDir(), allow, nil)
	defer s.Reset()
	c, other := connect(t, s), connect(t, s)
	slot, err := s.Upload(file("a", nil))
	if err != nil {
		t.Fatal(err)
	}
	path := "/objects/" + slot.Token
	for _, name := range []string{slot.Token, "/objects/../" + slot.Token, "/objects/", "/Objects/" + slot.Token, path + ":stream", path + "\x00"} {
		expectStatus(t, c, open, openBody(name, 2, 0), denied)
	}
	for _, flags := range []uint32{0, 1, 3, 6, 10, 18, 34} {
		expectStatus(t, c, open, openBody(path, flags, 0), denied)
	}
	expectStatus(t, c, open, openBody(path, 2, 1), denied)
	expectStatus(t, c, open, []byte{255, 255, 255, 255}, malformed)
	for _, kind := range []byte{7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 200} {
		expectStatus(t, c, kind, objtest.String([]byte(path)), unsupported)
	}
	unbound := connect(t, New(t.TempDir(), allow, nil))
	expectStatus(t, unbound, open, openBody(path, 2, 0), denied)
	h := c.Open(slot.Token, 2)
	expectStatus(t, other, closeFile, h, denied)
	expectStatus(t, other, open, openBody(path, 2, 0), denied)
	if _, err := s.TakeUploads(); err == nil {
		t.Fatal("incomplete upload lent")
	}
	expectStatus(t, c, closeFile, h, ok)
	expectStatus(t, c, closeFile, h, denied)
	expectStatus(t, c, open, openBody(path, 2, 0), denied)
	if _, err := s.TakeUploads(); err != nil {
		t.Fatal(err)
	}
}

func TestRejectBadUploads(t *testing.T) {
	for _, name := range []string{"short", "gap", "overflow", "zero", "repeat", "digest", "trailing", "read", "reset"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			s := New(dir, allow, nil)
			defer s.Reset()
			c := connect(t, s)
			slot, err := s.Upload(file("a", []byte("ab")))
			if err != nil {
				t.Fatal(err)
			}
			h := c.Open(slot.Token, 2)
			switch name {
			case "short":
				expectStatus(t, c, write, writeBody(h, 0, "a"), ok)
				expectStatus(t, c, closeFile, h, failure)
			case "gap":
				expectStatus(t, c, write, writeBody(h, 1, "a"), failure)
			case "overflow":
				expectStatus(t, c, write, writeBody(h, 0, "abc"), failure)
			case "zero":
				expectStatus(t, c, write, writeBody(h, 0, ""), failure)
			case "repeat":
				expectStatus(t, c, write, writeBody(h, 0, "a"), ok)
				expectStatus(t, c, write, writeBody(h, 0, "b"), failure)
			case "digest":
				expectStatus(t, c, write, writeBody(h, 0, "ba"), ok)
				expectStatus(t, c, closeFile, h, failure)
			case "trailing":
				expectStatus(t, c, write, append(writeBody(h, 0, "ab"), 0), malformed)
			case "read":
				expectStatus(t, c, read, readBody(h, 0), failure)
			case "reset":
				if err := s.Reset(); err != nil {
					t.Fatal(err)
				}
			}
			expectStatus(t, c, closeFile, h, denied)
			expectStatus(t, c, open, openBody("/objects/"+slot.Token, 2, 0), denied)
			if _, err := s.TakeUploads(); name != "reset" && err == nil {
				t.Fatal("lent failed upload")
			}
			if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
				t.Fatal("file leaked", err)
			}
		})
	}
}

type source struct {
	io.Reader
	closed atomic.Int32
}

func (r *source) Close() error { r.closed.Add(1); return nil }

func TestDownloadRequiresExactBytesEOFAndClose(t *testing.T) {
	for _, name := range []string{"short", "long", "digest", "gap", "next", "early", "missingEOF", "write"} {
		t.Run(name, func(t *testing.T) {
			s := New(t.TempDir(), allow, nil)
			defer s.Reset()
			c := connect(t, s)
			b := []byte("ab")
			actual := map[string]string{"short": "a", "long": "abc", "digest": "ba"}[name]
			if actual == "" {
				actual = string(b)
			}
			src := &source{Reader: bytes.NewBufferString(actual)}
			slot, err := s.Download(file("a", b), src)
			if err != nil {
				t.Fatal(err)
			}
			extra := &source{}
			if _, err := s.Download(file("a", b), extra); err == nil || extra.closed.Load() != 1 {
				t.Fatal("second download")
			}
			h := c.Open(slot.Token, 1)
			switch name {
			case "next":
			case "gap":
				expectStatus(t, c, read, readBody(h, 1), failure)
			case "short":
				expectStatus(t, c, read, readBody(h, 0), failure)
			case "early":
				expectStatus(t, c, closeFile, h, failure)
			case "write":
				expectStatus(t, c, write, writeBody(h, 0, "ab"), failure)
			default:
				if k, _ := c.Do(read, readBody(h, 0)); k != data {
					t.Fatal("missing data")
				}
				switch name {
				case "long":
					expectStatus(t, c, read, readBody(h, 2), failure)
				case "digest":
					expectStatus(t, c, read, readBody(h, 2), eof)
					expectStatus(t, c, closeFile, h, failure)
				case "missingEOF":
					expectStatus(t, c, closeFile, h, failure)
				}
			}
			if !errors.Is(s.Next(), ErrTransfer) || src.closed.Load() != 1 {
				t.Fatal("missed failed download or leaked source")
			}
			expectStatus(t, c, closeFile, h, denied)
			if s.Next() != nil {
				t.Fatal("failed download retained")
			}
		})
	}
}

func TestPauseDuringReadSuppressesReply(t *testing.T) {
	var paused atomic.Bool
	var progress atomic.Int32
	s := New(t.TempDir(), func() error {
		if paused.Load() {
			return ErrTransfer
		}
		return nil
	}, func() { progress.Add(1) })
	defer s.Reset()
	c := connect(t, s)
	r, w := io.Pipe()
	slot, err := s.Download(file("a", []byte("ab")), r)
	if err != nil {
		t.Fatal(err)
	}
	h := c.Open(slot.Token, 1)
	done := make(chan error, 1)
	go func() {
		// The first byte cannot be drained until READ passes initial authorization.
		_, err := w.Write([]byte("a"))
		paused.Store(true)
		if err == nil {
			_, err = w.Write([]byte("b"))
		}
		w.Close()
		done <- err
	}()
	expectStatus(t, c, read, readBody(h, 0), denied)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if progress.Load() != 1 {
		t.Fatal("denial extended lease")
	}
	if _, err := s.Upload(file("a", nil)); err == nil {
		t.Fatal("paused issuance")
	}
	if s.Next() == nil {
		t.Fatal("denial counted as completion")
	}
}

func TestConcurrentOpenSingleWinner(t *testing.T) {
	s := New(t.TempDir(), allow, nil)
	defer s.Reset()
	slot, err := s.Upload(file("a", nil))
	if err != nil {
		t.Fatal(err)
	}
	answers := make(chan byte, 16)
	for i := 0; i < cap(answers); i++ {
		go func() {
			sub := &subsystem{s}
			answers <- sub.dispatch(open, 1, openBody("/objects/"+slot.Token, 2, 0))[4]
		}()
	}
	winners := 0
	for i := 0; i < cap(answers); i++ {
		if <-answers == handle {
			winners++
		}
	}
	if winners != 1 {
		t.Fatalf("%d successful opens", winners)
	}
}

func TestDisconnectCleansPrivateUpload(t *testing.T) {
	dir := t.TempDir()
	keep := filepath.Join(dir, ".upload-existing")
	if err := os.WriteFile(keep, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	s := New(dir, allow, nil)
	defer s.Reset()
	slot, err := s.Upload(file("a", []byte("ab")))
	if err != nil {
		t.Fatal(err)
	}
	client, server := net.Pipe()
	defer client.Close()
	done := make(chan error, 1)
	go func() { done <- s.Serve(server) }()
	client.SetDeadline(time.Now().Add(5 * time.Second))
	c := objtest.New(t, client)
	h := c.Open(slot.Token, 2)
	expectStatus(t, c, write, writeBody(h, 0, "a"), ok)
	client.Close()
	if !errors.Is(<-done, ErrTransfer) {
		t.Fatal("disconnect succeeded")
	}
	if _, err := s.TakeUploads(); err == nil {
		t.Fatal("incomplete upload")
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
		t.Fatal("stage left behind")
	}
	if b, err := os.ReadFile(keep); err != nil || string(b) != "keep" {
		t.Fatal("existing file changed")
	}
}

type stream struct {
	io.Reader
	io.Writer
}

func (stream) Close() error { return nil }

func TestInvalidFraming(t *testing.T) {
	s := New(t.TempDir(), allow, nil)
	initV3 := []byte{0, 0, 0, 5, 1, 0, 0, 0, 3}
	for _, p := range [][]byte{nil, {0}, {0, 0, 0, 4}, big.AppendUint32(nil, maxPacket+1), {0, 0, 0, 5, 1}, {0, 0, 0, 5, 1, 0, 0, 0, 4}, append(initV3, initV3...), append(initV3, 0)} {
		if !errors.Is(s.Serve(stream{bytes.NewReader(p), io.Discard}), ErrTransfer) {
			t.Fatal("accepted invalid frame")
		}
	}
}

func TestSlotBoundsAndAuthority(t *testing.T) {
	dir := t.TempDir()
	s := New(dir, allow, nil)
	defer s.Reset()
	f := file("a", nil)
	if _, err := New(dir, nil, nil).Upload(f); err == nil {
		t.Fatal("missing policy")
	}
	if _, err := New(".", allow, nil).Upload(f); err == nil {
		t.Fatal("untrusted directory")
	}
	for _, size := range []int64{-1, v1.MaxFileSize + 1} {
		f.Size = size
		if _, err := s.Upload(f); err == nil {
			t.Fatal("bad size")
		}
	}
	f.Size = v1.MaxFileSize
	for i := 0; i < v1.MaxInputSize/v1.MaxFileSize; i++ {
		f.Path = fmt.Sprint(i)
		if _, err := s.Upload(f); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Upload(file("past", []byte{1})); err == nil {
		t.Fatal("total size")
	}
}
