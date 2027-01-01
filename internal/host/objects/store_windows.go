// Package objects provides v1 temporary objects on an authenticated
// connection. No path supplied by the peer is used for local I/O.
package objects

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"hash"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"golang.org/x/sys/windows"
)

var ErrTransfer = errors.New("incomplete or invalid transfer")

// Store is connection-local. The control adapter owns lease/snapshot
// validation, the idle deadline and Reset on disconnect or lease turnover.
// Callbacks must not reenter this store.
type Store struct {
	// Verifying optionally suspends the peer idle timer during local hashing.
	// Set only before Serve. The returned callback resumes the timer.
	Verifying func() func()
	mu        sync.Mutex
	dir       string
	authorize func() error
	progress  func()
	slots     map[string]*object
	handles   map[string]*object
	uploads   map[string]*object
	inline    *object // never has an SFTP slot or handle
	download  *object
	bytes     int64
	taken     bool
}

type object struct {
	slot          v1.Slot
	upload        *os.File
	download      io.ReadCloser
	hash          hash.Hash
	offset        int64
	eof, complete bool
	owner         *subsystem
	handle        string
}

func New(dir string, authorize func() error, progress func()) *Store {
	return &Store{dir: dir, authorize: authorize, progress: progress, slots: make(map[string]*object), handles: make(map[string]*object), uploads: make(map[string]*object)}
}

func token() string {
	var b [16]byte
	rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}

func (s *Store) slot(f workspace.File) (v1.Slot, error) {
	if s.authorize == nil || f.Size < 0 || f.Size > v1.MaxFileSize || len(f.SHA256) != 64 || strings.Trim(f.SHA256, "0123456789abcdef") != "" {
		return v1.Slot{}, ErrTransfer
	}
	if err := s.authorize(); err != nil {
		return v1.Slot{}, err
	}
	slot := v1.Slot{Token: token(), Size: f.Size, SHA256: f.SHA256}
	if s.slots[slot.Token] != nil {
		return v1.Slot{}, ErrTransfer
	}
	return slot, nil
}

// Upload creates an unshared, delete-on-close file in the trusted Host
// directory. It retains the same handle through verification and commit.
func (s *Store) Upload(f workspace.File) (v1.Slot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	obj, err := s.newUpload(f)
	if err != nil {
		return v1.Slot{}, err
	}
	s.slots[obj.slot.Token] = obj
	return obj.slot, nil
}

// Inline uses the same pinned upload and verification as SFTP. It is
// exclusive to one small replacement in a scoped snapshot. Never expose
// the private file through the object channel, even after a failed write.
func (s *Store) Inline(f workspace.File, data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(data) > v1.MaxInline || int64(len(data)) != f.Size || len(s.uploads) != 0 || s.download != nil {
		return ErrTransfer
	}
	obj, err := s.newUpload(f)
	if err != nil {
		return err
	}
	s.inline = obj
	if err = s.authorize(); err != nil {
		return errors.Join(err, obj.discard())
	}
	if len(data) != 0 && !obj.write(0, data) || !obj.finish() {
		return errors.Join(ErrTransfer, obj.discard())
	}
	if err = s.authorize(); err != nil {
		return errors.Join(err, obj.discard())
	}
	obj.complete = true
	return nil
}

func (s *Store) newUpload(f workspace.File) (*object, error) {
	if s.inline != nil || s.taken || f.Path == "" || s.uploads[f.Path] != nil || len(s.uploads) >= v1.MaxFiles || f.Size > v1.MaxInputSize-s.bytes {
		return nil, ErrTransfer
	}
	slot, err := s.slot(f)
	if err != nil {
		return nil, err
	}
	file, err := stage(s.dir)
	if err != nil {
		return nil, err
	}
	obj := &object{slot: slot, upload: file}
	s.uploads[f.Path] = obj
	s.bytes += f.Size
	return obj, nil
}

