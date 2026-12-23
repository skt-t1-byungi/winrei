//go:build unix

package devices

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
	"golang.org/x/crypto/ssh"
)

func enrollmentFixture(t *testing.T) (*Store, *fakeHost, map[string][]byte, verifiedPC) {
	t.Helper()
	s, h := testStore(t), host("pc")
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	peer := verifiedPC{id: h.ID, name: h.Alias, arch: "x64", user: rand.Text(), hostKey: key.Marshal()}
	h.HostKey = base64.StdEncoding.EncodeToString(peer.hostKey)
	h.facts.hostKey = h.HostKey
	s.host = h
	vault := map[string][]byte{}
	s.keychainID = func(ref string) (string, error) { return "original-" + ref, nil }
	s.addCredential = func(ref string, b []byte) error {
		if vault[ref] != nil {
			return ErrDenied
		}
		vault[ref] = bytes.Clone(b)
		return nil
	}
	s.credential = func(ref string) ([]byte, error) {
		if vault[ref] == nil {
			return nil, errKeychainMissing
		}
		return bytes.Clone(vault[ref]), nil
	}
	s.removeCredential = func(ref string, expected []byte) error {
		if !bytes.Equal(vault[ref], expected) {
			return ErrDenied
		}
		delete(vault, ref)
		return nil
	}
	s.exchange = func(context.Context, string, string, string, []byte, func(verifiedPC, string) error) (verifiedPC, error) {
		return peer, nil
	}
	return s, h, vault, peer
}

func TestApprovedKeyLifecycle(t *testing.T) {
	s, h, vault, pc := enrollmentFixture(t)
	id, err := s.MacID()
	if err != nil {
		t.Fatal(err)
	}
	var public []byte
	var shown string
	s.exchange = func(_ context.Context, addr, code, mac string, pub []byte, known func(verifiedPC, string) error) (verifiedPC, error) {
		if mac != id || code != "000017" || addr != h.Address || known(pc, "KMR-TWX") != nil || shown != macName(id)+" KMR-TWX" {
			t.Fatal("wrong local comparison")
		}
		public = bytes.Clone(pub)
		return pc, nil
	}
	proof := func(ctx context.Context, cfg sshwire.Config) error {
		if len(vault) != 0 || cfg.DeviceID != pc.id || cfg.Address != h.Address+":49732" || cfg.User != pc.user || !bytes.Equal(cfg.HostKey, pc.hostKey) || !bytes.Equal(cfg.Signer.PublicKey().Marshal(), public) {
			t.Fatal("wrong proof binding")
		}
		return nil
	}
	pair := func() (Device, error) {
		return s.register(t.Context(), id, h.Address, "000017", func(_ context.Context, name, check string, _ bool) error { shown = name + " " + check; return nil }, proof)
	}
	h.commandErr = ErrCommand
	d, err := pair()
	if err != ErrCommand || d.State == "ready" || len(vault) != 1 {
		t.Fatal("approval lost or false readiness", err)
	}
	h.commandErr = nil
	d, err = s.Check(t.Context(), pc.id)
	if err != nil || d.State != "ready" || h.writes != 1 || h.removes != 1 {
		t.Fatal("readiness", err)
	}
	cfg, err := s.SSHConfig(t.Context(), d.ID, d.Enrollment)
	if err != nil || !bytes.Equal(cfg.Signer.PublicKey().Marshal(), public) || cfg.User != pc.user {
		t.Fatal("different approved key", err)
	}
	settings, err := os.ReadFile(filepath.Join(s.dir, "devices.json"))
	if err != nil || bytes.Contains(settings, []byte(pc.user)) || bytes.Contains(settings, []byte("000017")) {
		t.Fatal("private data persisted")
	}
	for _, raw := range vault {
		var item credential
		if ssh.Unmarshal(raw, &item) != nil || len(item.Seed) != ed25519.SeedSize || bytes.Contains(settings, item.Seed) || bytes.Contains(settings, []byte(base64.StdEncoding.EncodeToString(item.Seed))) {
			t.Fatal("secret exposed")
		}
	}
	h.revokeErr = ErrOffline
	if !errors.Is(s.Revoke(t.Context(), d.ID), ErrPending) || len(vault) != 1 {
		t.Fatal("unconfirmed cleanup")
	}
	h.revokeErr = nil
	remove := s.removeCredential
	s.removeCredential = func(string, []byte) error { return ErrDenied }
	if s.Revoke(t.Context(), d.ID) != ErrLocalRemoval || len(vault) != 1 || h.revokes != 2 {
		t.Fatal("lost cleanup state")
	}
	if _, err := s.SSHConfig(t.Context(), d.ID, d.Enrollment); err != ErrPending {
		t.Fatal("reused revoked key")
	}
	s.removeCredential = remove
	h.connectErr = ErrOffline
	original := s.credential
	originalID := s.keychainID
	s.keychainID = func(string) (string, error) { return "other", nil }
	s.credential = func(string) ([]byte, error) { return nil, errKeychainMissing }
	if s.Revoke(t.Context(), d.ID) != ErrLocalRemoval || len(vault) != 1 || h.revokes != 2 {
		t.Fatal("lost reference after Keychain switch")
	}
	s.credential = original
	s.keychainID = originalID
	if s.Revoke(t.Context(), d.ID) != nil || len(vault) != 0 || h.revokes != 2 {
		t.Fatal("cleanup retried remote operation")
	}
	old := bytes.Clone(public)
	h.connectErr = nil
	fresh, err := pair()
	if err != nil || bytes.Equal(public, old) || fresh.Enrollment == d.Enrollment {
		t.Fatal("reused credential", err)
	}
	if _, err := s.check(t.Context(), fresh.ID, d.Enrollment); err != ErrIdentity {
		t.Fatal("old check reached replacement")
	}
}

