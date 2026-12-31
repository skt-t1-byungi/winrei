// Package sshwire connects an already approved identity to one WinRei Host.
// It neither enrolls devices nor consults the user's SSH settings.
package sshwire

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"reflect"
	"slices"
	"sync"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"golang.org/x/crypto/ssh"
)

type Config struct {
	Address  string // selected host:port
	User     string
	HostKey  []byte // complete approved SSH public key blob
	Signer   ssh.Signer
	DeviceID string
}

// Fault is a matched protocol fault, never evidence of a launch outcome.
type Fault string

func (f Fault) Error() string { return string(f) }

var (
	ErrIdentity   = errors.New("WinRei host identity mismatch")
	ErrDenied     = errors.New("WinRei client authentication denied")
	ErrConnection = errors.New("WinRei connection unavailable")
	// ErrRefused is an ErrDenied where the pinned Host rejected this exact
	// key. Under wire v1 the Host then holds no grant for it.
	ErrRefused = fmt.Errorf("%w: no grant for this key", ErrDenied)
)

// Conn owns both subsystems until Close. There is only one active operation.
// Cancellation interrupts network I/O by closing the connection, never by
// replaying a request. Local readers and writers must not block indefinitely.
type Conn struct {
	raw     net.Conn
	client  ssh.Conn
	control ssh.Channel
	hello   v1.Hello
	seq     uint32
	objects sftp
	pending *v1.Slot
	upload  bool
	mu      sync.Mutex
}

func (c *Conn) Close() error {
	err := c.raw.Close()
	if errors.Is(err, net.ErrClosed) {
		return nil
	}
	return err
}

func Dial(ctx context.Context, cfg Config, capabilities []string) (*Conn, error) {
	return dial(ctx, cfg, capabilities, 10*time.Second)
}

