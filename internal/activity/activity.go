// Package activity shares bounded, local job receipts between the Mac CLI
// and menu bar. Never store commands, file contents, keys or raw output here.
package activity

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/localfs"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

type Entry struct {
	Background                                                    bool `json:",omitempty"`
	GUI                                                           bool
	LiveSelection                                                 string `json:"liveSelection,omitempty"`
	Control                                                       bool   `json:"control,omitempty"`
	Input                                                         bool   `json:"physicalInput,omitempty"`
	PendingAction                                                 string `json:"pendingAction,omitempty"`
	ProgramHash                                                   string
	DeviceID, WorkspaceID, RequestID, RunID, State, Problem, Path string
	Updated                                                       time.Time
	InputID                                                       string
	Conflict                                                      *workspace.Conflict
	ExitCode                                                      *uint32
	// Review details stay in local receipts, outside model-facing jobs output.
	ProjectRoot string               `json:"-"`
	Conflicts   []workspace.Conflict `json:"-"`
	Resolved    []string             `json:"-"`
	// UsedPC holds the resolved paths where the PC version stayed. Trash names
	// the folder in this Mac's Trash with the files that were replaced.
	UsedPC []string `json:"-"`
	Trash  string   `json:"-"`
	// Once holds the conflicting paths that this one request was allowed to
	// send. Settling its conflict is still the same request.
	Once []string `json:"-"`
	// Withheld holds the sensitive files that the job ran without. They matter
	// if it fails.
	Withheld []string `json:"-"`
	// waiter is the CLI that waits for the result, or 0. Only save sets it.
	waiter int
}

type diskEntry struct {
	Entry
	ProjectRoot string               `json:",omitempty"`
	Conflicts   []workspace.Conflict `json:",omitempty"`
	Resolved    []string             `json:",omitempty"`
	UsedPC      []string             `json:",omitempty"`
	Trash       string               `json:",omitempty"`
	Once        []string             `json:",omitempty"`
	Withheld    []string             `json:",omitempty"`
	Waiter      int                  `json:",omitempty"`
}

func waits(pid int) bool {
	if pid == 0 {
		return false
	}
	p, err := os.FindProcess(pid)
	return err != nil || !errors.Is(p.Signal(syscall.Signal(0)), os.ErrProcessDone)
}

// abandoned reports whether the CLI ended before it could save a result, so
// that stays unknown until someone asks the PC.
func (e Entry) abandoned() bool {
	switch e.State {
	case "submitting":
		return !waits(e.waiter)
	case "running": // what another CLI heard while the first one was waiting
		return !e.Background && !e.GUI && e.waiter != 0 && !waits(e.waiter)
	}
	return false
}

func directory() (string, error) {
	config, e := os.UserConfigDir()
	if e != nil {
		return "", e
	}
	return filepath.Join(config, "WinRei", "activity"), nil
}

func validID(s string) bool {
	return len(s) >= 26 && len(s) <= 128 && strings.Trim(s, "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567") == ""
}

func Recent() ([]Entry, error) {
	dir, e := directory()
	if e != nil {
		return nil, e
	}
	files, e := os.ReadDir(dir)
	list := []Entry{}
	if errors.Is(e, os.ErrNotExist) {
		return list, nil
	}
	if e != nil {
		return nil, e
	}
	for _, f := range files {
		if !f.Type().IsRegular() || !validID(f.Name()) {
			continue
		}
		b, e := os.ReadFile(filepath.Join(dir, f.Name()))
		if errors.Is(e, os.ErrNotExist) {
			continue
		}
		if e != nil {
			return nil, e
		}
		var entry diskEntry
		if json.Unmarshal(b, &entry) != nil || entry.RequestID != f.Name() {
			return nil, errors.New("invalid activity record")
		}
		entry.Entry.ProjectRoot, entry.Entry.Conflicts, entry.Entry.Resolved = entry.ProjectRoot, entry.Conflicts, entry.Resolved
		entry.Entry.UsedPC, entry.Entry.Trash, entry.Entry.Once, entry.Entry.Withheld = entry.UsedPC, entry.Trash, entry.Once, entry.Withheld
		if entry.Entry.waiter = entry.Waiter; entry.abandoned() {
			entry.Entry.State = "unknown"
		}
		list = append(list, entry.Entry)
	}
	slices.SortFunc(list, func(a, b Entry) int { return b.Updated.Compare(a.Updated) })
	return list, nil
}

var ErrChanged = errors.New("receipt already identifies a different run or outcome")

// An older lookup can arrive after another CLI has recorded completion.
// Never let it change the accepted input, replace the run or revive a job.
func (previous Entry) accepts(next Entry, clearing bool) bool {
	if previous.DeviceID != next.DeviceID || previous.WorkspaceID != next.WorkspaceID ||
		previous.InputID != next.InputID || previous.RunID != "" && previous.RunID != next.RunID {
		return false
	}
	if clearing {
		return true // save compares the exact run and pending action below.
	}
	switch previous.State {
	case "submitting", "unknown", "running":
		return next.State != "submitting"
	case "conflict":
		return next.State == "conflict" || next.State == "resolved"
	default:
		if previous.State != next.State {
			return false
		}
		if previous.ExitCode == nil || next.ExitCode == nil {
			return previous.ExitCode == next.ExitCode
		}
		return *previous.ExitCode == *next.ExitCode
	}
}

