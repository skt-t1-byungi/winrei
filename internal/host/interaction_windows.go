//go:build winrei_uia

package host

import (
	"context"
	"os"
	"sync"
	"time"
	"unsafe"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/desktop"
	"golang.org/x/sys/windows"
)

// One UIA call per desktop worker. A stuck provider keeps this slot, never
// the policy lock. The tray, cancellation and action lookup remain available.
var interactionSlot = make(chan struct{}, 1)
var lastInput = windows.NewLazySystemDLL("user32.dll").NewProc("GetLastInputInfo")

func inputTick() (uint32, error) {
	info := struct{ size, tick uint32 }{size: 8}
	if ok, _, _ := lastInput.Call(uintptr(unsafe.Pointer(&info))); ok == 0 {
		return 0, access.ErrDenied
	}
	return info.tick, nil
}

// The grant belongs to this launch and its original pause generation. It
// cannot be rearmed by reconnecting, relisting windows or resuming the Host.
type controlRun struct {
	epoch                 string
	input                 bool
	frame                 *visualFrame
	tick                  uint32
	mu                    sync.Mutex
	closed, busy, stopped bool
	actions               map[string]string // delivery only, no values or UI text
	window                string
	engine                desktop.Automation
}

func newControlRun(epoch string, input bool) (*controlRun, error) {
	tick, err := inputTick()
	if err != nil {
		return nil, err
	}
	return &controlRun{epoch: epoch, input: input, tick: tick, actions: make(map[string]string)}, nil
}

func (r *controlRun) close() {
	r.mu.Lock()
	r.closed = true
	idle := !r.busy
	r.mu.Unlock()
	if idle {
		go r.engine.Close()
	}
}

func (r *controlRun) reserve(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return ErrInstance
	}
	if id != "" && r.actions[id] != "" {
		return ErrLookup
	}
	if r.stopped {
		return ErrConflict
	}
	if r.busy {
		return ErrBusy
	}
	if id != "" {
		// Never evict a receipt while a run can still accept actions.
		if len(r.actions) >= 4096 {
			return ErrCapacity
		}
		r.actions[id] = "unknown"
	}
	r.busy = true
	return nil
}

func (r *controlRun) finish(id, state string) {
	r.mu.Lock()
	if id != "" {
		r.actions[id] = state
		if state == "unknown" {
			r.stopped = true
		}
	}
	r.busy = false
	closed := r.closed
	r.mu.Unlock()
	if closed {
		r.engine.Close()
	}
}

func (r *controlRun) checkInput(tick uint32, err error) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return ErrInstance
	}
	if err != nil || tick != r.tick || r.stopped {
		r.stopped = true
		return ErrConflict
	}
	return nil
}

func (c *control) interact(ctx context.Context, q v1.Interaction) (*v1.Observation, error) {
	h, t := c.gate.host, q.Selection.Target
	var job *Job
	if err := h.managed(c.who, t.Key, t.RunID, func(j *Job) error {
		if j.control == nil || j.targets == nil || q.Physical() && !j.control.input {
			return access.ErrDenied
		}
		job = j
		return nil
	}); err != nil {
		return nil, err
	}
	r := job.control
	if q.Kind == "status" {
		r.mu.Lock()
		state := r.actions[q.ActionID]
		r.mu.Unlock()
		if state == "" {
			return nil, os.ErrNotExist
		}
		return &v1.Observation{Selection: q.Selection, ActionID: q.ActionID, State: state}, nil
	}
	select {
	case interactionSlot <- struct{}{}:
	default:
		return nil, ErrBusy
	}
	if err := r.reserve(q.ActionID); err != nil {
		<-interactionSlot
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second+time.Duration(q.WaitMS)*time.Millisecond)
	defer cancel()
	type result struct {
		obs v1.Observation
		err error
	}
	done := make(chan result, 1)
	go func() {
		var res result
		var admitted bool
		v := job.targets
		v.mu.Lock()
		w, ok := v.refs[q.Selection.WindowID]
		v.mu.Unlock()
		// A provider can block. Only take a fresh, short admission immediately
		// before dispatch. Never wait for COM or a window event under admission.
		check := func() error {
			if err := ctx.Err(); err != nil {
				return err
			}
			return h.managedAt(c.who, t.Key, t.RunID, &r.epoch, func(j *Job) error {
				if j != job {
					return ErrInstance
				}
				// Dispatch checks each event's marker after admission. A tick
				// comparison alone would classify our own drag as interruption.
				if !admitted || !q.Physical() {
					if err := r.checkInput(inputTick()); err != nil {
						return err
					}
				}
				return ctx.Err()
			})
		}
		admit := func() error {
			if err := check(); err != nil {
				return err
			}
			admitted = true
			return nil
		}
		res.err = ErrInstance
		if ok {
			err := job.child.Process().WithHandle(func(raw uintptr) {
				if res.err = check(); res.err != nil {
					return
				}
				if r.window != "" && r.window != q.Selection.WindowID {
					r.engine.Close()
					r.engine = desktop.Automation{}
				}
				r.window = q.Selection.WindowID
				frame := r.frame
				if q.ActionID != "" || frame != nil && frame.request.Selection != q.Selection {
					r.frame = nil
				}
				if q.Physical() {
					res.err = r.dispatch(windows.Handle(raw), w, q, frame, check, admit)
					if res.err == nil {
						res.obs = v1.Observation{Selection: q.Selection, ActionID: q.ActionID, State: "dispatched"}
					}
					return
				}
				res.obs, res.err = r.engine.Inspect(windows.Handle(raw), w, q, admit)
			})
			if err != nil {
				res.err = ErrInstance
			}
		}
		state := res.obs.State
		if res.err != nil {
			state = "rejected"
			if admitted && q.ActionID != "" {
				state = "unknown"
				res.err = ErrLookup
			}
		}
		r.finish(q.ActionID, state)
		<-interactionSlot
		done <- res
	}()
	select {
	case res := <-done:
		return &res.obs, res.err
	case <-ctx.Done():
		return nil, ErrLookup
	}
}
