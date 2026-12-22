package host

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/sshhost"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/discovery"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"golang.org/x/crypto/ssh"
)

func signer(t *testing.T) ssh.Signer {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// The ledger, route and helper source are synthetic. The listeners, SSH and
// both serving loops are the production ones.
func TestRuntimeRoutesAndWorkers(t *testing.T) {
	policy := access.Policy{Dir: t.TempDir()}
	if err := policy.Initialize(); err != nil {
		t.Fatal(err)
	}
	mac, host := signer(t), signer(t)
	e, err := policy.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Attempt(func() (string, string, error) { return "mac", ssh.FingerprintSHA256(mac.PublicKey()), nil }); err != nil {
		t.Fatal(err)
	}
	who, err := e.Decide("Synthetic Mac", true)
	if err != nil {
		t.Fatal(err)
	}
	if err := policy.StoreCredential(who, mac.PublicKey().Marshal()); err != nil {
		t.Fatal(err)
	}

	type pair struct{ enrollment, ssh net.Listener }
	opened := make(chan pair, 4)
	var routes atomic.Int32
	r := &Runtime{policy: policy, consent: &access.Consent{}, retry: 20 * time.Millisecond}
	r.server = sshhost.Server{HostKey: host, Account: "user", Authorize: policy.SSHPrincipal}
	r.pick.Open = func(context.Context) (Route, error) {
		if routes.Add(1) == 1 {
			return Route{}, discovery.ErrRouteLost
		}
		var p pair
		for _, l := range []*net.Listener{&p.enrollment, &p.ssh} {
			var err error
			if *l, err = net.Listen("tcp4", "127.0.0.1:0"); err != nil {
				return Route{}, err
			}
		}
		opened <- p
		return Route{Enrollment: p.enrollment, SSH: p.ssh, Address: "synthetic"}, nil
	}
	r.next = func(ctx context.Context) (*service.Launched, error) { <-ctx.Done(); return nil, ctx.Err() }

	ctx, cancel := context.WithCancel(t.Context())
	done, ready := make(chan error, 1), make(chan struct{})
	go func() { done <- r.run(ctx, new(service.Bridge), func() { close(ready) }) }()
	<-ready
	p := <-opened
	for until := time.Now().Add(time.Second); r.route() != (RouteView{RouteListening, "synthetic"}); time.Sleep(time.Millisecond) {
		if time.Now().After(until) {
			t.Fatal("listening state not shown", r.route())
		}
	}

	// Enrollment is off: the port accepts and closes without a byte.
	c, err := net.Dial("tcp4", p.enrollment.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	c.SetDeadline(time.Now().Add(3 * time.Second))
	if b, err := io.ReadAll(c); len(b) != 0 || err != nil {
		t.Fatal("inactive enrollment answered", err)
	}
	c.Close()

	dial := func(addr string) error {
		cfg := ssh.ClientConfig{User: "user", Auth: []ssh.AuthMethod{ssh.PublicKeys(mac)}, HostKeyCallback: ssh.FixedHostKey(host.PublicKey()), Timeout: 3 * time.Second}
		conn, err := ssh.Dial("tcp4", addr, &cfg)
		if err != nil {
			return err
		}
		defer conn.Close()
		ch, reqs, err := conn.OpenChannel("session", nil)
		if err != nil {
			return err
		}
		go ssh.DiscardRequests(reqs)
		if ok, err := ch.SendRequest("subsystem", true, ssh.Marshal(struct{ Name string }{"winrei-v1"})); err != nil || !ok {
			return errors.New("subsystem refused")
		}
		_, err = io.ReadFull(ch, make([]byte, 2))
		return err
	}
	if dial(p.ssh.Addr().String()) == nil {
		t.Fatal("served without a worker")
	}
	fake := func(tag string) Attach {
		return func(context.Context) (WorkerPipes, error) {
			ca, cb := net.Pipe()
			oa, ob := net.Pipe()
			ga, gb := net.Pipe()
			go func() { io.WriteString(cb, tag); io.Copy(io.Discard, cb); ob.Close(); gb.Close() }()
			return WorkerPipes{ca, oa, ga}, nil
		}
	}
	clearOld := r.worker.set(fake("w1"))
	if err := dial(p.ssh.Addr().String()); err != nil {
		t.Fatal("worker not used", err)
	}
	clearNew := r.worker.set(fake("w2"))
	clearOld() // a late exit of the old worker must not drop the new one
	if err := dial(p.ssh.Addr().String()); err != nil {
		t.Fatal("replacement dropped", err)
	}
	clearNew()
	if dial(p.ssh.Addr().String()) == nil {
		t.Fatal("served after the worker left")
	}

	// Losing either port closes both, then the approved route reopens.
	p.enrollment.Close()
	q := <-opened
	if _, err := net.DialTimeout("tcp4", p.ssh.Addr().String(), time.Second); err == nil {
		t.Fatal("old SSH port outlived its route")
	}
	r.worker.set(fake("w3"))
	if err := dial(q.ssh.Addr().String()); err != nil {
		t.Fatal("route not restored", err)
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("runtime did not drain")
	}
	if _, err := net.DialTimeout("tcp4", q.ssh.Addr().String(), time.Second); err == nil {
		t.Fatal("listening after stop")
	}
}

func TestRunNeedsServiceIdentity(t *testing.T) {
	if err := Run(t.Context(), new(service.Bridge), func() { t.Error("ready") }, t.TempDir(), Selection{}); err == nil {
		t.Fatal("ran without an approved selection")
	}
}

func TestRouteStates(t *testing.T) {
	taken, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	_, busy := net.Listen("tcp4", taken.Addr().String())
	for want, err := range map[string]error{RoutePortBusy: busy, RouteElsewhere: errors.Join(discovery.ErrRouteLost, io.EOF), RouteFailed: io.EOF} {
		if got := routeState(err); got != want {
			t.Fatal(got, err)
		}
	}
}

// Nothing is announced while paused. An uncertain withdrawal ends discovery
// but not the listeners, and ends the service only once the approved
// network is gone.
func TestAnnouncement(t *testing.T) {
	for _, mode := range []string{"registration", "pause", "network"} {
		t.Run(mode, func(t *testing.T) {
			policy := access.Policy{Dir: t.TempDir()}
			if err := errors.Join(policy.Initialize(), policy.Pause(true)); err != nil {
				t.Fatal(err)
			}
			r := &Runtime{policy: policy, consent: &access.Consent{}, retry: 5 * time.Millisecond}
			published, failed := make(chan struct{}, 8), make(chan struct{}, 8)
			opened := make(chan net.Listener, 8)
			var away atomic.Bool
			r.pick.Open = func(context.Context) (Route, error) {
				if away.Load() {
					return Route{}, discovery.ErrRouteLost
				}
				a, err := net.Listen("tcp4", "127.0.0.1:0")
				if err != nil {
					return Route{}, err
				}
				b, err := net.Listen("tcp4", "127.0.0.1:0")
				if err != nil {
					return Route{}, err
				}
				opened <- b
				return Route{Enrollment: a, SSH: b, Announce: func(ctx context.Context, allowed func() bool) error {
					published <- struct{}{}
					for mode != "registration" && allowed() && pause(ctx, time.Millisecond) {
					}
					failed <- struct{}{}
					return errors.Join(context.DeadlineExceeded, discovery.ErrWithdrawal)
				}}, nil
			}
			r.next = func(ctx context.Context) (*service.Launched, error) { <-ctx.Done(); return nil, ctx.Err() }
			done := make(chan error, 1)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			go func() { done <- r.run(ctx, new(service.Bridge), func() {}) }()
			ssh := <-opened
			select {
			case <-published:
				t.Fatal("announced while paused")
			case <-time.After(60 * time.Millisecond):
			}
			if err := policy.Pause(false); err != nil {
				t.Fatal(err)
			}
			<-published
			if mode == "pause" {
				if err := policy.Pause(true); err != nil {
					t.Fatal(err)
				}
			}
			serving := func(l net.Listener) {
				t.Helper()
				select {
				case err := <-done:
					t.Fatal("service ended", err)
				case <-published:
					t.Fatal("announced again")
				case <-time.After(60 * time.Millisecond):
				}
				c, err := net.Dial("tcp4", l.Addr().String())
				if err != nil {
					t.Fatal("listener closed", err)
				}
				c.Close()
			}
			if mode != "network" {
				<-failed
				if err := policy.Pause(false); err != nil {
					t.Fatal(err)
				}
				serving(ssh)
				// The same network with another address: serve, stay silent.
				ssh.Close()
				ssh = <-opened
				serving(ssh)
			}
			away.Store(true)
			ssh.Close()
			select {
			case err := <-done:
				var step *service.StepError
				if !errors.Is(err, discovery.ErrWithdrawal) || !errors.As(err, &step) || step.Step != service.StepDiscovery {
					t.Fatal(err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("kept running with a record that may appear elsewhere")
			}
		})
	}
}
