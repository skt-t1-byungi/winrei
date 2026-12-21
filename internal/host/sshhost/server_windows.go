// Package sshhost accepts the two WinRei v1 subsystems on a caller-supplied
// connection. It never opens a listener, imports SSH settings or runs a shell.
package sshhost

import (
	"bytes"
	"context"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"golang.org/x/crypto/ssh"
)

type Server struct {
	Handshake time.Duration
	HostKey   ssh.Signer
	Account   string
	// Authorize looks up an approved key in trusted local storage. Recheck
	// the same generation on every operation in the subsystem handlers.
	// ErrDenied means this exact key has no grant and becomes an SSH
	// authentication failure, which a pinned Mac accepts as removal. On any
	// other error the connection closes without an authentication answer.
	Authorize func(ssh.PublicKey) (access.Principal, error)
}

// ServeConn owns c. The caller limits connections and approves the local
// route. serve receives control first, then a lazy restricted object stream.
// It must honor cancellation and return only after both handlers stop.
// Closing either stream terminates this connection without cancelling jobs.
func (s Server) ServeConn(parent context.Context, c net.Conn, serve func(context.Context, access.Principal, io.ReadWriteCloser, io.ReadWriteCloser) error) error {
	if c == nil {
		return access.ErrDenied
	}
	ctx, cancel := context.WithCancel(parent)
	closeConn := sync.OnceFunc(func() { c.Close() })
	stop := context.AfterFunc(ctx, closeConn)
	var work sync.WaitGroup
	defer func() { cancel(); stop(); closeConn(); work.Wait() }()
	if serve == nil || s.Account == "" || s.HostKey == nil || s.Authorize == nil || s.HostKey.PublicKey().Type() != ssh.KeyAlgoED25519 {
		return access.ErrDenied
	}

	// The deadline covers both authentication and opening the control subsystem.
	if s.Handshake <= 0 {
		s.Handshake = 10 * time.Second
	}
	if err := c.SetDeadline(time.Now().Add(s.Handshake)); err != nil {
		return err
	}
	var who access.Principal
	var key ssh.PublicKey
	cfg := ssh.ServerConfig{
		MaxAuthTries: 3, PublicKeyAuthAlgorithms: []string{ssh.KeyAlgoED25519},
		PublicKeyCallback: func(meta ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
			if meta.User() != s.Account || k.Type() != ssh.KeyAlgoED25519 || bytes.Equal(k.Marshal(), s.HostKey.PublicKey().Marshal()) {
				return nil, access.ErrDenied
			}
			return &ssh.Permissions{}, nil
		},
		// A key offer is not proof. Bind only after signature verification.
		VerifiedPublicKeyCallback: func(_ ssh.ConnMetadata, k ssh.PublicKey, p *ssh.Permissions, algo string) (*ssh.Permissions, error) {
			grant, err := s.Authorize(k)
			if err != nil && err != access.ErrDenied {
				closeConn()
				return nil, access.ErrLedger
			}
			if err != nil || algo != ssh.KeyAlgoED25519 || grant.Mac == "" || grant.Device == "" || grant.Generation == "" || grant.Fingerprint != ssh.FingerprintSHA256(k) {
				return nil, access.ErrDenied
			}
			who, key = grant, k
			return p, nil
		},
	}
	cfg.AddHostKey(s.HostKey)
	_, channels, requests, err := ssh.NewServerConn(c, &cfg)
	if err != nil {
		return access.ErrDenied
	}
	work.Go(func() { ssh.DiscardRequests(requests) })
	control := newStream(ctx, cancel)
	objects := newStream(ctx, cancel)
	work.Go(func() {
		defer cancel()
		accepted := 0
		for next := range channels {
			if ctx.Err() != nil || next.ChannelType() != "session" || len(next.ExtraData()) != 0 || accepted >= 2 {
				next.Reject(ssh.Prohibited, "unsupported")
				continue
			}
			ch, reqs, e := next.Accept()
			if e != nil {
				cancel()
				continue
			}
			accepted++
			work.Go(func() {
				first, ok := <-reqs
				if !ok || !s.admit(first, key, who, control, objects, ch) {
					cancel()
				}
				// Deny follow-up shell, exec, agent, environment and other requests.
				ssh.DiscardRequests(reqs)
				cancel()
			})
		}
	})
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-control.ready:
	}
	deadline, _ := ctx.Deadline()
	if err := c.SetDeadline(deadline); err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return serve(ctx, who, control, objects)
}

func (s Server) admit(first *ssh.Request, key ssh.PublicKey, who access.Principal, control, objects *stream, ch ssh.Channel) bool {
	var sub struct{ Name string }
	var selected *stream
	if first.Type == "subsystem" && ssh.Unmarshal(first.Payload, &sub) == nil {
		switch sub.Name {
		case "winrei-v1":
			selected = control
		case "sftp":
			selected = objects
		}
	}
	if selected == nil || selected.ctx.Err() != nil || !selected.claimed.CompareAndSwap(false, true) {
		first.Reply(false, nil)
		return false
	}
	if grant, err := s.Authorize(key); err != nil || grant != who {
		first.Reply(false, nil)
		return false
	}
	if first.Reply(true, nil) != nil {
		return false
	}
	selected.ch = ch
	close(selected.ready)
	return true
}

type stream struct {
	ctx     context.Context
	cancel  context.CancelFunc
	claimed atomic.Bool
	ready   chan struct{}
	ch      ssh.Channel
}

func newStream(ctx context.Context, cancel context.CancelFunc) *stream {
	return &stream{ctx: ctx, cancel: cancel, ready: make(chan struct{})}
}

func (s *stream) wait() error {
	select {
	case <-s.ctx.Done():
	case <-s.ready:
	}
	return s.ctx.Err()
}

func (s *stream) Read(p []byte) (int, error) {
	if err := s.wait(); err != nil {
		return 0, err
	}
	return s.ch.Read(p)
}

func (s *stream) Write(p []byte) (int, error) {
	if err := s.wait(); err != nil {
		return 0, err
	}
	return s.ch.Write(p)
}

func (s *stream) Close() error { s.cancel(); return nil }
