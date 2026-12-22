package discovery

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

const enrollmentPort = 49731
const sshPort = 49732

var (
	ErrRouteDenied = errors.New("route not permitted")
	ErrRouteLost   = errors.New("selected network route unavailable")
	vpnRange       = netip.MustParsePrefix("100.64.0.0/10")
)

// RouteCandidates includes private VPN and non-multicast adapters. A
// candidate is not an authorization to advertise, listen or admit a peer.
func RouteCandidates() ([]Link, error) { return inventory(true) }

func privateRoute(ip netip.Addr) bool {
	return !ip.Is4In6() && ip.Zone() == "" && (ip.IsPrivate() || ip.IsLinkLocalUnicast() || vpnRange.Contains(ip))
}
func (l Link) routeEligible() bool {
	return l.Index != 0 && l.LUID != 0 && l.Network != (windows.GUID{}) && privateRoute(l.Address)
}
func (l Link) current(links []Link, allowed func(Link) bool) error {
	found := false
	for _, item := range links {
		if item.Address != l.Address {
			continue
		}
		// A bind by IP cannot distinguish duplicate routes.
		if item != l || found {
			return ErrRouteLost
		}
		found = true
	}
	if !found {
		return ErrRouteLost
	}
	if !allowed(l) {
		return ErrRouteDenied
	}
	return nil
}

// Endpoints owns both listeners and every admitted connection. Closing
// either listener, canceling the caller or losing the route closes them all.
type Endpoints struct {
	Enrollment, SSH net.Listener
	sockets         [2]net.Listener
	ctx             context.Context
	cancel          context.CancelCauseFunc
	check           func() error
	peer            func(netip.Addr) bool
	mu              sync.Mutex
	clients         map[*admitted]struct{}
	once            sync.Once
	closeErr        error
}

// Bound sockets before any protocol work. One approved address can hold
// only part of a port, so a stuck Mac cannot lock out its own retry or
// another Mac. Excess connections are closed, never queued.
type limits struct{ total, peer int }

// The SSH total matches the worker's connection budget.
var portLimits = [2]limits{{8, 3}, {8, 6}} // enrollment, SSH

type scopedListener struct {
	raw  net.Listener
	pair *Endpoints
	port int
}
type admitted struct {
	net.Conn
	pair *Endpoints
	ip   netip.Addr
	port int
}

// ListenV1 requires explicit consent for both endpoints. allowed verifies
// the current private/VPN profile and bootstrap policy. peer checks the
// remote address against approved routes. Both must be concurrency safe and
// deny unknowns. Cancel on profile or service changes. Periodic revalidation
// guards missed notifications. Neither callback replaces authentication.
func ListenV1(ctx context.Context, l Link, allowed func(Link) bool, peer func(Link, netip.Addr) bool) (*Endpoints, error) {
	if !l.routeEligible() || allowed == nil || peer == nil {
		return nil, ErrRouteDenied
	}
	check := func() error {
		links, err := RouteCandidates()
		if err != nil {
			return errors.Join(ErrRouteLost, err)
		}
		return l.current(links, allowed)
	}
	addr := l.Address
	if addr.Is6() && addr.IsLinkLocalUnicast() {
		addr = addr.WithZone(strconv.FormatUint(uint64(l.Index), 10))
	}
	return bindPair(ctx, addr, [2]uint16{enrollmentPort, sshPort}, check, func(ip netip.Addr) bool {
		return privateRoute(ip) && addr.Is4() == ip.Is4() && peer(l, ip)
	})
}

// Winsock requires SO_EXCLUSIVEADDRUSE before bind, including the first
// socket. Never fall back to a wildcard, reuse, another link or another port.
func exclusive(_, _ string, c syscall.RawConn) error {
	var setErr error
	if err := c.Control(func(fd uintptr) {
		setErr = windows.SetsockoptInt(windows.Handle(fd), windows.SOL_SOCKET, exclusiveAddrUse, 1)
	}); err != nil {
		return err
	}
	return setErr
}

// PortsFree binds both ports without listening, so no peer can connect and
// Windows Firewall has nothing to ask about. The result can change later.
func PortsFree(ip netip.Addr) error {
	domain := windows.AF_INET
	var sa windows.Sockaddr
	for _, port := range []int{enrollmentPort, sshPort} {
		if ip.Is4() {
			sa = &windows.SockaddrInet4{Port: port, Addr: ip.As4()}
		} else {
			domain = windows.AF_INET6
			sa = &windows.SockaddrInet6{Port: port, Addr: ip.As16()}
		}
		h, err := windows.Socket(domain, windows.SOCK_STREAM, windows.IPPROTO_TCP)
		if err != nil {
			return err
		}
		if err = windows.SetsockoptInt(h, windows.SOL_SOCKET, exclusiveAddrUse, 1); err == nil {
			err = windows.Bind(h, sa)
		}
		if err = errors.Join(err, windows.Closesocket(h)); err != nil {
			return err
		}
	}
	return nil
}

