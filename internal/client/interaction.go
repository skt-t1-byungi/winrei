package client

import (
	"context"
	"crypto/rand"
	"errors"
	"slices"

	"github.com/skt-t1-byungi/winrei/internal/activity"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
)

var ErrNoControl = errors.New("UI Automation requires a compatible Host and an app started with --gui --control")

type controller interface {
	Interact(context.Context, v1.Interaction) (v1.Observation, error)
}

// A failed handshake cannot have sent an interaction. Distinguish it from
// a failed call whose outcome requires reconciliation.
type beforeAction struct{ error }

func (e beforeAction) Unwrap() error { return e.error }

func (h *remote) Interact(ctx context.Context, q v1.Interaction) (v1.Observation, error) {
	var r v1.Observation
	conn, err := h.open(ctx, q.Selection.Target.Key, append(desktopCaps(), v1.ControlCapability))
	if err != nil {
		return r, beforeAction{err}
	}
	defer conn.Close()
	err = conn.Call(ctx, "interact", &q, &r)
	return r, err
}

// Interact binds a request to a recorded run and its current window. Only
// status takes an existing action ID. Never submit a mutation a second time,
// including when the app could have closed as a result of the first.
func (c Client) Interact(ctx context.Context, id string, q v1.Interaction) (v1.Observation, error) {
	var empty v1.Observation
	h, ok := c.Host.(controller)
	if !v1.ControlEnabled || !ok {
		return empty, ErrNoControl
	}
	if q.Selection.Target != (v1.Target{}) || q.Kind != "status" && q.ActionID != "" ||
		q.AutomationID != "" && q.Selection.WindowID == "" {
		return empty, ErrScope
	}
	_, key, err := c.scope()
	if err != nil {
		return empty, err
	}
	entry, err := find(key, id)
	if err != nil {
		return empty, err
	}
	if !entry.GUI || !entry.Control {
		return empty, ErrNoControl
	}
	q.Selection.Target = v1.Target{Key: keyFor(entry), RunID: entry.RunID}
	if q.Kind == "status" {
		// Consult the action even if the job closed or the PC locked.
		if _, err := c.ready(ctx, key, false); err != nil {
			return empty, err
		}
	} else {
		job, windows, err := c.windows(ctx, id)
		if err != nil {
			return empty, err
		}
		if job.Key != keyFor(entry) || entry.RunID != "" && entry.RunID != job.RunID {
			return empty, ErrScope
		}
		q.Selection.Target.RunID = job.RunID
		entry.RunID, entry.State = job.RunID, string(job.State)
		if q.Selection.WindowID == "" && len(windows) == 1 {
			q.Selection.WindowID = windows[0].ID
		}
		if !slices.ContainsFunc(windows, func(w Window) bool { return w.ID == q.Selection.WindowID }) {
			return empty, Choose{Windows: windows}
		}
	}
	write := q.Kind != "elements" && q.Kind != "status"
	if write {
		q.ActionID = rand.Text()
	}
	if !q.Valid() {
		return empty, v1.ErrFrame
	}
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	if write {
		if entry.PendingAction != "" {
			return v1.Observation{Selection: v1.Selection{Target: q.Selection.Target}, ActionID: entry.PendingAction, State: "unknown"}, ErrUnknown
		}
		if err := activity.Action(entry, q.ActionID); err != nil {
			return empty, ErrReceipt
		}
		entry.PendingAction = q.ActionID
	}
	r, err := h.Interact(ctx, q)
	if err == nil && !q.Accepts(&r) {
		err = ErrScope
	}
	if err != nil {
		if !write {
			return empty, err
		}
		// A matched refusal precedes dispatch. A lost or malformed reply
		// might instead mean the action already reached the application.
		fault, refused := errors.AsType[sshwire.Fault](err)
		if _, early := errors.AsType[beforeAction](err); !early && (!refused || fault == "unknown") {
			return v1.Observation{Selection: q.Selection, ActionID: q.ActionID, State: "unknown"}, ErrUnknown
		}
		r = v1.Observation{Selection: q.Selection, ActionID: q.ActionID, State: "rejected"}
	}
	if r.State == "unknown" {
		return r, ErrUnknown
	}
	if q.ActionID != "" && entry.PendingAction == q.ActionID && activity.Action(entry, "") != nil {
		return r, ErrReceipt
	}
	return r, err
}
