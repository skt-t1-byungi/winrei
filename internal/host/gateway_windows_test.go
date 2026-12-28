package host

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/sshhost"
)

func testGate(t *testing.T, h *Host) *Gateway {
	t.Helper()
	g, err := NewGateway(h, Budget{Connections: 1, Jobs: 1, Files: 4, InputBytes: 1 << 20, Handshake: time.Second, Lifetime: 10 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestListenerShutdown(t *testing.T) {
	h, _, _, _ := fixture(t, "stdout")
	g := testGate(t, h)
	// Loopback never authorizes any operation, even with another local peer.
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	srv := sshhost.Server{HostKey: signer(t), Account: "test-user", Authorize: h.Policy.SSHPrincipal}
	go func() {
		done <- g.serveTransport(ctx, l, srv, func(context.Context, access.Principal, io.ReadWriteCloser, io.ReadWriteCloser) error {
			t.Error("dispatched an unauthenticated connection")
			return nil
		})
	}()
	conn, err := net.DialTimeout("tcp4", l.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	// The server sends its version line first, then waits for this silent peer.
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := io.ReadFull(conn, make([]byte, len("SSH-"))); err != nil {
		t.Fatal("no handshake", err)
	}
	cancel()
	select {
	case e := <-done:
		if !errors.Is(e, context.Canceled) || len(g.connections) != 0 {
			t.Fatal("shutdown", e)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("did not drain")
	}
}
