package host

import (
	"errors"
	"strings"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/tree"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/desktop"
	"golang.org/x/sys/windows"
)

func (h *Host) managed(who access.Principal, k contract.Key, id string, op func(*Job) error) error {
	return h.check(who, k, func() error {
		v, ok := h.active.Load(h.base(who, k))
		if !ok {
			return ErrInstance
		}
		j := v.(*Job)
		if j.who != who || j.key != k || j.id != id {
			return ErrInstance
		}
		return op(j)
	})
}

func (h *Host) instance(who access.Principal, k contract.Key, id string, op func(*Job, windows.Handle) error) error {
	return h.managed(who, k, id, func(j *Job) error {
		var err error
		if e := j.child.Process().WithHandle(func(handle uintptr) { err = op(j, windows.Handle(handle)) }); e != nil {
			return ErrInstance
		}
		return err
	})
}

func (h *Host) Windows(who access.Principal, k contract.Key, id string) (list []desktop.Window, err error) {
	err = h.instance(who, k, id, func(j *Job, handle windows.Handle) error {
		if !j.gui {
			return ErrInstance
		}
		var e error
		list, e = desktop.List(handle)
		return e
	})
	return
}

func (h *Host) Move(who access.Principal, k contract.Key, id string, w desktop.Window, x, y, width, height int) error {
	return h.instance(who, k, id, func(j *Job, handle windows.Handle) error {
		if !j.gui {
			return ErrInstance
		}
		return desktop.Move(handle, w, x, y, width, height)
	})
}

func (h *Host) Capture(who access.Principal, k contract.Key, id string, w desktop.Window) (data []byte, err error) {
	err = h.instance(who, k, id, func(j *Job, handle windows.Handle) error {
		if !j.gui {
			return ErrInstance
		}
		var e error
		data, e = desktop.Capture(handle, w)
		return e
	})
	return
}

// Cancel requests a graceful close first. A console process without an
// addressable window needs explicit force approval. Never rediscover by PID.
func (h *Host) Cancel(who access.Principal, k contract.Key, id string, force bool) error {
	return h.cancel(who, k, id, force, nil)
}

// replace authorizes only a graceful close. Check the active object in the
// same admission as the close request, before the caller attempts any sync.
func (h *Host) replace(who access.Principal, req contract.Request, opts Options, in Input) error {
	old := opts.Replace
	if old == nil || !opts.GUI || opts.Existing || !old.gui || old.who != who ||
		old.key.DeviceID != req.DeviceID || old.key.WorkspaceID != req.WorkspaceID ||
		old.key.RequestID == req.RequestID {
		return ErrInstance
	}
	for _, arg := range req.Args {
		if strings.IndexByte(arg, 0) >= 0 {
			return ErrInstance
		}
	}
	return h.cancel(who, old.key, old.id, false, func(active *Job) error {
		if active != old {
			return ErrInstance
		}
		t, err := tree.Open(h.base(who, req.Key))
		if err != nil {
			return err
		}
		dir, err := t.Dir(req.Dir)
		if err != nil || !active.child.MatchesLaunch(dir, req.Program) {
			return ErrInstance
		}
		files, sizes, err := in.plan(req.InputID)
		if err != nil {
			return err
		}
		tr, err := t.Stage(files, sizes, nil)
		if err != nil {
			return err
		}
		defer tr.Close()
		return tr.Check(in.Reviewed...)
	})
}

func (h *Host) cancel(who access.Principal, k contract.Key, id string, force bool, check func(*Job) error) error {
	var j *Job
	var closeErr error
	err := h.managed(who, k, id, func(active *Job) error {
		if check != nil {
			if err := check(active); err != nil {
				return err
			}
		}
		j = active
		if err := j.child.Process().WithHandle(func(handle uintptr) { closeErr = desktop.Close(windows.Handle(handle)) }); err != nil {
			closeErr = errors.New("main process exited; remaining descendants require explicit force approval")
		}
		return nil
	})
	if err != nil {
		return err
	}
	if closeErr == nil {
		select {
		case <-j.done:
			return j.err
		case <-time.After(3 * time.Second):
			closeErr = errors.New("process has not confirmed graceful exit")
		}
	}
	if !force {
		return closeErr
	}
	err = h.managed(who, k, id, func(active *Job) error {
		return active.child.StopFamily()
	})
	if err != nil {
		return err
	}
	select {
	case <-j.done:
		return j.err
	case <-time.After(5 * time.Second):
		return errors.New("termination unconfirmed; look up the original request")
	}
}
