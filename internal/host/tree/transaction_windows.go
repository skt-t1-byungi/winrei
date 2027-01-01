package tree

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"github.com/skt-t1-byungi/winrei/internal/host/local"
	"golang.org/x/sys/windows"
)

// A pending journal prevents use of a mixed tree after an interruption.
// Only a complete ownership record commits the update. Rollback never
// overwrites a file and never removes an unrecognized version.
type state struct {
	Owned   inventory
	Sizes   map[string]int64 `json:",omitempty"`
	Pending []change
	Phase   string `json:",omitempty"`
}

type change struct {
	Name, Token        string
	Before, After      version
	StagedID, BeforeID uint64
	Recover            bool     `json:",omitempty"` // durable intent to retain the displaced original
	pin                *os.File // exclusive and delete-pending until the preparation record is durable
}

func (c change) incoming() string { return c.Token + ".new" }

func (c change) backup() string { return c.Token + ".old" }

func load(root *os.File) (state, error) {
	f, err := at(root, "ownership.json", read, false)
	if errors.Is(err, fs.ErrNotExist) {
		return state{Owned: inventory{}}, nil
	}
	if err != nil {
		return state{}, err
	}
	defer f.Close()
	return loadJournal(f)
}

func loadJournal(f *os.File) (state, error) {
	var s state
	decoder := json.NewDecoder(f)
	decoder.DisallowUnknownFields()
	if decoder.Decode(&s) != nil || decoder.Decode(new(any)) != io.EOF || s.Owned == nil {
		return state{}, errPending
	}
	if s.Phase != "" && (len(s.Pending) == 0 || s.Phase != "incoming" && s.Phase != "retired" && s.Phase != "apply") {
		return state{}, errPending
	}
	for _, c := range s.Pending {
		if c.Recover && (!c.Before.Present || s.Phase != "apply" && s.Phase != "incoming") || !valid(c.Name) || len(c.Token) < 26 || strings.Trim(c.Token, "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567") != "" {
			return state{}, errPending
		}
	}
	return s, nil
}

func (t *Tree) save(s state) error {
	return t.saveChecked(s, nil)
}

// Flush the private record before the final absence check. An absent
// path cannot be locked, so do not encode or flush in the remaining gap.
func (t *Tree) saveChecked(s state, check func() error) error {
	f, err := os.CreateTemp(t.base, ".ownership-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(s)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	if check != nil {
		if err := check(); err != nil {
			return err
		}
	}
	return os.Rename(f.Name(), filepath.Join(t.base, "ownership.json"))
}

func fileID(f *os.File) (uint64, error) {
	var info windows.ByHandleFileInformation
	err := windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &info)
	runtime.KeepAlive(f)
	return uint64(info.FileIndexHigh)<<32 | uint64(info.FileIndexLow), err
}

// A Transfer holds private incoming files under the caller's workspace lease.
// Always Close after Stage succeeds, even if authorization later changes.
type Transfer struct {
	tree   *Tree
	files  []File
	sizes  map[string]int64
	staged map[string]change
	before *View
	adopt  bool
}

// Stage consumes one EOF-delimited reader per supplied path in manifest order.
// Never wait on these readers under the global policy lock. Call Resolve only
// after rechecking authorization. The caller retains ownership of the readers.
func (t *Tree) Stage(files []File, sizes map[string]int64, streams map[string]io.Reader) (*Transfer, error) {
	return t.stage(files, sizes, streams, false)
}

// StageLease keeps private v1 copies delete-pending until commit. A worker
// crash before the journal exists discards even partially written sources.
func (t *Tree) StageLease(files []File, sizes map[string]int64, streams map[string]io.Reader) (*Transfer, error) {
	return t.stage(files, sizes, streams, true)
}

