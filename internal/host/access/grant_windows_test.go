package access

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/host/local"
	"github.com/skt-t1-byungi/winrei/internal/transport/enroll"
	"golang.org/x/crypto/ssh"
	"golang.org/x/sys/windows"
)

// These tests cover "Grant without a click" in docs/wire-v1.md.

// panelFixture attaches a panel that lets verified Macs in.
func panelFixture(t *testing.T) (l *ServiceLedger, c *Consent, lose context.CancelFunc) {
	t.Helper()
	l, c = consentFixture(t)
	release, err := c.AcquirePanel()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	ctx, lose := context.WithCancel(t.Context())
	t.Cleanup(c.GrantWhile(ctx))
	return l, c, lose
}

func proves(name string, pub ssh.PublicKey) HostExchange {
	return func(_ context.Context, _ net.Conn, _ string, begin func() error) (string, []byte, string, error) {
		if err := begin(); err != nil {
			return "", nil, "", err
		}
		return name, pub.Marshal(), "HKT-RWX", nil
	}
}

// enter runs one whole exchange for the current code.
func enter(t *testing.T, c *Consent, ticket string, host HostExchange, complete func(context.Context, net.Conn) error) error {
	t.Helper()
	server, mac := net.Pipe()
	defer mac.Close()
	return c.exchange(t.Context(), server, ticket, host, complete)
}

// verified stops between the exchange and the ledger write.
func verified(t *testing.T, c *Consent, pub ssh.PublicKey) (code PairView, d *decision, leave context.CancelFunc) {
	t.Helper()
	code, err := c.Start()
	if err != nil {
		t.Fatal(err)
	}
	ctx, leave := context.WithDeadline(t.Context(), code.Expires)
	t.Cleanup(leave)
	link := &confirmation{ctx: ctx, cancel: leave, approved: make(chan struct{})}
	err = c.verify(ctx, code.Ticket, link, func(code string, begin func() error) (string, []byte, string, error) {
		return proves("Mac AAAA", pub)(ctx, nil, code, begin)
	})
	if err != nil || link.grant == nil {
		t.Fatal("no grant follows", err)
	}
	return code, link.grant, leave
}

