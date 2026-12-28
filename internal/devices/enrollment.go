package devices

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net"
	"time"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
	"golang.org/x/crypto/ssh"
)

// An exchange must mutually authenticate the exact identity records before
// returning. Open sets it only for the store of the current user.
// Call known with the confirmed identity before waiting for the grant.
type exchangeFunc func(ctx context.Context, address, code, macID string, publicKey []byte, known func(verifiedPC) error) (verifiedPC, error)

type verifiedPC struct {
	id, name, arch, user string
	hostKey              []byte
}

var errPausedRevoked = errors.New("new grant revoked during pause")

// Even after mutual confirmation, a completion signal is not a grant.
// Require fresh public-key authentication, pinned Host, matching v1 hello
// and current access before a credential can become usable on this Mac.
func proveGrant(ctx context.Context, cfg sshwire.Config) error {
	c, err := sshwire.Dial(ctx, cfg, nil)
	if err != nil {
		return wireError(err)
	}
	defer c.Close()
	var st v1.Status
	if err := c.Call(ctx, "status", &v1.Empty{}, &st); err != nil {
		return wireError(err)
	}
	// The first login made this fresh key permanent, but a paused PC
	// cannot finish pairing. Undo just this grant on the same session.
	// Only a confirmed reply clears the need to check the PC.
	if st.Access == "paused" {
		cleanup, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		if c.Call(cleanup, "revoke", &v1.Empty{}, &v1.Empty{}) == nil {
			return errPausedRevoked
		}
	}
	return (status{access: st.Access}).authorized()
}

func (s *Store) register(ctx context.Context, macID, address, code string, shown *Former, prove func(context.Context, sshwire.Config) error) (Paired, error) {
	if s.exchange == nil || s.credential == nil || s.addCredential == nil || s.removeCredential == nil || s.keychainID == nil {
		return Paired{}, ErrProtocol
	}
	ref := rand.Text()
	vault, err := s.keychainID(ref)
	if err != nil || vault == "" {
		return Paired{}, ErrCredential
	}
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return Paired{}, ErrDenied
	}
	defer clear(private)
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		return Paired{}, ErrDenied
	}
	// The Host's original deadline is authoritative. This is an additional
	// local upper bound on the single attempt.
	expires := time.Now().Add(2 * time.Minute)
	attempt, cancel := context.WithDeadline(ctx, expires)
	defer cancel()
	if err := attempt.Err(); err != nil {
		return Paired{}, err
	}
	var verified string
	var next succession
	pc, err := s.exchange(attempt, address, code, macID, signer.PublicKey().Marshal(), func(pc verifiedPC) (err error) {
		verified = pc.id
		next, err = s.settle(attempt, pairing{Device: Device{ID: pc.id, Address: address}, HostKey: base64.StdEncoding.EncodeToString(pc.hostKey)}, shown)
		return err
	})
	if errors.Is(err, errPaired) {
		d, err := s.check(ctx, verified, "")
		return Paired{Device: d, Kept: true}, err
	}
	if err != nil {
		safe := safeError(err, ErrDenied)
		if errors.Is(err, ErrUntracked) {
			safe = errors.Join(safe, ErrUntracked)
		}
		return Paired{}, safe
	}
	p := pairing{Device: Device{ID: pc.id, Alias: pc.name, Address: address, OS: "Windows 11", Arch: pc.arch},
		Scope: rand.Text(), Credential: ref, KeychainID: vault, HostKey: base64.StdEncoding.EncodeToString(pc.hostKey)}
	key, err := ssh.ParsePublicKey(pc.hostKey)
	if err != nil || key.Type() != ssh.KeyAlgoED25519 || !bytes.Equal(key.Marshal(), pc.hostKey) ||
		bytes.Equal(pc.hostKey, signer.PublicKey().Marshal()) || !p.valid() || !label(pc.user) ||
		(pc.arch != "x64" && pc.arch != "arm64") {
		return Paired{}, errors.Join(ErrIdentity, ErrUntracked)
	}
	cfg := sshwire.Config{DeviceID: p.ID, User: pc.user, HostKey: bytes.Clone(pc.hostKey), Signer: signer,
		Address: net.JoinHostPort(address, "49732")}
	if err := attempt.Err(); err != nil {
		return Paired{}, errors.Join(err, ErrUntracked)
	}
	if err := prove(attempt, cfg); err != nil {
		if err == errPausedRevoked {
			return Paired{}, ErrPaused
		}
		return Paired{}, errors.Join(safeError(err, ErrUnknown), ErrUntracked)
	}
	if err := attempt.Err(); err != nil {
		return Paired{}, errors.Join(err, ErrUntracked)
	}
	item := credential{ID: p.ID, Scope: p.Scope, User: pc.user, HostKey: pc.hostKey, Seed: private.Seed()}
	defer clear(item.Seed)
	raw := ssh.Marshal(item)
	defer clear(raw)
	if !s.sameKeychain(p) || s.addCredential(p.Credential, raw) != nil {
		return Paired{}, errors.Join(ErrCredential, ErrUntracked)
	}
	// Check this binary can read the exact new item before publishing a
	// reference. A failed create must never remove a pre-existing item.
	got, err := s.credential(p.Credential)
	match := err == nil && bytes.Equal(got, raw) && s.sameKeychain(p)
	clear(got)
	if !match {
		// A different item may now occupy the reference. Do not delete it.
		return Paired{}, errors.Join(ErrCredential, ErrUntracked)
	}
	paired, err := s.remember(attempt, macID, p, next, expires)
	if err != nil {
		if !s.sameKeychain(p) || s.removeCredential(p.Credential, raw) != nil {
			err = errors.Join(err, ErrCredential)
		}
		return Paired{}, errors.Join(err, ErrUntracked)
	}
	// A failed readiness probe keeps the approved identity for inspect.
	err = s.first(ctx, &paired)
	if err == nil && s.introduce != nil {
		s.introduce(ctx, cfg)
	}
	return paired, err
}

// The reference alone does not identify the default Keychain. Only count
// absence as cleanup after a durable remote ACK and in the original store.
func (s *Store) sameKeychain(p pairing) bool {
	if s.keychainID == nil || p.KeychainID == "" {
		return false
	}
	current, err := s.keychainID(p.Credential)
	return err == nil && current == p.KeychainID
}

func (s *Store) eraseCredential(p pairing) error {
	if s.credential == nil && s.removeCredential == nil && s.host != nil {
		return nil // synthetic Host has no Keychain
	}
	if !p.RemoteRevoked || s.credential == nil || s.removeCredential == nil || !s.sameKeychain(p) {
		return ErrLocalRemoval
	}
	raw, err := s.credential(p.Credential)
	defer clear(raw)
	if !s.sameKeychain(p) {
		return ErrLocalRemoval
	}
	if errors.Is(err, errKeychainMissing) {
		// Key deletion succeeded but publishing the updated settings failed.
		return nil
	}
	var item credential
	if err != nil || ssh.Unmarshal(raw, &item) != nil || item.ID != p.ID || item.Scope != p.Scope ||
		base64.StdEncoding.EncodeToString(item.HostKey) != p.HostKey || s.removeCredential(p.Credential, raw) != nil {
		return ErrLocalRemoval
	}
	return nil
}
