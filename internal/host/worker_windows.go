package host

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"golang.org/x/sys/windows"
)

// PipeNames is local launch information, never part of the control protocol.
// Hand it only to the original checked worker via the trusted bootstrap.
type PipeNames struct{ Control, Objects, Grants string }

// AttachWorker prepares three one-use service pipes for each verified SSH
// session. notify delivers just the names to the selected resident worker.
// Use only the handle from service.Endpoint. It must outlive all sessions.
func AttachWorker(account *windows.SID, worker service.Peer, session uint32, notify func(context.Context, PipeNames) error) (Attach, error) {
	if account == nil || !account.IsValid() || !service.LivePeer(worker) || session == 0 || session == ^uint32(0) || notify == nil {
		return nil, service.ErrHelper
	}
	owner, err := account.Copy()
	if err != nil {
		return nil, service.ErrHelper
	}
	return boundAttach(10*time.Second, func(ctx context.Context) (WorkerPipes, error) {
		var listeners [3]*service.HelperPipe
		for i := range listeners {
			if err := ctx.Err(); err != nil {
				return WorkerPipes{}, err
			}
			p, err := service.ListenHelper(owner)
			if err != nil {
				return WorkerPipes{}, err
			}
			defer p.Close()
			listeners[i] = p
		}
		names := PipeNames{listeners[0].Name(), listeners[1].Name(), listeners[2].Name()}
		if err := notify(ctx, names); err != nil {
			return WorkerPipes{}, err
		}
		return connectTriplet(ctx, func(i int) (io.ReadWriteCloser, error) { return listeners[i].Accept(ctx, worker, session) })
	}), nil
}

// Apply a deadline only until all three handles are established. The
// authenticated streams live until their owning connection closes.
func boundAttach(limit time.Duration, open Attach) Attach {
	return func(parent context.Context) (WorkerPipes, error) {
		ctx, cancel := context.WithCancel(parent)
		timer := time.AfterFunc(limit, cancel)
		pipes, err := open(ctx)
		if !timer.Stop() || ctx.Err() != nil || err != nil || !pipes.valid() {
			cancel()
			pipes.close()
			return WorkerPipes{}, errors.Join(err, service.ErrHelper)
		}
		pipes.Grants = &attachedGrant{pipes.Grants, cancel}
		return pipes, nil
	}
}

type attachedGrant struct {
	io.ReadWriteCloser
	cancel context.CancelFunc
}

func (g *attachedGrant) Close() error { g.cancel(); return g.ReadWriteCloser.Close() }

// ConnectService runs in the worker. Its caller must independently retain
// the original verified service handle. The pipe names convey no authority.
func ConnectService(ctx context.Context, n PipeNames, broker service.Peer) (WorkerPipes, error) {
	if !service.LivePeer(broker) || n.Control == "" || n.Objects == "" || n.Grants == "" || n.Control == n.Objects || n.Control == n.Grants || n.Objects == n.Grants {
		return WorkerPipes{}, service.ErrHelper
	}
	names := [3]string{n.Control, n.Objects, n.Grants}
	return connectTriplet(ctx, func(i int) (io.ReadWriteCloser, error) { return service.DialService(ctx, names[i], broker) })
}

func connectTriplet(ctx context.Context, open func(int) (io.ReadWriteCloser, error)) (WorkerPipes, error) {
	var p WorkerPipes
	for i, dst := range []*io.ReadWriteCloser{&p.Control, &p.Objects, &p.Grants} {
		if err := ctx.Err(); err != nil {
			p.close()
			return WorkerPipes{}, err
		}
		c, err := open(i)
		*dst = c
		if err != nil || c == nil || ctx.Err() != nil {
			p.close()
			return WorkerPipes{}, errors.Join(service.ErrHelper, err, ctx.Err())
		}
	}
	return p, nil
}