const exclusiveAddrUse = ^windows.SO_REUSEADDR

func bindPair(ctx context.Context, addr netip.Addr, ports [2]uint16, check func() error, peer func(netip.Addr) bool) (*Endpoints, error) {
	if check == nil || peer == nil || addr.Is4In6() || (!privateRoute(addr.WithZone("")) && !addr.IsLoopback()) {
		return nil, ErrRouteDenied
	}
	network := "tcp4"
	if addr.Is6() {
		network = "tcp6"
	}
	lc := net.ListenConfig{Control: exclusive}
	var sockets [2]net.Listener
	// Check before each bind and again before publishing either listener.
	for i := 0; i <= len(ports); i++ {
		err := ctx.Err()
		if err == nil {
			err = check()
		}
		if err == nil {
			err = ctx.Err()
		}
		if err == nil && i < len(ports) {
			sockets[i], err = lc.Listen(ctx, network, netip.AddrPortFrom(addr, ports[i]).String())
		}
		if err != nil {
			for _, ln := range sockets {
				if ln != nil {
					err = errors.Join(err, ln.Close())
				}
			}
			return nil, err
		}
	}
	ctx, cancel := context.WithCancelCause(ctx)
	p := &Endpoints{sockets: sockets, ctx: ctx, cancel: cancel, check: check, peer: peer, clients: make(map[*admitted]struct{})}
	p.Enrollment = &scopedListener{sockets[0], p, 0}
	p.SSH = &scopedListener{sockets[1], p, 1}
	context.AfterFunc(ctx, func() { p.Close() })
	go p.monitor()
	return p, nil
}

func (p *Endpoints) monitor() {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-p.ctx.Done():
			return
		case <-tick.C:
			if err := p.check(); err != nil {
				p.stop(err)
				return
			}
			p.mu.Lock()
			conns := make([]*admitted, 0, len(p.clients))
			for c := range p.clients {
				conns = append(conns, c)
			}
			p.mu.Unlock()
			for _, c := range conns {
				if !p.peer(c.ip) {
					c.Close()
				}
			}
		}
	}
}

func (l *scopedListener) Addr() net.Addr { return l.raw.Addr() }
func (l *scopedListener) Close() error   { return l.pair.Close() }
func (l *scopedListener) Accept() (net.Conn, error) {
	p := l.pair
	for {
		c, err := l.raw.Accept()
		if err != nil {
			if cause := context.Cause(p.ctx); cause != nil {
				return nil, errors.Join(err, cause)
			}
			return nil, err
		}
		if err := p.check(); err != nil {
			c.Close()
			p.stop(err)
			return nil, err
		}
		ip := c.RemoteAddr().(*net.TCPAddr).AddrPort().Addr().Unmap().WithZone("")
		if !p.peer(ip) {
			c.Close()
			continue
		}
		a := &admitted{c, p, ip, l.port}
		p.mu.Lock()
		err = context.Cause(p.ctx)
		full := err == nil && p.full(a)
		if err == nil && !full {
			p.clients[a] = struct{}{}
		}
		p.mu.Unlock()
		if err != nil {
			c.Close()
			return nil, err
		}
		if full {
			c.Close()
			continue
		}
		return a, nil
	}
}

// Call with mu held.
func (p *Endpoints) full(a *admitted) bool {
	total, same := 0, 0
	for c := range p.clients {
		if c.port == a.port {
			total++
			if c.ip == a.ip {
				same++
			}
		}
	}
	return total >= portLimits[a.port].total || same >= portLimits[a.port].peer
}

func (c *admitted) Close() error {
	c.pair.mu.Lock()
	defer c.pair.mu.Unlock()
	if _, ok := c.pair.clients[c]; !ok {
		return net.ErrClosed
	}
	delete(c.pair.clients, c)
	return c.Conn.Close()
}
func (p *Endpoints) Close() error { return p.stop(net.ErrClosed) }
func (p *Endpoints) stop(cause error) error {
	p.once.Do(func() {
		p.cancel(cause)
		p.closeErr = errors.Join(p.sockets[0].Close(), p.sockets[1].Close())
		p.mu.Lock()
		defer p.mu.Unlock()
		for c := range p.clients {
			p.closeErr = errors.Join(p.closeErr, c.Conn.Close())
		}
		clear(p.clients)
	})
	return p.closeErr
}
