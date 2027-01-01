package tree

import (
	"encoding/binary"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	ws "github.com/skt-t1-byungi/winrei/internal/workspace"
	"golang.org/x/sys/windows"
	"golang.org/x/text/unicode/norm"
)

// Watch is a job-local invalidation hint, never proof of file contents.
// One writer serializes inspections and commits. Job exit may close the
// handle concurrently. Never carry a clean bit over a gap or a restart.
type Watch struct {
	moves   sync.RWMutex // exclude a commit from each bounded audit step
	audit   *audit
	mu      sync.Mutex
	closed  bool
	dir     *directoryWatch
	input   string
	armed   time.Time
	managed map[string]bool // true for a file, false for a managed directory
}

type directoryWatch struct {
	handle windows.Handle
	info   windows.ByHandleFileInformation
	io     windows.Overlapped
	buffer [64 << 10]byte
	pin    runtime.Pinner
	issued bool
}

// Begin before a full observation. A failed registration only disables the
// optimization. The next full observation replaces any prior registration.
func (w *Watch) Begin(t *Tree) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.reset()
	if w.closed {
		return
	}
	root, err := t.root()
	if err != nil {
		return
	}
	defer root.Close()
	work, err := at(root, "work", directory, false)
	if err != nil {
		return
	}
	defer work.Close()
	name, err := windows.UTF16PtrFromString(filepath.Join(t.base, "work"))
	if err != nil {
		return
	}
	// Deny deletion of work itself. ReadDirectoryChangesW only reports
	// changes below the watched directory, not replacement of the root.
	h, err := windows.CreateFile(name, windows.FILE_LIST_DIRECTORY|windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OVERLAPPED|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return
	}
	d := &directoryWatch{handle: h}
	if windows.GetFileInformationByHandle(h, &d.info) != nil || !d.same(work) {
		windows.CloseHandle(h)
		return
	}
	// The OS owns both addresses until completion, including cancellation.
	d.pin.Pin(&d.io)
	d.pin.Pin(&d.buffer)
	w.dir = d
	w.armed = time.Now()
	if !d.listen() {
		w.reset()
	}
}

// Confirm associates the registration only with a full match of current,
// owned and proposed files. Keep parent paths too, for subtree renames.
func (w *Watch) Confirm(input string, files []ws.File) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.dir == nil {
		return
	}
	w.input = input
	w.managed = make(map[string]bool, len(files))
	for _, f := range files {
		name := strings.ToUpper(norm.NFC.String(f.Path))
		w.managed[name] = true
		for p := path.Dir(name); p != "."; p = path.Dir(p) {
			if _, seen := w.managed[p]; seen {
				break
			}
			w.managed[p] = false
		}
	}
}

func (w *Watch) Invalidate() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.reset()
}

func (w *Watch) Close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closed = true
	w.reset()
}

func (w *Watch) reset() {
	if d := w.dir; d != nil {
		// An immediately rejected request has no completion to wait for.
		if d.issued {
			windows.CancelIoEx(d.handle, &d.io)
			var n uint32
			windows.GetOverlappedResult(d.handle, &d.io, &n, true)
		}
		windows.CloseHandle(d.handle)
		d.pin.Unpin()
		w.dir = nil
	}
	if w.audit != nil {
		w.audit.discard()
		w.audit = nil
	}
	w.managed = nil
	w.input = ""
}

func (d *directoryWatch) same(f *os.File) bool {
	var got windows.ByHandleFileInformation
	err := windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &got)
	runtime.KeepAlive(f)
	return err == nil && got.VolumeSerialNumber == d.info.VolumeSerialNumber && got.FileIndexHigh == d.info.FileIndexHigh &&
		got.FileIndexLow == d.info.FileIndexLow && (got.FileIndexHigh|got.FileIndexLow) != 0
}

func (d *directoryWatch) listen() bool {
	const mask = windows.FILE_NOTIFY_CHANGE_FILE_NAME | windows.FILE_NOTIFY_CHANGE_DIR_NAME | windows.FILE_NOTIFY_CHANGE_SIZE |
		windows.FILE_NOTIFY_CHANGE_ATTRIBUTES | windows.FILE_NOTIFY_CHANGE_LAST_WRITE | windows.FILE_NOTIFY_CHANGE_CREATION |
		windows.FILE_NOTIFY_CHANGE_SECURITY
	d.io = windows.Overlapped{}
	err := windows.ReadDirectoryChanges(d.handle, &d.buffer[0], uint32(len(d.buffer)), true, mask, nil, &d.io, 0)
	d.issued = err == nil || err == windows.ERROR_IO_PENDING
	return d.issued
}

