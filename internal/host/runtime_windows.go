package host

import (
	"context"
	"errors"
	"net"
	"sync"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/sshhost"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"golang.org/x/sys/windows"
)

// Selection is the machine-wide choice an administrator approved locally.
// Nothing here comes from a peer, a helper or the interactive preview.
type Selection struct {
	Account *windows.SID
	Digest  [32]byte // installed image, from the installer's receipt
	// Open binds both approved listeners on the approved route, or fails.
	Open func(context.Context) (enrollment, ssh net.Listener, err error)
	// Exchange and Complete stay nil until the reviewed revision is pinned.
	// Enrollment connections are then closed without an answer.
	Exchange access.HostExchange
	Complete func(context.Context, net.Conn) error
}

// Runtime is the only owner of the service ledger. The SSH listener, the
// enrollment listener and the consent panel share its one policy and one
// attempt budget. It never runs a command itself.
type Runtime struct {
	pick    Selection
	policy  access.Policy
	consent *access.Consent
	panel   *PanelServer
	gate    *Gateway
	server  sshhost.Server
	worker  workerSlot
	next    func(context.Context) (*service.Launched, error)
	retry   time.Duration
}

// Run is the service body. It reports ready once local helpers can attach.
// Losing a route or a worker is not a service failure: the listeners close
// and reopen only on the approved route, and new work is refused meanwhile.
func Run(ctx context.Context, bridge *service.Bridge, ready func(), dir string, pick Selection) (err error) {
	if pick.Account == nil || pick.Open == nil {
		return access.ErrDenied
	}
	ledger, err := access.OpenServiceLedger(dir)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, ledger.Close()) }()
	user, err := ledger.Policy.BindAccount(pick.Account)
	if err != nil {
		return err
	}
	consent, err := access.NewConsent(ledger)
	if err != nil {
		return err
	}
	panel, err := NewPanelServer(ledger)
	if err != nil {
		return err
	}
	if err = service.ExposeService(pick.Account); err != nil {
		return err
	}
	endpoint, err := service.NewEndpoint(pick.Account, pick.Digest)
	if err != nil {
		return err
	}
	r := &Runtime{pick: pick, policy: ledger.Policy, consent: consent, panel: panel, next: endpoint.Next, retry: 2 * time.Second}
	r.server = sshhost.Server{HostKey: ledger.HostKey, Account: user, Authorize: ledger.Policy.SSHPrincipal}
	return r.run(ctx, bridge, ready)
}

func (r *Runtime) run(ctx context.Context, bridge *service.Bridge, ready func()) error {
	gate, err := NewGateway(&Host{Policy: r.policy}, workerBudget())
	if err != nil {
		return err
	}
	r.gate = gate
	ctx, cancel := context.WithCancel(ctx)
	var work sync.WaitGroup
	defer func() { cancel(); work.Wait() }()
	work.Go(func() { r.helpers(ctx, bridge) })
	ready()
	for {
		r.listen(ctx)
		if !pause(ctx, r.retry) {
			return ctx.Err()
		}
	}
}

func pause(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// listen serves one opening of the approved route. Either port ending
// closes the other, and every connection stops before it returns.
func (r *Runtime) listen(ctx context.Context) error {
	enrollment, ssh, err := r.pick.Open(ctx)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	var work sync.WaitGroup
	defer func() { cancel(); work.Wait() }()
	work.Go(func() {
		defer cancel()
		r.consent.Accept(ctx, enrollment, r.pick.Exchange, r.pick.Complete)
	})
	return r.gate.serveTransport(ctx, ssh, r.server, relay(r.policy, r.worker.open))
}

// helpers accepts verified launches one at a time and serves each in the
// background. A failed launch changes nothing about an existing helper.
func (r *Runtime) helpers(ctx context.Context, bridge *service.Bridge) {
	var work sync.WaitGroup
	defer work.Wait()
	slots := make(chan struct{}, 4)
	for {
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			return
		}
		l, err := r.next(ctx)
		if err != nil {
			<-slots
			if !pause(ctx, r.retry/10) {
				return
			}
			continue
		}
		work.Go(func() {
			defer func() { <-slots }()
			defer l.Close()
			if l.Mode == service.PanelMode {
				r.panel.Serve(ctx, bridge, l.Pipe, r.pick.Account, l.Peer, l.Session)
				return
			}
			attach, channel, err := AcceptWorker(ctx, l.Pipe, r.pick.Account, l.Peer, l.Session)
			if err != nil {
				return
			}
			defer channel.Close()
			// The worker proved it holds the workspace lock, so any earlier
			// worker has already exited.
			defer r.worker.set(attach)()
			(&service.Worker{Peer: l.Peer}).Wait(ctx)
		})
	}
}

// workerSlot routes new connections to the current worker only. Existing
// connections stay with the worker that accepted them.
type workerSlot struct {
	mu      sync.Mutex
	attach  Attach
	version uint64
}

func (s *workerSlot) set(a Attach) (clear func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.version++
	s.attach = a
	mine := s.version
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.version == mine {
			s.attach = nil
		}
	}
}

// open refuses at once while nobody is signed in with a running worker.
// The service never starts a login and never runs the work itself.
func (s *workerSlot) open(ctx context.Context) (WorkerPipes, error) {
	s.mu.Lock()
	attach := s.attach
	s.mu.Unlock()
	if attach == nil {
		return WorkerPipes{}, service.ErrHelper
	}
	return attach(ctx)
}