func (t *Tree) stage(files []File, sizes map[string]int64, streams map[string]io.Reader, private bool) (*Transfer, error) {
	tr := &Transfer{tree: t, files: files, sizes: sizes, staged: make(map[string]change)}
	for _, f := range files {
		size, ok := sizes[f.Name]
		if !ok || size < 0 || size == math.MaxInt64 || (f.Data != nil && int64(len(f.Data)) != size) {
			return nil, errIncomplete
		}
		if r, supplied := streams[f.Name]; supplied && (r == nil || f.Data != nil) {
			return nil, errIncomplete
		}
	}
	if len(streams) == 0 {
		return tr, nil
	}
	desired, _, _, err := manifest(files, inventory{})
	if err != nil {
		return nil, err
	}
	for name := range streams {
		if !desired.version(name).Present {
			return nil, errIncomplete
		}
	}
	for _, file := range files {
		r, ok := streams[file.Name]
		if !ok {
			continue
		}
		c := change{Name: file.Name, After: desired.version(file.Name)}
		if err := t.receive(&c, r, sizes[file.Name], private); err != nil {
			return nil, errors.Join(err, tr.Close())
		}
		tr.staged[c.Name] = c
	}
	return tr, nil
}

func (tr *Transfer) Close() error {
	var err error
	for name, c := range tr.staged {
		err = errors.Join(err, tr.tree.discard(c))
		delete(tr.staged, name)
	}
	tr.tree = nil
	return err
}

// A disconnected channel may clean up its private staging, never a file
// substituted at the same name or one with unverified NTFS streams.
func (t *Tree) discard(c change) error {
	if c.pin != nil {
		return c.pin.Close()
	}
	f, err := local.PinRemoval(filepath.Join(t.base, c.incoming()))
	if err != nil {
		return err
	}
	defer f.Close()
	if id, err := fileID(f); err != nil || id == 0 || id != c.StagedID {
		return errStale
	}
	return local.DeletePinned(f)
}

