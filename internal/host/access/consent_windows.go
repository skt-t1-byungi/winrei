package access

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"sync"

	"golang.org/x/crypto/ssh"
)

var ErrUnsupported = errors.New("WinRei enrollment is unavailable")

// randomCode is the only production source for a one-time code: six uniform
// digits, leading zeros included. It stays unused until both sides pin the
// reviewed enrollment revision and newCode is set.
func randomCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n), nil
}

// Consent belongs to the service, shared by every connection for its
// lifetime. Only a pinned interactive helper may see or act on a prompt.
// The helper cannot supply a name, fingerprint, code or client key.
type Consent struct {
	pair   *Pairing
	device string
	host   []byte
	// Remains nil in production until the common provider is approved.
	newCode func() (string, error)
}

// NewConsent returns the same controller on reconnect. Opening a helper
// must not reset attempt counts or introduce another independent prompt.
func NewConsent(l *ServiceLedger) (*Consent, error) {
	if l == nil || l.consent == nil || l.HostKey == nil {
		return nil, ErrDenied
	}
	return l.consent, nil
}

// Supported reports provider availability only. It never opens a prompt.
func (c *Consent) Supported() bool {
	return c != nil && c.pair != nil && c.newCode != nil
}

// AcquirePanel grants one already authenticated local channel exclusive
// use of this controller until release. Run only after pinning the helper
// and release after joining its requests. Release is idempotent.
func (c *Consent) AcquirePanel() (release func(), err error) {
	if c == nil || c.pair == nil {
		return nil, ErrDenied
	}
	p := c.pair
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.panel || p.Policy.Dir == "" {
		return nil, ErrDenied
	}
	p.panel = true
	return sync.OnceFunc(func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.clear(false)
		p.panel = false
	}), nil
}

// Start requires an explicit local action. No automatic retry or fallback.
func (c *Consent) Start() (PairView, error) {
	if !c.Supported() {
		return PairView{}, ErrUnsupported
	}
	p := c.pair
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.current() != nil || p.Policy.Dir == "" {
		return PairView{}, ErrDenied
	}
	code, err := c.newCode()
	if err != nil || p.start(code) != nil || p.active.device != c.device {
		p.clear(false)
		return PairView{}, ErrDenied
	}
	return p.view, nil
}

// verify is an internal integration point for the reviewed provider, not
// an IPC operation. The provider authenticates both endpoints and binds the
// name and complete SSH blob before returning. Derive the displayed key
// fingerprint locally. The ledger's relationship ID never comes from a peer.
func (c *Consent) verify(ctx context.Context, ticket string, link *confirmation, exchange func(code string, begin func() error) (name string, key []byte, err error)) error {
	if !c.Supported() {
		return ErrUnsupported
	}
	if exchange == nil {
		return ErrDenied
	}
	return c.pair.attempt(ctx, ticket, link, func(code string, begin func() (*Enrollment, error)) (string, string, string, error) {
		var e *Enrollment
		name, blob, err := exchange(code, func() (err error) { e, err = begin(); return })
		if err != nil || e == nil {
			return "", "", "", ErrDenied
		}
		// A verified exchange consumes the code even for an unusable key
		// or an unsafe display label.
		e.consumed = true
		// Both roles require canonical Ed25519 SSH public key blobs.
		if len(blob) != len(c.host) || bytes.Equal(blob, c.host) {
			return "", "", "", ErrDenied
		}
		key, err := ssh.ParsePublicKey(blob)
		if err != nil || key.Type() != ssh.KeyAlgoED25519 {
			return "", "", "", ErrDenied
		}
		e.credential = key.Marshal()
		if !bytes.Equal(e.credential, blob) {
			return "", "", "", ErrDenied
		}
		return name, rand.Text(), ssh.FingerprintSHA256(key), nil
	})
}

func (c *Consent) View() PairView {
	if !c.Supported() {
		return PairView{}
	}
	return c.pair.View()
}

func (c *Consent) Decide(ticket string, approve bool) (Principal, error) {
	return c.DecideContext(context.Background(), ticket, approve)
}

// DecideContext binds approval to the live authenticated helper. A
// disconnected helper cannot grant access after waiting on a policy lock.
func (c *Consent) DecideContext(ctx context.Context, ticket string, approve bool) (Principal, error) {
	if !c.Supported() {
		return Principal{}, ErrUnsupported
	}
	who, err := c.pair.decide(ctx, ticket, approve)
	if err != nil {
		return Principal{}, ErrDenied
	}
	return who, nil
}

// Cancel on loss of the selected interactive session or local prompt pipe.
// A button click uses Decide(ticket, false), so a stale click cannot cancel
// a later prompt.
func (c *Consent) Cancel() {
	if c != nil && c.pair != nil {
		c.pair.mu.Lock()
		defer c.pair.mu.Unlock()
		c.pair.clear(false)
	}
}

func (c *Consent) close() {
	if c != nil && c.pair != nil {
		c.pair.mu.Lock()
		defer c.pair.mu.Unlock()
		c.pair.clear(false)
		c.pair.Policy = Policy{}
	}
}
