package host

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
)

func testGate(t *testing.T, h *Host) *Gateway {
	t.Helper()
	g, err := NewGateway(h, Budget{Connections: 1, Jobs: 1, Files: 4, InputBytes: 1 << 20, Handshake: time.Second, Lifetime: 10 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func localExchange(t *testing.T, g *Gateway, p access.Principal, invoke func(*Channel, net.Conn) error) error {
	t.Helper()
	server, client := net.Pipe()
	defer client.Close()
	return g.handle(t.Context(), server, func(ctx context.Context, c net.Conn) (access.Principal, func(*Channel) error, error) {
		return p, func(ch *Channel) error { return invoke(ch, client) }, nil
	})
}

func TestChannelRoundTrip(t *testing.T) {
	h, who, r, in := fixture(t, "exit-7")
	g := testGate(t, h)
	forged := who
	forged.Generation = "stale"
	if err := localExchange(t, g, forged, func(*Channel, net.Conn) error { t.Fatal("accepted forged identity"); return nil }); !errors.Is(err, access.ErrDenied) {
		t.Fatal(err)
	}
	var previous *Channel
	err := localExchange(t, g, who, func(c *Channel, _ net.Conn) error {
		previous = c
		oversized := Input{Files: append(in.Files[:0:0], in.Files...)}
		oversized.Files[0].Size = 1 << 20
		if _, e := c.Foreground(r, oversized, false); !errors.Is(e, ErrCapacity) {
			t.Fatal(e)
		}
		out, e := c.Foreground(r, in, true)
		if e != nil || out.Validate(r) != nil || out.Exit == nil || out.Exit.Code != 7 || out.Exit.LogRef != "" {
			t.Fatal(out.State, e)
		}
		b, e := c.Pull(r.Key, in.Files[0].Path)
		if e != nil || string(b) != string(in.Payload[in.Files[0].Path]) {
			t.Fatal("readback", e)
		}
		if err := h.Policy.Pause(true); err != nil {
			t.Fatal(err)
		}
		if _, e = c.Lookup(r.Key); !errors.Is(e, access.ErrDenied) {
			t.Fatal("paused", e)
		}
		return h.Policy.Pause(false)
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = previous.Lookup(r.Key); !errors.Is(err, context.Canceled) {
		t.Fatal("stale channel", err)
	}
	if err = localExchange(t, g, who, func(c *Channel, _ net.Conn) error {
		out, e := c.Lookup(r.Key)
		if e != nil || out.Exit == nil || out.Exit.Code != 7 {
			t.Fatal("receipt missing", e)
		}
		if _, e = c.Foreground(r, in, false); !errors.Is(e, ErrLookup) {
			t.Fatal("replayed", e)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestDisconnectBeforeAdmission(t *testing.T) {
	h, who, r, in := fixture(t, "exit-7")
	g := testGate(t, h)
	server, peer := net.Pipe()
	defer peer.Close()
	name := in.Files[0].Path
	b := in.Payload[name]
	delete(in.Payload, name)
	in.Streams = map[string]io.Reader{name: server}
	err := g.handle(t.Context(), server, func(context.Context, net.Conn) (access.Principal, func(*Channel) error, error) {
		return who, func(c *Channel) error {
			done := make(chan error, 1)
			go func() { _, err := c.Foreground(r, in, false); done <- err }()
			peer.SetWriteDeadline(time.Now().Add(3 * time.Second))
			if _, err := peer.Write(b[:1]); err != nil {
				return err
			}
			if _, e := c.Lookup(r.Key); !errors.Is(e, ErrBusy) {
				t.Fatal("concurrent channel", e)
			}
			c.Disconnect()
			if err := <-done; err == nil {
				t.Fatal("accepted short input")
			}
			return nil
		}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = h.Lookup(who, r.Key); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unexpected receipt", err)
	}
	assertNoStaging(t, h.base(who, r.Key))
	if len(g.jobs) != 0 {
		t.Fatal("leaked job capacity")
	}
}

func TestDisconnectAfterAdmission(t *testing.T) {
	h, who, r, in := fixture(t, "crash-worker")
	g := testGate(t, h)
	var job *Job
	release := filepath.Join(h.base(who, r.Key), "work", r.Dir, "release")
	defer func() {
		if job != nil {
			os.WriteFile(release, nil, 0600)
			job.Wait()
		}
	}()
	err := localExchange(t, g, who, func(c *Channel, _ net.Conn) error {
		done := make(chan contract.Result, 1)
		go func() { result, _ := c.Foreground(r, in, false); done <- result }()
		for deadline := time.Now().Add(4 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
			if _, live, e := h.Lookup(who, r.Key); e == nil && live != nil {
				job = live
				break
			}
		}
		if job == nil {
			t.Fatal("no live job")
		}
		c.Disconnect()
		out := <-done
		if out.State != contract.Unknown || out.RunID != job.ID() || out.Validate(r) != nil {
			t.Fatal("lost start", out.State)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = localExchange(t, g, who, func(c *Channel, _ net.Conn) error {
		next := r
		next.WorkspaceID = "other"
		if _, e := c.Foreground(next, in, false); !errors.Is(e, ErrCapacity) {
			t.Fatal("unbounded running jobs", e)
		}
		if err := os.WriteFile(release, nil, 0600); err != nil {
			return err
		}
		if _, err := job.Wait(); err != nil {
			return err
		}
		observed, e := c.Lookup(r.Key)
		if e != nil || observed.Exit == nil || observed.Exit.Code != 0 || observed.RunID != job.ID() {
			t.Fatal("lookup after disconnect", e)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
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
	accepted := make(chan struct{}, 1)
	done := make(chan error, 1)
	go func() {
		done <- g.Serve(ctx, l, func(_ context.Context, c net.Conn) (access.Principal, func(*Channel) error, error) {
			accepted <- struct{}{}
			var b [1]byte
			c.Read(b[:])
			return access.Principal{}, nil, access.ErrDenied
		})
	}()
	conn, err := net.DialTimeout("tcp4", l.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	select {
	case <-accepted:
	case <-time.After(3 * time.Second):
		t.Fatal("listener timeout")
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
