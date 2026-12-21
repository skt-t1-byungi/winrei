package host

import (
	"context"
	"crypto/rand"
	"sync"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/desktop"
)

// Session binds operations to an already authenticated principal. The caller
// must get that principal from trusted enrollment state, never a request.
type Session struct {
	h       *Host
	who     access.Principal
	mu      sync.Mutex
	key     contract.Key
	run     string
	windows map[string]desktop.Window
}

func (h *Host) Bind(who access.Principal) (*Session, error) {
	if err := h.Policy.Admit(who, func() error { return nil }); err != nil {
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

// Target is a snapshot for local selection. A reference is valid only on the
// session that listed it, until the next list (even a failed one). Native
// process, desktop and window checks are repeated on each use.
type Target struct {
	Ref, Title          string
	X, Y, Width, Height int
	Minimized           bool
}

func (s *Session) List(k contract.Key, run string) ([]Target, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.windows = nil
	list, err := s.h.Windows(s.who, k, run)
	if err != nil {
		return nil, err
	}
	s.key, s.run, s.windows = k, run, make(map[string]desktop.Window, len(list))
	out := make([]Target, 0, len(list))
	for _, w := range list {
		ref := rand.Text()
		s.windows[ref] = w
		out = append(out, Target{ref, w.Title, w.X, w.Y, w.Width, w.Height, w.Minimized})
	}
	return out, nil
}

func (s *Session) Capture(ref string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.windows[ref]
	if !ok {
		return nil, ErrInstance
	}
	return s.h.Capture(s.who, s.key, s.run, w)
}

func (s *Session) Move(ref string, x, y, width, height int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.windows[ref]
	if !ok {
		return ErrInstance
	}
	return s.h.Move(s.who, s.key, s.run, w, x, y, width, height)
}
