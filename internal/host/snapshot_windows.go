//go:build winrei_uia

package host

import (
	"context"
	"crypto/rand"
	"errors"
	"image"
	"time"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/desktop"
	"golang.org/x/sys/windows"
)

// Owned by the run's single reserved operation. Retain neither pixels nor
// a history of tokens. The digest covers the full window, even for a crop.
type visualFrame struct {
	request v1.Snapshot
	id      string
	expires time.Time
	bounds  v1.Rect
	digest  [32]byte
	scale   uint32
}

func (c *control) visualSnapshot(ctx context.Context, q v1.Snapshot) (*v1.Shot, error) {
	h, t := c.gate.host, q.Selection.Target
	var job *Job
	if err := h.managed(c.who, t.Key, t.RunID, func(j *Job) error {
		if j.control == nil || j.targets == nil {
			return access.ErrDenied
		}
		job = j
		return nil
	}); err != nil {
		return nil, err
	}
	select {
	case interactionSlot <- struct{}{}:
	default:
		return nil, ErrBusy
	}
	defer func() { <-interactionSlot }()
	r := job.control
	if err := r.reserve(""); err != nil {
		return nil, err
	}
	defer r.finish("", "")
	r.frame = nil
	check := func() error {
		return h.managedAt(c.who, t.Key, t.RunID, &r.epoch, func(j *Job) error {
			if j != job {
				return ErrInstance
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			return r.checkInput(inputTick())
		})
	}
	if err := check(); err != nil {
		return nil, err
	}
	v := job.targets
	v.mu.Lock()
	w, ok := v.refs[q.Selection.WindowID]
	v.mu.Unlock()
	if !ok {
		return nil, ErrInstance
	}
	var data []byte
	var captureErr error
	f := &visualFrame{request: q, id: rand.Text()}
	for end := time.Now().Add(drawLimit); ; {
		if err := check(); err != nil {
			return nil, err
		}
		if err := job.child.Process().WithHandle(func(raw uintptr) {
			f.scale = desktop.MonitorScale(w)
			data, f.bounds, f.digest, captureErr = desktop.CaptureRegion(windows.Handle(raw), w, q.Region)
		}); err != nil {
			return nil, ErrInstance
		}

		if !errors.Is(captureErr, desktop.ErrBlank) || !time.Now().Before(end) {
			break
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	if f.scale == 0 {
		return nil, ErrStale
	}
	if captureErr != nil {
		return nil, captureErr
	}
	if err := check(); err != nil {
		return nil, err
	}
	slot, err := c.downloadPNG(data)
	if err != nil {
		return nil, err
	}
	f.expires = time.Now().Add(v1.CaptureLifetime)
	r.frame = f
	return &v1.Shot{Selection: q.Selection, PNG: slot, Bounds: f.bounds, ScalePercent: f.scale, CaptureID: f.id}, nil
}

func (f *visualFrame) points(q v1.Interaction) (image.Point, image.Point, error) {
	i := q.Input
	if f == nil || f.id != i.CaptureID || f.request.Selection != q.Selection || !time.Now().Before(f.expires) ||
		min(i.X, i.Y, i.ToX, i.ToY) < 0 || max(i.X, i.ToX) >= f.bounds.Width || max(i.Y, i.ToY) >= f.bounds.Height {
		return image.Point{}, image.Point{}, ErrStale
	}
	base := image.Pt(int(f.bounds.X), int(f.bounds.Y))
	return base.Add(image.Pt(int(i.X), int(i.Y))), base.Add(image.Pt(int(i.ToX), int(i.ToY))), nil
}

func (r *controlRun) dispatch(h windows.Handle, w desktop.Window, q v1.Interaction, f *visualFrame, check, admit func() error) error {
	var from, to image.Point
	if q.Input.CaptureID != "" {
		var err error
		from, to, err = f.points(q)
		if err != nil {
			return err
		}
	}
	from, err := r.engine.PhysicalTarget(h, w, q, from, to)
	if err != nil {
		return err
	}
	if q.Input.CaptureID != "" {
		_, b, digest, err := desktop.CaptureRegion(h, w, f.request.Region)
		if err != nil || b != f.bounds || desktop.MonitorScale(w) != f.scale || digest != f.digest {
			return ErrStale
		}
		before := admit
		admit = func() error {
			if !time.Now().Before(f.expires) {
				return ErrStale
			}
			return before()
		}
	}
	if q.Element != "" {
		guard := check
		check = func() error {
			if err := r.engine.VerifyElement(w, q, from); err != nil {
				return err
			}
			return guard()
		}
	}
	tick, err := desktop.Dispatch(h, w, q, from, to, check, admit)
	r.mu.Lock()
	defer r.mu.Unlock()
	if errors.Is(err, desktop.ErrInputConflict) {
		r.stopped = true
		return ErrConflict
	}
	if err == nil {
		r.tick = tick
	}
	return err
}
