package host

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/sshhost"
	"golang.org/x/crypto/ssh"
)

// Budget is local worker capacity, not a negotiated protocol revision.
// Bound requests before decoding too: a manifest check cannot undo an
// allocation already made by the transport.
type Budget struct {
	Connections, Jobs, Files int
	InputBytes               int64
	Handshake, Lifetime      time.Duration
}

// Gateway owns no address or credentials. A reviewed transport supplies
// its listener and authenticated exchange. No default listener is created.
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

// Exchange must authenticate, negotiate and bind a grant before returning
// a handler. Never construct a principal from request fields. The handler
// owns framing, bounded decoding and disconnect detection. Its readers must
// unblock on connection close. Neither step may retain the connection.
type Exchange func(context.Context, net.Conn) (access.Principal, func(*Channel) error, error)

// Serve takes ownership of l. Shutdown drains connections, never cancels
// an admitted process, and never tries to replay a request.
func (g *Gateway) Serve(ctx context.Context, l net.Listener, open Exchange) error {
	if open == nil {
		if l != nil {
			l.Close()
		}
		return access.ErrDenied
	}
	return g.listen(ctx, l, func(ctx context.Context, c net.Conn) { g.handle(ctx, c, open) })
}

// serveSSH is for a verified user worker only. There is no address, default
// account, enrollment or service-token fallback. The caller owns route policy.
func (g *Gateway) serveSSH(ctx context.Context, l net.Listener, key ssh.Signer, account string) error {
	srv := sshhost.Server{HostKey: key, Account: account, Authorize: g.host.Policy.SSHPrincipal, Handshake: g.budget.Handshake}
	return g.listen(ctx, l, func(parent context.Context, c net.Conn) {
		ctx, cancel := context.WithTimeout(parent, g.budget.Lifetime)
		defer cancel()
		srv.ServeConn(ctx, c, g.serveControl)
	})
}

func (g *Gateway) listen(ctx context.Context, l net.Listener, handle func(context.Context, net.Conn)) error {
	if l == nil {
		return access.ErrDenied
	}
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	stop := context.AfterFunc(ctx, func() { l.Close() })
	defer func() {
		cancel()
		if stop() {
			l.Close()
		}
		wg.Wait()
	}()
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
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-g.connections }()
			handle(ctx, c)
		}()
	}
}

func (g *Gateway) handle(parent context.Context, c net.Conn, open Exchange) error {
	ctx, cancel := context.WithTimeout(parent, g.budget.Lifetime)
	defer cancel()
	closeConn := sync.OnceFunc(func() { c.Close() })
	defer closeConn()
	stop := context.AfterFunc(ctx, closeConn)
	defer stop()
	auth, done := context.WithTimeout(ctx, g.budget.Handshake)
	defer done()
	deadline, _ := auth.Deadline()
	if err := c.SetDeadline(deadline); err != nil {
		return err
	}
	who, run, err := open(auth, c)
	if err != nil || run == nil || auth.Err() != nil {
		return access.ErrDenied
	}
	done()
	session, err := g.host.Bind(who)
	if err != nil {
		return err
	}
	deadline, _ = ctx.Deadline()
	if err = c.SetDeadline(deadline); err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return run(&Channel{session: session, gate: g, ctx: ctx, disconnect: cancel})
}

// Channel is scoped to one authenticated connection. Concurrent independent
// channels are allowed. Keep at most one operation per channel and reserve
// a job slot until all descendants exit, even after the observer goes away.
type Channel struct {
	session    *Session
	gate       *Gateway
	ctx        context.Context
	busy       atomic.Bool
	disconnect context.CancelFunc
}

// Disconnect unblocks an observer when the transport detects a lost peer.
func (c *Channel) Disconnect() { c.disconnect() }

func (c *Channel) enter() error {
	if err := c.ctx.Err(); err != nil {
		return err
	}
	if !c.busy.CompareAndSwap(false, true) {
		return ErrBusy
	}
	return nil
}

func (c *Channel) Lookup(k contract.Key) (contract.Result, error) {
	if err := c.enter(); err != nil {
		return contract.Result{}, err
	}
	defer c.busy.Store(false)
	return c.session.Lookup(k)
}

func (c *Channel) Pull(k contract.Key, name string) ([]byte, error) {
	if err := c.enter(); err != nil {
		return nil, err
	}
	defer c.busy.Store(false)
	return c.gate.host.Pull(c.session.who, k, name)
}

// Foreground takes data only from a bounded decoder. The channel lifetime
// limits observation and admission, not the lifetime of a running command.
func (c *Channel) Foreground(r contract.Request, in Input, noRetain bool) (contract.Result, error) {
	refused := contract.Result{Key: r.Key, State: contract.TransportFailed, Reason: "Request not submitted."}
	if err := c.enter(); err != nil {
		return refused, err
	}
	defer c.busy.Store(false)
	g := c.gate
	n := len(in.Files)
	if n > g.budget.Files || len(in.Payload) > n || len(in.Streams) > n || len(in.Reviewed) > g.budget.Files {
		return refused, ErrCapacity
	}
	left := g.budget.InputBytes
	for _, f := range in.Files {
		if f.Size < 0 || f.Size > left {
			return refused, ErrCapacity
		}
		left -= f.Size
	}
	select {
	case g.jobs <- struct{}{}:
	default:
		return refused, ErrCapacity
	}
	j, ack, err := g.host.start(c.ctx, c.session.who, r, in, Options{NoRetain: noRetain})
	if err != nil {
		<-g.jobs
		return ack, err
	}
	out, err := c.session.observe(c.ctx, j, ack)
	select {
	case <-j.Done():
		<-g.jobs
	default:
		go func() { <-j.Done(); <-g.jobs }()
	}
	return out, err
}
