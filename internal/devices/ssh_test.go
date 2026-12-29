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
	"sync"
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
		t.Fatal("custom settings directory can enroll")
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
		if _, err := lookup(d.Enrollment); err != ErrNoKey {
			t.Fatal("wrong binding accepted", err)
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
	h.facts.desktop, h.facts.rdp = "ready", "ready"
	fresh, err := s.Live(t.Context(), d.ID)
	if err != nil || fresh.Desktop != "ready" || fresh.RDP != "unknown" || h.commands != 1 || h.writes != 1 {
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
	if live, err := s.Live(t.Context(), d.ID); err != ErrCheckRequired || live.State != "unknown" {
		t.Fatal("status did not request a fresh readiness check", live.State, err)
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
			if mode == "lost" {
				s.redial = func(context.Context) (channel, error) { return nil, ErrOffline }
			}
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
	s, h := testStore(t), host("7K2MQ")
	h.Address, h.facts.address = "pc.local", "pc.local"
	d := enroll(t, s, h)
	enroll(t, s, host("other"))
	if err := s.update(func(c *settings) error { c.Paired[0].PCName = "STUDIO-PC"; return nil }); err != nil {
		t.Fatal(err)
	}
	cfg, err := s.read()
	if err != nil {
		t.Fatal(err)
	}
	p := cfg.Paired[0]
	const (
		home    = "pc.local"
		offline = "silent.local"
		taken   = "other.local" // another PC, whatever it announces
		moved   = "new.local"
		refused = "refused.local"
	)
	near := func(name string, addresses ...string) (list []Candidate) {
		for _, a := range addresses {
			list = append(list, Candidate{Name: name, Address: a, OS: d.OS, Arch: d.Arch})
		}
		return list
	}
	for _, tc := range []struct {
		name    string
		initial error
		found   []Candidate
		want    error
		asked   []string // after the stored address was silent twice
	}{
		{"new address", ErrOffline, append(near(d.Alias, moved), near("someone", taken)...), nil, []string{moved}},
		{"computer name", ErrOffline, append(near("STUDIO-PC", moved), near("someone", taken)...), nil, []string{moved}},
		{"name from the ID", ErrOffline, append(near("Windows PC 7K2M", moved), near("Windows PC", taken)...), nil, []string{moved}},
		{"same name twice", ErrOffline, near(d.Alias, taken, moved), nil, []string{moved, taken}},
		{"new name", ErrOffline, near("someone", moved, taken), nil, []string{moved, taken}},
		{"name taken over", ErrOffline, append(near(d.Alias, taken), near("someone", moved)...), nil, []string{moved, taken}},
		{"removed on the PC", ErrOffline, near("someone", refused), errRefused, []string{refused}},
		{"offline", ErrOffline, nil, ErrOffline, []string{home}},
		{"only others", ErrOffline, append(near(d.Alias, taken), near("someone", offline)...), ErrOffline, []string{taken, home, offline}},
		{"other kind", ErrOffline, []Candidate{{Name: d.Alias, Address: moved, OS: d.OS, Arch: "arm64"}}, ErrOffline, []string{home}},
		{"pin mismatch", ErrIdentity, near(d.Alias, moved), ErrIdentity, nil},
		{"denied", ErrDenied, near(d.Alias, moved), ErrDenied, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				var mu sync.Mutex
				var asked []string
				dial := func(_ context.Context, address string) (session, error) {
					mu.Lock()
					asked = append(asked, address)
					mu.Unlock()
					switch address {
					case home:
						return nil, tc.initial
					case taken:
						return nil, ErrIdentity // the pin decides, not the name
					case refused:
						return nil, errRefused
					case moved:
						time.Sleep(time.Millisecond) // the others answer first
						return h, nil
					}
					return nil, ErrOffline
				}
				conn, err := s.reconnect(t.Context(), p, []string{"workspace", "foreground"}, dial, func(context.Context) ([]Candidate, error) { return tc.found, nil })
				if err != tc.want || (conn != nil) != (tc.want == nil) {
					t.Fatal(conn, err)
				}
				want, delay := []string{home}, time.Duration(0)
				if tc.initial == ErrOffline {
					want, delay = append([]string{home, home}, tc.asked...), 1250*time.Millisecond
				}
				if len(asked) > 2 {
					slices.Sort(asked[2:])
				}
				if !slices.Equal(asked, want) || time.Since(start).Truncate(10*time.Millisecond) != delay {
					t.Fatalf("asked %v after %v", asked, time.Since(start))
				}
			})
		})
	}
}

type recoveryPeer struct {
	*probePeer
	observed v1.Lookup
	closed   bool
}