func stage(dir string) (*os.File, error) {
	if !filepath.IsAbs(dir) {
		return nil, ErrTransfer
	}
	fi, err := os.Lstat(dir)
	if err != nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		return nil, ErrTransfer
	}
	root, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	name, err := windows.NewNTUnicodeString(".upload-" + token())
	if err != nil {
		return nil, err
	}
	attr := windows.OBJECT_ATTRIBUTES{RootDirectory: windows.Handle(root.Fd()), ObjectName: name, Attributes: windows.OBJ_DONT_REPARSE}
	attr.Length = uint32(unsafe.Sizeof(attr))
	var h windows.Handle
	const access = windows.FILE_GENERIC_READ | windows.FILE_GENERIC_WRITE | windows.DELETE
	const opts = windows.FILE_NON_DIRECTORY_FILE | windows.FILE_DELETE_ON_CLOSE | windows.FILE_SYNCHRONOUS_IO_NONALERT
	err = windows.NtCreateFile(&h, access, &attr, &windows.IO_STATUS_BLOCK{}, nil, 0, 0, windows.FILE_CREATE, opts, 0, 0)
	runtime.KeepAlive(root)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), "private upload"), nil
}

// Download takes ownership of an immutable, scoped source, even on failure.
// The caller selects the source under the lease. The SFTP path never does.
func (s *Store) Download(f workspace.File, r io.ReadCloser) (v1.Slot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r == nil {
		return v1.Slot{}, ErrTransfer
	}
	if s.inline != nil || s.download != nil {
		return v1.Slot{}, errors.Join(ErrTransfer, r.Close())
	}
	slot, err := s.slot(f)
	if err != nil {
		return v1.Slot{}, errors.Join(err, r.Close())
	}
	s.download = &object{slot: slot, download: r, hash: sha256.New()}
	s.slots[slot.Token] = s.download
	return slot, nil
}

// TakeUploads lends all verified files exactly once. Reset closes them.
// The control adapter checks this set against the exact inspected delta.
func (s *Store) TakeUploads() (map[string]io.Reader, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.taken || s.download != nil || s.authorize == nil {
		return nil, ErrTransfer
	}
	if err := s.authorize(); err != nil {
		return nil, err
	}
	files := make(map[string]io.Reader, len(s.uploads))
	for name, obj := range s.uploads {
		if !obj.complete || obj.upload == nil {
			return nil, ErrTransfer
		}
		files[name] = obj.upload
	}
	s.taken = true
	return files, nil
}

// Next is called at the beginning of each control request. A missed
// download is invalidated even when the peer still holds its handle.
func (s *Store) Next() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d := s.download; d != nil {
		delete(s.slots, d.slot.Token)
		delete(s.handles, d.handle)
		s.download = nil
		return errors.Join(ErrTransfer, d.discard())
	}
	return nil
}

// Reset retires all slots and handles. No cleanup by filename.
func (s *Store) Reset() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var err error
	for _, obj := range s.slots {
		err = errors.Join(err, obj.discard())
	}
	if s.inline != nil {
		err = errors.Join(err, s.inline.discard())
		s.inline = nil
	}
	clear(s.slots)
	clear(s.handles)
	clear(s.uploads)
	s.download = nil
	s.bytes = 0
	s.taken = false
	return err
}

func (o *object) discard() error {
	if f := o.upload; f != nil {
		o.upload = nil
		return f.Close()
	}
	if r := o.download; r != nil {
		o.download = nil
		return r.Close()
	}
	return nil
}

func (o *object) write(offset uint64, data []byte) bool {
	if o.upload == nil || offset != uint64(o.offset) || len(data) == 0 || int64(len(data)) > o.slot.Size-o.offset {
		return false
	}
	n, err := o.upload.Write(data)
	o.offset += int64(n)
	return err == nil && n == len(data)
}

func (o *object) read(offset uint64, size uint32) ([]byte, error) {
	if o.download == nil || offset != uint64(o.offset) || size == 0 || o.eof {
		return nil, ErrTransfer
	}
	if o.offset == o.slot.Size {
		var extra [1]byte
		if n, err := io.ReadFull(o.download, extra[:]); n != 0 || err != io.EOF {
			return nil, ErrTransfer
		}
		o.eof = true
		return nil, io.EOF
	}
	data := make([]byte, min(int64(size), o.slot.Size-o.offset, maxData))
	if _, err := io.ReadFull(o.download, data); err != nil {
		return nil, ErrTransfer
	}
	o.hash.Write(data)
	o.offset += int64(len(data))
	return data, nil
}

func (o *object) finish() bool {
	if o.offset != o.slot.Size {
		return false
	}
	if f := o.upload; f != nil {
		if err := f.Sync(); err != nil {
			return false
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil || o.slot.Verify(f) != nil {
			return false
		}
		_, err := f.Seek(0, io.SeekStart)
		return err == nil
	}
	return o.download != nil && o.eof && hex.EncodeToString(o.hash.Sum(nil)) == o.slot.SHA256 && o.discard() == nil
}
