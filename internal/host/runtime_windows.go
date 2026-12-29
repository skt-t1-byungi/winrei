package host

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/sshhost"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/discovery"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"github.com/skt-t1-byungi/winrei/internal/transport/enroll"
	"golang.org/x/sys/windows"
)

// Selection is the machine-wide choice an administrator approved locally.
// Nothing here comes from a peer, a helper or the interactive preview.
type Selection struct {
	Account *windows.SID
	Digest  [32]byte // installed image, from the installer's receipt
	// Open binds both listeners on the approved network, or fails. They
	// close when the context ends. device is the ID of this installation.
	Open func(ctx context.Context, device string) (Route, error)
}

// Route is one opening of the approved network.
type Route struct {
	Enrollment, SSH net.Listener
	Address         string // for the local screen only
	// Name is what anyone on this network may see. A Mac finds the PC again by
	// the name it got while pairing, so announce the same one.
	Name string
	// Announce publishes the discovery hint until the context ends or allowed
	// turns false. Optional.
	Announce func(ctx context.Context, allowed func() bool) error
	Public   bool // Windows calls this network public
}

// RouteView is what the local screen may show about the listeners.
type RouteView struct {
	State, Address, Name string
	Public               bool
}

const (
	RouteListening = "listening"
	RouteElsewhere = "other-network" // not on the approved network now
	RoutePortBusy  = "port-conflict"
	RouteFailed    = "failed"
)

func routeState(err error) string {
	switch {
	case errors.Is(err, windows.WSAEADDRINUSE), errors.Is(err, windows.WSAEACCES):
		return RoutePortBusy
	case errors.Is(err, discovery.ErrRouteLost), errors.Is(err, discovery.ErrRouteDenied):
		return RouteElsewhere
	}
	return RouteFailed
}

// Runtime is the only owner of the service ledger. The SSH listener, the
// enrollment listener and the consent panel share its one policy and one
// attempt budget. It never runs a command itself.
type Runtime struct {
	pick    Selection
	policy  access.Policy
	pairing func(name string) (access.HostExchange, error)
	consent *access.Consent
	panel   *PanelServer
	gate    *Gateway
	server  sshhost.Server
	worker  workerSlot
	view    atomic.Pointer[RouteView]
	next    func(context.Context) (*service.Launched, error)
	retry   time.Duration
	// uncertain is set once a discovery record may still be out. listen's
	// goroutine writes it, and run reads it after they have ended.
	uncertain bool
}

// Run is the service body. It reports ready once local helpers can attach.
// Losing a route or a worker is not a service failure: the listeners close
// and reopen only on the approved route, and new work is refused meanwhile.
func Run(ctx context.Context, bridge *service.Bridge, ready func(), dir string, pick Selection) (err error) {
	if pick.Account == nil || pick.Open == nil {
		return access.ErrDenied
	}
	ledger, err := access.OpenServiceLedger(dir)
	if errors.Is(err, access.ErrHostKey) {
		return service.At(service.StepHostKey, err)
	}
	if err != nil {
		return service.At(service.StepLedger, err)
	}
	defer func() { err = errors.Join(err, ledger.Close()) }()
	user, err := ledger.Policy.BindAccount(pick.Account)
	if err != nil {
		return service.At(service.StepAccount, err)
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
		return service.At(service.StepIdentity, err)
	}
	endpoint, err := service.NewEndpoint(pick.Account, pick.Digest)
	if err == nil {
		err = endpoint.Check()
	}
	if err != nil {
		return service.At(service.StepPipe, err)
	}
	r := &Runtime{pick: pick, policy: ledger.Policy, pairing: ledger.Exchange, consent: consent, panel: panel, next: endpoint.Next, retry: 2 * time.Second}
	panel.route = r.route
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
		err := r.listen(ctx)
		if ctx.Err() == nil {
			r.view.Store(&RouteView{State: routeState(err)})
		}
		if r.uncertain && ctx.Err() == nil && routeState(err) == RouteElsewhere {
			// The record could now show up on another network. Only the
			// end of this process certainly removes it.
			return service.At(service.StepDiscovery, errors.Join(discovery.ErrWithdrawal, err))
		}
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
func (r *Runtime) listen(ctx context.Context) (err error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	state, err := r.policy.Snapshot()
	if err != nil {
		return err
	}
	route, err := r.pick.Open(ctx, state.Device)
	if err != nil {
		return err
	}
	exchange, err := r.pairing(route.Name)
	if err != nil {
		return err
	}
	r.view.Store(&RouteView{RouteListening, route.Address, route.Name, route.Public})
	var work sync.WaitGroup
	defer func() { cancel(); work.Wait() }()
	work.Go(func() {
		defer cancel()
		r.consent.Accept(ctx, route.Enrollment, exchange, enroll.Complete)
	})
	if route.Announce != nil && !r.uncertain {
		work.Go(func() { r.uncertain = r.announce(ctx, route.Announce) })
	}
	return r.gate.serveTransport(ctx, route.SSH, r.server, relay(r.policy, r.worker.open))
}

// announce keeps the hint up while the Host accepts new work. Discovery is
// optional: after an uncertain withdrawal it stops until the next service
// start and the listeners stay, because a typed address still works.
func (r *Runtime) announce(ctx context.Context, publish func(context.Context, func() bool) error) (uncertain bool) {
	active := func() bool {
		s, err := r.policy.Snapshot()
		return err == nil && !s.Paused
	}
	for {
		if active() {
			if err := publish(ctx, active); errors.Is(err, discovery.ErrWithdrawal) {
				return true
			}
		}
		if !pause(ctx, r.retry) {
			return false
		}
	}
}

func (r *Runtime) route() RouteView {
	if v := r.view.Load(); v != nil {
		return *v
	}
	return RouteView{}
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
