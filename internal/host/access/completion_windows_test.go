package access

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

func blockCommit(t *testing.T, c *Consent, l *ServiceLedger, v PairView) {
	t.Helper()
	f, err := os.Open(l.Policy.path())
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err = c.Decide(v.Ticket, true); err == nil {
		t.Fatal("failed publication accepted")
	}
}

func TestConsentProviderLifecycle(t *testing.T) {
	_, c := consentFixture(t)
	v, err := c.Start()
	if err != nil {
		t.Fatal(err)
	}
	var calls int
	fail := func(_ context.Context, _ net.Conn, _ string, begin func() error) (string, []byte, string, error) {
		if err := begin(); err != nil {
			return "", nil, "", err
		}
		calls++
		return "", nil, "", errors.New("private provider response")
	}
	complete := func(context.Context, net.Conn) error {
		t.Error("unexpected completion")
		return nil
	}
	for range 7 {
		server, peer := net.Pipe()
		err := c.exchange(t.Context(), server, v.Ticket, fail, complete)
		peer.Close()
		if err != ErrDenied {
			t.Fatal("failed verification")
		}
	}
	if calls != 5 || c.View() != (PairView{Exhausted: true}) {
		t.Fatal("attempt budget reset per connection")
	}
	v, err = c.Start()
	if err != nil {
		t.Fatal(err)
	}
	server, peer := net.Pipe()
	defer peer.Close()
	entered := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- c.exchange(t.Context(), server, v.Ticket, func(_ context.Context, conn net.Conn, _ string, begin func() error) (string, []byte, string, error) {
			if err := begin(); err != nil {
				return "", nil, "", err
			}
			close(entered)
			var buf [1]byte
			_, err := conn.Read(buf[:])
			return "", nil, "", err
		}, complete)
	}()
	<-entered
	c.Cancel()
	select {
	case err := <-done:
		if err != ErrDenied {
			t.Fatal("stale verification")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("provider still blocked")
	}
}

func TestConsentPanel(t *testing.T) {
	l, c := consentFixture(t)
	release, err := c.AcquirePanel()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.AcquirePanel(); err != ErrDenied {
		t.Fatal("duplicate helper")
	}
	held := pendingConsent(t, c, testMacKey(t))
	release()
	if _, err = c.Decide(held.Ticket, true); err == nil {
		t.Fatal("approval survived disconnect")
	}
	next, err := c.AcquirePanel()
	if err != nil {
		t.Fatal(err)
	}
	defer next()
	held = pendingConsent(t, c, testMacKey(t))
	release()
	if c.View() != held {
		t.Fatal("stale release cancelled a newer panel")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = c.DecideContext(ctx, held.Ticket, true); err != ErrDenied {
		t.Fatal("local helper cancellation ignored")
	}
	if s, err := l.Policy.Snapshot(); err != nil || len(s.Macs) != 0 {
		t.Fatal("wrote cancelled grant")
	}
}

func TestConsentCompletion(t *testing.T) {
	for _, mode := range []string{"success", "lost-approval", "refuse", "expired", "pause", "disconnect", "extra-input", "cancel", "panel-lost", "stale-ticket", "superseded", "write-blocked"} {
		t.Run(mode, func(t *testing.T) {
			l, c := consentFixture(t)
			release, err := c.AcquirePanel()
			if err != nil {
				t.Fatal(err)
			}
			defer release()
			pub := testMacKey(t)
			v, err := c.Start()
			if err != nil {
				t.Fatal(err)
			}
			if mode == "expired" {
				v.Expires = time.Now().Add(350 * time.Millisecond)
				c.pair.active.expires = v.Expires
				c.pair.view.Expires = v.Expires
			}
			conn, mac := net.Pipe()
			defer mac.Close()
			mac.SetDeadline(time.Now().Add(4 * time.Second))
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var attempts, completed atomic.Int32
			check := func(ctx context.Context, s net.Conn) {
				if d, ok := ctx.Deadline(); !ok || d != v.Expires || s != conn {
					t.Error("changed connection or deadline")
				}
			}
			host := func(ctx context.Context, s net.Conn, code string, begin func() error) (string, []byte, string, error) {
				check(ctx, s)
				if err := begin(); err != nil {
					return "", nil, "", err
				}
				attempts.Add(1)
				if code != v.Code {
					t.Error("changed provider code")
				}
				return "synthetic", pub.Marshal(), "HKT-RWX", nil
			}
			complete := func(ctx context.Context, s net.Conn) error {
				check(ctx, s)
				completed.Add(1)
				if _, err := l.Policy.SSHPrincipal(pub); err != nil {
					t.Error("approval not durable before completion")
				}
				if mode == "lost-approval" {
					return errors.New("private completion failure")
				}
				return nil
			}
			id := v.Ticket
			if mode == "stale-ticket" {
				id = "other"
			}
			done := make(chan error, 1)
			go func() { done <- c.exchange(ctx, conn, id, host, complete) }()
			var held PairView
			if mode != "stale-ticket" {
				for until := time.Now().Add(2 * time.Second); time.Now().Before(until); time.Sleep(time.Millisecond) {
					held = c.View()
					if held.Name != "" {
						break
					}
				}
				if held.Name == "" || completed.Load() != 0 {
					t.Fatal("missing approval gate")
				}
			}
			var replacement PairView
			switch mode {
			case "success", "lost-approval":
				if _, err := c.Decide(held.Ticket, true); err != nil {
					t.Fatal(err)
				}
			case "refuse":
				if _, err := c.Decide(held.Ticket, false); err != nil {
					t.Fatal(err)
				}
			case "pause":
				if l.Policy.Pause(true) != nil || l.Policy.Pause(false) != nil {
					t.Fatal("pause")
				}
			case "disconnect":
				mac.Close()
			case "extra-input":
				if _, err := mac.Write([]byte{1}); err != nil {
					t.Fatal(err)
				}
			case "cancel":
				cancel()
			case "panel-lost":
				release()
			case "superseded":
				c.Cancel()
				replacement = pendingConsent(t, c, testMacKey(t))
			case "write-blocked":
				blockCommit(t, c, l, held)
			}
			select {
			case err = <-done:
			case <-time.After(3 * time.Second):
				t.Fatal("exchange leaked")
			}
			if mode != "disconnect" {
				var buf [1]byte
				if _, err := mac.Read(buf[:]); err != io.EOF {
					t.Fatal("transport still open", err)
				}
			}
			if mode == "stale-ticket" {
				if attempts.Load() != 0 || c.View() != v {
					t.Fatal("stale exchange reached provider")
				}
			} else if attempts.Load() != 1 {
				t.Fatal("host attempt count")
			}
			if mode == "superseded" && c.View() != replacement {
				t.Fatal("cancelled replacement")
			}
			if _, e := c.Decide(held.Ticket, true); e == nil {
				t.Fatal("approval reused")
			}
			_, grant := l.Policy.SSHPrincipal(pub)
			switch mode {
			case "success", "lost-approval":
				if completed.Load() != 1 || grant != nil || (mode == "success") != (err == nil) {
					t.Fatal("unexpected approval outcome", err, grant)
				}
			default:
				if err != ErrDenied || completed.Load() != 0 || grant == nil {
					t.Fatal("invalid completion", err, grant)
				}
			}
		})
	}
}
