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
	Expires                         time.Time `json:"-"`
	Ticket, Code, Name, Fingerprint string    `json:"-"`
	Expired                         bool      `json:"-"`
	Exhausted                       bool      `json:"-"` // too many failed codes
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
}

func (p *Pairing) clear(expired bool) {
	if p.link != nil {
		p.link.cancel()
		p.link = nil
	}
	p.active = nil
	p.view = PairView{Expired: expired}
	p.turn = nil
}

// Call with mu held. A missing or changed policy invalidates the prompt.
func (p *Pairing) current() *Enrollment {
	e := p.active
	if e == nil {
		return nil
	}
	state, err := p.Policy.Snapshot()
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
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.start(code)
}

func (p *Pairing) start(code string) error {
	if len(code) != 6 {
		return ErrDenied
	}
	for _, c := range code {
		if c < '0' || c > '9' {
			return ErrDenied
		}
	}
	if p.current() != nil {
		return ErrDenied
	}
	e, err := p.Policy.Begin()
	if err != nil {
		return ErrDenied
	}
	p.active = e
	p.turn = make(chan struct{}, 1)
	p.view = PairView{Ticket: rand.Text(), Code: code, Expires: e.expires}
	return nil
}

func (p *Pairing) View() PairView {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.current()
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

func (p *Pairing) Attempt(ticket string, exchange func() (name, mac, fingerprint string, err error)) error {
	if exchange == nil {
		return ErrDenied
	}
	// No wait: a local caller has no deadline to bound its turn.
	now, cancel := context.WithCancel(context.Background())
	cancel()
	return p.attempt(now, ticket, nil, func(_ string, begin func() (*Enrollment, error)) (string, string, string, error) {
		if _, err := begin(); err != nil {
			return "", "", "", err
		}
		return exchange()
	})
}

// attempt lets several connections reach the prompt, but only begin counts.
// The exchange must call it once, after the peer sent a complete request and
// before anything derived from the code is computed or revealed. A silent or
// malformed peer therefore costs nothing and blocks nobody. Charged attempts
// run one at a time.
func (p *Pairing) attempt(ctx context.Context, ticket string, link *confirmation, exchange func(code string, begin func() (*Enrollment, error)) (name, mac, fingerprint string, err error)) error {
	p.mu.Lock()
	e := p.current()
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
		p.mu.Lock()
		defer p.mu.Unlock()
		e := p.current()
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
	name, mac, key, err := exchange(code, begin)
	if trial == nil {
		return ErrDenied
	}
	defer func() { <-turn }()
	if err == nil && (!validLabel(name) || !validLabel(mac) || !validLabel(key)) {
		err = ErrDenied
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.current() != charged {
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
	p.active = trial
	p.view = PairView{Ticket: rand.Text(), Name: name, Fingerprint: key, Expires: trial.expires}
	return nil
}

func (p *Pairing) Decide(ticket string, approve bool) (Principal, error) {
	return p.decide(context.Background(), ticket, approve)
}

func (p *Pairing) decide(helper context.Context, ticket string, approve bool) (Principal, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	e := p.current()
	if e == nil || ticket != p.view.Ticket || approve && e.pending == nil {
		return Principal{}, ErrDenied
	}
	name := p.view.Name
	if !approve {
		p.clear(false)
		return Principal{}, nil
	}
	defer p.clear(false)
	ctx := context.Background()
	if p.link != nil {
		ctx = p.link.ctx
	}
	who, err := e.decide(helper, ctx, name, true)
	if err == nil && p.link != nil {
		// The durable grant survives a lost completion. Hand only the
		// original connection back to its owner and never retry the grant.
		close(p.link.approved)
		p.link = nil
	}
	return who, err
}
