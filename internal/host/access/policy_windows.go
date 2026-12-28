// Package access enforces local policy after transport authentication. No
// network endpoint or public key installation is enabled by this package.
package access

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/host/local"
	"golang.org/x/sys/windows"
)

var ErrDenied = errors.New("WinRei access denied")

// ErrLedger means the grants could not be read, saved or trusted. It still
// refuses access, but is never evidence that a relationship was removed.
// Compare with == where that difference matters.
var ErrLedger = fmt.Errorf("%w: records unavailable", ErrDenied)

type Policy struct{ Dir string }

type State struct {
	Device string
	Paused bool
	Macs   map[string]Grant
	// A pause invalidates pending approvals even across a quick resume.
	// Existing policy files start with the empty generation.
	PauseGeneration string
	// Opaque selector for the one approved Windows account. Empty in the
	// interactive preview. Grants never outlive the account they allow.
	Account string `json:",omitempty"`
	// One per code that let a Mac in, oldest first, until the user of this PC
	// dismisses it. It outlives the grant, a locked screen and a restart.
	Notices []Notice `json:",omitempty"`
}

// Notice tells the user of this PC that a Mac got in. Nobody clicked for that
// Mac, so this is what makes a stranger's grant visible.
type Notice struct {
	Mac  Principal
	Name string // as the Mac sent it, also once its grant is gone
	Made time.Time
	Used bool `json:",omitempty"` // the Mac has signed in with its key
}

type Grant struct {
	Name, Fingerprint string
	// Fresh on every approval. Re-enrollment cannot revive a reused session.
	Generation string
	// Display only, never part of a decision. Label is what the approved Mac
	// calls itself. Alias is what the owner typed on this PC and wins.
	Label string `json:",omitempty"`
	Alias string `json:",omitempty"`
	// Made is when this grant was stored. Older Hosts left it out, so a grant
	// without it is older than any with one.
	Made time.Time `json:",omitzero"`
	// Waiting is when this approval lapses unless its Mac connects first.
	// Snapshots fill it in. It is never stored here.
	Waiting time.Time `json:",omitzero"`
}

type Principal struct{ Device, Mac, Fingerprint, Generation string }

func (p Policy) path() string { return filepath.Join(p.Dir, "access.dat") }

// Initialize is a local installation step only. Missing policy during an
// authorization check is a hard failure, never an implicit first run.
func (p Policy) Initialize() error {
	if !filepath.IsAbs(p.Dir) {
		return ErrDenied
	}
	if err := os.MkdirAll(p.Dir, 0700); err != nil {
		return err
	}
	lock, err := local.Lock(filepath.Join(p.Dir, "access.lock"), true)
	if err != nil {
		return err
	}
	defer lock.Close()
	if _, err = os.Lstat(p.path()); !errors.Is(err, os.ErrNotExist) {
		return ErrDenied
	}
	return local.Write(p.path(), State{Device: rand.Text(), Macs: map[string]Grant{}})
}

// The private payload never enters snapshots or diagnostics. Keep it in
// the same user-protected transaction as the grants so revocation is atomic.
// An older Host that discards this optional field loses the credential and
// must refuse the connection.
type policyRecord struct {
	State
	Credentials map[string][]byte `json:",omitempty"`
	// The Windows account behind State.Account. Local evidence only, never
	// part of a snapshot, a panel message or an enrollment record.
	AccountSID string `json:",omitempty"`
	// Grants whose Mac has not yet proved its key, by generation. The Mac can
	// still fail to store what it needs, so an unproven grant ends with the
	// enrollment that made it, also across a service restart.
	Unproven map[string]time.Time `json:",omitempty"`
}

// lapse drops every grant that ran out before its Mac used it. A deadline
// beyond a whole enrollment means that the clock was set back.
func (r *policyRecord) lapse(now time.Time) bool {
	before := len(r.Macs)
	for id, g := range r.Macs {
		if end, ok := r.Unproven[g.Generation]; ok && (!now.Before(end) || end.Sub(now) > EnrollmentLifetime) {
			delete(r.Macs, id)
		}
	}
	return len(r.Macs) != before
}

