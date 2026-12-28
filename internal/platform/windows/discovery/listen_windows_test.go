package discovery

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestNativeRouteInventory(t *testing.T) {
	links, err := RouteCandidates()
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range links {
		if !l.routeEligible() {
			t.Fatal("unsafe route")
		}
	}
	t.Log("route candidates", len(links))
}

func TestVPNRouteSeparateFromMulticast(t *testing.T) {
	var raw syscall.RawSockaddrAny
	*(*windows.RawSockaddrInet4)(unsafe.Pointer(&raw)) = windows.RawSockaddrInet4{Family: windows.AF_INET, Addr: [4]byte{100, 99, 8, 7}}
	u := windows.IpAdapterUnicastAddress{DadState: windows.IpDadStatePreferred, Address: windows.SocketAddress{Sockaddr: &raw, SockaddrLength: int32(unsafe.Sizeof(raw))}}
	a := windows.IpAdapterAddresses{FirstUnicastAddress: &u, IfIndex: 1, Luid: 11, NetworkGuid: windows.GUID{Data1: 42}, Flags: 0x10, OperStatus: windows.IfOperStatusUp}
	for _, kind := range []uint32{windows.IF_TYPE_PPP, windows.IF_TYPE_TUNNEL, 53, windows.IF_TYPE_ETHERNET_CSMACD} {
		a.IfType = kind
		if len(collect(&a, true)) != 1 || len(collect(&a, false)) != 0 {
			t.Fatal("wrong scope for VPN")
		}
	}
	a.NetworkGuid = windows.GUID{}
	if len(collect(&a, true)) != 0 {
		t.Fatal("missing network identity")
	}
}

func TestRouteScopeAndTurnover(t *testing.T) {
	l := targetLink()
	l.Network.Data1 = 1
	allow := func(Link) bool { return true }
	if l.current([]Link{l}, allow) != nil || !errors.Is(l.current([]Link{l}, func(Link) bool { return false }), ErrRouteDenied) {
		t.Fatal("policy")
	}
	for _, change := range []func(*Link){
		func(l *Link) { l.LUID++ }, func(l *Link) { l.Index++ }, func(l *Link) { l.Network.Data1++ }, func(l *Link) { l.Address = l.Address.Next() },
	} {
		item := l
		change(&item)
		if !errors.Is(l.current([]Link{item}, allow), ErrRouteLost) {
			t.Fatal("stale route")
		}
	}
	if !errors.Is(l.current([]Link{l, l}, allow), ErrRouteLost) {
		t.Fatal("duplicate address")
	}
	if _, err := ListenV1(t.Context(), l, allow, nil); !errors.Is(err, ErrRouteDenied) {
		t.Fatal("missing peer policy")
	}
	peer := func(Link, netip.Addr) bool { return true }
	if _, err := ListenV1(t.Context(), l, nil, peer); !errors.Is(err, ErrRouteDenied) {
		t.Fatal("missing local policy")
	}
	for _, s := range []string{"0.0.0.0", "::", "::1", "127.0.0.1", "192.0.2.10", "2001:db8::1", "::ffff:10.0.0.1", "fe80::2%1", "224.0.0.1"} {
		l.Address = netip.MustParseAddr(s)
		if l.routeEligible() || privateRoute(l.Address) {
			t.Fatal("unsafe route", s)
		}
	}
}

func loopbackCheck() error            { return nil }
func loopbackPeer(ip netip.Addr) bool { return ip.IsLoopback() }

var loopback = netip.MustParseAddr("127.0.0.1")

