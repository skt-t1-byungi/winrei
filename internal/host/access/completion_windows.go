package access

import (
	"context"
	"net"
	"sync"
	"time"
)

// A confirmation owns exactly one transport. The controller can cancel
// it or release it to the completion writer after the policy replacement.
type confirmation struct {
	ctx      context.Context
	cancel   context.CancelFunc
	approved chan struct{}
	grant    *decision // set once the exchange is verified and may be stored
}

// exchangeLimit bounds one peer's protocol phase, before and again after its
// attempt is charged. It applies to the transport only. The confirmation
// context keeps the prompt's original deadline for the local decision.
const exchangeLimit = 10 * time.Second

// policyCheck is how soon a pause closes a connection that is mid-exchange.
// The decision itself never relies on it.
const policyCheck = 500 * time.Millisecond

// HostExchange performs the authenticated exchange. It must call begin once
// a complete request has arrived and before using the code, and stop if
// begin fails.
type HostExchange func(ctx context.Context, conn net.Conn, code string, begin func() error) (name string, key []byte, check string, err error)

// exchange takes ownership of the connection. Host and Complete are
// private integration seams for the future shared adapter. They do all
// protocol I/O and must respect the original deadline. No provider is
// installed by this package.
func (c *Consent) exchange(parent context.Context, conn net.Conn, ticket string,
	host HostExchange,
	complete func(context.Context, net.Conn) error,
) error {
	if conn == nil {
		return ErrDenied
	}
	shutdown := sync.OnceFunc(func() { conn.Close() })
	defer shutdown()
	if !c.Supported() {
		return ErrUnsupported
	}
	view := c.View()
	if host == nil || complete == nil || view.Code == "" || ticket != view.Ticket || parent.Err() != nil {
		return ErrDenied
	}
	ctx, cancel := context.WithDeadline(parent, view.Expires)
	limit := func() bool {
		t := time.Now().Add(exchangeLimit)
		if view.Expires.Before(t) {
			t = view.Expires
		}
		return conn.SetDeadline(t) == nil
	}
	if !limit() {
		cancel()
		return ErrDenied
	}
	stop := context.AfterFunc(ctx, shutdown)
	defer stop()
	link := &confirmation{ctx: ctx, cancel: cancel, approved: make(chan struct{})}
	var readers sync.WaitGroup
	defer func() {
		cancel()
		shutdown()
		readers.Wait()
	}()
	queue, leave := context.WithTimeout(ctx, exchangeLimit)
	defer leave()
	err := c.verify(queue, ticket, link, func(code string, begin func() error) (string, []byte, string, error) {
		if ctx.Err() != nil {
			return "", nil, "", ErrDenied
		}
		// Check policy independently of UI polling, including during a
		// blocked provider call. Pause generations survive a quick resume.
		readers.Go(func() {
			ticker := time.NewTicker(policyCheck)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-link.approved:
					return
				case <-ticker.C:
					c.View()
				}
			}
		})
		name, key, check, err := host(ctx, conn, code, func() error {
			if err := begin(); err != nil {
				return err
			}
			if !limit() {
				return ErrDenied
			}
			return nil
		})
		if err == nil && conn.SetDeadline(view.Expires) != nil {
			err = ErrDenied
		}
		if err == nil {
			// The authenticated client must stay silent until it gets the
			// completion. Any input or observed disconnect cancels this
			// exact exchange, including while waiting for the ledger.
			// Complete is a writer only. No further client input is valid.
			readers.Go(func() {
				var b [1]byte
				conn.Read(b[:])
				cancel()
			})
		}
		return name, key, check, err
	})
	if err != nil {
		return ErrDenied
	}
	if d := link.grant; d != nil {
		// Written once, here, and never retried. The panel's own context
		// reaches the transaction, so a lost panel stops it too.
		if _, err := c.pair.commit(d.panel, d); err != nil {
			return ErrDenied
		}
	}
	select {
	case <-ctx.Done():
		// Invalidate the lost exchange without touching a newer ticket.
		c.pair.mu.Lock()
		if c.pair.link == link {
			c.pair.clear(!time.Now().Before(view.Expires))
		}
		c.pair.mu.Unlock()
		return ErrDenied
	case <-link.approved:
		if ctx.Err() != nil || complete(ctx, conn) != nil {
			return ErrDenied
		}
		return nil
	}
}

// Accept hands each connection on an already route-checked listener to the
// current prompt. Without an approved provider or an open prompt it closes
// the connection at once and sends nothing. The listener owner bounds the
// number of connections. Accept returns after every exchange has stopped.
func (c *Consent) Accept(ctx context.Context, l net.Listener, host HostExchange, complete func(context.Context, net.Conn) error) error {
	if c == nil || l == nil {
		return ErrDenied
	}
	ctx, cancel := context.WithCancel(ctx)
	var work sync.WaitGroup
	stop := context.AfterFunc(ctx, func() { l.Close() })
	defer func() { stop(); cancel(); l.Close(); work.Wait() }()
	for {
		conn, err := l.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
		work.Go(func() { c.exchange(ctx, conn, c.View().Ticket, host, complete) })
	}
}