func (p *recoveryPeer) Close() error { p.closed = true; return nil }
func (p *recoveryPeer) Call(ctx context.Context, op string, q, r any) error {
	if p.closed {
		p.t.Fatal("reused failed channel")
	}
	switch op {
	case "start":
		p.ops = append(p.ops, op)
		req := q.(*v1.Start).Request
		p.observed = v1.Lookup{Key: req.Key, InputID: req.InputID}
		switch p.mode {
		case "fault":
			return sshwire.Fault("unknown")
		case "lost":
			return sshwire.ErrConnection
		}
		p.observed.RunID = "known-run"
		*r.(*contract.Result) = contract.Result{Key: req.Key, VerifiedInputID: req.InputID, State: contract.Unknown, RunID: p.observed.RunID, Reason: p.mode}
		return nil
	case "lookup":
		p.ops = append(p.ops, op)
		if *q.(*v1.Lookup) != p.observed {
			p.t.Fatal("lost original receipt", q, p.observed)
		}
		if p.mode == "no evidence" {
			return sshwire.Fault("not-found")
		}
		v := contract.Result{Key: p.observed.Key, VerifiedInputID: p.observed.InputID, RunID: "known-run", State: contract.Exited, Exit: &contract.Exit{}}
		if p.mode == "wrong run" {
			v.RunID = "other"
		}
		if p.mode == "suppressed" {
			v.State = contract.Unknown
			v.Reason = "paused"
			v.Exit = nil
		}
		*r.(*contract.Result) = v
		return nil
	default:
		return p.probePeer.Call(ctx, op, q, r)
	}
}

func TestProbeUsesFreshLookup(t *testing.T) {
	for mode, want := range map[string]error{"fault": nil, "lost": nil, "uncertain": nil, "paused": ErrPaused, "denied": ErrDenied, "wrong run": ErrProbeUnknown, "suppressed": ErrPaused, "no evidence": ErrProbeUnknown, "expired": context.DeadlineExceeded, "revoked": ErrPending} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx := t.Context()
				if mode == "expired" {
					var cancel context.CancelFunc
					ctx, cancel = context.WithTimeout(ctx, time.Millisecond)
					defer cancel()
				}
				peer := &probePeer{t: t, mode: mode}
				initial := &recoveryPeer{probePeer: peer}
				s := &sshSession{channel: initial, pair: pairing{Device: Device{ID: "pc"}}}
				var attempts int
				s.redial = func(ctx context.Context) (channel, error) {
					attempts++
					if !initial.closed || ctx.Err() != nil {
						t.Fatal("bad recovery lifetime")
					}
					if mode == "revoked" {
						return nil, ErrPending
					}
					return &recoveryPeer{probePeer: peer, observed: initial.observed}, nil
				}
				err := probe(ctx, s)
				if !errors.Is(err, want) {
					t.Fatalf("got %v, want %v", err, want)
				}
				expected := []string{"start", "lookup"}
				if mode == "paused" || mode == "denied" || mode == "expired" || mode == "revoked" {
					expected = expected[:1]
				}
				actual := slices.DeleteFunc(peer.ops, func(op string) bool { return op != "start" && op != "lookup" })
				if !slices.Equal(expected, actual) || attempts > 1 || peer.retired != (want == nil) {
					t.Fatal("unexpected replay or incomplete file probe", actual, attempts, peer.retired)
				}
			})
		})
	}
}

type roamHost struct {
	*fakeHost
	store *Store
	tries int
}

func (h *roamHost) connect(ctx context.Context, p pairing) (session, error) {
	return h.store.reconnect(ctx, p, nil, func(_ context.Context, address string) (session, error) {
		h.tries++
		if address == h.facts.address {
			return h.fakeHost, nil
		}
		return nil, ErrOffline
	}, func(context.Context) ([]Candidate, error) {
		return []Candidate{{Name: p.Alias, Address: h.facts.address, OS: p.OS, Arch: p.Arch}}, nil
	})
}

func TestPendingRevocationRediscovery(t *testing.T) {
	for _, mode := range []string{"success", "lost response", "wrong pin"} {
		t.Run(mode, func(t *testing.T) {
			s, h := testStore(t), host("paired")
			d := enroll(t, s, h)
			h.facts.address = "new.local"
			if mode == "lost response" {
				h.revokeErr = ErrOffline
			}
			if mode == "wrong pin" {
				h.facts.hostKey = "changed"
			}
			roaming := &roamHost{fakeHost: h, store: s}
			s.host = roaming
			if _, err := s.Live(t.Context(), d.ID); err != ErrOffline || roaming.tries != 1 {
				t.Fatal("passive status tried discovery", err)
			}
			roaming.tries = 0
			synctest.Test(t, func(t *testing.T) {
				err := s.Revoke(t.Context(), d.ID)
				if mode == "success" && err != nil || mode != "success" && !errors.Is(err, ErrPending) {
					t.Fatal(err)
				}
				if roaming.tries != 3 || mode == "wrong pin" && h.revokes != 0 || mode != "wrong pin" && h.revokes != 1 {
					t.Fatal("unexpected dispatch", roaming.tries, h.revokes)
				}
			})
		})
	}
}