func TestRegistrationFailureDoesNotPublish(t *testing.T) {
	for _, mode := range []string{"display", "cancel-display", "exchange", "pin", "cancel", "unproven", "after-proof", "create", "verify", "settings", "replaced"} {
		t.Run(mode, func(t *testing.T) {
			s, h, vault, pc := enrollmentFixture(t)
			id, err := s.MacID()
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var attempts, proofs, stores, removals int
			add := s.addCredential
			s.addCredential = func(ref string, b []byte) error {
				stores++
				if mode == "create" {
					return ErrDenied
				}
				if mode == "settings" {
					cancel()
				}
				return add(ref, b)
			}
			if mode == "verify" {
				s.credential = func(ref string) ([]byte, error) { vault[ref] = []byte("mismatch"); return bytes.Clone(vault[ref]), nil }
			}
			s.removeCredential = func(ref string, expected []byte) error { removals++; delete(vault, ref); return nil }
			s.exchange = func(_ context.Context, addr, code, mac string, pub []byte, known func(verifiedPC, string) error) (verifiedPC, error) {
				attempts++
				if err := known(pc, "KMR-TWX"); err != nil {
					return verifiedPC{}, err
				}
				switch mode {
				case "exchange":
					return verifiedPC{}, errors.New("private 000017")
				case "pin":
					pc.hostKey = pub
				case "cancel":
					cancel()
				case "replaced":
					if s.update(func(c *settings) error { c.MacID = rand.Text(); return nil }) != nil {
						t.Fatal("replace")
					}
				}
				return pc, nil
			}
			show := func(context.Context, string, string, bool) error {
				if mode == "cancel-display" {
					cancel()
				}
				if mode == "display" {
					return errors.New("private 000017")
				}
				return nil
			}
			proof := func(context.Context, sshwire.Config) error {
				proofs++
				if mode == "after-proof" {
					cancel()
				}
				if mode == "unproven" {
					return ErrIdentity
				}
				return nil
			}
			_, err = s.register(ctx, id, h.Address, "000017", show, proof)
			devices, listErr := s.List()
			if err == nil || strings.Contains(err.Error(), "000017") || listErr != nil || len(devices) != 0 || (mode != "verify" && len(vault) != 0) || h.commands != 0 || attempts > 1 || proofs > 1 {
				t.Fatal("published, replayed or disclosed")
			}
			if (proofs > 0 || stores > 0) && !errors.Is(err, ErrUntracked) {
				t.Fatal("no remediation")
			}
			switch mode {
			case "display", "cancel-display":
				if attempts != 1 || proofs != 0 {
					t.Fatal("continued after failed display")
				}
			case "exchange", "pin", "cancel":
				if proofs != 0 {
					t.Fatal("unverified peer dialed")
				}
			case "unproven", "after-proof":
				if stores != 0 {
					t.Fatal("stored without pinned authentication")
				}
			case "verify":
				if len(vault) != 1 || removals != 0 {
					t.Fatal("removed a replaced item")
				}
			case "create":
				if removals != 0 {
					t.Fatal("deleted existing item")
				}
			default:
				if removals != 1 {
					t.Fatal("missed rollback")
				}
			}
		})
	}
}

// Simulate failure after the item was deleted, before the settings rename.
// Recover against the original Keychain without another Windows request.
func TestRemovalRetryMissingItem(t *testing.T) {
	s, h, vault, _ := enrollmentFixture(t)
	id, err := s.MacID()
	if err != nil {
		t.Fatal(err)
	}
	d, err := s.register(t.Context(), id, h.Address, "000017", func(context.Context, string, string, bool) error { return nil }, func(context.Context, sshwire.Config) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	remove := s.removeCredential
	s.removeCredential = func(ref string, raw []byte) error {
		if err := remove(ref, raw); err != nil {
			t.Fatal(err)
		}
		return ErrLocalRemoval
	}
	if s.Revoke(t.Context(), d.ID) != ErrLocalRemoval || len(vault) != 0 || h.revokes != 1 {
		t.Fatal("lost confirmation")
	}
	h.connectErr = ErrOffline
	if err := s.Revoke(t.Context(), d.ID); err != nil || h.revokes != 1 {
		t.Fatal("failed to finish acknowledged cleanup", err)
	}
	if _, err := s.Resolve(d.ID, ""); err != ErrNotFound {
		t.Fatal("still pending")
	}
}

// Windows can remove this Mac first, or the reply to a revoke can be lost.
func TestRevokeAfterWindowsRemoval(t *testing.T) {
	for _, tc := range []struct {
		connect error
		gone    bool
	}{{errRefused, true}, {ErrDenied, false}, {ErrIdentity, false}, {ErrOffline, false}} {
		s, h, vault, _ := enrollmentFixture(t)
		id, err := s.MacID()
		if err != nil {
			t.Fatal(err)
		}
		d, err := s.register(t.Context(), id, h.Address, "000017", func(context.Context, string, string, bool) error { return nil }, func(context.Context, sshwire.Config) error { return nil })
		if err != nil {
			t.Fatal(err)
		}
		h.connectErr = tc.connect
		err = s.Revoke(t.Context(), d.ID)
		list := stored(t, s).Paired
		if h.revokes != 0 || (err == nil) != tc.gone || (len(list) == 0) != tc.gone || (len(vault) == 0) != tc.gone || !tc.gone && !errors.Is(err, ErrPending) {
			t.Fatal(tc.connect, err, list, len(vault))
		}
	}
}
