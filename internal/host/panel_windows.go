package host

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/prereq"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/desktop"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"golang.org/x/sys/windows"
)

// Only the service's local UI pipe uses these messages. No RPC accepts
// identity material for approval, a user-selected account, or a storage path.
type panelRequest struct {
	Action string
	Ticket string           // only for cancel
	Mac    access.Principal // only for remove, rename and dismiss
	Name   string           // only for rename, empty to clear it
}

// localView leaves out the check value. Nobody compares it any more, so it
// never leaves the service.
type localView struct {
	Ticket, Code               string
	Expires                    time.Time
	Expired, Exhausted, Failed bool
}
type panelReply struct {
	OK     bool
	Policy access.State
	Prompt *localView
	Route  RouteView
}

// A single verified panel owns consent for this service ledger. Separate
// worker connections cannot open this window or receive a code. A Mac that
// proves the code gets its grant without another click, so everything that
// ends the panel must also end the code.
type PanelServer struct {
	policy access.Policy
	flow   *access.Consent
	route  func() RouteView
}

func NewPanelServer(l *access.ServiceLedger) (*PanelServer, error) {
	c, err := access.NewConsent(l)
	if err != nil {
		return nil, err
	}
	return &PanelServer{policy: l.Policy, flow: c}, nil
}

func (p *PanelServer) Serve(ctx context.Context, bridge *service.Bridge, launch *service.HelperPipe, account *windows.SID, peer service.Peer, session uint32) error {
	if launch == nil {
		return service.ErrHelper
	}
	defer launch.Close()
	if p == nil || p.flow == nil || bridge == nil {
		return service.ErrHelper
	}
	// A helper that never connects must not keep its slot.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	timer := time.AfterFunc(10*time.Second, cancel)
	pipe, err := launch.AcceptAccount(ctx, peer, session, account)
	if err != nil {
		return err
	}
	defer pipe.Close()
	if !timer.Stop() {
		return service.ErrHelper
	}
	release, err := p.flow.AcquirePanel()
	if err != nil {
		return err
	}
	defer release()
	binding, err := bridge.Bind(peer, session, account)
	if err != nil {
		return err
	}
	return p.bound(ctx, binding, pipe)
}

// bound serves one panel for as long as its binding. That ends as soon as the
// PC is locked, the session changes or the helper exits. Grants depend on this
// same context, so none of these needs another step to reach them.
func (p *PanelServer) bound(ctx context.Context, binding *service.Binding, pipe io.ReadWriteCloser) error {
	defer binding.Close()
	stop := context.AfterFunc(ctx, binding.Close)
	defer stop()
	return p.serve(binding.Context(), pipe, func(call context.Context, req panelRequest) (panelReply, error) {
		return service.Observe(call, binding, func(task context.Context) (panelReply, error) { return p.apply(task, req), nil })
	})
}

func (p *PanelServer) serve(ctx context.Context, pipe io.ReadWriteCloser, dispatch func(context.Context, panelRequest) (panelReply, error)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer p.flow.GrantWhile(ctx)()
	requests := make(chan panelRequest)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer cancel()
		for {
			var r panelRequest
			if receiveLocal(pipe, &r) != nil {
				return
			}
			select {
			case requests <- r:
			case <-ctx.Done():
				return
			}
		}
	}()
	stop := context.AfterFunc(ctx, func() { pipe.Close() })
	defer func() { stop(); cancel(); pipe.Close(); <-done }()
	for {
		select {
		case <-ctx.Done():
			return service.ErrHelper
		case req := <-requests:
			if ctx.Err() != nil {
				return service.ErrHelper
			}
			reply, err := dispatch(ctx, req)
			if err != nil || ctx.Err() != nil || sendLocal(pipe, reply) != nil {
				return service.ErrHelper
			}
		}
	}
}

func (p *PanelServer) apply(ctx context.Context, req panelRequest) panelReply {
	var out panelReply
	exact := req.Action == "remove" || req.Action == "rename" || req.Action == "dismiss"
	if ctx.Err() != nil || (req.Action == "cancel") != (req.Ticket != "") || exact != (req.Mac != (access.Principal{})) || req.Name != "" && req.Action != "rename" {
		return out
	}
	var err error
	switch req.Action {
	case "status":
		if p.route != nil {
			out.Route = p.route()
		}
		out.Policy, out.Prompt, err = p.status(ctx)
	case "pause", "resume":
		p.flow.Cancel()
		err = p.policy.PauseContext(ctx, req.Action == "pause")
	case "remove":
		err = p.policy.Disconnect(req.Mac)
	case "dismiss":
		err = p.policy.Dismiss(req.Mac)
	case "rename":
		err = p.policy.SetAlias(req.Mac, req.Name)
	case "start":
		_, err = p.flow.Start()
	case "cancel":
		// OK does not mean that no Mac got in. The window reads the state next.
		err = p.flow.CancelTicket(ctx, req.Ticket)
	default:
		return out
	}
	if err != nil {
		return panelReply{}
	}
	out.OK = true
	return out
}

