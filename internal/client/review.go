package client

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/contract"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

type (
	Comparison = workspace.Comparison
	// Refused and NotRestored are errors of Settle.
	Refused     = workspace.Refused
	NotRestored = workspace.NotRestored
)

var (
	ErrConflictChanged = workspace.ErrConflictChanged
	// ErrReviewIncomplete is also an ErrConflictChanged. Comparing the same
	// conflicts again cannot help, only running the command again.
	ErrReviewIncomplete = workspace.ErrIncomplete
	ErrNotApplied       = workspace.ErrNotApplied
	ErrUnconfirmed      = workspace.ErrUnconfirmed
	ErrTrash            = errors.New("could not move the replaced files to the Trash of this Mac, so nothing was replaced")
	ErrNoAdopt          = errors.New("WinRei on this PC cannot settle a file that it did not receive from this Mac; update it there")
)

// pending returns the receipt of an unsettled conflict and all of its files.
func (c Client) pending(requestID string) (w workspace.Options, k contract.Key, r activity.Entry, err error) {
	if w, k, err = c.scope(); err != nil {
		return w, k, r, err
	}
	r, err = find(k, requestID)
	if err != nil || r.RequestID != requestID || !filepath.IsAbs(r.ProjectRoot) {
		return w, k, r, ErrScope
	}
	if r.State != "conflict" {
		return w, k, r, ErrConflictChanged
	}
	return w, k, r, nil
}

func (c Client) selection(ctx context.Context, requestID string, indices []int, copyOnly bool) (workspace.Options, []workspace.Conflict, error) {
	w, k, r, err := c.pending(requestID)
	if err != nil {
		return w, nil, err
	}
	if len(indices) == 0 {
		return w, nil, ErrScope
	}
	var selected []workspace.Conflict
	for _, i := range indices {
		if i < 0 || i >= len(r.Conflicts) {
			return w, nil, ErrScope
		}
		f := r.Conflicts[i]
		if f.WorkspaceID != k.WorkspaceID {
			return w, nil, ErrScope
		}
		if slices.Contains(r.Resolved, f.Path) {
			return w, nil, ErrConflictChanged
		}
		selected = append(selected, f)
	}
	if err = c.checkScope(ctx, k); err != nil {
		return w, nil, err
	}
	if !copyOnly {
		if err = c.prepare(ctx, &w, k); err != nil {
			return w, nil, err
		}
	} else {
		// Recovering a PC copy does not require renewing a one-shot send grant.
		w.CheckAccess = func() error { return c.checkScope(ctx, k) }
	}
	return w, selected, nil
}

func (c Client) Review(ctx context.Context, requestID string, index int) (Comparison, error) {
	w, selected, err := c.selection(ctx, requestID, []int{index}, false)
	if err != nil {
		return Comparison{}, err
	}
	return workspace.Review(ctx, w, c.Host, selected[0])
}

func (c Client) SaveCopy(ctx context.Context, requestID string, index int, dest string) error {
	w, selected, err := c.selection(ctx, requestID, []int{index}, true)
	if err != nil {
		return err
	}
	return workspace.Recover(ctx, w, c.Host, selected[0], dest)
}

// Side is the version of a conflicting file that stays.
type Side string

const (
	KeepMac Side = "mac"
	KeepPC  Side = "pc"
)

