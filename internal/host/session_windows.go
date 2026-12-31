package host

import (
	"context"
	"crypto/rand"
	"errors"
	"sync"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/desktop"
	"golang.org/x/sys/windows"
)

// Session binds operations to an already authenticated principal. The caller
// must get that principal from trusted enrollment state, never a request.
type Session struct {
	h   *Host
	who access.Principal
	mu  sync.Mutex
	key contract.Key
	run string
}

func (h *Host) Bind(who access.Principal) (*Session, error) {
	if err := h.grants().Admit(who, func() error { return nil }); err != nil {
		return nil, err
	}
	return &Session{h: h, who: who}, nil
}

// Foreground observes a single submission. Losing the observer after dispatch
// never kills the job or retries it. Reconnect by looking up the original key.
func (s *Session) Foreground(ctx context.Context, req contract.Request, input Input) (contract.Result, error) {
	if err := ctx.Err(); err != nil {
		return contract.Result{Key: req.Key, State: contract.TransportFailed, Reason: "Submission cancelled before dispatch."}, err
	}
	j, ack, err := s.h.start(ctx, s.who, req, input, Options{})
	if err != nil {
		return ack, err
	}
	return s.observe(ctx, j, ack)
}

func (s *Session) observe(ctx context.Context, j *Job, ack contract.Result) (contract.Result, error) {
	select {
	case <-ctx.Done():
		return ack, ctx.Err()
	case <-j.directDone:
		if err := s.h.check(s.who, j.key, func() error { return nil }); err != nil {
			// Dispatch was already acknowledged. Reveal no outcome or output
			// after access changes, but keep the identity needed for lookup.
			ack.Reason = "Result access denied. Do not resubmit."
			return ack, err
		}
		return j.result, j.directErr
	}
}

func (s *Session) Lookup(k contract.Key) (contract.Result, error) {
	r, _, err := s.h.Lookup(s.who, k)
	return r, err
}

// Target is an opaque selection scoped to a live managed run. A fresh
// authenticated session can list the same run without changing its refs.
type Target struct {
	Ref, Title          string
	X, Y, Width, Height int
	Minimized           bool
}

// The helper owns one set per GUI job. No numeric handles or cross-process
// identifiers are accepted from the caller. Forget disappeared windows even
// if the next window happens to have the same handle and title.
type windowSet struct {
	mu     sync.Mutex
	closed bool
	watch  *desktop.Lifetime
	refs   map[string]desktop.Window
}

func (v *windowSet) reset() {
	if v.watch != nil {
		v.watch.Close()
	}
	v.watch = nil
	v.refs = nil
}

func (v *windowSet) close() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.closed = true
	v.reset()
}

func (v *windowSet) list(handle windows.Handle) (result []Target, err error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed {
		return nil, ErrInstance
	}
	defer func() {
		if err != nil {
			v.reset()
		}
	}()
	if v.watch == nil {
		v.watch, err = desktop.Watch(handle)
		if err != nil {
			return nil, err
		}
	}
	list, err := desktop.List(handle)
	if err != nil {
		return nil, err
	}
	byHandle := make(map[windows.HWND]string, len(v.refs))
	for ref, w := range v.refs {
		byHandle[w.Handle] = ref
	}
	next := make(map[string]desktop.Window, len(list))
	result = make([]Target, 0, len(list))
	for _, fresh := range list {
		w, e := v.watch.Bind(fresh)
		if e != nil {
			return nil, e
		}
		ref := byHandle[w.Handle]
		if ref == "" || !w.SameLifetime(v.refs[ref]) {
			ref = rand.Text()
		}
		next[ref] = w
		result = append(result, Target{ref, w.Title, w.X, w.Y, w.Width, w.Height, w.Minimized})
	}
	v.refs = next
	return result, nil
}

func (s *Session) List(k contract.Key, run string) (out []Target, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.run = ""
	err = s.h.instance(s.who, k, run, func(j *Job, h windows.Handle) error {
		if j.targets == nil {
			return ErrInstance
		}
		var e error
		out, e = j.targets.list(h)
		return e
	})
	if err == nil {
		s.key, s.run = k, run
	}
	return
}

func (s *Session) selected(ref string, act func(windows.Handle, desktop.Window) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ref == "" || s.run == "" {
		return ErrInstance
	}
	return s.h.instance(s.who, s.key, s.run, func(j *Job, h windows.Handle) error {
		v := j.targets
		if v == nil {
			return ErrInstance
		}
		v.mu.Lock()
		defer v.mu.Unlock()
		w, ok := v.refs[ref]
		if !ok || v.closed {
			return ErrInstance
		}
		if err := act(h, w); err != nil {
			// Fail closed on an ambiguous native result.
			delete(v.refs, ref)
			return err
		}
		return nil
	})
}

// Desktop mutations and wake-up share admission with input. Do not let
// another connection move the target between a hit test and a click.
var interactionSlot = make(chan struct{}, 1)

// An app may need a moment to draw a new window.
const drawLimit = 2 * time.Second

// Capture turns on a sleeping display first, because apps such as WPF draw
// nothing without one and would show an old image. Pausing access must not wait
// for the display or the app, so each step checks access and the window anew.
func (s *Session) Capture(ref string) ([]byte, error) {
	if desktop.DisplayOff() {
		if v1.ControlEnabled {
			select {
			case interactionSlot <- struct{}{}:
				defer func() { <-interactionSlot }()
			default:
				return nil, ErrBusy
			}
		}
		if err := s.selected(ref, desktop.Check); err != nil {
			return nil, err
		}
		if err := desktop.WakeDisplay(); err != nil {
			return nil, err
		}
	}
	for end := time.Now().Add(drawLimit); ; time.Sleep(100 * time.Millisecond) {
		var data []byte
		err := s.selected(ref, func(h windows.Handle, w desktop.Window) error {
			var e error
			data, e = desktop.Capture(h, w)
			if errors.Is(e, desktop.ErrBlank) && time.Now().Before(end) {
				return nil // keep the selection for another look
			}
			return e
		})
		if err != nil {
			return nil, err
		}
		if data != nil {
			return data, nil
		}
	}
}

func (s *Session) Move(ref string, x, y, width, height int) error {
	if v1.ControlEnabled {
		select {
		case interactionSlot <- struct{}{}:
			defer func() { <-interactionSlot }()
		default:
			return ErrBusy
		}
	}
	return s.selected(ref, func(h windows.Handle, w desktop.Window) error {
		return desktop.Move(h, w, x, y, width, height)
	})
}