func (p *PanelServer) status(ctx context.Context) (access.State, *localView, error) {
	if !p.flow.Supported() {
		state, err := p.policy.Snapshot()
		return state, nil, err
	}
	state, v, err := p.flow.Status(ctx)
	if err != nil {
		// The window has no code to show now, so the code ends here.
		p.flow.Cancel()
		return access.State{}, nil, err
	}
	if state.Paused {
		return state, nil, nil
	}
	return state, &localView{v.Ticket, v.Code, v.Expires, v.Expired, v.Exhausted, v.Failed}, nil
}

// Panel has no fallback to the interactive user's preview ledger. A lost
// mutation reply is ambiguous, so discard this channel and never replay it.
type Panel struct {
	mu      sync.Mutex
	pipe    io.ReadWriteCloser
	ready   func() error
	replies chan panelReply
	lost    chan struct{}
}

func newPanel(pipe io.ReadWriteCloser, ready func() error) *Panel {
	p := &Panel{pipe: pipe, ready: ready, replies: make(chan panelReply, 1), lost: make(chan struct{})}
	go p.read()
	return p
}

// read notices the end of the channel between requests too. The service
// closes it when the session changes, for example when the PC is locked.
func (p *Panel) read() {
	defer close(p.lost)
	defer p.pipe.Close()
	for {
		var reply panelReply
		if receiveLocal(p.pipe, &reply) != nil {
			return
		}
		select {
		case p.replies <- reply:
		default:
			return // nobody asked
		}
	}
}

// Lost is closed once this panel can never work again. Open a new one.
func (p *Panel) Lost() <-chan struct{} { return p.lost }

func OpenPanel(ctx context.Context, name string, broker service.Peer) (*Panel, error) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil || !prereq.SignedIn(u.User.Sid) || desktop.Status() != "available" {
		return nil, service.At(service.StepSignIn, errors.Join(service.ErrHelper, err))
	}
	pipe, err := service.DialService(ctx, name, broker)
	if err != nil {
		return nil, service.At(service.StepChannel, err)
	}
	return newPanel(pipe, desktop.Ready), nil
}

func (p *Panel) Close() error { return p.pipe.Close() }

// panelLimit leaves room for the operations of a Mac that a request may have
// to wait for. A window capture takes up to three seconds, and a state that a
// new grant interrupts waits for the ledger three times. A Mac that holds the
// ledger for longer, for example with a very large workspace, ends the window.
const panelLimit = 10 * time.Second

// cancelLimit is shorter, because until then a Mac could still use the code.
// The end of the channel cancels it too.
const cancelLimit = 4 * time.Second

func (p *Panel) call(req panelRequest) (panelReply, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ready != nil && p.ready() != nil {
		p.pipe.Close()
		return panelReply{}, service.ErrHelper
	}
	stop := time.AfterFunc(panelLimit, func() { p.pipe.Close() })
	defer stop.Stop()
	var reply panelReply
	if sendLocal(p.pipe, req) != nil {
		p.pipe.Close()
		return panelReply{}, service.ErrHelper
	}
	select {
	case reply = <-p.replies:
	case <-p.lost:
		return panelReply{}, service.ErrHelper
	}
	if !reply.OK {
		return panelReply{}, access.ErrDenied
	}
	return reply, nil
}
func (p *Panel) Snapshot() (access.State, *access.PairView, RouteView, error) {
	r, err := p.call(panelRequest{Action: "status"})
	if err != nil || r.Prompt == nil {
		return r.Policy, nil, r.Route, err
	}
	v := r.Prompt
	return r.Policy, &access.PairView{Ticket: v.Ticket, Code: v.Code, Expires: v.Expires, Expired: v.Expired, Exhausted: v.Exhausted, Failed: v.Failed}, r.Route, nil
}
func (p *Panel) StartPairing() error { _, err := p.call(panelRequest{Action: "start"}); return err }

// CancelPairing ends the code with this ticket. A Mac may have used it just
// before, so only the next Snapshot tells whether one got in.
func (p *Panel) CancelPairing(ticket string) error {
	// Count from the click. Another request may be in the way.
	stop := time.AfterFunc(cancelLimit, func() { p.pipe.Close() })
	defer stop.Stop()
	_, err := p.call(panelRequest{Action: "cancel", Ticket: ticket})
	return err
}
func (p *Panel) SetPaused(paused bool) error {
	action := "resume"
	if paused {
		action = "pause"
	}
	_, err := p.call(panelRequest{Action: action})
	return err
}

// Revoke disconnects one exact grant and settles its notice.
func (p *Panel) Revoke(who access.Principal) error {
	_, err := p.call(panelRequest{Action: "remove", Mac: who})
	return err
}

// Dismiss ends the notice of one exact grant. Its Mac stays connected.
func (p *Panel) Dismiss(who access.Principal) error {
	_, err := p.call(panelRequest{Action: "dismiss", Mac: who})
	return err
}

// Rename sets the owner's own name for one Mac. An empty name clears it.
func (p *Panel) Rename(who access.Principal, name string) error {
	_, err := p.call(panelRequest{Action: "rename", Mac: who, Name: name})
	return err
}