func dial(parent context.Context, cfg Config, capabilities []string, timeout time.Duration) (*Conn, error) {
	hello := v1.Hello{DeviceID: cfg.DeviceID, Capabilities: slices.Clone(capabilities)}
	if hello.Accept(hello) != nil {
		return nil, v1.ErrFrame
	}
	pin, err := ssh.ParsePublicKey(cfg.HostKey)
	if err != nil || pin.Type() != ssh.KeyAlgoED25519 || !bytes.Equal(pin.Marshal(), cfg.HostKey) {
		return nil, ErrIdentity
	}
	if cfg.User == "" || cfg.Signer == nil || cfg.Signer.PublicKey().Type() != ssh.KeyAlgoED25519 || bytes.Equal(cfg.HostKey, cfg.Signer.PublicKey().Marshal()) {
		return nil, ErrDenied
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	raw, err := (&net.Dialer{}).DialContext(ctx, "tcp", cfg.Address)
	if err != nil {
		if parent.Err() != nil {
			return nil, parent.Err()
		}
		return nil, ErrConnection
	}
	c := &Conn{raw: raw, hello: hello}
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	if err = c.connect(cfg, pin); err != nil || !stop() {
		c.Close()
		if parent.Err() != nil {
			return nil, parent.Err()
		}
		// Only the caller can cancel discovery. A stalled route may have
		// moved, so report an internal handshake deadline as offline.
		if ctx.Err() != nil {
			return nil, ErrConnection
		}
		return nil, err
	}
	return c, nil
}

// An SSH server accepting "none" must not count as an approved grant.
type credential struct {
	ssh.Signer
	signed bool
}

func (k *credential) Sign(random io.Reader, data []byte) (*ssh.Signature, error) {
	sig, err := k.Signer.Sign(random, data)
	k.signed = err == nil
	return sig, err
}

// x/crypto adds "publickey" to TriedMethods even when the connection dies in
// the middle of it. Only its final error tells a received rejection from a
// lost or altered reply, and it has no type. If a new version changes the
// text, a refusal becomes a plain ErrDenied or ErrConnection, never the reverse.
const rejected = "ssh: handshake failed: ssh: unable to authenticate, attempted methods [none publickey], no supported methods remain"

func (c *Conn) connect(cfg Config, pin ssh.PublicKey) error {
	key := &credential{Signer: cfg.Signer}
	client, channels, reqs, err := ssh.NewClientConn(c.raw, cfg.Address, &ssh.ClientConfig{
		User:              cfg.User,
		HostKeyAlgorithms: []string{ssh.KeyAlgoED25519},
		HostKeyCallback: func(_ string, _ net.Addr, k ssh.PublicKey) error {
			if !bytes.Equal(k.Marshal(), pin.Marshal()) {
				return ErrIdentity
			}
			return nil
		},
		AuthCallback: func(a *ssh.ClientAuthContext) (ssh.AuthMethod, error) {
			if slices.Contains(a.TriedMethods, "publickey") {
				return nil, nil // ends the handshake with its own error
			}
			if !slices.Contains(a.AllowedMethods, "publickey") || len(a.PartialSuccessMethods) > 0 {
				return nil, ErrDenied
			}
			return ssh.PublicKeys(key), nil
		},
	})
	if errors.Is(err, ErrIdentity) {
		return ErrIdentity
	}
	if err != nil && err.Error() == rejected {
		return ErrRefused
	}
	if errors.Is(err, ErrDenied) || (err == nil && !key.signed) {
		return ErrDenied
	}
	if err != nil {
		return ErrConnection
	}
	c.client = client
	go ssh.DiscardRequests(reqs)
	go func() {
		for ch := range channels {
			ch.Reject(ssh.Prohibited, "unsupported")
		}
	}()
	c.control, err = c.subsystem("winrei-v1")
	if err != nil {
		return err
	}
	return c.call("hello", &c.hello, &v1.Hello{})
}

func (c *Conn) subsystem(name string) (ssh.Channel, error) {
	ch, reqs, err := c.client.OpenChannel("session", nil)
	if err != nil {
		return nil, ErrConnection
	}
	go ssh.DiscardRequests(reqs)
	ok, err := ch.SendRequest("subsystem", true, ssh.Marshal(struct{ Name string }{name}))
	if err != nil {
		return nil, ErrConnection
	}
	if !ok {
		return nil, ErrDenied
	}
	return ch, nil
}

const idle = 120 * time.Second

func (c *Conn) run(ctx context.Context, fn func() error) error {
	if !c.mu.TryLock() {
		return errors.New("a WinRei request is already in progress")
	}
	defer c.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	if c.raw.SetDeadline(time.Now().Add(idle)) != nil {
		c.Close()
		return ErrConnection
	}
	err := fn()
	_, fault := err.(Fault)
	if !stop() || (err != nil && !fault) {
		c.Close()
		if ctx.Err() != nil && err != nil {
			return ctx.Err()
		}
	}
	return err
}

// Call requires pointers to the matching v1 records. A successful slot reply
// must be consumed on this same connection before the next control request.
//
// A finished command can hold its workspace a moment longer, until its console
// host exits. A busy acquire started nothing, so only that request is repeated.
func (c *Conn) Call(ctx context.Context, op string, request, response any) error {
	for end := time.Now().Add(2 * time.Second); ; {
		err := c.run(ctx, func() error { return c.call(op, request, response) })
		if op != "acquire" || err != Fault("busy") || time.Now().After(end) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func (c *Conn) call(op string, request, response any) error {
	c.seq++
	q := v1.Frame{Version: v1.Version, Seq: c.seq, Op: op, Body: request}
	dst := reflect.ValueOf(response)
	if c.pending != nil || dst.Kind() != reflect.Pointer || dst.IsNil() || (c.seq != 1 && c.hello.CheckRequest(q, c.seq) != nil) {
		return v1.ErrFrame
	}
	b, err := v1.Encode(q)
	if err != nil {
		return err
	}
	if n, err := c.control.Write(b); err != nil || n != len(b) {
		return ErrConnection
	}
	// The foreground process can legitimately outlive the idle timeout.
	if op == "start" && c.raw.SetDeadline(time.Time{}) != nil {
		return ErrConnection
	}
	reply, err := v1.Read(c.control)
	if err != nil && !errors.Is(err, v1.ErrFrame) {
		return ErrConnection
	}
	if err != nil || !q.Match(reply) {
		return v1.ErrFrame
	}
	if reply.Fault != "" {
		return Fault(reply.Fault)
	}
	if reflect.TypeOf(reply.Body) != dst.Type() {
		return v1.ErrFrame
	}
	switch out := reply.Body.(type) {
	case *v1.Slot:
		c.pending, c.upload = out, op == "stage"
	case *v1.Shot:
		c.pending, c.upload = &out.PNG, false
	case *v1.Image:
		c.pending, c.upload = &out.PNG, false
	case *contract.Result:
		var req contract.Request
		switch r := request.(type) {
		case *v1.Start:
			req = r.Request
		case *v1.Lookup:
			req = contract.Request{Key: r.Key, InputID: r.InputID, Dir: ".", Program: "redacted"}
		case *v1.Target:
			// Cancel has no input field. The caller must also match the receipt.
			req = contract.Request{Key: r.Key, InputID: out.VerifiedInputID, Dir: ".", Program: "redacted"}
		}
		if c.hello.CheckResult(req, nil, *out) != nil {
			return v1.ErrFrame
		}
	}
	dst.Elem().Set(reflect.ValueOf(reply.Body).Elem())
	return nil
}