// Flush each incoming file outside the execution copy. Check the received
// bytes here and hash the staged handle again immediately before installation.
func (t *Tree) receive(c *change, r io.Reader, size int64, private bool) error {
	c.Token = rand.Text()
	var f *os.File
	var err error
	if private {
		root, e := t.root()
		if e != nil {
			return e
		}
		f, err = at(root, c.incoming(), privateStage, true)
		root.Close()
		if err == nil {
			if err := local.DeletePinned(f); err != nil {
				return errors.Join(err, f.Close())
			}
			c.pin = f
		}
	} else {
		f, err = os.OpenFile(filepath.Join(t.base, c.incoming()), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	}
	if err != nil {
		c.Token = ""
		return err
	}
	c.StagedID, err = fileID(f)
	if err == nil && c.StagedID == 0 {
		err = errPath
	}
	if err == nil {
		h := sha256.New()
		var n int64
		n, err = copyBytes(io.MultiWriter(f, h), io.LimitReader(r, size+1))
		if err == nil && (n != size || digest(h.Sum(nil)) != c.After.Digest) {
			err = errIncomplete
		}
	}
	if err == nil {
		err = f.Sync()
	}
	if private {
		if err != nil {
			return errors.Join(err, f.Close())
		}
		return nil
	}
	if err = errors.Join(err, f.Close()); err != nil {
		cleanup := t.discard(*c)
		c.Token = ""
		return errors.Join(err, cleanup)
	}
	return nil
}

func (t *Tree) prepare(changes []change, payload map[string][]byte, staged map[string]change) (err error) {
	defer func() {
		if err != nil {
			err = errors.Join(err, t.cleanupStaged(changes))
		}
	}()
	root, err := t.root()
	if err != nil {
		return err
	}
	defer root.Close()
	for i := range changes {
		c := &changes[i]
		if c.Before.Present {
			// Record the original file identity before journaling. Recheck
			// both ID and digest on each move, including recovery.
			f, e := at(root, workPath(c.Name), read, false)
			if e != nil {
				return e
			}
			c.BeforeID, e = fileID(f)
			f.Close()
			if e != nil || c.BeforeID == 0 {
				return errStale
			}
		}
		if !c.After.Present {
			c.Token = rand.Text()
			continue
		}
		if incoming, ok := staged[c.Name]; ok {
			// The journal now owns cleanup, including after failed rollback.
			c.Token, c.StagedID, c.pin = incoming.Token, incoming.StagedID, incoming.pin
			delete(staged, c.Name)
			continue
		}
		data := payload[c.Name]
		if err = t.receive(c, bytes.NewReader(data), int64(len(data)), false); err != nil {
			return err
		}
	}
	return nil
}

// Only a completed commit owns the retired originals. A failed transaction
// can remove its incoming files only after restoring all originals.
func (t *Tree) cleanupRetired(changes []change) (err error) {
	for _, c := range changes {
		if c.Token != "" && c.Before.Present {
			err = errors.Join(err, t.removeVerified(c.backup(), c.Before.Digest, c.BeforeID))
		}
	}
	return err
}

func (t *Tree) cleanupStaged(changes []change) (err error) {
	for _, c := range changes {
		if c.pin != nil {
			err = errors.Join(err, c.pin.Close())
		} else if c.Token != "" && c.After.Present {
			err = errors.Join(err, t.removeVerified(c.incoming(), c.After.Digest, c.StagedID))
		}
	}
	return err
}

func (t *Tree) removeVerified(name string, want digest, id uint64) error {
	f, err := local.PinRemoval(filepath.Join(t.base, name))
	if err != nil {
		return err
	}
	defer f.Close()
	if err = verifySource(f, want, id); err != nil {
		return err
	}
	return local.DeletePinned(f)
}

// Hash before admission, then move those exact handles. They deny writes
// and renames until this batch ends, including while awaiting the ledger.
func applyBatch(root *os.File, changes []change, admit func(func() error) error) error {
	type moveFile struct {
		source      *os.File
		destination string
	}
	var moves []moveFile
	defer func() {
		for _, m := range moves {
			m.source.Close()
		}
	}()
	pin := func(src, dst string, want digest, id uint64) error {
		f, err := verifiedMove(root, src, want, id)
		if err == nil {
			moves = append(moves, moveFile{f, dst})
		}
		return err
	}
	for _, c := range changes {
		name := workPath(c.Name)
		if c.Before.Present {
			if err := pin(name, c.backup(), c.Before.Digest, c.BeforeID); err != nil {
				return err
			}
		}
		if c.After.Present {
			if err := pin(c.incoming(), name, c.After.Digest, c.StagedID); err != nil {
				return err
			}
		}
	}
	return admit(func() error {
		for _, m := range moves {
			if err := renamePinned(root, m.source, m.destination); err != nil {
				return err
			}
		}
		return nil
	})
}

// Only after saving the preparation record can staged bytes outlive
// the process. No live move is permitted until every disposition has
// been cleared and the ordinary pending journal has been published.
func publishStages(changes []change) (err error) {
	for i := range changes {
		if f := changes[i].pin; f != nil {
			var keep byte
			if err == nil {
				err = windows.SetFileInformationByHandle(windows.Handle(f.Fd()), windows.FileDispositionInfo, &keep, 1)
			}
			err = errors.Join(err, f.Close())
			changes[i].pin = nil
		}
	}
	return err
}

// Keep the old file outside work/ when the application edited a replacement
// between move batches. Its random journal token makes the recovery path
// stable across crashes and unique even after several edits to the same name.
// This is a preserved original, never staging or a candidate for cleanup.
func (c change) recovered() string { return "recovered/" + c.Token + "/" + c.Name }

// The original path is occupied, but is no longer a single regular
// file. Do not open a link target, move it or clean it up.
func substituted(err error) bool {
	return errors.Is(err, errPath) || errors.Is(err, windows.STATUS_FILE_IS_A_DIRECTORY) ||
		errors.Is(err, windows.STATUS_NOT_A_DIRECTORY) ||
		errors.Is(err, windows.STATUS_REPARSE_POINT_ENCOUNTERED) ||
		errors.Is(err, windows.STATUS_STOPPED_ON_SYMLINK) ||
		errors.Is(err, windows.STATUS_IO_REPARSE_TAG_NOT_HANDLED)
}

// A failed rename alone proves nothing. Keep known changes without a
// second open. Otherwise propagate a new sharing violation to rollback
// even when the first attempt failed for a different reason.
func (c change) edited(root *os.File, moveErr error) (bool, error) {
	if errors.Is(moveErr, errStale) || substituted(moveErr) {
		return true, nil
	}
	f, err := at(root, workPath(c.Name), read, false)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) || substituted(err) {
			return true, nil
		}
		return false, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return false, err
	}
	if info.Mode().Perm()&0200 == 0 {
		return true, nil
	}
	id, err := fileID(f)
	if err != nil {
		return false, err
	}
	if id == 0 {
		return false, errStale
	}
	if id != c.StagedID {
		return true, nil
	}
	d, _, err := hash(f)
	return d != c.After.Digest, err
}

