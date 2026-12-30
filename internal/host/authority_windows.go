package host

import (
	"context"
	"errors"
	"io"
	"net/rpc"
	"net/rpc/jsonrpc"
	"sync"

	"github.com/skt-t1-byungi/winrei/internal/host/access"
)

// Authority is the worker's narrow view of the service ledger. Implementations
// must serialize admission with pause and revocation, run op locally at most
// once, and fail closed on IPC loss. Never copy a ledger into the workspace.
type Authority interface {
	Access(access.Principal) (bool, string, error)
	Admit(access.Principal, func() error) error
	AdmitGeneration(access.Principal, string, func() error) error
	RevokeEnrollment(access.Principal) error
	SetLabel(access.Principal, string) error
}

func (h *Host) grants() Authority {
	if h.authority != nil {
		return h.authority
	}
	return h.Policy // local harness only
}

// Windows-local only. Run the standard library RPC codec on a separate,
// authenticated service/helper pipe. Neither SSH subsystem is an RPC endpoint.
// The service binds exactly one principal from verified SSH state. The
// worker never sends an identity, key, path or command to the service. The
// only text it passes on is a display name, which the service checks again.
type GrantView struct {
	Principal  access.Principal
	Paused     bool
	Generation string
}

// A remote disconnect normally closes the local grant pipe immediately.
// Once the service confirms a suspended child's final start, both ends defer
// that close until the worker has resumed or rejected it. The RPC handler
// (or the serialized worker caller) alone reads and writes active.
type launchGate struct {
	mu     sync.Mutex
	active bool
}

func (g *launchGate) begin(ctx context.Context) error {
	if g.active {
		return access.ErrDenied
	}
	g.mu.Lock()
	if ctx.Err() != nil {
		g.mu.Unlock()
		return access.ErrDenied
	}
	g.active = true
	return nil
}

func (g *launchGate) end() {
	if g.active {
		g.active = false
		g.mu.Unlock()
	}
}

func (g *launchGate) disconnect(pipe io.Closer) {
	g.mu.Lock()
	defer g.mu.Unlock()
	pipe.Close()
}

type grantSession struct {
	start   launchGate
	ctx     context.Context
	policy  access.Policy
	who     access.Principal
	release chan struct{}
	done    chan error
}

// ServeRequest dispatches serially. A broken local pipe always releases
// any admission in progress. A remote peer cannot hold admission over I/O.
func serveGrants(ctx context.Context, pipe io.ReadWriteCloser, p access.Policy, who access.Principal) error {
	grants := &grantSession{ctx: ctx, policy: p, who: who}
	stop := context.AfterFunc(ctx, func() { grants.start.disconnect(pipe) })
	defer stop()
	codec := jsonrpc.NewServerCodec(pipe)
	defer codec.Close()
	defer grants.finish()
	srv := rpc.NewServer()
	if err := srv.RegisterName("Grant", grants); err != nil {
		return err
	}
	for ctx.Err() == nil || grants.start.active {
		if err := srv.ServeRequest(codec); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func (s *grantSession) Inspect(_ struct{}, r *GrantView) error {
	if s.release != nil {
		return access.ErrDenied
	}
	paused, epoch, err := s.policy.Access(s.who)
	if err != nil {
		return access.ErrDenied
	}
	*r = GrantView{s.who, paused, epoch}
	return nil
}
func (s *grantSession) Revoke(_ struct{}, _ *struct{}) error {
	if s.release != nil || s.ctx.Err() != nil || s.policy.RevokeEnrollment(s.who) != nil {
		return access.ErrDenied
	}
	return nil
}

func (s *grantSession) Label(name string, _ *struct{}) error {
	if s.release != nil || s.ctx.Err() != nil || s.policy.SetLabel(s.who, name) != nil {
		return access.ErrDenied
	}
	return nil
}

// A nil epoch checks ordinary admission. An explicit empty epoch is
// significant, since an installation need not have paused yet.
type Admission struct{ Generation *string }

func (s *grantSession) Enter(q Admission, _ *struct{}) error {
	if s.release != nil || s.ctx.Err() != nil {
		return access.ErrDenied
	}
	ready, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	op := func() error {
		if err := s.ctx.Err(); err != nil {
			return err
		}
		close(ready)
		<-release
		return nil
	}
	go func() {
		if q.Generation == nil {
			done <- s.policy.Admit(s.who, op)
		} else {
			done <- s.policy.AdmitGeneration(s.who, *q.Generation, op)
		}
	}()
	select {
	case <-ready:
		s.release, s.done = release, done
		return nil
	case <-done:
		return access.ErrDenied
	}
}

// ConfirmStart is local to the pinned worker pipe. It cannot create a
// grant or authorize a second launch outside the current admission.
func (s *grantSession) ConfirmStart(_ struct{}, _ *struct{}) error {
	if s.release == nil {
		return access.ErrDenied
	}
	return s.start.begin(s.ctx)
}

func (s *grantSession) finish() error {
	s.start.end()
	if s.release == nil {
		return access.ErrDenied
	}
	close(s.release)
	err := <-s.done
	s.release, s.done = nil, nil
	return err
}
func (s *grantSession) Leave(_ struct{}, _ *struct{}) error { return s.finish() }

type delegated struct {
	start  launchGate
	mu     sync.Mutex
	client *rpc.Client
	ctx    context.Context
	who    access.Principal
}

func (d *delegated) call(method string, in, out any) error {
	if d.ctx.Err() != nil || d.client.Call("Grant."+method, in, out) != nil {
		return access.ErrDenied
	}
	return nil
}
func (d *delegated) Access(who access.Principal) (bool, string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var r GrantView
	if d.who != who || d.call("Inspect", struct{}{}, &r) != nil || r.Principal != who {
		return false, "", access.ErrDenied
	}
	return r.Paused, r.Generation, nil
}
func (d *delegated) RevokeEnrollment(who access.Principal) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.who != who {
		return access.ErrDenied
	}
	return d.call("Revoke", struct{}{}, &struct{}{})
}
func (d *delegated) SetLabel(who access.Principal, name string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.who != who {
		return access.ErrDenied
	}
	return d.call("Label", name, &struct{}{})
}
func (d *delegated) Admit(who access.Principal, op func() error) error { return d.run(who, nil, op) }
func (d *delegated) AdmitGeneration(who access.Principal, epoch string, op func() error) error {
	return d.run(who, &epoch, op)
}

// Called only under run's mutex, immediately before ResumeThread.
func (d *delegated) confirmStart() error {
	if err := d.call("ConfirmStart", struct{}{}, &struct{}{}); err != nil {
		return err
	}
	return d.start.begin(d.ctx)
}

func (d *delegated) run(who access.Principal, epoch *string, op func() error) (err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.who != who || op == nil || d.call("Enter", Admission{epoch}, &struct{}{}) != nil {
		return access.ErrDenied
	}
	defer func() {
		d.start.end()
		if e := d.call("Leave", struct{}{}, &struct{}{}); e != nil {
			err = errors.Join(err, e)
		}
	}()
	if err = d.ctx.Err(); err != nil {
		return err
	}
	return op()
}