// Check drains a bounded number of completed buffers without waiting for a
// change. Windows retains intervening notifications on the same handle.
// Even a successful zero-byte completion can indicate overflow.
func (w *Watch) Check(t *Tree, input string) bool {
	return w.check(t, input, nil, true)
}

// Age bounds admission of new scoped inspections. A slow upload can finish
// under the same registration, subject to all notification and disk checks.
func (w *Watch) CheckCommit(t *Tree, input string, writes map[string]ws.File) bool {
	return w.check(t, input, writes, false)
}

func (w *Watch) check(t *Tree, input string, writes map[string]ws.File, starting bool) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.dir == nil || w.input == "" || w.input != input {
		return false
	}
	if (!starting || w.fresh()) && w.clean(t, writes) {
		return true
	}
	w.reset()
	return false
}

func (w *Watch) clean(t *Tree, writes map[string]ws.File) bool {
	root, err := t.root()
	if err != nil {
		return false
	}
	defer root.Close()
	work, err := at(root, "work", directory, false)
	if err != nil {
		return false
	}
	defer work.Close()
	d := w.dir
	if !d.same(work) {
		return false
	}
	checks := make(map[string]mode)
	for range 8 {
		var n uint32
		err := windows.GetOverlappedResult(d.handle, &d.io, &n, false)
		if err == windows.ERROR_IO_INCOMPLETE {
			// Even a name without "~" can be a custom DOS alias. Ignore
			// output activity only after checking the long name on a
			// real, non-reparsed handle. Missing or moved means rescan.
			for name, kind := range checks {
				f, err := at(root, workPath(name), kind, false)
				if err != nil || f.Close() != nil {
					return false
				}
			}
			return true
		}
		if err != nil || n > uint32(len(d.buffer)) || !w.expected(d.buffer[:n], writes, checks) || !d.listen() {
			return false
		}
	}
	return false
}

// Never opt a path into a move whose own notification the observer
// cannot distinguish from a short name, malformed UTF-16 or a stream.
func unambiguous(name string) bool {
	return !strings.ContainsAny(name, "~:\x00\ufffd") && valid(name)
}

// Ignore only exact paths being independently rehashed and unrelated output
// files. Short names, streams, malformed records and aliases require a scan.
func (w *Watch) expected(b []byte, writes map[string]ws.File, checks map[string]mode) bool {
	for len(b) >= 12 {
		next, action, n := binary.LittleEndian.Uint32(b), binary.LittleEndian.Uint32(b[4:]), binary.LittleEndian.Uint32(b[8:])
		if n == 0 || n%2 != 0 || n > uint32(len(b)-12) || action < 1 || action > 5 {
			return false
		}
		u := make([]uint16, n/2)
		for i := range u {
			u[i] = binary.LittleEndian.Uint16(b[12+2*i:])
		}
		name := filepath.ToSlash(string(utf16.Decode(u)))
		if !unambiguous(name) {
			return false
		}
		if _, ok := writes[name]; !ok {
			kind := outputIdentity
			if file, managed := w.managed[strings.ToUpper(norm.NFC.String(name))]; managed {
				// NTFS can notify the parent's last write when a child is
				// replaced. Reopen that exact directory without reparsing.
				// Renamed, removed or replaced ancestors always invalidate.
				if file || action != windows.FILE_ACTION_MODIFIED {
					return false
				}
				kind = directory
			}
			checks[name] = kind
			// The budget is for distinct metadata opens, not managed
			// updates. Keep enough room for a burst of compiler outputs.
			if len(checks) > 1024 {
				return false
			}
		}
		if next == 0 {
			return true
		}
		if next%4 != 0 || next < 12+n || next >= uint32(len(b)) {
			return false
		}
		b = b[next:]
	}
	return false
}

// Advance never extends the full-scan deadline.
func (w *Watch) Advance(input string, files []ws.File) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.dir != nil {
		if w.audit != nil {
			// Replacements keep the path order. PinChanges verified every
			// updated path, even those the audit has already passed.
			w.audit.files = slices.Clone(files)
		}
		w.input = input
	}
}
