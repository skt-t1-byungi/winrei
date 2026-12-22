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
	Ticket string
	Mac    access.Principal // only for remove and rename
	Name   string           // only for rename, empty to clear it
}
type localView struct {
	Ticket, Code, Name, Check string
	Expires                   time.Time
	Expired, Exhausted        bool
}
type panelReply struct {
	OK     bool
	Policy access.State
	Prompt *localView
	Route  RouteView
}

type consentFlow interface {
	Supported() bool
	View() access.PairView
	Start() (access.PairView, error)
	AcquirePanel() (func(), error)
	DecideContext(context.Context, string, bool) (access.Principal, error)
	Cancel()
}

// A single verified panel owns consent for this service ledger. Separate
// worker connections cannot open an approval window or receive a code.
type PanelServer struct {
	policy access.Policy
	flow   consentFlow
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
	defer binding.Close()
	stop := context.AfterFunc(binding.Context(), func() { pipe.Close() })
	defer stop()
	return p.serve(ctx, pipe, func(call context.Context, req panelRequest) (panelReply, error) {
		return service.Observe(call, binding, func(task context.Context) (panelReply, error) { return p.apply(task, req), nil })
	})
}

func (p *PanelServer) serve(ctx context.Context, pipe io.ReadWriteCloser, dispatch func(context.Context, panelRequest) (panelReply, error)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer p.flow.Cancel()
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
	decision := req.Action == "accept" || req.Action == "reject"
	if ctx.Err() != nil || decision != (req.Ticket != "") || (req.Action == "remove" || req.Action == "rename") != (req.Mac != (access.Principal{})) || req.Name != "" && req.Action != "rename" {
		return out
	}
	var err error
	switch req.Action {
	case "status":
		out.Policy, err = p.policy.Snapshot()
		if p.route != nil {
			out.Route = p.route()
		}
		if err == nil && !out.Policy.Paused && p.flow.Supported() {
			v := p.flow.View()
			out.Prompt = &localView{v.Ticket, v.Code, v.Name, v.Check, v.Expires, v.Expired, v.Exhausted}
		}
	case "pause", "resume":
		p.flow.Cancel()
		err = p.policy.PauseContext(ctx, req.Action == "pause")
	case "remove":
		err = p.policy.RevokeEnrollment(req.Mac)
	case "rename":
		err = p.policy.SetAlias(req.Mac, req.Name)
	case "start":
		_, err = p.flow.Start()
	case "accept", "reject":
		_, err = p.flow.DecideContext(ctx, req.Ticket, req.Action == "accept")
	default:
		return out
	}
	if err != nil {
		return panelReply{}
	}
	out.OK = true
	return out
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

func (p *Panel) call(req panelRequest) (panelReply, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ready != nil && p.ready() != nil {
		p.pipe.Close()
		return panelReply{}, service.ErrHelper
	}
	stop := time.AfterFunc(4*time.Second, func() { p.pipe.Close() })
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
	return r.Policy, &access.PairView{Ticket: v.Ticket, Code: v.Code, Name: v.Name, Check: v.Check, Expires: v.Expires, Expired: v.Expired, Exhausted: v.Exhausted}, r.Route, nil
}
func (p *Panel) StartPairing() error { _, err := p.call(panelRequest{Action: "start"}); return err }
func (p *Panel) DecidePairing(ticket string, yes bool) error {
	action := "reject"
	if yes {
		action = "accept"
	}
	_, err := p.call(panelRequest{Action: action, Ticket: ticket})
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
func (p *Panel) Revoke(who access.Principal) error {
	_, err := p.call(panelRequest{Action: "remove", Mac: who})
	return err
}

// Rename sets the owner's own name for one Mac. An empty name clears it.
func (p *Panel) Rename(who access.Principal, name string) error {
	_, err := p.call(panelRequest{Action: "rename", Mac: who, Name: name})
	return err
}
