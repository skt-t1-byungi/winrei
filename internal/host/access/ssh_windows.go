package access

import (
	"bytes"

	"golang.org/x/crypto/ssh"
)

// Access reports pause state for a current authenticated relationship.
// Only status and self-revocation remain available while paused. Continue to
// use Admit for work, including on a previously authenticated connection.
func (p Policy) Access(who Principal) (paused bool, pauseGeneration string, err error) {
	err = p.with(false, func(s *State) error {
		if !s.matches(who) {
			return ErrDenied
		}
		paused, pauseGeneration = s.Paused, s.PauseGeneration
		return nil
	})
	return
}

// SSHPrincipal looks up the exact approved public key after SSH verifies
// possession, which also makes a fresh grant permanent. Preview
// identities and fingerprints alone grant no access.
// ErrDenied is a positive answer: this exact key has no grant. A Mac may
// treat it as confirmed removal, so report any unreadable, incomplete or
// ambiguous record as ErrLedger instead.
func (p Policy) SSHPrincipal(pub ssh.PublicKey) (Principal, error) {
	if pub == nil || pub.Type() != ssh.KeyAlgoED25519 {
		return Principal{}, ErrDenied
	}
	blob := pub.Marshal()
	key, err := ssh.ParsePublicKey(blob)
	if err != nil || key.Type() != ssh.KeyAlgoED25519 {
		return Principal{}, ErrDenied
	}
	fingerprint := ssh.FingerprintSHA256(key)
	var who Principal
	var unproven bool
	err = p.record(false, func(r *policyRecord) error {
		for id, g := range r.Macs {
			if g.Fingerprint != fingerprint {
				continue
			}
			if who.Mac != "" || id == "" || g.Generation == "" || !bytes.Equal(blob, r.Credentials[g.Generation]) {
				return ErrLedger
			}
			who = Principal{Device: r.Device, Mac: id, Fingerprint: fingerprint, Generation: g.Generation}
		}
		if who.Mac == "" {
			return ErrDenied
		}
		_, unproven = r.Unproven[who.Generation]
		return nil
	})
	if err == nil && unproven {
		// It can lapse or be revoked in between, which is a plain refusal.
		err = p.record(true, func(r *policyRecord) error {
			if !r.matches(who) {
				return ErrDenied
			}
			delete(r.Unproven, who.Generation)
			for i := range r.Notices {
				if r.Notices[i].Mac == who {
					r.Notices[i].Used = true
				}
			}
			return nil
		})
		if err != nil && err != ErrDenied {
			err = ErrLedger
		}
	}
	if err != nil {
		return Principal{}, err
	}
	return who, nil
}