func (p Policy) with(write bool, fn func(*State) error) error {
	return p.record(write, func(r *policyRecord) error { return fn(&r.State) })
}

func (p Policy) record(write bool, fn func(*policyRecord) error) error {
	if !filepath.IsAbs(p.Dir) {
		return ErrLedger
	}
	lock, err := local.Lock(filepath.Join(p.Dir, "access.lock"), true)
	if err != nil {
		return ErrLedger
	}
	defer lock.Close()
	var state policyRecord
	defer func() {
		for _, v := range state.Credentials {
			clear(v)
		}
	}()
	if local.Read(p.path(), &state) != nil || state.Device == "" || state.Macs == nil {
		return ErrLedger
	}
	// Persist an observed lapse even on a read or a refused login. Do this
	// before fn, which can add display fields, fail or start work.
	if state.lapse(time.Now()) && state.save(p.path()) != nil {
		return ErrLedger
	}
	if err = fn(&state); err != nil {
		return err
	}
	if write {
		return state.save(p.path())
	}
	return nil
}

func (r *policyRecord) save(path string) error {
	live := map[string]bool{}
	for _, grant := range r.Macs {
		live[grant.Generation] = grant.Generation != ""
	}
	for generation, data := range r.Credentials {
		if !live[generation] {
			clear(data)
			delete(r.Credentials, generation)
		}
	}
	maps.DeleteFunc(r.Unproven, func(generation string, _ time.Time) bool { return !live[generation] })
	return local.Write(path, r)
}

func (p Policy) Snapshot() (s State, err error) {
	err = p.record(false, func(r *policyRecord) error {
		for id, g := range r.Macs {
			g.Waiting = r.Unproven[g.Generation]
			r.Macs[id] = g
		}
		s = r.State
		return nil
	})
	return
}

// BindAccount ties the ledger to one local account and returns its opaque
// selector. Selecting another account mints a new selector and removes every
// grant and credential in the same replacement, so a key approved for one
// login can never run as another. Pending approvals become invalid too.
func (p Policy) BindAccount(sid *windows.SID) (string, error) {
	if sid == nil || !sid.IsValid() {
		return "", ErrDenied
	}
	id := sid.String()
	var user string
	err := p.record(false, func(r *policyRecord) error {
		if r.AccountSID == id && r.Account != "" {
			user = r.Account
		}
		return nil
	})
	if err != nil || user != "" {
		return user, err
	}
	err = p.record(true, func(r *policyRecord) error {
		user = rand.Text()
		r.AccountSID, r.Account = id, user
		clear(r.Macs)
		r.Notices = nil // of another account's Macs, which all lose access here
		return nil
	})
	if err != nil {
		return "", err
	}
	return user, nil
}

func (p Policy) Pause(paused bool) error {
	return p.PauseContext(context.Background(), paused)
}

// Recheck after waiting for the service ledger. A UI disconnect or session
// change must not revive an earlier resume request.
func (p Policy) PauseContext(ctx context.Context, paused bool) error {
	return p.with(true, func(s *State) error {
		if ctx.Err() != nil {
			return ErrDenied
		}
		if paused && !s.Paused {
			s.PauseGeneration = rand.Text()
		}
		s.Paused = paused
		return nil
	})
}

func (p Policy) Revoke(mac string) error {
	return p.with(true, func(s *State) error {
		if _, ok := s.Macs[mac]; !ok {
			return ErrDenied
		}
		delete(s.Macs, mac)
		return nil
	})
}

// Disconnect is the owner's own removal on this PC, for one exact grant. It
// also settles its notice. A Mac that removes itself uses RevokeEnrollment,
// which leaves the notice, or a Mac could use a code and vanish unseen.
func (p Policy) Disconnect(who Principal) error {
	return p.record(true, func(r *policyRecord) error {
		noticed := r.settle(who)
		if r.matches(who) {
			delete(r.Macs, who.Mac)
		} else if !noticed {
			return ErrDenied
		}
		return nil
	})
}

// Dismiss ends the notice of one exact grant and changes no access.
func (p Policy) Dismiss(who Principal) error {
	return p.record(true, func(r *policyRecord) error {
		if !r.settle(who) {
			return ErrDenied
		}
		return nil
	})
}

