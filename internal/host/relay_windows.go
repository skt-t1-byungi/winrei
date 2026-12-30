package host

import (
	"context"
	"errors"
	"io"
	"net/rpc/jsonrpc"
	"sync"

	"github.com/skt-t1-byungi/winrei/internal/host/access"
)

// WorkerPipes are three separate, freshly authenticated, local-only pipes
// to the same pinned worker process. Control and Objects carry unchanged v1
// and SFTP bytes. Grants never carries network input or private keys.
type WorkerPipes struct {
	Control, Objects, Grants io.ReadWriteCloser
}

func (p WorkerPipes) close() {
	for _, rw := range []io.ReadWriteCloser{p.Control, p.Objects, p.Grants} {
		if rw != nil {
			rw.Close()
		}
	}
}
func (p WorkerPipes) valid() bool { return p.Control != nil && p.Objects != nil && p.Grants != nil }

// Attach must honor cancellation and retain both original peer process
// handles for the channel lifetime. Never locate a peer by a received PID.
// The one exception is a pending launch: service.Endpoint resolves the ID
// named by the pinned launcher while that launcher holds the original handle.
type Attach func(context.Context) (WorkerPipes, error)

// Both ends of a native pipe follow the context supplied at creation.
// Forward cancellation until connected, then let the session close the
// grant pipe through its launch gate. Peer death still closes the pipe.
func attachLocal(ctx context.Context, attach Attach) (WorkerPipes, error) {
	local, cancel := context.WithCancel(context.WithoutCancel(ctx))
	abort := context.AfterFunc(ctx, cancel)
	pipes, err := attach(local)
	if !abort() || ctx.Err() != nil || err != nil || !pipes.valid() {
		cancel()
		pipes.close()
		return WorkerPipes{}, access.ErrDenied
	}
	pipes.Grants = &attachedGrant{pipes.Grants, cancel}
	return pipes, nil
}

// Dispatch takes one authenticated connection. The two streams carry only
// the agreed subsystems. Closing either must interrupt both pending reads.
type Dispatch func(context.Context, access.Principal, io.ReadWriteCloser, io.ReadWriteCloser) error

func relay(policy access.Policy, attach Attach) Dispatch {
	return func(parent context.Context, who access.Principal, control, objects io.ReadWriteCloser) error {
		ctx, cancel := context.WithCancel(parent)
		defer cancel()
		pipes, err := attachLocal(ctx, attach)
		if err != nil {
			return err
		}
		// Service-side SSH Close cancels both subsystem streams. Flush the
		// final control reply before closing even if the object pipe drains first.
		shutdown := sync.OnceFunc(func() {
			cancel()
			control.Close()
			objects.Close()
			pipes.Control.Close()
			pipes.Objects.Close()
		})
		stop := context.AfterFunc(ctx, shutdown)
		var wg sync.WaitGroup
		defer func() { stop(); shutdown(); wg.Wait() }()
		wg.Go(func() { serveGrants(ctx, pipes.Grants, policy, who) })
		wg.Go(func() { io.Copy(pipes.Control, control); shutdown() })
		wg.Go(func() { io.Copy(pipes.Objects, objects); pipes.Objects.Close() })
		wg.Go(func() { io.Copy(objects, pipes.Objects) })
		_, err = io.Copy(control, pipes.Control)
		return err
	}
}

// Share job ownership and capacity across observers, but keep authorization
// bound to the new pipe. A disconnected pipe cannot authorize another job.
func (g *Gateway) runPipes(parent context.Context, pipes WorkerPipes) error {
	if !pipes.valid() {
		pipes.close()
		return access.ErrDenied
	}
	deadline, stopDeadline := context.WithTimeout(parent, g.budget.Lifetime)
	defer stopDeadline()
	ctx, cancel := context.WithCancelCause(deadline)
	defer cancel(nil)
	defer pipes.close()
	select {
	case g.connections <- struct{}{}:
		defer func() { <-g.connections }()
	default:
		return ErrCapacity
	}
	authority := &delegated{ctx: ctx, client: jsonrpc.NewClient(grantWatch{pipes.Grants, func() { cancel(errGrantDisconnect) }})}
	defer authority.client.Close()
	stop := context.AfterFunc(ctx, func() {
		pipes.Control.Close()
		pipes.Objects.Close()
		authority.start.disconnect(pipes.Grants)
	})
	defer stop()
	var view GrantView
	if err := authority.call("Inspect", struct{}{}, &view); err != nil {
		return err
	}
	authority.who = view.Principal
	if authority.who.Generation == "" || authority.who.Device == "" || authority.who.Mac == "" || authority.who.Fingerprint == "" {
		return access.ErrDenied
	}
	worker := *g
	worker.host = &Host{Policy: g.host.Policy, shared: g.host.registry(), authority: authority}
	err := worker.serveControl(ctx, authority.who, pipes.Control, pipes.Objects)
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

var errGrantDisconnect = errors.New("worker grant channel disconnected")

// The worker does not inherit the service context across a process boundary.
// The RPC reader is active even while foreground waits for direct exit. Loss
// of its pipe ends observation immediately, never the admitted job.
type grantWatch struct {
	io.ReadWriteCloser
	cancel context.CancelFunc
}

func (w grantWatch) Read(b []byte) (int, error) {
	n, err := w.ReadWriteCloser.Read(b)
	if err != nil {
		w.cancel()
	}
	return n, err
}