// Roll back only WinRei's own moves. The original ownership stays unchanged
// so a subsequent inspection reports a PC edit, deletion or unowned arrival
// through the ordinary conflict workflow. A legacy journal cannot establish
// the apply phase and must keep failing closed on any divergence.
func (t *Tree) undo(root *os.File, s state, i int) error {
	c := s.Pending[i]
	applying := s.Phase == "apply"
	name := workPath(c.Name)
	backup := false
	if c.Before.Present {
		_, err := os.Lstat(filepath.Join(t.base, c.backup()))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		backup = err == nil
	}
	// A delete has no staged file to prove an earlier move. A persisted
	// recovery decision must survive a crash on either side of the rename.
	if c.Recover {
		if backup {
			return relocate(root, c.backup(), c.recovered(), c.Before.Digest, c.BeforeID)
		}
		return c.verifyRecovery(root)
	}
	preserve := false
	if c.After.Present {
		_, err := os.Lstat(filepath.Join(t.base, c.incoming()))
		if errors.Is(err, fs.ErrNotExist) {
			if applying && c.Before.Present && !backup {
				// A previous rollback already archived this preimage, then stopped
				// on another path. Never move the user's file on a second attempt.
				return c.verifyRecovery(root)
			}
			if err := relocate(root, name, c.incoming(), c.After.Digest, c.StagedID); err != nil {
				if !applying {
					return err
				}
				edited, checkErr := c.edited(root, err)
				if checkErr != nil || !edited {
					return errors.Join(err, checkErr)
				}
				// The formerly installed file was edited, replaced or deleted.
				// Leave the visible path alone, including an intentional absence.
				preserve = true
			}
		} else if err != nil {
			return err
		}
	}
	if !backup {
		return nil
	}
	// Verify the backup first. A non-replacing rename is the test
	// for an empty destination, with no hash or check-to-move gap.
	original, err := verifiedMove(root, c.backup(), c.Before.Digest, c.BeforeID)
	if err != nil {
		return err
	}
	defer original.Close()
	if !preserve {
		err = renamePinned(root, original, name)
		if err == nil || !applying {
			return err
		}
		if !errors.Is(err, windows.STATUS_OBJECT_NAME_COLLISION) && !errors.Is(err, fs.ErrExist) && !substituted(err) {
			// A directory or reparse point may also deny the rename.
			f, e := at(root, name, read, false)
			if e == nil {
				f.Close()
			} else if !substituted(e) {
				return errors.Join(err, e)
			}
		}
	}
	s.Pending[i].Recover = true
	if err := t.save(s); err != nil {
		// Pending is shared with later undo calls. A retry must
		// publish its intent before it can move the original.
		s.Pending[i].Recover = false
		return err
	}
	// An archive collision is a hard refusal. Never replace either
	// version or redirect this private move back into the live tree.
	return renamePinned(root, original, c.recovered())
}

func (c change) verifyRecovery(root *os.File) error {
	f, err := at(root, c.recovered(), read, false)
	if err != nil {
		return err
	}
	defer f.Close()
	return verifySource(f, c.Before.Digest, c.BeforeID)
}

