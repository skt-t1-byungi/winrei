package devices

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"net"
	"time"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
	"golang.org/x/crypto/ssh"
)

// Protected Keychain value only. Account, grant and complete Host pin come
// from one item. Settings contain an opaque local reference and public data.
type credential struct {
	ID, Scope, User string
	HostKey, Seed   []byte
}

// SSHConfig loads a previously approved Mac key for this exact generation.
// Do not reuse across commands or re-enrollment. A live Host decision is
// still required on every operation.
func (s *Store) SSHConfig(ctx context.Context, deviceID, enrollment string) (sshwire.Config, error) {
	cfg, err := s.read()
	if err != nil {
		return sshwire.Config{}, err
	}
	p, err := cfg.find(deviceID)
	if err != nil {
		return sshwire.Config{}, err
	}
	if p.Enrollment != enrollment || enrollment == "" {
		return sshwire.Config{}, ErrIdentity
	}
	if p.pending() {
		return sshwire.Config{}, ErrPending
	}
	return s.config(ctx, *p)
}

func (s *Store) checkBinding(before pairing) error {
	cfg, err := s.read()
	if err != nil {
		return err
	}
	p, err := cfg.find(before.ID)
	if err != nil {
		return err
	}
	if p.pending() && !before.pending() {
		return ErrPending
	}
	if p.Credential != before.Credential || p.Scope != before.Scope || p.HostKey != before.HostKey || p.Address != before.Address {
		return ErrIdentity
	}
	return nil
}

