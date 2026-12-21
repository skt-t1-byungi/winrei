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
}

// Pairing serializes local prompts for one policy. The authenticated adapter
// supplies the code and attests the Mac identity. No exchange runs under the
// UI or policy locks.
type Pairing struct {
	Policy     Policy `json:"-"`
	mu         sync.Mutex
	active     *Enrollment
	view       PairView
	exchanging bool
	link       *confirmation
	panel      bool
}

func (p *Pairing) clear(expired bool) {
	if p.link != nil {
		p.link.cancel()
		p.link = nil
	}
	p.active = nil
	p.view = PairView{Expired: expired}
	p.exchanging = false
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
	return p.attempt(ticket, nil, func(*Enrollment, string) (string, string, string, error) {
		return exchange()
	})
}

func (p *Pairing) attempt(ticket string, link *confirmation, exchange func(*Enrollment, string) (name, mac, fingerprint string, err error)) error {
	p.mu.Lock()
	e := p.current()
	if e == nil || ticket != p.view.Ticket || exchange == nil || p.exchanging || e.pending != nil {
		p.mu.Unlock()
		return ErrDenied
	}
	// Work on a private copy. Cancellation can discard the original while
	// the exchange is blocked, and its result can never revive that prompt.
	trial := *e
	code := p.view.Code
	p.link = link
	p.exchanging = true
	p.mu.Unlock()

	var name string
	err := trial.Attempt(func() (string, string, error) {
		var mac, key string
		var err error
		name, mac, key, err = exchange(&trial, code)
		if err != nil || !validLabel(name) || !validLabel(mac) || !validLabel(key) {
			return "", "", ErrDenied
		}
		return mac, key, nil
	})

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.current() != e {
		return ErrDenied
	}
	p.exchanging = false
	p.active = &trial
	if err != nil {
		p.link = nil
		if trial.attempts <= 0 {
			p.clear(true)
		}
		return ErrDenied
	}
	p.view = PairView{Ticket: rand.Text(), Name: name, Fingerprint: trial.pending.Fingerprint, Expires: trial.expires}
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
