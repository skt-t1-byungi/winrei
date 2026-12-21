//go:build unix

package devices

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"golang.org/x/crypto/ssh"
)

func TestApprovedCredential(t *testing.T) {
	s, h := testStore(t), host("pc")
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pin, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	h.HostKey = base64.StdEncoding.EncodeToString(pin.Marshal())
	h.facts.hostKey = h.HostKey
	h.Address = "2001:db8::1"
	h.facts.address = h.Address
	d := enroll(t, s, h)
	s.host = nil
	if s.PairingAvailable() {
		t.Fatal("unaudited enrollment available")
	}
	lookup := func(scope string) (sshwire.Config, error) { return s.SSHConfig(t.Context(), d.ID, scope) }
	if _, err := lookup(d.Enrollment); err != ErrProtocol {
		t.Fatal("custom settings directory accessed Keychain", err)
	}
	rec := credential{ID: d.ID, Scope: d.Enrollment, User: "test-user", HostKey: pin.Marshal(), Seed: make([]byte, ed25519.SeedSize)}
	rand.Read(rec.Seed)
	var scratch []byte
	s.credential = func(ref string) ([]byte, error) {
		if ref != h.Credential {
			t.Fatalf("wrong reference %q", ref)
		}
		scratch = ssh.Marshal(rec)
		return scratch, nil
	}
	for _, scope := range []string{"", "stale"} {
		if _, err := lookup(scope); err != ErrIdentity || scratch != nil {
			t.Fatal("read wrong key", err)
		}
	}
	cfg, err := lookup(d.Enrollment)
	if err != nil || cfg.Address != "[2001:db8::1]:49732" || cfg.User != rec.User || cfg.DeviceID != d.ID ||
		!bytes.Equal(cfg.HostKey, pin.Marshal()) || cfg.Signer == nil || !bytes.Equal(scratch, make([]byte, len(scratch))) {
		t.Fatal("pin, scope or key material mismatch", err)
	}
	for _, change := range []func(*credential){
		func(c *credential) { c.ID = "different" },
		func(c *credential) { c.Scope = "another" },
		func(c *credential) { c.User = "\n" },
		func(c *credential) { c.Seed = nil },
		func(c *credential) { c.HostKey = cfg.Signer.PublicKey().Marshal() },
	} {
		stored := rec
		change(&rec)
		if _, err := lookup(d.Enrollment); err != ErrIdentity {
			t.Fatal("wrong binding accepted")
		}
		rec = stored
	}
	s.credential = func(string) ([]byte, error) {
		if err := s.update(func(c *settings) error { c.Paired[0].State = "revocation-pending"; return nil }); err != nil {
			t.Fatal(err)
		}
		return ssh.Marshal(rec), nil
	}
	if _, err := lookup(d.Enrollment); err != ErrPending {
		t.Fatal("stale approval after key lookup", err)
	}
	s.credential = func(string) ([]byte, error) { t.Fatal("pending credential read"); return nil, nil }
	if _, err := lookup(d.Enrollment); err != ErrPending {
		t.Fatal("pending grant accepted", err)
	}
}

func TestLiveAccessWithoutSideEffects(t *testing.T) {
	s, h := testStore(t), host("pc")
	d := enroll(t, s, h)
	h.facts.desktop = "ready"
	fresh, err := s.Live(t.Context(), d.ID)
	if err != nil || fresh.Desktop != "ready" || h.commands != 1 || h.writes != 1 {
		t.Fatal(fresh, err)
	}
	stored, err := s.Resolve(d.ID, "")
	if err != nil || stored != d {
		t.Fatal("live changed stored readiness")
	}
	h.facts.access = "paused"
	if live, err := s.Live(t.Context(), d.ID); err != ErrPaused || live.State != "paused" {
		t.Fatal("stale access")
	}
	if _, err := s.Check(t.Context(), d.ID); err != ErrPaused {
		t.Fatal(err)
	}
	h.facts.access = "allowed"
	if live, err := s.Live(t.Context(), d.ID); err != nil || live.State == "ready" {
		t.Fatal("status promoted to ready")
	}
}

type probePeer struct {
	t               *testing.T
	mode, workspace string
	ops             []string
	files, desired  []workspace.File
	data            []byte
	retired         bool
}

