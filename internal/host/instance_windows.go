package host

import (
	"context"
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

// Cancel requests a graceful close first. A console process without an
// addressable window needs explicit force approval. Never rediscover by PID.
func (h *Host) Cancel(who access.Principal, k contract.Key, id string, force bool) error {
	return h.cancel(who, k, id, force, nil, nil)
}

// vacant reports whether another run could take this workspace right now.
func (h *Host) vacant(who access.Principal, k contract.Key) bool {
	base := h.base(who, k)
	return h.check(who, k, func() error {
		f, err := h.takeWorkspace(who, base)
		if err != nil {
			return err
		}
		return f.Close()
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
	if err := ctx.Err(); err != nil {
		return err
	}
	// PinReplacement probes DELETE access on the incumbent's input.
	// Yield any pending audit read before probing, just as for a live
	// commit. The job can still close its watch while we wait for exit.
	if old.syncGrant != nil {
		defer old.syncGrant.watch.SuspendAudit()()
	}
	// Verify staged bytes outside the ledger. Keep the pins through the
	// identity and access checks immediately preceding graceful close.
	release, err := tr.PinReplacement(reviewed...)
	if err != nil {
		return errors.Join(ErrConflict, err)
	}
	defer release()
	return h.cancel(who, old.key, old.id, false, epoch, func(active *Job) error {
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
