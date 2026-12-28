package access

import (
	"context"
	"crypto/rand"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// PairView is transient local UI state. The ticket identifies a specific
// prompt so an old click cannot act on a newer prompt.
type PairView struct {
	Expires            time.Time `json:"-"`
	Ticket, Code, Name string    `json:"-"`
	// Check is the short value of the exchange. Neither side shows it any
	// more. Never store, log or send it, not even to the local window.
	Check     string `json:"-"`
	Expired   bool   `json:"-"`
	Exhausted bool   `json:"-"` // too many failed codes
	Failed    bool   `json:"-"` // a Mac proved the code, but got no grant
}

// Pairing serializes local prompts for one policy. The authenticated adapter
// supplies the code and attests the Mac identity. No exchange runs under the
// UI or policy locks.
type Pairing struct {
	Policy Policy `json:"-"`
	mu     sync.Mutex
	active *Enrollment
	view   PairView
	turn   chan struct{} // one charged attempt at a time, per prompt
	link   *confirmation
	panel  bool
	// While this lives, a Mac that proves the code gets its grant at once.
	// See Consent.GrantWhile.
	holder context.Context
	// The one grant on its way to the ledger. See hand.
	writing *decision
	handed  uint64 // how many there have been
}

// clear also reaches a grant that is being written. The transaction checks
// for that once more before it stores anything.
func (p *Pairing) clear(expired bool) {
	if p.link != nil {
		p.link.cancel()
		p.link = nil
	}
	if p.writing != nil {
		p.writing.stopped = true
		p.writing.cancel()
	}
	p.active = nil
	p.view = PairView{Expired: expired}
	p.turn = nil
}

// enter returns with mu held and the current prompt checked, or with an
// error and mu released. Another process can hold the ledger for a while, so
// read it without mu and stop waiting when ctx ends. A decision checks the
// ledger again inside its own transaction.
func (p *Pairing) enter(ctx context.Context) (*Enrollment, error) {
	for {
		p.mu.Lock()
		e, policy := p.active, p.Policy
		if e == nil {
			return nil, nil
		}
		p.mu.Unlock()
		type reading struct {
			state State
			err   error
		}
		done := make(chan reading, 1)
		go func() { s, err := policy.Snapshot(); done <- reading{s, err} }()
		select {
		case r := <-done:
			p.mu.Lock()
			if p.active == e {
				return p.check(r.state, r.err), nil
			}
			p.mu.Unlock()
		case <-ctx.Done():
			return nil, ErrDenied
		}
	}
}

// Call with mu held. A missing or changed policy invalidates the prompt.
func (p *Pairing) check(state State, err error) *Enrollment {
	e := p.active
	if err != nil || e.policy != p.Policy || !e.validFor(state) {
		p.clear(false)
	} else if !time.Now().Before(e.expires) {
		p.clear(true)
	} else if p.link != nil && p.link.ctx.Err() != nil {
		p.clear(false)
	}
	return p.active
}

func (p *Pairing) Start(code string) error {
	_, err := p.start(code, "")
	return err
}

// start opens a prompt only on the given device, if one is named.
func (p *Pairing) start(code, device string) (PairView, error) {
	if len(code) != 6 {
		return PairView{}, ErrDenied
	}
	for _, c := range code {
		if c < '0' || c > '9' {
			return PairView{}, ErrDenied
		}
	}
	p.mu.Lock()
	policy := p.Policy
	p.mu.Unlock()
	e, err := policy.Begin()
	if err != nil || device != "" && e.device != device {
		return PairView{}, ErrDenied
	}
	old, err := p.enter(context.Background())
	if err != nil {
		return PairView{}, err
	}
	defer p.mu.Unlock()
	if old != nil || p.writing != nil || p.Policy != policy {
		return PairView{}, ErrDenied
	}
	p.active = e
	p.turn = make(chan struct{}, 1)
	p.view = PairView{Ticket: rand.Text(), Code: code, Expires: e.expires}
	return p.view, nil
}

func (p *Pairing) View() PairView {
	if _, err := p.enter(context.Background()); err != nil {
		return PairView{}
	}
	defer p.mu.Unlock()
	return p.view
}

// Never silently rewrite a displayed identity. Reject controls, bidi
// overrides, empty labels and malformed UTF-8 at the adapter boundary.
func validLabel(s string) bool {
	if s == "" || len(s) > 256 || !utf8.ValidString(s) || strings.TrimSpace(s) != s {
		return false
	}
	visible := false
	for _, r := range s {
		if !unicode.IsPrint(r) {
			return false
		}
		if !unicode.IsMark(r) && r != ' ' {
			visible = true
		}
	}
	return visible
}

func (p *Pairing) Attempt(ticket string, exchange func() (name, mac, fingerprint, check string, err error)) error {
	if exchange == nil {
		return ErrDenied
	}
	// No wait: a local caller has no deadline to bound its turn.
	now, cancel := context.WithCancel(context.Background())
	cancel()
	return p.attempt(now, ticket, nil, func(_ string, begin func() (*Enrollment, error)) (string, string, string, string, error) {
		if _, err := begin(); err != nil {
			return "", "", "", "", err
		}
		return exchange()
	})
}

// attempt lets several connections reach the prompt, but only begin counts.
// The exchange must call it once, after the peer sent a complete request and
// before anything derived from the code is computed or revealed. A silent or
// malformed peer therefore costs nothing and blocks nobody. Charged attempts
// run one at a time.
func (p *Pairing) attempt(ctx context.Context, ticket string, link *confirmation, exchange func(code string, begin func() (*Enrollment, error)) (name, mac, fingerprint, check string, err error)) error {
	wait := ctx
	if ctx.Err() != nil && link == nil {
		wait = context.Background() // Attempt: reads the ledger, never queues
	}
	e, err := p.enter(wait)
	if err != nil {
		return err
	}
	if e == nil || ticket != p.view.Ticket || exchange == nil || e.pending != nil {
		p.mu.Unlock()
		return ErrDenied
	}
	code, turn := p.view.Code, p.turn
	p.mu.Unlock()

	// Work on a private copy. Cancellation can discard the original while
	// the exchange is blocked, and its result can never revive that prompt.
	var charged, trial *Enrollment
	begin := func() (*Enrollment, error) {
		if trial != nil {
			return nil, ErrDenied
		}
		select {
		case turn <- struct{}{}: // free, even if the caller cannot wait
		default:
			select {
			case turn <- struct{}{}:
			case <-ctx.Done():
				return nil, ErrDenied
			}
			if ctx.Err() != nil {
				<-turn
				return nil, ErrDenied
			}
		}
		e, err := p.enter(wait)
		if err != nil {
			<-turn
			return nil, err
		}
		defer p.mu.Unlock()
		if e == nil || ticket != p.view.Ticket || e.pending != nil || e.attempts <= 0 {
			<-turn
			return nil, ErrDenied
		}
		e.attempts--
		local := *e
		charged, trial = e, &local
		p.link = link
		return trial, nil
	}
	name, mac, key, check, err := exchange(code, begin)
	if trial == nil {
		return ErrDenied
	}
	defer func() { <-turn }()
	if err == nil && (!validLabel(name) || !validLabel(mac) || !validLabel(key) || !validLabel(check)) {
		err = ErrDenied
	}

	e, stale := p.enter(context.Background())
	if stale != nil {
		return stale
	}
	defer p.mu.Unlock()
	if e != charged {
		return ErrDenied
	}
	if err != nil {
		p.link = nil
		switch {
		case trial.consumed:
			p.clear(true)
		case charged.attempts <= 0:
			p.clear(false)
			p.view.Exhausted = true
		}
		return ErrDenied
	}
	trial.pending = &Principal{trial.device, mac, key, rand.Text()}
	trial.attempts = 0
	if p.holder != nil && link != nil {
		// Under the lock that just checked the prompt, so nothing can open,
		// show or use this code between here and the ledger write.
		link.grant = p.hand(trial, name)
		link.grant.panel = p.holder
		return nil
	}
	// Without a panel that grants, the Mac waits for a decision that no
	// panel offers. The exchange ends with its deadline.
	p.active = trial
	p.view = PairView{Ticket: rand.Text(), Name: name, Check: check, Expires: trial.expires}
	return nil
}

func (p *Pairing) Decide(ticket string, approve bool) (Principal, error) {
	return p.decide(context.Background(), ticket, approve)
}

func (p *Pairing) decide(helper context.Context, ticket string, approve bool) (Principal, error) {
	d, err := p.take(helper, ticket, approve)
	if err != nil || d == nil {
		return Principal{}, err
	}
	return p.commit(helper, d)
}

// decision is a verified Mac on its way to the ledger.
type decision struct {
	*Enrollment
	name   string
	ticket string // of the prompt it came from
	link   *confirmation
	// Ends with the Mac's connection, a cancel, a pause or the panel.
	ctx     context.Context
	cancel  context.CancelFunc
	stopped bool // cancelled on this PC, guarded by the prompt's lock
	done    chan struct{}
	// Set when the grant follows from the code alone. It lives as long as
	// the panel that shows the code.
	panel context.Context
}

// hand moves a verified Mac from the prompt to its one ledger write. Call
// with mu held. The code leaves every view here, before the write starts, and
// no new one can open until commit has finished.
func (p *Pairing) hand(e *Enrollment, name string) *decision {
	d := &decision{Enrollment: e, name: name, ticket: p.view.Ticket, link: p.link, done: make(chan struct{})}
	peer := context.Background()
	if d.link != nil {
		peer = d.link.ctx
	}
	d.ctx, d.cancel = context.WithCancel(peer)
	p.link = nil
	p.clear(false)
	p.writing = d
	p.handed++
	return d
}

// take hands the prompt to exactly one decision. No new prompt can open
// until commit has finished. A refusal ends here and returns nil.
func (p *Pairing) take(helper context.Context, ticket string, approve bool) (*decision, error) {
	e, err := p.enter(helper)
	if err != nil {
		return nil, err
	}
	defer p.mu.Unlock()
	if e == nil || ticket != p.view.Ticket || approve && e.pending == nil {
		return nil, ErrDenied
	}
	if !approve {
		p.clear(false)
		return nil, nil
	}
	return p.hand(e, p.view.Name), nil
}

// commit may wait for the ledger, so it holds no lock of its own. The
// transaction checks the panel, connection, pause and deadline again.
func (p *Pairing) commit(helper context.Context, d *decision) (who Principal, err error) {
	defer func() {
		p.mu.Lock()
		p.writing = nil
		if err != nil && d.panel != nil && !d.stopped {
			p.view = PairView{Failed: true}
		}
		p.mu.Unlock()
		d.cancel()
		close(d.done)
	}()
	who, err = d.Enrollment.decide(helper, d.ctx, d.name, true)
	if d.link != nil {
		if err != nil {
			d.link.cancel()
		} else {
			// The durable grant survives a lost completion. Hand only the
			// original connection back to its owner and never retry the grant.
			close(d.link.approved)
		}
	}
	return who, err
}

// cancel ends the prompt with this ticket. A grant that is already being
// written has one outcome, and cancel returns only once it is settled. So
// after a nil error the ledger tells whether that Mac got in. A ticket that
// is no longer in use changes nothing.
func (p *Pairing) cancel(ctx context.Context, ticket string) error {
	p.mu.Lock()
	d := p.writing
	switch {
	case ticket == "":
		p.mu.Unlock()
		return ErrDenied
	case p.active != nil && ticket == p.view.Ticket:
		p.clear(false)
		d = nil
	case d != nil && ticket == d.ticket:
		d.stopped = true
		d.cancel()
	default:
		d = nil
	}
	p.mu.Unlock()
	return d.wait(ctx)
}

// status reads the ledger and the prompt as of one moment. If a Mac proved
// the code meanwhile, it reads again. So a code never stands next to the
// grant that it led to, and never disappears without that grant.
func (p *Pairing) status(ctx context.Context) (State, PairView, error) {
	for {
		p.mu.Lock()
		e, d, n, policy := p.active, p.writing, p.handed, p.Policy
		p.mu.Unlock()
		if err := d.wait(ctx); err != nil {
			return State{}, PairView{}, err
		}
		if d != nil {
			continue
		}
		state, err := policy.Snapshot()
		if err != nil {
			return State{}, PairView{}, err
		}
		p.mu.Lock()
		if p.active == e && p.handed == n && p.Policy == policy {
			if e != nil {
				p.check(state, nil)
			}
			v := p.view
			p.mu.Unlock()
			return state, v, nil
		}
		p.mu.Unlock()
		if ctx.Err() != nil {
			return State{}, PairView{}, ErrDenied
		}
	}
}

func (d *decision) wait(ctx context.Context) error {
	if d == nil {
		return nil
	}
	select {
	case <-d.done:
		return nil
	case <-ctx.Done():
		return ErrDenied
	}
}
