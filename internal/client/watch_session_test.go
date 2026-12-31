//go:build unix && winrei_sync

package client

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
	"github.com/skt-t1-byungi/winrei/internal/workspace/workspacetest"
	"golang.org/x/crypto/ssh"
)

func TestLiveSyncWatchSession(t *testing.T) {
	for _, mode := range []string{"current", "legacy", "expired", "lost", "paused"} {
		t.Run(mode, func(t *testing.T) {
			c, pc := scripted(t)
			pc.noInline = mode == "legacy"
			ctx := t.Context()
			o, err := c.Run(ctx, Options{Program: "serve", Dir: ".", Live: true, Background: true})
			if err != nil {
				t.Fatal(err)
			}
			job, err := c.syncTarget(o.RunID)
			if err != nil {
				t.Fatal(err)
			}
			var s watchSession
			defer s.close()
			w := watchBase{session: &s, poll: func(bool) watchEvents { return watchEvents{} }}
			if _, err = c.sync(ctx, job, &w, nil); err != nil {
				t.Fatal(err)
			}
			first := s.idle
			if pc.noInline != (first == nil) {
				t.Fatal("negotiation")
			}
			if mode == "expired" {
				s.until = time.Now().Add(-time.Second)
			}
			if mode == "lost" {
				pc.dropCommit = true
			}
			if mode == "paused" {
				pc.paused = true
			}
			opens := pc.opens
			before := len(pc.uploads)
			for i, n := range []int{1, 0, v1.MaxInline, v1.MaxInline + 1} {
				data := bytes.Repeat([]byte("z"), n)
				workspacetest.Write(t, c.Root, "empty", string(data))
				r, err := c.sync(ctx, job, &w, []string{"empty"})
				switch mode {
				case "lost":
					if !errors.Is(err, sshwire.ErrConnection) || r.InputID != "" || len(pc.uploads) != before+1 {
						t.Fatal("replayed uncertain request", err, r)
					}
					return
				case "paused":
					if err == nil || len(pc.uploads) != before || r.InputID != "" {
						t.Fatal("staged despite pause", err, r)
					}
					return
				}
				if err != nil || r.Scope != "changes" || r.Bytes != int64(n) || r.Sent != 1 || !bytes.Equal(pc.uploads[before+i], data) {
					t.Fatal(r, err)
				}
				if s.idle != nil && s.idle.(*scriptedChannel).held {
					t.Fatal("retained writer")
				}
			}
			switch mode {
			case "current":
				if pc.opens != opens || s.idle != first || pc.inlineStages != 3 {
					t.Fatal("not reused", pc.opens-opens, pc.inlineStages)
				}
			case "expired":
				if pc.opens != opens+1 || s.idle == first || pc.inlineStages != 3 {
					t.Fatal("expired transport retained")
				}
			case "legacy":
				if pc.opens != opens+4 || pc.inlineStages != 0 || s.idle != nil {
					t.Fatal("SFTP fallback")
				}
			}
			workspacetest.Write(t, c.Root, "empty", "one")
			workspacetest.Write(t, c.Root, "한글.txt", "two")
			inline := pc.inlineStages
			r, err := c.sync(ctx, job, &w, []string{"empty", "한글.txt"})
			if err != nil || r.Sent != 2 || r.Scope != "changes" || pc.inlineStages != inline {
				t.Fatal("mixed stages", err, r)
			}
		})
	}
}

func TestLiveSyncCachedBinding(t *testing.T) {
	signer := func() ssh.Signer {
		_, key, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		s, err := ssh.NewSignerFromKey(key)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	cfg := sshwire.Config{DeviceID: "pc", Address: "test", User: "user", HostKey: []byte("host"), Signer: signer()}
	ch := watchConnection{device: "pc", enrollment: "enrolled", user: "user", address: "test", host: []byte("host"), mac: cfg.Signer.PublicKey().Marshal()}
	if !ch.matches(cfg, "enrolled") || ch.matches(cfg, "replaced") {
		t.Fatal("enrollment")
	}
	for _, change := range []func(*sshwire.Config){
		func(c *sshwire.Config) { c.User = "other" },
		func(c *sshwire.Config) { c.DeviceID = "another" },
		func(c *sshwire.Config) { c.HostKey = []byte("different") },
		func(c *sshwire.Config) { c.Address = "other" },
		func(c *sshwire.Config) { c.Signer = signer() },
	} {
		bad := cfg
		change(&bad)
		if ch.matches(bad, "enrolled") {
			t.Fatal("stale binding")
		}
	}
}

type watchRegistry struct {
	*reviewHost
	cfg        sshwire.Config
	alias      string
	reassigned bool
}

func (r *watchRegistry) Resolve(selector, root string) (devices.Device, error) {
	d := r.device
	if selector == r.alias && r.reassigned {
		d.ID = "other"
	}
	return d, nil
}

func (r *watchRegistry) SSHConfig(_ context.Context, id, enrollment string) (sshwire.Config, error) {
	if id != r.device.ID || enrollment != r.device.Enrollment {
		return sshwire.Config{}, devices.ErrIdentity
	}
	return r.cfg, nil
}

func TestLiveSyncSessionResolve(t *testing.T) {
	for _, selector := range []string{"", "desk"} {
		c, pc := scripted(t)
		_, key, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		signer, err := ssh.NewSignerFromKey(key)
		if err != nil {
			t.Fatal(err)
		}
		reg := &watchRegistry{reviewHost: c.Registry.(*reviewHost), alias: selector,
			cfg: sshwire.Config{DeviceID: "lab", Address: "test", User: "user", HostKey: []byte("host"), Signer: signer}}
		c.Registry = reg
		c.Target = "lab"
		_, k, err := c.scope()
		if err != nil {
			t.Fatal(err)
		}
		ch, err := pc.open(t.Context(), k, []string{"workspace"})
		if err != nil {
			t.Fatal(err)
		}
		s := &watchSession{until: time.Now().Add(time.Minute), idle: &watchConnection{
			channel: ch, selector: selector, device: "lab", enrollment: "generation", address: "test", user: "user",
			host: []byte("host"), mac: signer.PublicKey().Marshal()}}
		defer s.close()
		if _, err = c.watchReady(t.Context(), k, s); err != nil {
			t.Fatal(err)
		}
		pc.paused = true
		if _, err = c.watchReady(t.Context(), k, s); !errors.Is(err, devices.ErrPaused) {
			t.Fatal("access ignored", err)
		}
		pc.paused = false
		reg.reassigned = true
		if _, err = c.watchReady(t.Context(), k, s); !errors.Is(err, devices.ErrIdentity) {
			t.Fatal("fresh connection and reused socket resolve differently", err)
		}
	}
}
