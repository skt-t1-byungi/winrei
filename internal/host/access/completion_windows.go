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
}

// exchange takes ownership of the connection. Host and Complete are
// private integration seams for the future shared adapter. They do all
// protocol I/O and must respect the original deadline. No provider is
// installed by this package.
func (c *Consent) exchange(parent context.Context, conn net.Conn, ticket string,
	host func(context.Context, net.Conn, string) (string, []byte, error),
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
	if conn.SetDeadline(view.Expires) != nil {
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
	err := c.verify(ticket, link, func(code string) (string, []byte, error) {
		if ctx.Err() != nil {
			return "", nil, ErrDenied
		}
		// Check policy independently of UI polling, including during a
		// blocked provider call. Pause generations survive a quick resume.
		readers.Go(func() {
			ticker := time.NewTicker(100 * time.Millisecond)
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
		name, key, err := host(ctx, conn, code)
		if err == nil {
			// The authenticated client must stay silent while awaiting
			// Windows approval. Any input or observed disconnect cancels
			// this exact exchange, including while waiting for the ledger.
			// Complete is a writer only. No further client input is valid.
			readers.Go(func() {
				var b [1]byte
				conn.Read(b[:])
				cancel()
			})
		}
		return name, key, err
	})
	if err != nil {
		return ErrDenied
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
