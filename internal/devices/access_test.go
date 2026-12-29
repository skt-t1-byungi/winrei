//go:build unix

package devices

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type fakeHost struct {
	approval
	facts                                                                   status
	enrollErr, connectErr, commandErr, putErr, getErr, removeErr, revokeErr error
	corrupt                                                                 bool
	enrolls, commands, writes, removes, revokes, closes                     int
	temp                                                                    string
	data                                                                    []byte
	lastKey                                                                 string
}

func host(id string) *fakeHost {
	return &fakeHost{
		approval: approval{approved: true, expires: time.Now().Add(time.Minute),
			pairing: pairing{
				Device:     Device{ID: id, Alias: "PC " + id, OS: "Windows", Arch: "x64", Address: id + ".local"},
				Credential: "ref-" + id, HostKey: "key-" + id,
			}},
		facts: status{id, "key-" + id, id + ".local", "allowed", "locked", "disabled"},
	}
}

func (h *fakeHost) enroll(_ context.Context, macID, address, code string) (approval, error) {
	h.enrolls++
	if macID == "" || address != h.Address || code != "003456" {
		return approval{}, ErrDenied
	}
	return h.approval, h.enrollErr
}

func (h *fakeHost) connect(_ context.Context, p pairing) (session, error) {
	h.lastKey = p.Credential
	return h, h.connectErr
}
func (h *fakeHost) status(context.Context) (status, error) { return h.facts, nil }
func (h *fakeHost) command(context.Context) error          { h.commands++; return h.commandErr }
func (h *fakeHost) putTemp(_ context.Context, name string, data []byte) error {
	h.writes++
	h.temp, h.data = name, data
	if h.corrupt {
		h.data[0] ^= 1
	}
	return h.putErr
}
func (h *fakeHost) getTemp(_ context.Context, name string) ([]byte, error) {
	if name != h.temp {
		return nil, errors.New("wrong temp path")
	}
	return h.data, h.getErr
}
func (h *fakeHost) removeTemp(_ context.Context, name string) error {
	if name != h.temp {
		return errors.New("wrong temp path")
	}
	h.removes++
	return h.removeErr
}
func (h *fakeHost) revoke(context.Context) error { h.revokes++; return h.revokeErr }
func (h *fakeHost) close()                       { h.closes++ }

func testStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func enroll(t *testing.T, s *Store, h *fakeHost) Device {
	t.Helper()
	s.host = h
	d, err := s.Pair(t.Context(), h.Address, "003456", nil)
	if err != nil || d.State != "ready" {
		t.Fatalf("enroll failed: %v, %s", err, d.State)
	}
	return d.Device
}

func TestEnrollmentRejectsBeforeProbe(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*fakeHost)
		want   error
	}{
		{"approval", func(h *fakeHost) { h.approved = false }, ErrDenied},
		{"expired", func(h *fakeHost) { h.expires = time.Now().Add(-time.Hour) }, ErrExpired},
		{"no credential", func(h *fakeHost) { h.Credential = "" }, ErrDenied},
		{"no identity", func(h *fakeHost) { h.HostKey = "" }, ErrDenied},
		{"bounded rejection", func(h *fakeHost) { h.enrollErr = fmt.Errorf("%w: 003456", ErrDenied) }, ErrDenied},
		{"raw backend error", func(h *fakeHost) { h.enrollErr = errors.New("003456") }, ErrDenied},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, h := testStore(t), host("one")
			s.host = h
			tc.change(h)
			_, err := s.Pair(t.Context(), h.Address, "003456", nil)
			if err != tc.want || h.enrolls != 1 || h.commands != 0 {
				t.Fatal("expected single sanitized rejection")
			}
			list, err := s.List()
			if err != nil || len(list) != 0 {
				t.Fatal("unexpected approval")
			}
			assertPrivate(t, s)
		})
	}
}

func assertPrivate(t *testing.T, s *Store) {
	t.Helper()
	path := filepath.Join(s.dir, "devices.json")
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("unsafe settings permissions")
	}
	data, err := os.ReadFile(path)
	if err != nil || bytes.Contains(data, []byte("003456")) {
		t.Fatal("unexpected settings content")
	}
}

func TestNoProductionFallback(t *testing.T) {
	s := testStore(t)
	ctx := t.Context()
	for _, tc := range []struct {
		address, code string
		want          error
	}{
		{"pc", "012345", ErrProtocol}, {"192.0.2.1", "012345", ErrProtocol}, {"2001:db8::3", "012345", ErrProtocol},
		{"pc", "12345", ErrCode}, {"pc", " 123456", ErrCode}, {"pc", "１２３４５６", ErrCode},
		{"pc:22", "123456", ErrAddress}, {"pc\n", "123456", ErrAddress}, {"ssh://pc", "123456", ErrAddress},
		{"admin@pc", "123456", ErrAddress}, {"999.1.0.1", "123456", ErrAddress}, {"-oProxy", "123456", ErrAddress},
	} {
		if _, err := s.Pair(ctx, tc.address, tc.code, nil); err != tc.want {
			t.Errorf("unexpected validation error %v", err)
		}
	}
	d := enroll(t, s, host("one"))
	reopened, err := Open(s.dir)
	if err != nil {
		t.Fatal(err)
	}
	d, err = reopened.Check(ctx, d.ID)
	if err != ErrProtocol || d.State != "unknown" {
		t.Fatalf("cached readiness bypassed check: %v", err)
	}
}