func (s *State) settle(who Principal) (found bool) {
	s.Notices = slices.DeleteFunc(s.Notices, func(n Notice) bool {
		same := who.Generation != "" && n.Mac == who
		found = found || same
		return same
	})
	return found
}

// RevokeEnrollment is for actions against a specific approved relationship.
// A delayed request must never remove a replacement with the same Mac ID.
// Pausing blocks new remote work but still permits local revocation.
func (p Policy) RevokeEnrollment(who Principal) error {
	return p.with(true, func(s *State) error {
		if !s.matches(who) {
			return ErrDenied
		}
		delete(s.Macs, who.Mac)
		return nil
	})
}

// SetLabel stores the name an approved Mac gives itself. It ends with the
// grant and never replaces a name typed on this PC.
func (p Policy) SetLabel(who Principal, name string) error {
	if !v1.ValidName(name) {
		return ErrDenied
	}
	return p.rename(who, func(s *State, g *Grant) bool {
		ok := !s.Paused
		g.Label = name
		return ok
	})
}

// SetAlias is a local action. An empty name removes the alias.
func (p Policy) SetAlias(who Principal, name string) error {
	if name != "" && !v1.ValidName(name) {
		return ErrDenied
	}
	return p.rename(who, func(_ *State, g *Grant) bool { g.Alias = name; return true })
}

func (p Policy) rename(who Principal, set func(*State, *Grant) bool) error {
	return p.with(true, func(s *State) error {
		if !s.matches(who) {
			return ErrDenied
		}
		g := s.Macs[who.Mac]
		if !set(s, &g) {
			return ErrDenied
		}
		s.Macs[who.Mac] = g
		return nil
	})
}

func (s *State) matches(who Principal) bool {
	g, ok := s.Macs[who.Mac]
	return ok && who.Device == s.Device && who.Generation != "" && who.Generation == g.Generation && who.Fingerprint != "" && who.Fingerprint == g.Fingerprint
}

var queues sync.Map // one *sync.Mutex per ledger folder

// queue lets only one operation of a Mac at a time wait for the ledger lock.
// Such an operation can hold it for seconds, for example during a capture.
// Several in line would keep the user of this PC from seeing a new Mac,
// pausing or disconnecting it. Now a local request waits for one at most.
func (p Policy) queue() (done func()) {
	v, _ := queues.LoadOrStore(filepath.Clean(p.Dir), new(sync.Mutex))
	q := v.(*sync.Mutex)
	q.Lock()
	return q.Unlock
}

// Admit serializes a new operation with pause and revocation. Never hold the
// policy lock while waiting for a process or remote client.
func (p Policy) Admit(who Principal, op func() error) error {
	defer p.queue()()
	return p.with(false, func(s *State) error {
		if s.Paused || !s.matches(who) {
			return ErrDenied
		}
		return op()
	})
}

// AdmitGeneration invalidates transfers that outlive a pause, including
// when the user has already resumed before the next operation arrives.
func (p Policy) AdmitGeneration(who Principal, pauseGeneration string, op func() error) error {
	defer p.queue()()
	return p.with(false, func(s *State) error {
		if s.Paused || !s.matches(who) || s.PauseGeneration != pauseGeneration {
			return ErrDenied
		}
		return op()
	})
}

// Enrollment models local expiry, attempt and consent limits around a future
// authenticated exchange. The exchange owns the code, proof and host-key
// binding. No digits, secrets or peer-supplied verification flags enter here.
type Enrollment struct {
	policy          Policy
	device          string
	pauseGeneration string
	account         string
	expires         time.Time
	attempts        int
	pending         *Principal
	consumed        bool   // verified, but unusable
	credential      []byte // only the verified service path, never a request field
}

// EnrollmentLifetime is also the scale of the local code countdown.
const EnrollmentLifetime = 2 * time.Minute

// MaxNotices bounds the grants that nobody on this PC has looked at. The
// local window reads all of them in one message of limited size. Without a
// bound, enough of them would keep the window that removes them from opening.
const MaxNotices = 16