// Update requires an existing receipt even when the submitting process
// still holds its original, unstamped entry.
func Update(entry Entry) error { return save(entry, true, false, nil) }

// Learn is Update for an outcome that nobody waited for. The receipt keeps its
// time, because the job ended at some unknown moment before now. So it also
// stays below what was run after it, such as a conflict that needs an answer.
func Learn(entry Entry) error { return save(entry, true, true, nil) }

func Save(entry Entry) error { return save(entry, false, false, nil) }

// Action records only the identity of an unconfirmed action. A concurrent
// process lookup must never clear it, nor may a late reply clear a newer ID.
func Action(entry Entry, next string) error {
	if !entry.Control || entry.RunID == "" || (next == "") == (entry.PendingAction == "") ||
		next != "" && (!validID(next) || entry.State != "running") {
		return ErrChanged
	}
	return save(entry, true, true, &next)
}

func save(entry Entry, updating, keepTime bool, action *string) error {
	if !validID(entry.RequestID) || entry.DeviceID == "" || entry.WorkspaceID == "" {
		return errors.New("missing receipt identity")
	}
	dir, e := directory()
	if e != nil {
		return e
	}
	if e = os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	// Serialize the local check, replacement and pruning only. A network
	// request can outlive this process and must never hold this lock.
	lock, e := localfs.LockDir(dir)
	if e != nil {
		return e
	}
	defer lock.Close()
	entries, e := Recent()
	if e != nil {
		return e
	}
	i := slices.IndexFunc(entries, func(prior Entry) bool { return prior.RequestID == entry.RequestID })
	entry.waiter = os.Getpid()
	now := time.Now().UTC()
	if i >= 0 {
		// Clearing a matching delivery must preserve a newer terminal
		// process outcome even if the reply predates that observation.
		clearing := action != nil && *action == ""
		if entries[i].LiveSelection != entry.LiveSelection || entries[i].Control != entry.Control || entries[i].Input != entry.Input || !entries[i].accepts(entry, clearing) {
			return ErrChanged
		}
		if action != nil {
			if entries[i].PendingAction != entry.PendingAction || entries[i].RunID != entry.RunID || *action != "" && entries[i].State != "running" {
				return ErrChanged
			}
			entry = entries[i]
			entry.PendingAction = *action
		} else {
			entry.PendingAction = entries[i].PendingAction
		}
		if entry.waiter = entries[i].waiter; !waits(entry.waiter) {
			entry.waiter = 0
		}
		if keepTime {
			now = entries[i].Updated
		}
		entries = slices.Delete(entries, i, i+1)
	} else if updating || !entry.Updated.IsZero() {
		return ErrChanged // pruned during lookup
	}
	f, e := os.CreateTemp(dir, ".receipt-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	entry.Updated = now
	e = json.NewEncoder(f).Encode(diskEntry{entry, entry.ProjectRoot, entry.Conflicts, entry.Resolved, entry.UsedPC, entry.Trash, entry.Once, entry.Withheld, entry.waiter})
	if closeErr := f.Close(); e == nil {
		e = closeErr
	}
	if e != nil {
		return e
	}
	if e = os.Rename(f.Name(), filepath.Join(dir, entry.RequestID)); e != nil {
		return e
	}
	const limit = 100
	// Reserve one slot for the receipt just written.
	for i, item := range entries {
		if i < limit-1 || item.State == "running" || item.State == "unknown" || item.State == "submitting" {
			continue
		}
		if e = os.Remove(filepath.Join(dir, item.RequestID)); e != nil && !errors.Is(e, os.ErrNotExist) {
			return e
		}
	}
	return nil
}

// Expand finds the full request or run ID that starts with prefix, at least
// four characters in any case. Several jobs give an Ambiguous and none gives
// ErrNoRecord. A full request ID is accepted without a record.
func Expand(prefix string) (string, error) {
	jobs, err := Recent()
	if err != nil {
		return "", err
	}
	starts := func(id string) bool {
		return len(prefix) >= 4 && len(id) >= len(prefix) && strings.EqualFold(id[:len(prefix)], prefix)
	}
	var id string
	var found Ambiguous
	for _, j := range jobs {
		if prefix == j.RequestID || prefix != "" && prefix == j.RunID {
			return prefix, nil
		}
		switch {
		case starts(j.RequestID):
			id = j.RequestID
		case starts(j.RunID):
			id = j.RunID
		default:
			continue
		}
		found = append(found, j)
	}
	switch {
	case len(found) > 1:
		return "", found
	case len(found) == 1:
		return id, nil
	case validID(prefix):
		return prefix, nil
	}
	return "", ErrNoRecord
}

// Ambiguous lists the jobs whose IDs start with the same characters.
type Ambiguous []Entry

func (Ambiguous) Error() string { return "several jobs start with this ID" }

var ErrNoRecord = errors.New("no job with this ID on this Mac")