func grants(t *testing.T, l *ServiceLedger) State {
	t.Helper()
	s, err := l.Policy.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// Conditions 1 and 4. One action opens one code, and it lets one Mac in.
func TestOneCodeOneGrant(t *testing.T) {
	l, c, _ := panelFixture(t)
	codes := 0
	c.newCode = func() (string, error) { codes++; return "000123", nil }
	code, err := c.Start()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Start(); err == nil {
		t.Fatal("second code next to an open one")
	}
	first, second := testMacKey(t), testMacKey(t)
	before := time.Now().Add(-time.Second)
	completed := false
	err = enter(t, c, code.Ticket, proves("Mac AAAA", first), func(context.Context, net.Conn) error {
		completed = true
		if s := grants(t, l); len(s.Macs) != 1 || c.View() != (PairView{}) {
			t.Error("completed before the grant, or with the code still shown")
		}
		return nil
	})
	if err != nil || !completed {
		t.Fatal("no grant", err)
	}
	if enter(t, c, code.Ticket, proves("Mac BBBB", second), noComplete) == nil {
		t.Fatal("code used twice")
	}
	s := grants(t, l)
	if len(s.Macs) != 1 || len(s.Notices) != 1 || c.View() != (PairView{}) || codes != 2 { // one refused above
		t.Fatal("state after one grant", len(s.Macs), len(s.Notices), codes)
	}
	n := s.Notices[0]
	g := s.Macs[n.Mac.Mac]
	if g.Generation != n.Mac.Generation || g.Fingerprint != ssh.FingerprintSHA256(first) || n.Name != "Mac AAAA" || n.Used || g.Waiting.IsZero() ||
		g.Made.Before(before) || g.Made.After(time.Now().Add(time.Second)) || !g.Made.Equal(n.Made) {
		t.Fatal("notice differs from its grant")
	}
}

// Without a panel that grants, proving the code is not enough. Neither is an
// exchange that failed after the code was proved.
func TestNoGrantWithoutPanelOrExchange(t *testing.T) {
	l, c := consentFixture(t)
	stop := c.GrantWhile(t.Context())
	stop()
	pub := testMacKey(t)
	pendingConsent(t, c, pub)
	c.Cancel()

	defer c.GrantWhile(t.Context())()
	code, err := c.Start()
	if err != nil {
		t.Fatal(err)
	}
	stop() // a late stop of the earlier panel
	if c.View() != code {
		t.Fatal("late stop closed a newer code")
	}
	err = enter(t, c, code.Ticket, func(ctx context.Context, conn net.Conn, code string, begin func() error) (string, []byte, string, error) {
		name, key, check, err := proves("Mac AAAA", pub)(ctx, conn, code, begin)
		return name, key, check, errors.Join(err, enroll.ErrVerified)
	}, noComplete)
	if err == nil || c.View().Ticket != "" {
		t.Fatal("failed exchange kept its code")
	}
	if s := grants(t, l); len(s.Macs)+len(s.Notices) != 0 {
		t.Fatal("grant without a complete exchange")
	}
}

// Condition 4. A failed write is final for its code.
func TestFailedGrantIsFinal(t *testing.T) {
	l, c, _ := panelFixture(t)
	code, err := c.Start()
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(l.Policy.path()) // Windows refuses to replace it now
	if err != nil {
		t.Fatal(err)
	}
	// The file is free again as soon as the failure shows, so that any later
	// try would succeed. Within one write there is nothing left to try, see
	// TestDecisionIsUsedUp.
	freed := make(chan struct{})
	go func() {
		defer close(freed)
		defer f.Close()
		for until := time.Now().Add(3 * time.Second); !c.View().Failed && time.Now().Before(until); {
			time.Sleep(time.Millisecond)
		}
	}()
	pub := testMacKey(t)
	err = enter(t, c, code.Ticket, proves("Mac AAAA", pub), func(context.Context, net.Conn) error { t.Error("completed"); return nil })
	<-freed
	if err == nil || c.View() != (PairView{Failed: true}) {
		t.Fatal("failure not shown", err)
	}
	for _, key := range []ssh.PublicKey{pub, testMacKey(t)} {
		if enter(t, c, code.Ticket, proves("Mac BBBB", key), noComplete) == nil {
			t.Fatal("code reused after a failed write")
		}
	}
	time.Sleep(100 * time.Millisecond)
	if s := grants(t, l); len(s.Macs)+len(s.Notices) != 0 {
		t.Fatal("write was retried")
	}
	if v, err := c.Start(); err != nil || v.Failed {
		t.Fatal("no new code after a failure", err)
	}
}

func TestDecisionIsUsedUp(t *testing.T) {
	l, c, _ := panelFixture(t)
	_, d, _ := verified(t, c, testMacKey(t))
	f, err := os.Open(l.Policy.path())
	if err != nil {
		t.Fatal(err)
	}
	_, err = d.Enrollment.decide(t.Context(), t.Context(), d.name, true)
	f.Close()
	if err == nil {
		t.Fatal("stored while the ledger could not be replaced")
	}
	if _, err := d.Enrollment.decide(t.Context(), t.Context(), d.name, true); err == nil || len(grants(t, l).Macs) != 0 {
		t.Fatal("second try with the same code")
	}
}

// Condition 6. The window reads the ledger just while a Mac proves the code.
// It must get either the open code or the new Mac, never neither.
func TestStatusIsOneMoment(t *testing.T) {
	l, c, _ := panelFixture(t)
	code, err := c.Start()
	if err != nil {
		t.Fatal(err)
	}
	if s, v, err := c.Status(t.Context()); err != nil || v != code || len(s.Notices) != 0 {
		t.Fatal("open code", err)
	}
	lock, err := local.Lock(filepath.Join(l.Policy.Dir, "access.lock"), true)
	if err != nil {
		t.Fatal(err)
	}
	type reading struct {
		s State
		v PairView
	}
	done := make(chan reading, 1)
	go func() {
		s, v, err := c.Status(t.Context())
		if err != nil {
			t.Error(err)
		}
		done <- reading{s, v}
	}()
	time.Sleep(50 * time.Millisecond) // it waits for the ledger now
	key := testMacKey(t)
	c.pair.mu.Lock()
	trial := *c.pair.active
	trial.credential = key.Marshal()
	trial.pending = &Principal{trial.device, "mac", ssh.FingerprintSHA256(key), "generation"}
	d := c.pair.hand(&trial, "Mac AAAA")
	d.panel = c.pair.holder
	c.pair.mu.Unlock()
	lock.Close()
	select {
	case r := <-done:
		t.Fatal("answered before the outcome", len(r.s.Notices), r.v.Code != "")
	case <-time.After(100 * time.Millisecond):
	}
	if _, err := c.pair.commit(d.panel, d); err != nil {
		t.Fatal(err)
	}
	if r := <-done; len(r.s.Notices) != 1 || r.v != (PairView{}) {
		t.Fatal("neither code nor Mac")
	}
}

// A whole pairing can fit between two looks. Without an open code before and
// after it, only the count of grants tells.
func TestStatusCountsGrants(t *testing.T) {
	l, c, _ := panelFixture(t)
	lock, err := local.Lock(filepath.Join(l.Policy.Dir, "access.lock"), true)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, _, err := c.Status(t.Context()); done <- err }()
	time.Sleep(50 * time.Millisecond) // it waits for the ledger now
	d := &decision{done: make(chan struct{})}
	c.pair.mu.Lock()
	c.pair.handed++
	c.pair.writing = d
	c.pair.mu.Unlock()
	lock.Close()
	select {
	case <-done:
		t.Error("answered with the state before the grant")
	case <-time.After(100 * time.Millisecond):
	}
	c.pair.mu.Lock()
	c.pair.writing = nil
	c.pair.mu.Unlock()
	close(d.done)
	if t.Failed() {
		return
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// Conditions 8 and 9. A Mac that keeps the ledger busy must not keep the user
// of this PC from seeing, pausing or disconnecting it.
func TestBusyMacLeavesRoom(t *testing.T) {
	l, c, _ := panelFixture(t)
	_, d, _ := verified(t, c, testMacKey(t))
	who, err := c.pair.commit(d.panel, d)
	if err != nil {
		t.Fatal(err)
	}
	const hold = 150 * time.Millisecond
	var work sync.WaitGroup
	var ran atomic.Int32
	for i := range 8 {
		work.Go(func() {
			for {
				op := func() error { ran.Add(1); time.Sleep(hold); return nil }
				var err error
				if i%2 == 0 {
					err = l.Policy.Admit(who, op)
				} else {
					err = l.Policy.AdmitGeneration(who, "", op)
				}
				if err != nil {
					return // disconnected
				}
			}
		})
	}
	for ran.Load() < 2 {
		time.Sleep(time.Millisecond)
	}
	for name, request := range map[string]func() error{
		"see":     func() error { _, _, err := c.Status(t.Context()); return err },
		"dismiss": func() error { return l.Policy.Dismiss(who) },
	} {
		start := time.Now()
		err := request()
		if d := time.Since(start); err != nil || d > 3*hold {
			t.Error(name, d, err)
		}
	}
	before := ran.Load()
	for ran.Load() < before+2 {
		time.Sleep(time.Millisecond) // the Mac goes on in between
	}
	if err := l.Policy.Disconnect(who); err != nil {
		t.Error(err)
	}
	work.Wait()
}

// The Mac can also spoil its own grant through the connection. The ledger is
// busy long enough for the Host to see that.
func TestGrantNeedsQuietMac(t *testing.T) {
	for name, spoil := range map[string]func(net.Conn){
		"hangs up":    func(c net.Conn) { c.Close() },
		"sends input": func(c net.Conn) { c.Write([]byte{0}) },
	} {
		t.Run(name, func(t *testing.T) {
			l, c, _ := panelFixture(t)
			code, err := c.Start()
			if err != nil {
				t.Fatal(err)
			}
			server, mac := net.Pipe()
			defer mac.Close()
			pub := testMacKey(t)
			err = c.exchange(t.Context(), server, code.Ticket, func(ctx context.Context, conn net.Conn, code string, begin func() error) (string, []byte, string, error) {
				name, key, check, err := proves("Mac AAAA", pub)(ctx, conn, code, begin)
				lock, e := local.Lock(filepath.Join(l.Policy.Dir, "access.lock"), true)
				if e != nil {
					t.Error(e)
				}
				go spoil(mac)
				time.AfterFunc(150*time.Millisecond, func() { lock.Close() })
				return name, key, check, err
			}, func(context.Context, net.Conn) error { t.Error("completed"); return nil })
			if s := grants(t, l); err == nil || len(s.Macs)+len(s.Notices) != 0 {
				t.Fatal("grant for a Mac that is gone", err)
			}
		})
	}
}

// The grant is durable before the Mac hears of it. If that message is lost,
// the PC still shows the Mac, and the unused grant lapses.
func TestLostCompletionIsAnnounced(t *testing.T) {
	l, c, _ := panelFixture(t)
	code, err := c.Start()
	if err != nil {
		t.Fatal(err)
	}
	err = enter(t, c, code.Ticket, proves("Mac AAAA", testMacKey(t)), func(context.Context, net.Conn) error { return ErrDenied })
	s := grants(t, l)
	if err == nil || len(s.Notices) != 1 || s.Notices[0].Used || s.Macs[s.Notices[0].Mac.Mac].Waiting.IsZero() || c.View() != (PairView{}) {
		t.Fatal("lost completion", err)
	}
}

// Conditions 3, 5 and 6. Each event comes while the write already waits for
// the ledger. The transaction must notice it, and nothing else may block.
func TestGrantGap(t *testing.T) {
	for _, event := range []string{"none", "panel-lost", "panel-released", "cancel", "pause", "pause-resume", "disconnect", "expiry", "closed"} {
		t.Run(event, func(t *testing.T) {
			l, c, lose := panelFixture(t)
			pub := testMacKey(t)
			code, d, leave := verified(t, c, pub)
			if c.View() != (PairView{}) {
				t.Fatal("code shown while its grant is written")
			}
			if _, err := c.Start(); err == nil {
				t.Fatal("new code while a grant is written")
			}
			switch event {
			case "pause", "pause-resume":
				// Another process changes the ledger. No cancel reaches us.
				if err := l.Policy.Pause(true); err != nil {
					t.Fatal(err)
				}
				if event == "pause-resume" && l.Policy.Pause(false) != nil {
					t.Fatal("resume")
				}
			case "expiry":
				d.expires = time.Now().Add(50 * time.Millisecond)
			}
			lock, err := local.Lock(filepath.Join(l.Policy.Dir, "access.lock"), true)
			if err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { _, err := c.pair.commit(d.panel, d); done <- err }()
			time.Sleep(60 * time.Millisecond)
			cancelled := make(chan error, 1)
			switch event {
			case "panel-lost":
				lose()
			case "panel-released":
				c.Cancel()
			case "closed":
				c.close()
			case "disconnect":
				leave()
			case "cancel":
				go func() { cancelled <- c.CancelTicket(t.Context(), code.Ticket) }()
				select {
				case <-cancelled:
					t.Fatal("cancel reported before the outcome was known")
				case <-time.After(60 * time.Millisecond):
				}
			}
			free := make(chan struct{})
			go func() { c.pair.mu.Lock(); c.pair.mu.Unlock(); close(free) }()
			select {
			case <-free:
			case <-time.After(time.Second):
				t.Fatal("the window waits for the ledger")
			}
			lock.Close()
			if err := <-done; (err == nil) != (event == "none") {
				t.Fatal("commit", err)
			}
			if event == "cancel" {
				if err := <-cancelled; err != nil {
					t.Fatal("cancel", err)
				}
			}
			want := 0
			if event == "none" {
				want = 1
			}
			if s := grants(t, l); len(s.Macs) != want || len(s.Notices) != want {
				t.Fatal("grant", len(s.Macs), len(s.Notices))
			}
			stopped := event == "cancel" || event == "panel-released" || event == "closed"
			if v := c.View(); v.Failed != (want == 0 && !stopped) || v.Code != "" {
				t.Fatal("result shown", v.Failed)
			}
		})
	}
}

// Condition 5. The exchange itself must carry the panel into the write. Here
// the panel ends and nothing else has reacted to that yet.
func TestExchangeCarriesPanel(t *testing.T) {
	l, c, lose := panelFixture(t)
	code, err := c.Start()
	if err != nil {
		t.Fatal(err)
	}
	pub := testMacKey(t)
	err = enter(t, c, code.Ticket, func(ctx context.Context, conn net.Conn, code string, begin func() error) (string, []byte, string, error) {
		defer lose()
		return proves("Mac AAAA", pub)(ctx, conn, code, begin)
	}, noComplete)
	if s := grants(t, l); err == nil || len(s.Macs)+len(s.Notices) != 0 || !c.View().Failed {
		t.Fatal("grant without its panel", err)
	}
}

// Condition 6. The Mac was faster. The cancel succeeds, and the ledger that
// is read next names the Mac.
func TestCancelAfterGrant(t *testing.T) {
	l, c, _ := panelFixture(t)
	code, d, _ := verified(t, c, testMacKey(t))
	if _, err := c.pair.commit(d.panel, d); err != nil {
		t.Fatal(err)
	}
	next, err := c.Start()
	if err != nil {
		t.Fatal(err)
	}
	if err := c.CancelTicket(t.Context(), code.Ticket); err != nil || c.View() != next {
		t.Fatal("stale cancel", err)
	}
	if s := grants(t, l); len(s.Macs) != 1 || len(s.Notices) != 1 {
		t.Fatal("grant hidden by a cancel")
	}
	if c.CancelTicket(t.Context(), "") == nil || c.View() != next {
		t.Fatal("cancel without a ticket")
	}
	if err := c.CancelTicket(t.Context(), next.Ticket); err != nil || c.View() != (PairView{}) {
		t.Fatal("cancel", err)
	}
	// Nobody waits forever for an outcome.
	code, d, _ = verified(t, c, testMacKey(t))
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if _, _, err := c.Status(ctx); err == nil {
		t.Fatal("state read before the outcome")
	}
	if c.CancelTicket(ctx, code.Ticket) == nil {
		t.Fatal("reported an unknown outcome")
	}
	if _, err := c.pair.commit(d.panel, d); err == nil {
		t.Fatal("cancelled grant stored")
	}
}

// Condition 5. The Mac hangs up at any moment around the write.
func TestGrantNeedsLiveMac(t *testing.T) {
	l, c, _ := panelFixture(t)
	code, err := c.Start()
	if err != nil {
		t.Fatal(err)
	}
	server, mac := net.Pipe()
	gone := make(chan struct{})
	pub := testMacKey(t)
	err = c.exchange(t.Context(), server, code.Ticket, func(ctx context.Context, conn net.Conn, code string, begin func() error) (string, []byte, string, error) {
		defer func() {
			// The connection ends right after the proof.
			mac.Close()
			context.AfterFunc(ctx, func() { close(gone) })
		}()
		return proves("Mac AAAA", pub)(ctx, conn, code, begin)
	}, func(context.Context, net.Conn) error { <-gone; return ErrDenied })
	<-gone
	if err == nil {
		t.Fatal("completed without a Mac")
	}
	// The race is real, so either outcome is right. A stored grant must be
	// unused and announced.
	if s := grants(t, l); len(s.Macs) != len(s.Notices) || len(s.Notices) == 1 && s.Notices[0].Used {
		t.Fatal("unannounced grant")
	}
}

func grantMac(t *testing.T, c *Consent, pub ssh.PublicKey) Principal {
	t.Helper()
	_, d, _ := verified(t, c, pub)
	who, err := c.pair.commit(d.panel, d)
	if err != nil {
		t.Fatal(err)
	}
	return who
}

func TestLapseOnRead(t *testing.T) {
	for _, read := range []string{"snapshot", "login", "blocked replacement"} {
		t.Run(read, func(t *testing.T) {
			l, c, _ := panelFixture(t)
			key := testMacKey(t)
			expired, live := grantMac(t, c, key), grantMac(t, c, testMacKey(t))
			p := Policy{Dir: l.Policy.Dir}
			if err := p.record(true, func(r *policyRecord) error {
				r.Unproven[expired.Generation] = time.Now().Add(-time.Second)
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			switch read {
			case "snapshot":
				if s, err := p.Snapshot(); err != nil || len(s.Macs) != 1 || s.Macs[live.Mac].Waiting.IsZero() {
					t.Fatal("snapshot", err)
				}
			case "blocked replacement":
				// A reader without delete sharing prevents atomic replacement.
				f, err := os.Open(p.path())
				if err != nil {
					t.Fatal(err)
				}
				_, err = p.SSHPrincipal(key)
				f.Close()
				if err != ErrLedger {
					t.Fatal("confirmed removal without saving it", err)
				}
				fallthrough
			case "login":
				if _, err := p.SSHPrincipal(key); err != ErrDenied {
					t.Fatal("expired grant", err)
				}
			}
			// Read the file directly. Another policy read would hide stale grants.
			var r policyRecord
			if err := local.Read(p.path(), &r); err != nil {
				t.Fatal(err)
			}
			if len(r.Macs) != 1 || !r.matches(live) || !r.Macs[live.Mac].Waiting.IsZero() ||
				len(r.Unproven) != 1 || r.Unproven[live.Generation].IsZero() ||
				len(r.Credentials) != 1 || len(r.Credentials[live.Generation]) == 0 {
				t.Fatal("lapse not persisted or other grant changed")
			}
			if len(r.Notices) != 2 || r.Notices[0].Mac != expired || r.Notices[0].Used ||
				r.Notices[1].Mac != live || r.Notices[1].Used {
				t.Fatal("notices changed")
			}
		})
	}
}

// Conditions 7 and 8. A notice is about one exact grant and outlives it.
func TestNoticeOutlivesGrant(t *testing.T) {
	l, c, _ := panelFixture(t)
	find := func(who Principal) (n Notice, live bool) {
		t.Helper()
		// As a restarted service reads it.
		s, err := Policy{Dir: l.Policy.Dir}.Snapshot()
		if err != nil {
			t.Fatal(err)
		}
		for _, n = range s.Notices {
			if n.Mac == who {
				return n, s.Macs[who.Mac].Generation == who.Generation
			}
		}
		t.Fatal("notice gone")
		return
	}
	used, lapsed, own, cut := testMacKey(t), testMacKey(t), testMacKey(t), testMacKey(t)
	a, b := grantMac(t, c, used), grantMac(t, c, lapsed)
	x, y := grantMac(t, c, own), grantMac(t, c, cut)
	if n, live := find(a); n.Used || !live {
		t.Fatal("connected before the first login")
	}
	if _, err := l.Policy.SSHPrincipal(used); err != nil {
		t.Fatal(err)
	}
	if n, live := find(a); !n.Used || !live {
		t.Fatal("login not recorded")
	}
	// Time runs out for a Mac that never came.
	if err := l.Policy.record(true, func(r *policyRecord) error { r.Unproven[b.Generation] = time.Now().Add(-time.Second); return nil }); err != nil {
		t.Fatal(err)
	}
	if n, live := find(b); n.Used || live {
		t.Fatal("lapsed grant", n.Used, live)
	}
	if _, err := l.Policy.SSHPrincipal(lapsed); err != ErrDenied {
		t.Fatal("lapsed key", err)
	}
	// A Mac that takes what it wants and removes itself stays visible.
	if _, err := l.Policy.SSHPrincipal(own); err != nil {
		t.Fatal(err)
	}
	if err := l.Policy.RevokeEnrollment(x); err != nil {
		t.Fatal(err)
	}
	if n, live := find(x); !n.Used || live {
		t.Fatal("self-removed Mac", n.Used, live)
	}
	// Condition 9. The owner disconnects one exact grant before its login.
	wrong := y
	wrong.Generation = a.Generation
	if l.Policy.Disconnect(wrong) == nil || l.Policy.Disconnect(Principal{}) == nil || l.Policy.Dismiss(wrong) == nil || l.Policy.Dismiss(Principal{}) == nil {
		t.Fatal("inexact request")
	}
	if err := l.Policy.Disconnect(y); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Policy.SSHPrincipal(cut); err != ErrDenied {
		t.Fatal("disconnected key", err)
	}
	if l.Policy.Admit(y, func() error { return nil }) == nil || l.Policy.Disconnect(y) == nil {
		t.Fatal("disconnected grant still in use")
	}
	// Dismissing changes no access, and no other notice.
	if err := l.Policy.Dismiss(a); err != nil {
		t.Fatal(err)
	}
	if s := grants(t, l); len(s.Notices) != 2 || len(s.Macs) != 1 || s.Notices[0].Mac != b || s.Notices[1].Mac != x {
		t.Fatal("other notices changed", len(s.Notices), len(s.Macs))
	}
	if _, err := l.Policy.SSHPrincipal(used); err != nil {
		t.Fatal("dismissed Mac lost access", err)
	}
	// Dismissed after the grant is gone, too.
	if l.Policy.Dismiss(b) != nil || l.Policy.Disconnect(x) != nil || len(grants(t, l).Notices) != 0 {
		t.Fatal("cannot dismiss")
	}
}

// The window reads every notice in one message. So many unseen ones that it
// could not open must never build up.
func TestUnseenMacsAreBounded(t *testing.T) {
	l, c, _ := panelFixture(t)
	last := Principal{Device: "pc", Mac: "last", Fingerprint: "f", Generation: "g"}
	if err := l.Policy.record(true, func(r *policyRecord) error {
		for range MaxNotices - 1 {
			r.Notices = append(r.Notices, Notice{Mac: last, Name: "Mac AAAA"})
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	_, d, _ := verified(t, c, testMacKey(t))
	if _, err := c.pair.commit(d.panel, d); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Start(); err == nil || len(grants(t, l).Notices) != MaxNotices {
		t.Fatal("code without room for its notice")
	}
	if err := l.Policy.Dismiss(last); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Start(); err != nil {
		t.Fatal(err)
	}
}

// Condition 10. A ledger from an older Host has neither dates nor notices.
func TestOlderLedger(t *testing.T) {
	l, c, _ := panelFixture(t)
	key := testMacKey(t)
	_, d, _ := verified(t, c, key)
	if _, err := c.pair.commit(d.panel, d); err != nil {
		t.Fatal(err)
	}
	if err := l.Policy.record(true, func(r *policyRecord) error {
		for id, g := range r.Macs {
			g.Made = time.Time{}
			r.Macs[id] = g
		}
		r.Notices = nil
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Policy.SSHPrincipal(key); err != nil {
		t.Fatal("older grant refused", err)
	}
	for _, g := range grants(t, l).Macs {
		if !g.Made.IsZero() {
			t.Fatal("invented a date")
		}
	}
}

// Another account must not see or keep the Macs of the one before.
func TestAccountChangeEndsNotices(t *testing.T) {
	l, c, _ := panelFixture(t)
	_, d, _ := verified(t, c, testMacKey(t))
	if _, err := c.pair.commit(d.panel, d); err != nil {
		t.Fatal(err)
	}
	other, err := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Policy.BindAccount(other); err != nil {
		t.Fatal(err)
	}
	if s := grants(t, l); len(s.Macs)+len(s.Notices) != 0 {
		t.Fatal("kept for another account")
	}
}
