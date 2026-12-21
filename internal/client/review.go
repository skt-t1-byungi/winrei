package client

import (
	"context"
	"path/filepath"
	"slices"

	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

type Comparison = workspace.Comparison

var ErrConflictChanged = workspace.ErrConflictChanged

func (c Client) selection(ctx context.Context, requestID string, indices []int, copyOnly bool) (workspace.Options, []workspace.Conflict, error) {
	w, k, err := c.scope()
	if err != nil {
		return w, nil, err
	}
	r, err := find(k, requestID)
	if err != nil || r.RequestID != requestID || !filepath.IsAbs(r.ProjectRoot) || len(indices) == 0 {
		return w, nil, ErrScope
	}
	if r.State != "conflict" {
		return w, nil, ErrConflictChanged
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
	return workspace.ApplyMac(ctx, w, c.Host, selected, func() error {
		// The lease still serializes other reviewers. Preserve progress made by
		// anyone who finished while we waited for the same workspace.
		_, k, err := c.scope()
		if err != nil || k.WorkspaceID != selected[0].WorkspaceID {
			return ErrReceipt
		}
		r, err := find(k, requestID)
		if err != nil || r.State != "conflict" {
			return ErrReceipt
		}
		for _, f := range selected {
			r.Resolved = append(r.Resolved, f.Path)
		}
		if len(r.Resolved) == len(r.Conflicts) {
			r.State = "resolved"
		}
		if activity.Update(r) != nil {
			return ErrReceipt
		}
		return nil
	})
}
