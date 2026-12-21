package access

import (
	"os"
	"testing"
	"time"
)

func TestAdmission(t *testing.T) {
	p := Policy{t.TempDir()}
	op := func() error { return nil }
	if p.Admit(Principal{}, op) == nil {
		t.Fatal("missing policy admitted")
	}
	if err := p.Initialize(); err != nil {
		t.Fatal(err)
	}
	if p.Initialize() == nil {
		t.Fatal("overwrote policy")
	}
	enroll := func(id, key string, allow bool) (Principal, error) {
		e, err := p.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if err = e.Attempt(func() (string, string, error) { return id, key, nil }); err != nil {
			t.Fatal(err)
		}
		who, err := e.Decide(id, allow)
		if _, retry := e.Decide(id, true); retry == nil {
			t.Fatal("replay")
		}
		return who, err
	}
	if _, err := enroll("one", "key", false); err == nil {
		t.Fatal("denied")
	}
	a, err := enroll("one", "key", true)
	if err != nil {
		t.Fatal(err)
	}
	b, err := enroll("two", "other", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]string{{"one", "new"}, {"three", "key"}} {
		if _, err = enroll(pair[0], pair[1], true); err == nil {
			t.Fatal("replaced identity")
		}
	}
	bad := a
	bad.Fingerprint = b.Fingerprint
	if p.Admit(bad, op) == nil {
		t.Fatal("changed credential")
	}
	if p.Pause(true) != nil || (Policy{p.Dir}).Admit(a, op) == nil || p.Pause(false) != nil || p.Admit(a, op) != nil {
		t.Fatal("pause failed")
	}
	if p.Revoke(a.Mac) != nil || p.Admit(a, op) == nil || p.Admit(b, op) != nil {
		t.Fatal("revocation failed")
	}
	if _, err = enroll("one", "key", true); err != nil || p.Admit(a, op) == nil {
		t.Fatal("session revived")
	}
	if err = os.WriteFile(p.path(), []byte("{}"), 0600); err != nil || p.Admit(b, op) == nil {
		t.Fatal("unreadable policy admitted")
	}
}

func TestBoundedExchange(t *testing.T) {
	p := Policy{t.TempDir()}
	if err := p.Initialize(); err != nil {
		t.Fatal(err)
	}
	e, err := p.Begin()
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	fail := func() (string, string, error) { calls++; return "", "", ErrDenied }
	for range 10 {
		if e.Attempt(fail) == nil {
			t.Fatal("failed exchange accepted")
		}
	}
	if calls != 5 {
		t.Fatal("attempt limit")
	}
	e, err = p.Begin()
	if err != nil {
		t.Fatal(err)
	}
	e.expires = time.Now().Add(-time.Second)
	if e.Attempt(fail) == nil || calls != 5 {
		t.Fatal("expired")
	}
}

func TestRevokeExactEnrollment(t *testing.T) {
	p := Policy{Dir: t.TempDir()}
	if err := p.Initialize(); err != nil {
		t.Fatal(err)
	}
	enroll := func(id string) Principal {
		t.Helper()
		e, err := p.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if err = e.Attempt(func() (string, string, error) { return id, "key-" + id, nil }); err != nil {
			t.Fatal(err)
		}
		who, err := e.Decide(id, true)
		if err != nil {
			t.Fatal(err)
		}
		return who
	}
	a, b := enroll("mac-a"), enroll("mac-b")
	reopened := Policy{Dir: p.Dir}
	for _, bad := range []Principal{
		{},
		{"other", a.Mac, a.Fingerprint, a.Generation},
		{a.Device, b.Mac, a.Fingerprint, a.Generation},
		{a.Device, a.Mac, b.Fingerprint, a.Generation},
		{a.Device, a.Mac, a.Fingerprint, b.Generation},
	} {
		if err := reopened.RevokeEnrollment(bad); err != ErrDenied {
			t.Fatal("revoked unrelated grant")
		}
	}
	if p.Pause(true) != nil || reopened.RevokeEnrollment(a) != nil || p.Pause(false) != nil {
		t.Fatal("could not revoke while paused")
	}
	fresh := enroll("mac-a")
	if fresh.Generation == a.Generation {
		t.Fatal("generation reused")
	}
	if err := reopened.RevokeEnrollment(a); err != ErrDenied {
		t.Fatal("stale grant revoked new enrollment")
	}
	ok := func() error { return nil }
	if p.Admit(a, ok) != ErrDenied || p.Admit(fresh, ok) != nil || p.Admit(b, ok) != nil {
		t.Fatal("wrong grant survived")
	}
	results := make(chan error, 2)
	for range 2 {
		go func() { results <- reopened.RevokeEnrollment(fresh) }()
	}
	one, two := <-results, <-results
	if !(one == nil && two == ErrDenied || one == ErrDenied && two == nil) || p.Admit(fresh, ok) != ErrDenied || p.Admit(b, ok) != nil {
		t.Fatal("revocation race")
	}
}