func TestVerifiedProbeAndRecovery(t *testing.T) {
	s, h := testStore(t), host("one")
	d := enroll(t, s, h)
	assertPrivate(t, s)
	if since := time.Since(d.Checked); since < 0 || since > time.Minute {
		t.Fatal("missing time of the check", d.Checked)
	}
	s.answers = func(_ context.Context, address string) bool { return address == h.facts.address }
	if d.Desktop != "locked" || d.RDP != "disabled" || h.removes != 1 || h.commands != 1 || h.closes != 1 || h.lastKey != "ref-one" {
		t.Fatal("incomplete readiness evidence")
	}
	h.facts.address = "vpn.example"
	h.facts.hostKey = "different"
	if got, err := s.Check(t.Context(), d.ID); err != ErrIdentity || got.Address != d.Address || got.State != "identity-changed" || h.commands != 1 {
		t.Fatal("identity changed silently")
	}
	h.facts.hostKey = h.HostKey
	h.facts.id = "other"
	if _, err := s.Check(t.Context(), d.ID); err != ErrIdentity || h.commands != 1 {
		t.Fatal("stable ID changed silently")
	}
	h.facts.id = d.ID
	h.facts.access = "paused"
	h.facts.rdp = "ready"
	if got, err := s.Check(t.Context(), d.ID); err != ErrPaused || got.State != "paused" || got.RDP != "ready" || h.commands != 1 {
		t.Fatal("pause ignored or RDP affected")
	}
	h.facts.access = ""
	if _, err := s.Check(t.Context(), d.ID); err != ErrUnknown || h.commands != 1 {
		t.Fatal("unknown state authorized")
	}
	h.facts.access = "denied"
	if _, err := s.Check(t.Context(), d.ID); err != ErrDenied || h.commands != 1 {
		t.Fatal("denied state authorized")
	}
	h.facts.access = "allowed"
	if got, err := s.Check(t.Context(), d.ID); err != nil || got.Address != "vpn.example" || h.commands != 2 {
		t.Fatal("recovery failed")
	}
}

func TestProbeFailures(t *testing.T) {
	raw := errors.New("unsafe details")
	for _, tc := range []struct {
		name    string
		change  func(*fakeHost)
		want    error
		cleanup int
	}{
		{"command", func(h *fakeHost) { h.commandErr = raw }, ErrCommand, 0},
		{"partial write", func(h *fakeHost) { h.putErr = raw }, ErrTransfer, 1},
		{"corruption", func(h *fakeHost) { h.corrupt = true }, ErrTransfer, 1},
		{"interrupted read", func(h *fakeHost) { h.getErr = raw }, ErrTransfer, 1},
		{"paused during transfer", func(h *fakeHost) { h.getErr = ErrPaused }, ErrPaused, 1},
		{"cleanup", func(h *fakeHost) { h.removeErr = raw }, ErrCleanup, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, h := testStore(t), host("one")
			s.host = h
			tc.change(h)
			d, err := s.Pair(t.Context(), h.Address, "003456", nil)
			if !errors.Is(err, tc.want) || d.State == "ready" || d.ID != "one" || h.removes != tc.cleanup || h.commands != 1 || h.enrolls != 1 || h.closes != 1 {
				t.Fatalf("wrong probe result: %v", err)
			}
		})
	}
}

func TestAuthorizeChecksLiveAccessWithoutProbe(t *testing.T) {
	s, h := testStore(t), host("lab")
	d := enroll(t, s, h)
	commands, writes, removes := h.commands, h.writes, h.removes
	for access, want := range map[string]error{"allowed": nil, "paused": ErrPaused, "denied": ErrDenied, "unexpected": ErrUnknown} {
		h.facts.access = access
		if err := s.Authorize(t.Context(), d); err != want {
			t.Fatalf("%s: %v", access, err)
		}
	}
	h.facts.access = "allowed"
	h.facts.hostKey = "changed"
	if err := s.Authorize(t.Context(), d); err != ErrIdentity {
		t.Fatal(err)
	}
	h.facts.hostKey = h.HostKey
	d.Enrollment = "changed"
	if err := s.Authorize(t.Context(), d); err != ErrIdentity {
		t.Fatal(err)
	}
	if h.commands != commands || h.writes != writes || h.removes != removes {
		t.Fatal("authorization issued a probe")
	}
}

// The PC reports a setting. Only an answer to this Mac makes it ready.
func TestRemoteDesktop(t *testing.T) {
	s, h := testStore(t), host("one")
	enroll(t, s, h)
	h.facts.address = "vpn.example"
	for _, tc := range []struct {
		reported string
		answers  bool
		want     string
		live     string
	}{
		{"ready", true, "ready", "ready"},
		{"ready", false, "unavailable", "unavailable"},
		{"disabled", true, "disabled", "disabled"},
		{"unsupported", true, "unsupported", "unsupported"},
		{"unknown", true, "unknown", "unknown"},
		{"", true, "unknown", "unknown"},
	} {
		h.facts.rdp = tc.reported
		s.answers = func(_ context.Context, address string) bool {
			if address != "vpn.example" || tc.reported != "ready" {
				t.Error("tested", address, tc.reported)
			}
			return tc.answers
		}
		if d, err := s.Check(t.Context(), h.ID); err != nil || d.RDP != tc.want || d.State != "ready" {
			t.Fatal(tc, d, err)
		}
		s.answers = nil
		if d, err := s.Live(t.Context(), h.ID); err != nil || d.RDP != tc.live {
			t.Fatal("live", tc, d, err)
		}
	}
	// Canceling is no evidence of a closed port.
	ctx, stop := context.WithCancel(t.Context())
	h.facts.rdp = "ready"
	s.answers = func(context.Context, string) bool { stop(); return false }
	if d, _ := s.Check(ctx, h.ID); d.RDP != "unknown" {
		t.Fatal(d)
	}
}