// Settle applies one decision per conflict of the receipt, in its order, all
// at once or not at all. Every version that disappears goes to the Trash of
// this Mac first, and the receipt says where. It never reruns the command.
func (c Client) Settle(ctx context.Context, requestID string, sides []Side) error {
	w, k, r, err := c.pending(requestID)
	if err != nil {
		return err
	}
	if len(sides) != len(r.Conflicts) {
		return ErrScope
	}
	tx := &remote{settling: true}
	var choices []workspace.Choice
	for i, f := range r.Conflicts {
		if sides[i] != KeepMac && sides[i] != KeepPC || f.WorkspaceID != k.WorkspaceID {
			return ErrScope
		}
		// An earlier version could settle one file at a time.
		if !slices.Contains(r.Resolved, f.Path) {
			choices = append(choices, workspace.Choice{Conflict: f, UsePC: sides[i] == KeepPC})
			tx.adopt = tx.adopt || f.Owned == nil
		}
	}
	if len(choices) == 0 {
		return ErrConflictChanged
	}
	if base, ok := c.Host.(*remote); ok {
		tx.open = base.open
		c.Host = tx
	}
	if err := c.checkScope(ctx, k); err != nil {
		return err
	}
	if err := c.prepare(ctx, &w, k); err != nil {
		return err
	}
	err = workspace.Settle(ctx, w, c.Host, choices, func(dir string) error {
		if c.Trash == nil {
			return ErrTrash
		}
		place, err := c.Trash(dir)
		if err == nil {
			// Also a crash after this must leave a hint where the files are.
			r.Trash = abbreviate(place)
			err = activity.Update(r)
		}
		if err != nil {
			return fmt.Errorf("%w: %w", ErrTrash, err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	return markResolved(k, map[string]bool{requestID: true}, choices, r.Trash)
}

func abbreviate(name string) string {
	if home, err := os.UserHomeDir(); err == nil {
		if rest, ok := strings.CutPrefix(name, home+"/"); ok {
			return "~/" + rest
		}
	}
	return name
}

func (c Client) ApplyMac(ctx context.Context, requestID string, indices []int) error {
	w, selected, err := c.selection(ctx, requestID, indices, false)
	if err != nil {
		return err
	}
	for _, f := range selected {
		if f.Owned == nil || f.Mac == nil {
			return ErrScope
		}
	}
	k := contract.Key{DeviceID: w.DeviceID, WorkspaceID: selected[0].WorkspaceID}
	return workspace.ApplyMac(ctx, w, c.Host, selected, func() error {
		return markResolved(k, map[string]bool{requestID: true}, macVersions(selected), "")
	})
}

func macVersions(files []workspace.Conflict) (choices []workspace.Choice) {
	for _, f := range files {
		choices = append(choices, workspace.Choice{Conflict: f})
	}
	return choices
}

// Consume each exact version in all pending receipts for this checkout.
// Another unsuccessful run can have recorded the same conflict. Marking
// only the most recent receipt would make an old decision reusable.
func markResolved(k contract.Key, required map[string]bool, choices []workspace.Choice, trash string) error {
	entries, err := activity.Recent()
	if err != nil {
		return ErrReceipt
	}
	approved := make(map[string]workspace.Choice, len(choices))
	for _, c := range choices {
		approved[c.Path] = c
	}
	for _, entry := range entries {
		if entry.State != "conflict" || entry.DeviceID != k.DeviceID || entry.WorkspaceID != k.WorkspaceID {
			continue
		}
		files := entry.Conflicts
		if len(files) == 0 && entry.Conflict != nil {
			files = []workspace.Conflict{*entry.Conflict}
		}
		before := len(entry.Resolved)
		for _, f := range files {
			if choice, ok := approved[f.Path]; ok && reflect.DeepEqual(f, choice.Conflict) && !slices.Contains(entry.Resolved, f.Path) {
				entry.Resolved = append(entry.Resolved, f.Path)
				if choice.UsePC {
					entry.UsedPC = append(entry.UsedPC, f.Path)
				}
			}
		}
		if len(entry.Resolved) == before {
			continue
		}
		if len(entry.Resolved) == len(files) {
			entry.State = "resolved"
		}
		entry.Trash = cmp.Or(trash, entry.Trash)
		if activity.Update(entry) != nil {
			return ErrReceipt
		}
		delete(required, entry.RequestID)
	}
	if len(required) > 0 {
		return ErrReceipt
	}
	return nil
}

// A choice identifies one reviewed version, never every file in a receipt.
// Preserve the original unqualified ID as the first conflict only.
func conflictAt(k contract.Key, choice string) (*workspace.Conflict, error) {
	id, n, indexed := strings.Cut(choice, ":")
	entry, err := find(k, id)
	if err != nil || entry.RequestID != id || entry.State != "conflict" || entry.Conflict == nil {
		return nil, ErrScope
	}
	f := entry.Conflict
	if indexed {
		i, err := strconv.Atoi(n)
		if err != nil || i <= 0 || i > len(entry.Conflicts) || strconv.Itoa(i) != n {
			return nil, ErrScope
		}
		f = &entry.Conflicts[i-1]
	}
	if f.WorkspaceID != k.WorkspaceID || slices.Contains(entry.Resolved, f.Path) {
		return nil, ErrConflictChanged
	}
	return f, nil
}

type ConflictChoice struct{ ID, Path string }

func (c Client) ConflictList(id string) ([]ConflictChoice, error) {
	_, k, err := c.scope()
	if err != nil {
		return nil, err
	}
	e, err := find(k, id)
	if err != nil || e.RequestID != id || e.Conflict == nil || (e.State != "conflict" && e.State != "resolved") {
		return nil, ErrScope
	}
	if e.State == "resolved" {
		return []ConflictChoice{}, nil
	}
	if len(e.Conflicts) == 0 {
		return []ConflictChoice{{id, e.Conflict.Path}}, nil
	}
	choices := make([]ConflictChoice, 0, len(e.Conflicts))
	for i, f := range e.Conflicts {
		if !slices.Contains(e.Resolved, f.Path) {
			choices = append(choices, ConflictChoice{id + ":" + strconv.Itoa(i+1), f.Path})
		}
	}
	return choices, nil
}
