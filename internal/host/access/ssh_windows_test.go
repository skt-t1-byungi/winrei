package access

import (
	"crypto/ed25519"
	"crypto/rand"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestSSHGrant(t *testing.T) {
	p := Policy{Dir: t.TempDir()}
	if err := p.Initialize(); err != nil {
		t.Fatal(err)
	}
	key := func() ssh.PublicKey {
		pub, _, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		k, err := ssh.NewPublicKey(pub)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	a, b := key(), key()
	enroll := func() Principal {
		e, err := p.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if err = e.Attempt(func() (string, string, error) { return "test", ssh.FingerprintSHA256(a), nil }); err != nil {
			t.Fatal(err)
		}
		who, err := e.Decide("sample", true)
		if err != nil {
			t.Fatal(err)
		}
		return who
	}
	deny := func(k ssh.PublicKey) {
		t.Helper()
		if who, err := p.SSHPrincipal(k); err != ErrDenied || who != (Principal{}) {
			t.Fatal("unapproved SSH key")
		}
	}
	// A grant without its exact credential is damaged, not absent.
	broken := func(k ssh.PublicKey) {
		t.Helper()
		if who, err := p.SSHPrincipal(k); err != ErrLedger || who != (Principal{}) {
			t.Fatal("damaged record reported as an answer", err)
		}
	}
	first := enroll()
	broken(a)
	if err := p.StoreCredential(first, b.Marshal()); err != nil {
		t.Fatal(err)
	}
	broken(a)
	deny(b)
	if err := p.RevokeEnrollment(first); err != nil {
		t.Fatal(err)
	}
	deny(a)
	who := enroll()
	broken(a)
	if err := p.StoreCredential(who, a.Marshal()); err != nil {
		t.Fatal(err)
	}
	deny(nil)
	deny(b)
	if _, _, err := p.Access(first); err != ErrDenied {
		t.Fatal("stale relationship")
	}
	if err := p.Pause(true); err != nil {
		t.Fatal(err)
	}
	paused, generation, err := p.Access(who)
	if err != nil || !paused || generation == "" {
		t.Fatal("pause missing")
	}
	if got, err := p.SSHPrincipal(a); err != nil || got != who {
		t.Fatal("paused status unavailable")
	}
	if p.Admit(who, func() error { return nil }) != ErrDenied {
		t.Fatal("allowed work during pause")
	}
	if err := p.Pause(false); err != nil {
		t.Fatal(err)
	}
	if paused, fence, err := p.Access(who); err != nil || paused || fence != generation {
		t.Fatal("lost pause generation")
	}
	if err := p.RevokeEnrollment(who); err != nil {
		t.Fatal(err)
	}
	deny(a)
}
