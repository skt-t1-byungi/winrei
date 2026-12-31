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
	address, user, device, enrollment string
	host, mac                         []byte
}

func (c *watchConnection) matches(cfg sshwire.Config, enrollment string) bool {
	return c.device == cfg.DeviceID && c.enrollment == enrollment && c.address == cfg.Address &&
		c.user == cfg.User && bytes.Equal(c.host, cfg.HostKey) && bytes.Equal(c.mac, cfg.Signer.PublicKey().Marshal())
}

func (c Client) watchReady(ctx context.Context, k contract.Key, s *watchSession) (devices.Device, error) {
	if s != nil && s.idle != nil {
		if time.Now().After(s.until) {
			s.close()
		} else if ch, ok := s.idle.(*watchConnection); ok {
			store, ok := c.Registry.(*devices.Store)
			if !ok {
				return devices.Device{}, ErrScope
			}
			d, err := store.Resolve(c.Target, c.Root)
			if err != nil {
				return d, err
			}
			_, scope, err := c.deviceScope(d)
			if err != nil {
				return d, err
			}
			if scope.DeviceID != k.DeviceID || scope.WorkspaceID != k.WorkspaceID || d.State != "ready" {
				return d, devices.ErrIdentity
			}
			cfg, err := store.SSHConfig(ctx, d.ID, d.Enrollment)
			if err != nil {
				return d, err
			}
			if !ch.matches(cfg, d.Enrollment) {
				return d, devices.ErrIdentity
			}
			// Ask the pinned peer, not a cached access flag. The following sync
			// still checks the precise launch and its original grant generation.
			_, err = (&wireLease{conn: ch}).authorize(ctx, false)
			return d, err
		}
	}
	return c.ready(ctx, k, false)
}