// config reads the stored key. An item that is missing, unreadable or not the
// one saved for p says nothing about the PC.
func (s *Store) config(ctx context.Context, p pairing) (sshwire.Config, error) {
	var out sshwire.Config
	if err := ctx.Err(); err != nil {
		return out, err
	}
	if s.credential == nil {
		return out, ErrProtocol
	}
	raw, err := s.credential(p.Credential)
	defer clear(raw)
	if err != nil {
		return out, ErrNoKey
	}
	var item credential
	if ssh.Unmarshal(raw, &item) != nil || item.ID != p.ID || item.Scope != p.Scope || !label(item.User) ||
		len(item.Seed) != ed25519.SeedSize || base64.StdEncoding.EncodeToString(item.HostKey) != p.HostKey {
		return out, ErrNoKey
	}
	key, err := ssh.ParsePublicKey(item.HostKey)
	if err != nil || key.Type() != ssh.KeyAlgoED25519 || !bytes.Equal(key.Marshal(), item.HostKey) {
		return out, ErrNoKey
	}
	signer, err := ssh.NewSignerFromKey(ed25519.NewKeyFromSeed(item.Seed))
	if err != nil || bytes.Equal(signer.PublicKey().Marshal(), item.HostKey) {
		return out, ErrNoKey
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	if err := s.checkBinding(p); err != nil {
		return out, err
	}
	return sshwire.Config{DeviceID: p.ID, User: item.User, Address: net.JoinHostPort(p.Address, "49732"), Signer: signer, HostKey: bytes.Clone(item.HostKey)}, nil
}

func wireError(err error) error {
	switch {
	case errors.Is(err, sshwire.ErrConnection):
		return ErrOffline
	case errors.Is(err, sshwire.ErrIdentity):
		return ErrIdentity
	case errors.Is(err, sshwire.ErrRefused):
		return errRefused
	case errors.Is(err, sshwire.ErrDenied), errors.Is(err, sshwire.Fault("denied")):
		return ErrDenied
	case errors.Is(err, sshwire.Fault("paused")):
		return ErrPaused
	default:
		return err
	}
}

func (s *Store) connectSSH(ctx context.Context, p pairing, capabilities []string) (session, error) {
	cfg, err := s.config(ctx, p)
	if err != nil {
		return nil, err
	}
	// Retain the exact credential and selected route for a possible
	// submission lookup. A changed local generation cancels the redial.
	dial := func(address string) (session, error) {
		pin := cfg
		pin.Address = net.JoinHostPort(address, "49732")
		open := func(ctx context.Context) (channel, error) {
			if err := s.checkBinding(p); err != nil {
				return nil, err
			}
			c, err := sshwire.Dial(ctx, pin, capabilities)
			if err != nil {
				return nil, wireError(err)
			}
			if err := s.checkBinding(p); err != nil {
				c.Close()
				return nil, err
			}
			return c, nil
		}
		c, err := open(ctx)
		if err != nil {
			return nil, err
		}
		matched := p
		matched.Address = address
		return &sshSession{channel: c, pair: matched, redial: open}, nil
	}
	return s.reconnect(ctx, p, capabilities, dial, Browse)
}

// Retry setup only. Never replay a probe, approval or revocation. A new
// Bonjour hint still has to authenticate with the original pin and ID.
func (s *Store) reconnect(ctx context.Context, p pairing, capabilities []string, dial func(string) (session, error), discover func(context.Context) ([]Candidate, error)) (session, error) {
	// An explicit revoke marks the pairing pending before connecting.
	// Rediscover for that one operation, never for passive authorization.
	if len(capabilities) == 0 && !p.pending() {
		return dial(p.Address)
	}
	conn, err := dial(p.Address)
	for retry, delay := range []time.Duration{250 * time.Millisecond, time.Second} {
		if !errors.Is(err, ErrOffline) {
			break
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(delay):
		}
		address := p.Address
		if retry == 1 {
			found, _ := discover(ctx)
			var hint string
			for _, c := range found {
				if c.Name == p.Alias && c.Arch == p.Arch && c.OS == p.OS && validAddress(c.Address) {
					if hint != "" {
						return nil, ErrIdentity
					}
					hint = c.Address
				}
			}
			if hint != "" {
				address = hint
			}
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := s.checkBinding(p); err != nil {
			return nil, err
		}
		conn, err = dial(address)
	}
	return conn, err
}

// reach authenticates p with its pin and stored key at one address.
func (s *Store) reach(ctx context.Context, p pairing, address string) (session, error) {
	if s.host != nil {
		p.Address = address
		return s.host.connect(ctx, p)
	}
	cfg, err := s.config(ctx, p)
	if err != nil {
		return nil, err
	}
	cfg.Address = net.JoinHostPort(address, "49732")
	c, err := sshwire.Dial(ctx, cfg, nil)
	if err != nil {
		return nil, wireError(err)
	}
	p.Address = address
	return &sshSession{channel: c, pair: p}, nil
}

// elsewhere looks for p after another PC answered at its stored address. PCs
// announce equal names, so ask every other one of the same kind, all at once
// so that a silent one hides nobody. The pin is checked before this Mac
// identifies itself. A refusal also proves the pin, so it has an address too.
func (s *Store) elsewhere(ctx context.Context, p pairing) (address string, conn session, err error) {
	if s.nearby == nil {
		return "", nil, ErrIdentity
	}
	if s.credential != nil {
		if _, err := s.config(ctx, p); err != nil {
			return "", nil, err // nobody could recognize this Mac
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	found, _ := s.nearby(ctx)
	type answer struct {
		address string
		conn    session
		err     error
	}
	answers, done, asked := make(chan answer), make(chan struct{}), 0
	defer close(done)
	for _, c := range found {
		if c.Arch != p.Arch || routeKey(c.Address) == routeKey(p.Address) {
			continue
		}
		asked++
		go func() {
			conn, err := s.reach(ctx, p, c.Address)
			select {
			case answers <- answer{c.Address, conn, err}:
			case <-done:
				if err == nil {
					conn.close()
				}
			}
		}()
	}
	for range asked {
		if a := <-answers; a.err == nil || errors.Is(a.err, errRefused) {
			return a.address, a.conn, a.err
		}
	}
	return "", nil, ErrIdentity
}

func (s *sshSession) status(ctx context.Context) (status, error) {
	var st v1.Status
	if err := s.call(ctx, "status", &v1.Empty{}, &st); err != nil {
		return status{}, err
	}
	return status{s.pair.ID, s.pair.HostKey, s.pair.Address, st.Access, st.Desktop, st.RDP}, nil
}

func (s *sshSession) revoke(ctx context.Context) error {
	return s.call(ctx, "revoke", &v1.Empty{}, &v1.Empty{})
}
func (s *sshSession) close() { s.channel.Close() }
