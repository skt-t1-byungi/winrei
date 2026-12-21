package access

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

func TestCredentialLifetime(t *testing.T) {
	p := Policy{t.TempDir()}
	if err := p.Initialize(); err != nil {
		t.Fatal(err)
	}
	enroll := func() Principal {
		e, err := p.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if e.Attempt(func() (string, string, error) { return "same", "sample-key", nil }) != nil {
			t.Fatal("attempt")
		}
		who, err := e.Decide("sample", true)
		if err != nil {
			t.Fatal(err)
		}
		return who
	}
	a := enroll()
	data := []byte("synthetic-test-handle-only")
	if p.StoreCredential(a, nil) == nil || p.StoreCredential(a, data) != nil || p.StoreCredential(a, data) == nil {
		t.Fatal("creation or replacement")
	}
	check := func(v []byte) bool { return bytes.Equal(v, data) }
	var held []byte
	if p.UseCredential(a, func(v []byte) bool { held = v; return check(v) }) != nil || !bytes.Equal(held, make([]byte, len(data))) {
		t.Fatal("scope or callback lifetime")
	}
	state, err := p.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	snap, _ := json.Marshal(state)
	encrypted, err := os.ReadFile(p.path())
	if err != nil || bytes.Contains(encrypted, data) || bytes.Contains(snap, []byte("Credentials")) {
		t.Fatal("disclosure")
	}
	if p.Pause(true) != nil || p.UseCredential(a, check) == nil || p.Pause(false) != nil || p.UseCredential(a, check) != nil {
		t.Fatal("pause")
	}
	if p.RevokeEnrollment(a) != nil {
		t.Fatal("revoke")
	}
	b := enroll()
	if p.UseCredential(a, check) == nil || p.UseCredential(b, check) == nil || p.StoreCredential(a, data) == nil {
		t.Fatal("stale access")
	}
	if p.record(false, func(r *policyRecord) error {
		if len(r.Credentials) != 0 {
			return ErrDenied
		}
		return nil
	}) != nil {
		t.Fatal("secret survived revocation")
	}
	if p.StoreCredential(b, data) != nil || p.RevokeEnrollment(a) == nil || p.UseCredential(b, check) != nil {
		t.Fatal("new enrollment")
	}
}
