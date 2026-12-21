// Package access enforces local policy after transport authentication. No
// network endpoint or public key installation is enabled by this package.
package access

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/host/local"
)

var ErrDenied = errors.New("WinRei access denied")

type Policy struct{ Dir string }

type State struct {
	Device string
	Paused bool
	Macs   map[string]Grant
	// A pause invalidates pending approvals even across a quick resume.
	// Existing policy files start with the empty generation.
	PauseGeneration string
}

type Grant struct {
	Name, Fingerprint string
	// Fresh on every approval. Re-enrollment cannot revive a reused session.
	Generation string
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

func (p Policy) with(write bool, fn func(*State) error) error {
	if !filepath.IsAbs(p.Dir) {
		return ErrDenied
	}
	lock, err := local.Lock(filepath.Join(p.Dir, "access.lock"), true)
	if err != nil {
		return ErrDenied
	}
	defer lock.Close()
	var state State
	if local.Read(p.path(), &state) != nil || state.Device == "" || state.Macs == nil {
		return ErrDenied
	}
	if err = fn(&state); err != nil {
		return err
	}
	if write {
		return local.Write(p.path(), state)
	}
	return nil
}

func (p Policy) Snapshot() (s State, err error) {
	err = p.with(false, func(state *State) error { s = *state; return nil })
	return
}

func (p Policy) Pause(paused bool) error {
	return p.with(true, func(s *State) error {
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

func (s *State) matches(who Principal) bool {
	g, ok := s.Macs[who.Mac]
	return ok && who.Device == s.Device && who.Generation != "" && who.Generation == g.Generation && who.Fingerprint != "" && who.Fingerprint == g.Fingerprint
}

// Admit serializes a new operation with pause and revocation. Never hold the
// policy lock while waiting for a process or remote client.
func (p Policy) Admit(who Principal, op func() error) error {
	return p.with(false, func(s *State) error {
		if s.Paused || !s.matches(who) {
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
	expires         time.Time
	attempts        int
	pending         *Principal
}

// EnrollmentLifetime is also the scale of the local code countdown.
const EnrollmentLifetime = 2 * time.Minute

func (p Policy) Begin() (*Enrollment, error) {
	state, err := p.Snapshot()
	if err != nil || state.Paused {
		return nil, ErrDenied
	}
	return &Enrollment{
		policy: p, device: state.Device, pauseGeneration: state.PauseGeneration,
		expires: time.Now().Add(EnrollmentLifetime), attempts: 5,
	}, nil
}

func (e *Enrollment) validFor(s State) bool {
	return !s.Paused && s.Device == e.device && s.PauseGeneration == e.pauseGeneration
}

// Call serially from the local enrollment controller. A failed exchange
// returns an error. A successful one supplies a verified Mac and fingerprint.
func (e *Enrollment) Attempt(exchange func() (mac, fingerprint string, err error)) error {
	if e.attempts <= 0 || time.Now().After(e.expires) || e.pending != nil {
		return ErrDenied
	}
	e.attempts--
	id, key, err := exchange()
	if err != nil || id == "" || key == "" || time.Now().After(e.expires) {
		return ErrDenied
	}
	e.pending = &Principal{e.device, id, key, rand.Text()}
	e.attempts = 0
	return nil
}

func (e *Enrollment) Decide(name string, approve bool) (Principal, error) {
	who := e.pending
	e.pending = nil
	e.attempts = 0
	if !approve || who == nil || name == "" || time.Now().After(e.expires) {
		return Principal{}, ErrDenied
	}
	err := e.policy.with(true, func(s *State) error {
		if !e.validFor(*s) || time.Now().After(e.expires) {
			return ErrDenied
		}
		if _, ok := s.Macs[who.Mac]; ok {
			return ErrDenied
		}
		for _, g := range s.Macs {
			if g.Fingerprint == who.Fingerprint {
				return ErrDenied
			}
		}
		s.Macs[who.Mac] = Grant{name, who.Fingerprint, who.Generation}
		return nil
	})
	if err != nil {
		return Principal{}, err
	}
	return *who, nil
}
