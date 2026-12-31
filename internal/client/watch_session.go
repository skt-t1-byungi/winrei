package client

import (
	"bytes"
	"context"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
)

// Retain only an idle authenticated transport. Every edit needs a fresh
// sync grant check, exclusive writer, snapshot, commit and acknowledged
// lease close. Never share a connection with the audit or another watch.
type watchSession struct {
	idle  channel
	until time.Time
}

func (s *watchSession) close() {
	if s != nil && s.idle != nil {
		s.idle.Close()
		s.idle = nil
	}
}

func (s *watchSession) take() channel {
	if s == nil {
		return nil
	}
	ch := s.idle
	s.idle = nil
	return ch
}

// Retain public binding information only. Re-reading the selected credential
// also detects a missing key or pending enrollment before reusing a socket.
type watchConnection struct {
	channel
	selector, address, user, device, enrollment string
	host, mac                                   []byte
}

func (c *watchConnection) sameIdentity(cfg sshwire.Config, enrollment string) bool {
	return c.device == cfg.DeviceID && c.enrollment == enrollment &&
		c.user == cfg.User && bytes.Equal(c.host, cfg.HostKey) && bytes.Equal(c.mac, cfg.Signer.PublicKey().Marshal())
}

func (c Client) watchReady(ctx context.Context, k contract.Key, s *watchSession) (devices.Device, error) {
	if s == nil || s.idle == nil {
		return c.ready(ctx, k, false)
	}
	if time.Now().After(s.until) {
		s.close()
		return c.ready(ctx, k, false)
	}
	ch, ok := s.idle.(*watchConnection)
	if !ok {
		return c.ready(ctx, k, false)
	}
	// Watch pins the run's device, but an implicit target or alias must
	// also resolve as it would on a new connection.
	d, err := c.Registry.Resolve(ch.selector, c.Root)
	if err != nil {
		return d, err
	}
	_, scope, err := c.deviceScope(d)
	if err != nil {
		return d, err
	}
	if scope.DeviceID != k.DeviceID || scope.WorkspaceID != k.WorkspaceID {
		return d, devices.ErrIdentity
	}
	if d.State != "ready" {
		s.close()
		return c.ready(ctx, k, false)
	}
	store, ok := c.Registry.(interface {
		SSHConfig(context.Context, string, string) (sshwire.Config, error)
	})
	if !ok {
		return d, ErrScope
	}
	cfg, err := store.SSHConfig(ctx, d.ID, d.Enrollment)
	if err != nil {
		return d, err
	}
	if !ch.sameIdentity(cfg, d.Enrollment) {
		return d, devices.ErrIdentity
	}
	if ch.address != cfg.Address {
		// Rediscovery can move the same pinned PC to another address.
		s.close()
		return c.ready(ctx, k, false)
	}
	// Bound the read-only probe of a potentially half-open connection.
	// A failure requires a fresh reconciliation before the next write.
	probe, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	_, err = (&wireLease{conn: ch}).authorize(probe, false)
	if ctx.Err() != nil {
		return d, ctx.Err()
	}
	if probe.Err() != nil {
		return d, sshwire.ErrConnection
	}
	return d, err
}
