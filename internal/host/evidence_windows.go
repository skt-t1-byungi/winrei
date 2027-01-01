package host

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/host/process"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"golang.org/x/sys/windows"
)

// Only an observed, still-live direct process permits a running reply.
// A durable reservation and a remaining child are both insufficient.
func (j *Job) running() bool {
	alive := false
	err := j.child.Process().WithHandle(func(handle uintptr) {
		status, e := windows.WaitForSingleObject(windows.Handle(handle), 0)
		alive = e == nil && status == uint32(windows.WAIT_TIMEOUT)
	})
	return err == nil && alive
}

func (c *control) observe(r contract.Result, j *Job) contract.Result {
	if r.State == contract.Unknown && j != nil && j.id == r.RunID && c.has("live") && j.running() {
		r.State = "running"
		r.Reason = ""
	}
	switch r.State {
	case contract.Unknown:
		r.Reason = "unknown"
	case contract.LaunchFailed:
		if r.Reason != contract.BatchFile && r.Reason != contract.ProgramNotFound {
			r.Reason = contract.NotStarted // also for the sentence of an earlier Host
		}
	}
	return r
}

func (c *control) start(ctx context.Context, q v1.Start) (*contract.Result, error) {
	g := c.gate
	select {
	case g.jobs <- struct{}{}:
	default:
		return nil, ErrBusy
	}
	j, r, err := c.lease.Start(ctx, q)
	// Even on refusal, require a fresh lease for another attempt. Close
	// still acknowledges the observer ID after a successful handoff.
	c.lease.Close()
	if j == nil {
		<-g.jobs
		if r.State != contract.LaunchFailed && r.State != contract.Unknown {
			if err == nil {
				err = ErrLookup
			}
			return nil, err
		}
	} else {
		defer func(j *Job) {
			select {
			case <-j.Done():
				<-g.jobs
			default:
				go func() { <-j.Done(); <-g.jobs }()
			}
		}(j)
		if q.Mode == "foreground" {
			s := Session{h: g.host, who: c.who}
			r, _ = s.observe(ctx, j, r)
			j = nil
		}
	}
	r = c.observe(r, j)
	if c.hello.CheckResult(q.Request, nil, r) != nil {
		return nil, ErrLookup
	}
	return &r, nil
}

func (c *control) lookup(key contract.Key, input, run string) (*contract.Result, error) {
	r, j, err := c.gate.host.Lookup(c.who, key)
	if err != nil {
		return nil, err
	}
	if input != "" && r.VerifiedInputID != input || run != "" && r.RunID != run {
		return nil, ErrStale
	}
	r = c.observe(r, j)
	req := contract.Request{Key: key, InputID: r.VerifiedInputID, Dir: ".", Program: "redacted"}
	if c.hello.CheckResult(req, nil, r) != nil {
		return nil, ErrLookup
	}
	return &r, nil
}

// stop is the user's explicit request to force, so it also ends children that
// outlived a recorded exit. Only an empty job and a free workspace confirm it.
func (c *control) stop(q v1.Target) (*contract.Result, error) {
	before, err := c.lookup(q.Key, "", q.RunID)
	if err != nil {
		return nil, err
	}
	h := c.gate.host
	// The run may also have ended on its own. Judge by what is left of it.
	gone := h.Cancel(c.who, q.Key, q.RunID, true) == nil || h.vacant(c.who, q.Key)
	if gone {
		after, err := c.lookup(q.Key, before.VerifiedInputID, q.RunID)
		if err == nil && after.State == contract.Exited && after.Exit != nil {
			return after, nil
		}
	}
	before.State, before.Exit, before.Reason = contract.Unknown, nil, "unknown"
	return before, nil
}

func (c *control) evidence(f v1.Frame) (any, error) {
	h := c.gate.host
	s := &Session{h: h, who: c.who}
	switch q := f.Body.(type) {
	case *v1.Log:
		if q.LogRef != q.Target.RunID {
			return nil, ErrStale
		}
		l, err := h.Logs(c.who, q.Target.Key, q.LogRef)
		if errors.Is(err, ErrInstance) {
			return nil, os.ErrNotExist
		}
		tail := c.has("tail")
		return &v1.Logs{Stdout: l.Stdout.excerpt(process.LogLimit, tail), Stderr: l.Stderr.excerpt(process.LogLimit, tail)}, err
	case *v1.Target:
		if f.Op == "stop" {
			return c.stop(*q)
		}
		if f.Op == "cancel" {
			before, err := c.lookup(q.Key, "", q.RunID)
			if err != nil {
				return nil, err
			}
			if before.Exit != nil {
				return before, nil
			}
			// A graceful request is not proof of cancellation. Observe the same
			// instance again, even if WM_CLOSE was ignored or the process raced us.
			h.Cancel(c.who, q.Key, q.RunID, false)
			after, err := c.lookup(q.Key, before.VerifiedInputID, q.RunID)
			if err != nil {
				before.State = contract.Unknown
				before.Exit = nil
				before.Reason = "unknown"
				return before, nil
			}
			return after, nil
		}
		list, err := s.List(q.Key, q.RunID)
		if err != nil {
			return nil, err
		}
		out := &v1.List{Target: *q, Windows: make([]v1.Window, 0, len(list))}
		for _, w := range list {
			out.Windows = append(out.Windows, v1.Window{ID: w.Ref, Title: w.Title, Minimized: w.Minimized, Bounds: v1.Rect{X: int32(w.X), Y: int32(w.Y), Width: int32(w.Width), Height: int32(w.Height)}})
		}
		return out, nil
	case *v1.Placement:
		s.key, s.run = q.Selection.Target.Key, q.Selection.Target.RunID
		b := q.Bounds
		return &v1.Empty{}, s.Move(q.Selection.WindowID, int(b.X), int(b.Y), int(b.Width), int(b.Height))
	case *v1.Selection:
		s.key, s.run = q.Target.Key, q.Target.RunID
		png, err := s.Capture(q.WindowID)
		if err != nil {
			return nil, err
		}
		slot, err := c.downloadPNG(png)
		return &v1.Image{Selection: *q, PNG: slot}, err
	}
	return nil, v1.ErrFrame
}

func (c *control) downloadPNG(png []byte) (v1.Slot, error) {
	file := workspace.File{Size: int64(len(png)), SHA256: fmt.Sprintf("%x", sha256.Sum256(png))}
	return c.store.Download(file, io.NopCloser(bytes.NewReader(png)))
}
