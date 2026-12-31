package client

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"slices"

	"github.com/skt-t1-byungi/winrei/internal/activity"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
)

var ErrNoControl = errors.New("UI Automation requires a compatible Host and an app started with --gui --control")

var ErrNoInput = errors.New("physical input requires a compatible Host and an app started with --gui --control --input")

func controlCaps(caps []string, input bool) []string {
	caps = append(caps, v1.ControlCapability)
	if input {
		caps = append(caps, v1.InputCapability)
	}
	return caps
}

type controller interface {
	Interact(context.Context, v1.Interaction) (v1.Observation, error)
}

// A failed handshake cannot have sent an interaction. Distinguish it from
// a failed call whose outcome requires reconciliation.
type beforeAction struct{ error }

func (e beforeAction) Unwrap() error { return e.error }

func (h *remote) Interact(ctx context.Context, q v1.Interaction) (v1.Observation, error) {
	var r v1.Observation
	conn, err := h.open(ctx, q.Selection.Target.Key, controlCaps(desktopCaps(), q.Physical()))
	if err != nil {
		return r, beforeAction{err}
	}
	defer conn.Close()
	err = conn.Call(ctx, "interact", &q, &r)
	return r, err
}

func (c Client) controlledRun(id string, input bool) (activity.Entry, error) {
	_, key, err := c.scope()
	if err != nil {
		return activity.Entry{}, err
	}
	entry, err := find(key, id)
	if err != nil {
		return activity.Entry{}, err
	}
	if input && !entry.Input {
		return activity.Entry{}, ErrNoInput
	}
	if !entry.GUI || !entry.Control {
		return activity.Entry{}, ErrNoControl
	}
	return entry, nil
}

func (c Client) controlWindow(ctx context.Context, id, window string, entry *activity.Entry) (v1.Selection, error) {
	job, windows, err := c.windows(ctx, id)
	if err != nil {
		return v1.Selection{}, err
	}
	if job.Key != keyFor(*entry) || entry.RunID != "" && entry.RunID != job.RunID {
		return v1.Selection{}, ErrScope
	}
	if window == "" && len(windows) == 1 {
		window = windows[0].ID
	}
	if !slices.ContainsFunc(windows, func(w Window) bool { return w.ID == window }) {
		return v1.Selection{}, Choose{Windows: windows}
	}
	entry.RunID, entry.State = job.RunID, string(job.State)
	return v1.Selection{Target: v1.Target{Key: job.Key, RunID: job.RunID}, WindowID: window}, nil
}

type snapshotter interface {
	Snapshot(context.Context, v1.Snapshot) (v1.Shot, []byte, error)
}

// Snapshot publishes the PNG and its coordinate reference together. Never
// substitute a plain capture when the Host refuses the requested snapshot.
func (c Client) Snapshot(ctx context.Context, id, window, dest string, region v1.Rect) (v1.Shot, error) {
	h, ok := c.Host.(snapshotter)
	if !v1.ControlEnabled || !ok {
		return v1.Shot{}, ErrNoControl
	}
	q := v1.Snapshot{Region: region}
	if !q.ValidRegion() {
		return v1.Shot{}, v1.ErrFrame
	}
	entry, err := c.controlledRun(id, false)
	if err != nil {
		return v1.Shot{}, err
	}
	q.Selection, err = c.controlWindow(ctx, id, window, &entry)
	if err != nil {
		return v1.Shot{}, err
	}
	if !q.Valid() {
		return v1.Shot{}, v1.ErrFrame
	}
	var shot v1.Shot
	err = saveNew(dest, func(dst io.Writer) error {
		r, data, err := h.Snapshot(ctx, q)
		if err != nil {
			return c.explain(ctx, id, err)
		}
		if !q.Accepts(&r) || r.PNG.Size != int64(len(data)) {
			return v1.ErrFrame
		}
		shot = r
		return writePNG(dst, data, int(r.Bounds.Width), int(r.Bounds.Height))
	})
	if err != nil {
		return v1.Shot{}, err
	}
	return shot, nil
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
	entry, err := c.controlledRun(id, q.Physical())
	if err != nil {
		return empty, err
	}
	write := q.Kind != "elements" && q.Kind != "status"
	if write && entry.PendingAction != "" {
		target := v1.Target{Key: keyFor(entry), RunID: entry.RunID}
		return v1.Observation{Selection: v1.Selection{Target: target}, ActionID: entry.PendingAction, State: "unknown"}, ErrUnknown
	}
	if q.Kind == "status" {
		// Consult the action even if the job closed or the PC locked.
		q.Selection.Target = v1.Target{Key: keyFor(entry), RunID: entry.RunID}
		if _, err := c.ready(ctx, keyFor(entry), false); err != nil {
			return empty, err
		}
	} else {
		q.Selection, err = c.controlWindow(ctx, id, q.Selection.WindowID, &entry)
		if err != nil {
			return empty, err
		}
	}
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