func (t *Tree) rollback(root *os.File, s state) error {
	// A legacy or partial journal cannot prove ownership. Refuse before
	// moving any live inputs or removing any recovery material.
	for _, c := range s.Pending {
		if c.Before.Present && c.BeforeID == 0 || c.After.Present && c.StagedID == 0 {
			return errStale
		}
	}
	if s.Phase == "incoming" || s.Phase == "retired" {
		return t.finishCleanup(root, s)
	}
	// A compiler may still be reading the first batch. Restore other
	// paths immediately, then retry only sharing violations within one
	// bounded window for the transaction. Never retry the commit.
	var blocked []int
	var failure error
	undo := func(i int) {
		err := t.undo(root, s, i)
		if s.Phase == "apply" && (errors.Is(err, windows.STATUS_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_SHARING_VIOLATION)) {
			blocked = append(blocked, i)
			return
		}
		// The journal fences the workspace until every path succeeds.
		// Keep restoring independent paths, even if one backup is damaged.
		if err != nil && failure == nil {
			failure = err
		}
	}
	for i := range s.Pending {
		undo(i)
	}
	for attempt := 0; len(blocked) > 0; attempt++ {
		if attempt == 5 {
			return errors.Join(failure, errPending)
		}
		time.Sleep((20 * time.Millisecond) << attempt)
		retry := blocked
		blocked = nil
		for _, i := range retry {
			undo(i)
		}
	}
	if failure != nil {
		return failure
	}
	if s.Phase == "" {
		// Legacy transfers may have explicitly released their private file
		// handles. Never adopt a file substituted during that interval.
		if err := t.save(state{Owned: s.Owned, Sizes: s.Sizes}); err != nil {
			return err
		}
		return t.cleanupStaged(s.Pending)
	}
	s.Phase = "incoming"
	if err := t.save(s); err != nil {
		return err
	}
	return t.finishCleanup(root, s)
}

// A cleanup record is already past the live move boundary. Resume only
// the specified private deletions, never replay or reverse the live edit.
// Missing files may have been removed by the kernel or a previous pass.
func (t *Tree) finishCleanup(root *os.File, s state) error {
	for _, c := range s.Pending {
		name, expected, id := c.incoming(), c.After, c.StagedID
		switch s.Phase {
		case "incoming":
			if c.Recover {
				if err := c.verifyRecovery(root); err != nil {
					return err
				}
			}
		case "retired":
			name, expected, id = c.backup(), c.Before, c.BeforeID
		default:
			return errPending
		}
		if expected.Present {
			err := t.removeVerified(name, expected.Digest, id)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
	}
	return t.save(state{Owned: s.Owned, Sizes: s.Sizes})
}

func verifySource(f *os.File, want digest, id uint64) error {
	if actual, err := fileID(f); err != nil || id == 0 || actual != id {
		return errStale
	}
	got, _, err := hash(f)
	if err != nil {
		return err
	}
	if got != want {
		return errStale
	}
	return nil
}

// Move the checked handle, with ReplaceIfExists disabled. A competing
// Windows write or newly created destination must stop the update.
func relocate(root *os.File, src, dst string, want digest, id uint64) error {
	f, err := verifiedMove(root, src, want, id)
	if err != nil {
		return err
	}
	defer f.Close()
	return renamePinned(root, f, dst)
}

func verifiedMove(root *os.File, src string, want digest, id uint64) (*os.File, error) {
	f, err := at(root, src, move, false)
	if err != nil {
		return nil, err
	}
	if err := verifySource(f, want, id); err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return f, nil
}

func renamePinned(root, f *os.File, dst string) error {
	parent := root
	if dir := path.Dir(dst); dir != "." {
		for p := range strings.SplitSeq(dir, "/") {
			next, err := at(parent, p, directory, true)
			if err != nil {
				return err
			}
			defer next.Close()
			parent = next
		}
	}
	name, err := windows.UTF16FromString(path.Base(dst))
	if err != nil || len(name) > 256 {
		return errPath
	}
	// FILE_RENAME_INFORMATION contains a byte count and a UTF-16 leaf.
	var info struct {
		Flags  uint32
		Parent windows.Handle
		Length uint32
		Name   [256]uint16
	}
	info.Parent = windows.Handle(parent.Fd())
	info.Length = uint32(2 * (len(name) - 1))
	copy(info.Name[:], name)
	err = windows.NtSetInformationFile(windows.Handle(f.Fd()), &windows.IO_STATUS_BLOCK{}, (*byte)(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)), windows.FileRenameInformation)
	runtime.KeepAlive(parent)
	return err
}