func loopSocket(t *testing.T, port uint16) net.Listener {
	t.Helper()
	if port == enrollmentPort || port == sshPort {
		t.Fatal("production port")
	}
	lc := net.ListenConfig{Control: exclusive}
	ln, err := lc.Listen(t.Context(), "tcp4", netip.AddrPortFrom(loopback, port).String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	return ln
}

func TestExclusiveBindRollsBackConflict(t *testing.T) {
	existing := loopSocket(t, 0)
	probe := loopSocket(t, 0)
	ports := [2]uint16{probe.Addr().(*net.TCPAddr).AddrPort().Port(), existing.Addr().(*net.TCPAddr).AddrPort().Port()}
	if err := probe.Close(); err != nil {
		t.Fatal(err)
	}
	for _, p := range ports {
		if p == enrollmentPort || p == sshPort {
			t.Skip("ephemeral port collision with production port")
		}
	}
	if pair, err := bindPair(t.Context(), loopback, ports, loopbackCheck, loopbackPeer); err == nil {
		pair.Close()
		t.Fatal("second port conflict ignored")
	} else if !errors.Is(err, windows.WSAEADDRINUSE) && !errors.Is(err, windows.WSAEACCES) {
		t.Fatal(err)
	}
	loopSocket(t, ports[0]) // first registration was rolled back
	client := dialLoop(t, existing)
	defer client.Close()
	c, err := existing.Accept()
	if err != nil {
		t.Fatal("existing listener displaced", err)
	}
	c.Close()
}

// No single address reaches its own limit of three here, so the ninth
// connection can only fail because of the total.
func TestTotalConnectionLimit(t *testing.T) {
	p, err := bindPair(t.Context(), loopback, [2]uint16{}, loopbackCheck, loopbackPeer)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	got := make(chan net.Conn, 16)
	go func() {
		for {
			c, err := p.Enrollment.Accept()
			if err != nil {
				return
			}
			got <- c
		}
	}()
	dial := func(last byte) net.Conn {
		d := net.Dialer{Timeout: 2 * time.Second, LocalAddr: &net.TCPAddr{IP: net.IPv4(127, 0, 0, last)}}
		c, err := d.Dial("tcp4", p.Enrollment.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		c.SetDeadline(time.Now().Add(4 * time.Second))
		return c
	}
	var held []net.Conn
	for i := range 8 {
		dial(byte(2 + i/2))
		select {
		case c := <-got:
			held = append(held, c)
		case <-time.After(4 * time.Second):
			t.Fatal("refused below the limit", i)
		}
	}
	expectDisconnect(t, dial(6))
	if len(got) != 0 {
		t.Fatal("ninth connection admitted")
	}
	held[0].Close()
	dial(6)
	select {
	case <-got:
	case <-time.After(4 * time.Second):
		t.Fatal("a freed place stays taken")
	}
}

func dialLoop(t *testing.T, ln net.Listener) net.Conn {
	t.Helper()
	if !ln.Addr().(*net.TCPAddr).IP.IsLoopback() {
		t.Fatal("not loopback")
	}
	c, err := net.DialTimeout("tcp", ln.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	if err := c.SetDeadline(time.Now().Add(4 * time.Second)); err != nil {
		t.Fatal(err)
	}
	return c
}
func expectDisconnect(t *testing.T, c net.Conn) {
	t.Helper()
	var b [1]byte
	if _, err := c.Read(b[:]); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatal("expected disconnect", err)
	}
}

func TestLoopbackScopedListeners(t *testing.T) {
	for _, ip := range []string{"127.0.0.1", "::1"} {
		t.Run(ip, func(t *testing.T) {
			var denied atomic.Bool
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			pair, err := bindPair(ctx, netip.MustParseAddr(ip), [2]uint16{}, loopbackCheck, func(ip netip.Addr) bool { return ip.IsLoopback() && !denied.Load() })
			if err != nil {
				t.Fatal(err)
			}
			defer pair.Close()
			for _, sock := range pair.sockets {
				raw, err := sock.(*net.TCPListener).SyscallConn()
				if err != nil {
					t.Fatal(err)
				}
				var enabled int
				var getErr error
				if err := raw.Control(func(fd uintptr) {
					enabled, getErr = windows.GetsockoptInt(windows.Handle(fd), windows.SOL_SOCKET, ^windows.SO_REUSEADDR)
				}); err != nil || getErr != nil || enabled == 0 {
					t.Fatal("exclusive binding", err, getErr, enabled)
				}
			}
			denied.Store(true)
			rejected := dialLoop(t, pair.SSH)
			got := make(chan net.Conn, 1)
			go func() { c, _ := pair.SSH.Accept(); got <- c }()
			expectDisconnect(t, rejected)
			denied.Store(false)
			accepted := dialLoop(t, pair.SSH)
			c := <-got
			if c == nil || c.RemoteAddr().String() != accepted.LocalAddr().String() {
				t.Fatal("wrong peer")
			}
			first := dialLoop(t, pair.Enrollment)
			if _, err := pair.Enrollment.Accept(); err != nil {
				t.Fatal(err)
			}
			cancel()
			expectDisconnect(t, accepted)
			expectDisconnect(t, first)
			if _, err := pair.SSH.Accept(); !errors.Is(err, context.Canceled) {
				t.Fatal("cancellation", err)
			}
		})
	}
}

func TestLossOfActiveRouteAndPeer(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
	defer cancel()
	var denied, lost atomic.Bool
	check := func() error {
		if lost.Load() {
			return ErrRouteLost
		}
		return nil
	}
	pair, err := bindPair(ctx, loopback, [2]uint16{}, check, func(ip netip.Addr) bool { return loopbackPeer(ip) && !denied.Load() })
	if err != nil {
		t.Fatal(err)
	}
	defer pair.Close()
	first := dialLoop(t, pair.Enrollment)
	if _, err := pair.Enrollment.Accept(); err != nil {
		t.Fatal(err)
	}
	denied.Store(true)
	expectDisconnect(t, first)
	denied.Store(false)
	second := dialLoop(t, pair.SSH)
	if _, err := pair.SSH.Accept(); err != nil {
		t.Fatal(err)
	}
	lost.Store(true)
	expectDisconnect(t, second)
	if _, err := pair.Enrollment.Accept(); !errors.Is(err, ErrRouteLost) {
		t.Fatal(err)
	}
}

func TestPolicyLostDuringBinding(t *testing.T) {
	for stop := 1; stop <= 3; stop++ {
		checks := 0
		p, err := bindPair(t.Context(), loopback, [2]uint16{}, func() error {
			checks++
			if checks == stop {
				return ErrRouteDenied
			}
			return nil
		}, loopbackPeer)
		if p != nil || !errors.Is(err, ErrRouteDenied) || checks != stop {
			t.Fatal("stale policy", checks, err)
		}
	}
}

func TestRecheckBeforeAdmission(t *testing.T) {
	var changed atomic.Bool
	p, err := bindPair(t.Context(), loopback, [2]uint16{}, func() error {
		if changed.Load() {
			return ErrRouteDenied
		}
		return nil
	}, loopbackPeer)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	c := dialLoop(t, p.Enrollment)
	changed.Store(true)
	if _, err := p.Enrollment.Accept(); !errors.Is(err, ErrRouteDenied) {
		t.Fatal(err)
	}
	expectDisconnect(t, c)
	if _, err := p.SSH.Accept(); !errors.Is(err, ErrRouteDenied) {
		t.Fatal(err)
	}
}

// Independent review S2. One address cannot take a whole port, the two
// ports do not share a budget, and a closed connection frees its place.
func TestPeerConnectionLimits(t *testing.T) {
	p, err := bindPair(t.Context(), loopback, [2]uint16{}, loopbackCheck, loopbackPeer)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	for port, l := range []net.Listener{p.Enrollment, p.SSH} {
		got := make(chan net.Conn, 32)
		go func() {
			for {
				c, err := l.Accept()
				if err != nil {
					return
				}
				got <- c
			}
		}()
		var held []net.Conn
		for range portLimits[port].peer {
			dialLoop(t, l)
			held = append(held, <-got)
		}
		expectDisconnect(t, dialLoop(t, l))
		if len(got) != 0 {
			t.Fatal("limit exceeded", port)
		}
		held[0].Close()
		dialLoop(t, l)
		select {
		case <-got:
		case <-time.After(2 * time.Second):
			t.Fatal("place not released", port)
		}
	}
	for _, l := range portLimits {
		if l.peer >= l.total {
			t.Fatal("one address can fill a port")
		}
	}
}