func (p Policy) Begin() (*Enrollment, error) {
	state, err := p.Snapshot()
	if err != nil || state.Paused || len(state.Notices) >= MaxNotices {
		return nil, ErrDenied
	}
	return &Enrollment{
		policy: p, device: state.Device, pauseGeneration: state.PauseGeneration, account: state.Account,
		expires: time.Now().Add(EnrollmentLifetime), attempts: 5,
	}, nil
}

func (e *Enrollment) validFor(s State) bool {
	return !s.Paused && s.Device == e.device && s.PauseGeneration == e.pauseGeneration && s.Account == e.account
}

// Call serially from the local enrollment controller. A failed exchange
// returns an error. A successful one supplies a verified Mac and fingerprint.
func (e *Enrollment) Attempt(exchange func() (mac, fingerprint string, err error)) error {
	if e.attempts <= 0 || !time.Now().Before(e.expires) || e.pending != nil {
		return ErrDenied
	}
	e.attempts--
	id, key, err := exchange()
	if err != nil || id == "" || key == "" || !time.Now().Before(e.expires) {
		return ErrDenied
	}
	e.pending = &Principal{e.device, id, key, rand.Text()}
	e.attempts = 0
	return nil
}

func (e *Enrollment) Decide(name string, approve bool) (Principal, error) {
	return e.decide(context.Background(), context.Background(), name, approve)
}

func (e *Enrollment) decide(helper, peer context.Context, name string, approve bool) (Principal, error) {
	who, key := e.pending, e.credential
	e.pending = nil
	e.credential = nil
	e.attempts = 0
	if !approve || who == nil || name == "" || !time.Now().Before(e.expires) {
		return Principal{}, ErrDenied
	}
	err := e.policy.record(true, func(r *policyRecord) error {
		if !e.validFor(r.State) {
			return ErrDenied
		}
		if _, ok := r.Macs[who.Mac]; ok {
			return ErrDenied
		}
		for _, g := range r.Macs {
			if g.Fingerprint == who.Fingerprint || g.Generation == who.Generation {
				return ErrDenied
			}
		}
		// Either endpoint can disappear while waiting for the ledger.
		if helper.Err() != nil || peer.Err() != nil || !time.Now().Before(e.expires) {
			return ErrDenied
		}
		made := time.Now().UTC()
		// Publish both halves of a service grant and its notice in one
		// protected replacement. Preview-only grants carry no credential.
		if key != nil {
			if r.Credentials == nil {
				r.Credentials = make(map[string][]byte)
			}
			r.Credentials[who.Generation] = key
			if r.Unproven == nil {
				r.Unproven = make(map[string]time.Time)
			}
			r.Unproven[who.Generation] = e.expires
			r.Notices = append(r.Notices, Notice{Mac: *who, Name: name, Made: made})
		}
		r.Macs[who.Mac] = Grant{Name: name, Fingerprint: who.Fingerprint, Generation: who.Generation, Made: made}
		return nil
	})
	if err != nil {
		return Principal{}, err
	}
	return *who, nil
}

// StoreCredential associates an opaque local credential with an already
// approved relationship. Never import personal SSH material or accept a
// credential directly from a request. Rotation requires fresh enrollment.
func (p Policy) StoreCredential(who Principal, value []byte) error {
	if len(value) == 0 || len(value) > 64<<10 {
		return ErrDenied
	}
	return p.record(true, func(r *policyRecord) error {
		if r.Paused || !r.matches(who) || r.Credentials[who.Generation] != nil {
			return ErrDenied
		}
		if r.Credentials == nil {
			r.Credentials = make(map[string][]byte)
		}
		r.Credentials[who.Generation] = append([]byte(nil), value...)
		return nil
	})
}

// UseCredential is for a short local verification step. The callback must
// neither retain the slice nor perform network I/O or reenter the policy.
func (p Policy) UseCredential(who Principal, verify func([]byte) bool) error {
	return p.record(false, func(r *policyRecord) error {
		if verify == nil || r.Paused || !r.matches(who) {
			return ErrDenied
		}
		data := r.Credentials[who.Generation]
		if len(data) == 0 || !verify(data) {
			return ErrDenied
		}
		return nil
	})
}
