package host

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/local"
	"github.com/skt-t1-byungi/winrei/internal/host/tree"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/desktop"
	"golang.org/x/sys/windows"
)

func (h *Host) managed(who access.Principal, k contract.Key, id string, op func(*Job) error) error {
	return h.managedAt(who, k, id, nil, op)
}

func (h *Host) managedAt(who access.Principal, k contract.Key, id string, epoch *string, op func(*Job) error) error {
	run := func() error {
		v, ok := h.registry().Load(h.base(who, k))
		if !ok {
			return ErrInstance
		}
		j := v.(*Job)
		if j.who != who || j.key != k || j.id != id {
			return ErrInstance
		}
		return op(j)
	}
	if epoch != nil {
		return h.grants().AdmitGeneration(who, *epoch, run)
	}
	return h.check(who, k, run)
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
	return h.cancel(who, k, id, force, nil, nil)
}

// vacant reports whether another run could take this workspace right now.
func (h *Host) vacant(who access.Principal, k contract.Key) bool {
	base := h.base(who, k)
	return h.check(who, k, func() error {
		f, err := local.Lock(filepath.Join(base, "workspace.lock"), false)
		if err != nil {
			return ErrBusy
		}
		defer f.Close()
		if _, err = os.Lstat(filepath.Join(base, "active")); !errors.Is(err, os.ErrNotExist) {
			return ErrBusy
		}
		return nil
	}) == nil
}

// Check the incumbent before consuming any replacement input. Repeat the
// check under the policy lock immediately before requesting a graceful close.
func (h *Host) checkReplacement(who access.Principal, req contract.Request, opts Options) error {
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
	return h.managed(who, old.key, old.id, func(active *Job) error {
		return h.matchReplacement(active, old, req)
	})
}

func (h *Host) matchReplacement(active, old *Job, req contract.Request) error {
	if active != old {
		return ErrInstance
	}
	t, err := tree.Open(h.base(old.who, req.Key))
	if err != nil {
		return err
	}
	dir, err := t.Dir(req.Dir)
	if err != nil || !active.child.MatchesLaunch(dir, req.Program) {
		return ErrInstance
	}
	return nil
}

func (h *Host) replace(ctx context.Context, who access.Principal, req contract.Request, opts Options, tr *tree.Transfer, reviewed []tree.Conflict, epoch *string) error {
	old := opts.Replace
	var release func()
	defer func() {
		if release != nil {
			release()
		}
	}()
	return h.cancel(who, old.key, old.id, false, epoch, func(active *Job) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		var err error
		if release, err = tr.PinReplacement(reviewed...); err != nil {
			return errors.Join(ErrConflict, err)
		}
		if err := h.matchReplacement(active, old, req); err != nil {
			return err
		}
		return ctx.Err()
	})
}

func (h *Host) cancel(who access.Principal, k contract.Key, id string, force bool, epoch *string, check func(*Job) error) error {
	var j *Job
	var closeErr error
	err := h.managedAt(who, k, id, epoch, func(active *Job) error {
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
