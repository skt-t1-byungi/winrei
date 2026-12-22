package host

import (
	"context"
	"errors"
	"net"
	"sync"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/sshhost"
)

// Budget is local worker capacity, not a negotiated protocol revision.
// Bound requests before decoding too: a manifest check cannot undo an
// allocation already made by the transport.
type Budget struct {
	Connections, Jobs, Files int
	InputBytes               int64
	Handshake, Lifetime      time.Duration
}

// Gateway owns no address or credentials. The approved route supplies the
// listener. No default listener is created.
type Gateway struct {
	host              *Host
	budget            Budget
	connections, jobs chan struct{}
}

var ErrCapacity = errors.New("host capacity exceeded")

func NewGateway(h *Host, b Budget) (*Gateway, error) {
	if h == nil || b.Connections < 1 || b.Jobs < 1 || b.Files < 1 || b.InputBytes < 1 || b.Handshake <= 0 || b.Lifetime <= b.Handshake {
		return nil, ErrCapacity
	}
	return &Gateway{h, b, make(chan struct{}, b.Connections), make(chan struct{}, b.Jobs)}, nil
}

// serveTransport takes ownership of an already scoped listener. The authorized
// worker is injected so the service process never invokes a command itself.
// Shutdown drains connections, never cancels an admitted process, and never
// tries to replay a request.
func (g *Gateway) serveTransport(ctx context.Context, l net.Listener, srv sshhost.Server, forward Dispatch) error {
	if l == nil {
		return access.ErrDenied
	}
	srv.Handshake = g.budget.Handshake
	ctx, cancel := context.WithCancel(ctx)
	context.AfterFunc(ctx, func() { l.Close() })
	var wg sync.WaitGroup
	defer func() { cancel(); wg.Wait() }()
	for {
		c, err := l.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
		select {
		case g.connections <- struct{}{}:
		default:
			c.Close()
			continue
		}
		wg.Go(func() {
			defer func() { <-g.connections }()
			ctx, cancel := context.WithTimeout(ctx, g.budget.Lifetime)
			defer cancel()
			srv.ServeConn(ctx, c, forward)
		})
	}
}