func (p *probePeer) Call(ctx context.Context, op string, q, r any) error {
	p.t.Helper()
	p.ops = append(p.ops, op)
	switch op {
	case "acquire":
		a := q.(*v1.Acquire)
		if a.DeviceID != "pc" || a.WorkspaceID == "" || p.workspace != "" && p.workspace != a.WorkspaceID {
			p.t.Fatal("wrong scope")
		}
		p.workspace = a.WorkspaceID
		r.(*v1.Lease).LeaseID = "lease"
	case "inspect":
		p.desired = q.(*v1.Inspect).Files
		inv := r.(*v1.Inventory)
		inv.Owned, inv.Current = p.files, p.files
		if p.mode == "foreign" && len(p.desired) == 1 && p.files == nil {
			inv.Current = p.desired
		}
		if p.mode == "changed" && len(p.desired) == 0 && len(p.files) > 0 {
			inv.Current = nil
		}
		if p.mode == "not retired" && p.retired {
			inv.Current = p.desired
		}
		inv.SnapshotID = "snapshot"
	case "commit":
		if q.(*v1.Commit).InputID != workspace.InputID(p.desired) {
			p.t.Fatal("wrong input identity")
		}
		p.retired = p.files != nil && len(p.desired) == 0
		p.files = p.desired
	case "start":
		a := q.(*v1.Start)
		if !a.NoRetain || a.Mode != "foreground" || a.Request.WorkspaceID != p.workspace || a.Request.InputID != workspace.InputID(nil) {
			p.t.Fatal("unexpected launch")
		}
		if p.mode == "lost" {
			return sshwire.ErrConnection
		}
		*r.(*contract.Result) = contract.Result{Key: a.Request.Key, State: contract.Exited, VerifiedInputID: a.Request.InputID, RunID: "run", Exit: &contract.Exit{}}
		if p.mode == "nonzero" {
			r.(*contract.Result).Exit.Code = 1
		}
	case "stage", "read":
		if q.(*v1.Transfer).File != p.desired[0] {
			p.t.Fatal("wrong file")
		}
	case "close":
		if p.mode == "close" && p.retired {
			return sshwire.Fault("unavailable")
		}
	default:
		p.t.Fatal(op)
	}
	return nil
}
func (p *probePeer) Close() error { return nil }
func (p *probePeer) Upload(_ context.Context, _ v1.Slot, r io.Reader) error {
	var err error
	p.data, err = io.ReadAll(r)
	return err
}
func (p *probePeer) Download(_ context.Context, _ v1.Slot, w io.Writer) error {
	if p.mode == "corrupt" {
		p.data[0] ^= 1
	}
	_, err := w.Write(p.data)
	return err
}

func TestProbeV1(t *testing.T) {
	for mode, want := range map[string]error{"success": nil, "lost": ErrOffline, "nonzero": ErrCommand, "foreign": ErrTransfer, "corrupt": ErrTransfer, "changed": ErrCleanup, "not retired": ErrCleanup, "close": ErrCleanup} {
		t.Run(mode, func(t *testing.T) {
			p := &probePeer{t: t, mode: mode}
			s := &sshSession{channel: p, pair: pairing{Device: Device{ID: "pc"}}}
			err := probe(t.Context(), s)
			if !errors.Is(err, want) {
				t.Fatalf("probe got %v, want %v", err, want)
			}
			if i := slices.Index(p.ops, "start"); i < 0 || slices.Contains(p.ops[i+1:], "start") {
				t.Fatal("replayed command")
			}
			if mode == "success" && (!p.retired || len(p.data) == 0 || p.ops[len(p.ops)-1] != "close") {
				t.Fatal("incomplete probe")
			}
			if mode == "foreign" && slices.Contains(p.ops, "stage") || mode == "changed" && p.retired {
				t.Fatal("modified unrelated input")
			}
		})
	}
}

func TestPinnedDiscoveryRetries(t *testing.T) {
	s, h := testStore(t), host("pc")
	d := enroll(t, s, h)
	enroll(t, s, host("other"))
	cfg, err := s.read()
	if err != nil {
		t.Fatal(err)
	}
	p := cfg.Paired[0]
	for _, tc := range []struct {
		name    string
		initial error
		hints   []string
		want    error
		tries   int
		delay   time.Duration
	}{
		{"new address", ErrOffline, []string{"new.local"}, nil, 3, 1250 * time.Millisecond},
		{"offline", ErrOffline, nil, ErrOffline, 3, 1250 * time.Millisecond},
		{"duplicate", ErrOffline, []string{"new.local", "another.local"}, ErrIdentity, 2, 1250 * time.Millisecond},
		{"another paired route", ErrOffline, []string{"OTHER.local."}, ErrIdentity, 2, 1250 * time.Millisecond},
		{"pin mismatch", ErrIdentity, nil, ErrIdentity, 1, 0},
		{"denied", ErrDenied, nil, ErrDenied, 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				var tries int
				dial := func(address string) (session, error) {
					tries++
					if address == d.Address {
						return nil, tc.initial
					}
					if address != "new.local" || tries != 3 {
						t.Fatal("unexpected route", address)
					}
					return h, nil
				}
				discover := func(context.Context) ([]Candidate, error) {
					hints := []Candidate{{Name: "someone", Address: "unrelated.local", OS: d.OS, Arch: d.Arch}}
					for _, a := range tc.hints {
						hints = append(hints, Candidate{Name: d.Alias, Address: a, OS: d.OS, Arch: d.Arch})
					}
					return hints, nil
				}
				_, err := s.reconnect(t.Context(), p, dial, discover)
				if err != tc.want || tries != tc.tries || time.Since(start) != tc.delay {
					t.Fatalf("error %v tries %d delay %v", err, tries, time.Since(start))
				}
			})
		})
	}
}
