//go:build unix

package devices

import (
	"context"
	"encoding/base64"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
)

// lan answers by address. Like the SSH client it checks the pinned key first.
type lan map[string]*fakeHost

func (l lan) enroll(ctx context.Context, macID, address, code string) (approval, error) {
	return l[address].enroll(ctx, macID, address, code)
}

func (l lan) connect(ctx context.Context, p pairing) (session, error) {
	h := l[p.Address]
	if h == nil {
		return nil, ErrOffline
	}
	if h.HostKey != p.HostKey {
		return nil, ErrIdentity
	}
	h.facts.address = p.Address
	return h.connect(ctx, p)
}

func (l lan) candidates(context.Context) ([]Candidate, error) {
	var found []Candidate
	for address := range l {
		found = append(found, Candidate{Name: "Windows PC", Address: address, OS: "Windows 11", Arch: "x64"})
	}
	return found, nil
}

// repairFixture is a Mac that uses one PC by default and for one project, and
// then finds another installation at the same address.
func repairFixture(t *testing.T) (s *Store, net lan, old, fresh *fakeHost, project string) {
	s, old, fresh, project = testStore(t), host("old"), host("new"), t.TempDir()
	enroll(t, s, old)
	if s.SetDefault(old.ID) != nil || s.Map(project, old.ID) != nil {
		t.Fatal("choices")
	}
	fresh.Address = old.Address
	net = lan{old.Address: fresh}
	s.host, s.nearby = net, net.candidates
	return
}

func stored(t *testing.T, s *Store) settings {
	t.Helper()
	cfg, err := s.read()
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestReinstalledPCReplaces(t *testing.T) {
	s, net, old, fresh, project := repairFixture(t)
	if d, err := s.Check(t.Context(), old.ID); !errors.Is(err, ErrIdentity) || d.State != "identity-changed" {
		t.Fatal(d, err)
	}
	d, err := s.Pair(t.Context(), old.Address, "003456", nil)
	if err != nil || d.ID != fresh.ID || d.State != "ready" {
		t.Fatal("no repair", d, err)
	}
	if list, _ := s.List(); len(list) != 1 || list[0] != d {
		t.Fatal("old installation still listed", list)
	}
	for _, where := range []string{"", project} {
		if got, err := s.Resolve("", where); err != nil || got.ID != fresh.ID {
			t.Fatal("lost a choice", got, err)
		}
	}
	// Nobody confirmed a removal, so the key must survive until that happens.
	s.Tidy(t.Context())
	if cfg := stored(t, s); len(cfg.Paired) != 2 || !cfg.Paired[0].pending() || cfg.Paired[0].RemoteRevoked || old.revokes != 0 || fresh.revokes != 0 {
		t.Fatal("claimed a removal", cfg.Paired)
	}
	net["back.local"] = old
	s.Tidy(t.Context())
	if cfg := stored(t, s); len(cfg.Paired) != 1 || cfg.Paired[0].ID != fresh.ID || old.revokes != 1 || fresh.revokes != 0 {
		t.Fatal("removal not finished", cfg.Paired, old.revokes)
	}
}

func TestReusedAddressKeepsBoth(t *testing.T) {
	s, net, old, fresh, project := repairFixture(t)
	net["moved.local"] = old
	if _, err := s.Pair(t.Context(), old.Address, "003456", nil); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.List(); len(list) != 2 || list[0].ID != old.ID || list[0].Address != "moved.local" {
		t.Fatal("dropped a healthy PC", list)
	}
	for _, where := range []string{"", project} {
		if got, err := s.Resolve("", where); err != nil || got.ID != old.ID {
			t.Fatal("redirected to another PC", got, err)
		}
	}
	for _, h := range []*fakeHost{old, fresh} {
		if d, err := s.Check(t.Context(), h.ID); err != nil || h.revokes != 0 {
			t.Fatal(d, err)
		}
	}
}

func TestOfflineRemovalFinishesLater(t *testing.T) {
	s, net, old, _, _ := repairFixture(t)
	delete(net, old.Address)
	if err := s.Revoke(t.Context(), old.ID); !errors.Is(err, ErrPending) {
		t.Fatal(err)
	}
	if list, _ := s.List(); len(list) != 0 {
		t.Fatal("still listed", list)
	}
	if _, err := s.Resolve("", ""); err != ErrNotFound {
		t.Fatal(err)
	}
	s.Tidy(t.Context())
	if len(stored(t, s).Paired) != 1 {
		t.Fatal("forgot an unconfirmed removal")
	}
	net[old.Address] = old
	s.Tidy(t.Context())
	if len(stored(t, s).Paired) != 0 || old.revokes != 1 {
		t.Fatal("not finished")
	}
	s.Tidy(t.Context())
	if old.revokes != 1 {
		t.Fatal("repeated a confirmed removal")
	}
}

// Every case starts from a PC that is stored with a real key in the vault and
// then pairs again through the exchange.
func TestPairAgain(t *testing.T) {
	for _, tc := range []struct {
		name     string
		before   func(*Store, *fakeHost, *verifiedPC)
		answer   error
		want     error
		asked    bool // the user compared letters
		replaces bool
		newKey   bool
		listed   int
	}{
		{name: "still accepted", before: func(*Store, *fakeHost, *verifiedPC) {}, listed: 1},
		{name: "removed on the PC", asked: true, newKey: true, listed: 1,
			before: func(_ *Store, h *fakeHost, _ *verifiedPC) { h.connectErr = errRefused }},
		{name: "unpaired while offline", asked: true, newKey: true, listed: 1,
			before: func(s *Store, h *fakeHost, _ *verifiedPC) {
				h.connectErr = ErrOffline
				_ = s.Revoke(context.Background(), h.ID)
				h.connectErr = nil
			}},
		{name: "installed again", asked: true, replaces: true, newKey: true, listed: 1, before: reinstall},
		{name: "installed again, declined", asked: true, replaces: true, answer: ErrCheck, want: ErrCheck, listed: 1, before: reinstall},
		{name: "same key, other ID", want: ErrIdentity, listed: 1,
			before: func(_ *Store, _ *fakeHost, pc *verifiedPC) { pc.id = "other" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, h, vault, pc := enrollmentFixture(t)
			id, err := s.MacID()
			if err != nil {
				t.Fatal(err)
			}
			s.exchange = func(_ context.Context, _, _, _ string, _ []byte, known func(verifiedPC, string) error) (verifiedPC, error) {
				return pc, known(pc, "KMR-TWX")
			}
			var asked, replaces bool
			var answer error
			pair := func() (Device, error) {
				return s.register(t.Context(), id, h.Address, "000017", func(_ context.Context, _, _ string, r bool) error {
					asked, replaces = true, r
					return answer
				}, func(context.Context, sshwire.Config) error { h.connectErr = nil; return nil })
			}
			first, err := pair()
			if err != nil {
				t.Fatal(err)
			}
			keys := func() (refs []string) {
				for ref := range vault {
					refs = append(refs, ref)
				}
				return
			}
			before := keys()
			tc.before(s, h, &pc)
			was := stored(t, s)
			asked, answer = false, tc.answer
			d, err := pair()
			if !errors.Is(err, tc.want) || asked != tc.asked || replaces != tc.replaces {
				t.Fatal(err, asked, replaces)
			}
			list, _ := s.List()
			if len(list) != tc.listed {
				t.Fatal(list)
			}
			after := stored(t, s)
			if !tc.newKey {
				if !slices.Equal(before, keys()) || tc.want != nil && !slices.Equal(after.Paired, was.Paired) || tc.want == nil && d.Enrollment != first.Enrollment {
					t.Fatal("a stored PC changed", after.Paired)
				}
				return
			}
			if d.ID != pc.id || d.State != "ready" || d.Enrollment == first.Enrollment {
				t.Fatal("not paired again", d)
			}
			// Only a replaced installation leaves a key, hidden and unconfirmed.
			hidden := len(after.Paired) - 1
			if (hidden == 1) != tc.replaces || len(vault) != 1+hidden || !tc.replaces && slices.Contains(keys(), before[0]) {
				t.Fatal("wrong keys left", after.Paired, len(vault))
			}
		})
	}
}

func reinstall(_ *Store, h *fakeHost, pc *verifiedPC) {
	pc.id, pc.hostKey = "fresh", slices.Clone(pc.hostKey)
	pc.hostKey[len(pc.hostKey)-1] ^= 1
	h.ID, h.HostKey = pc.id, base64.StdEncoding.EncodeToString(pc.hostKey)
	h.facts.id, h.facts.hostKey = h.ID, h.HostKey
	h.connectErr = nil
}

// Two WinRei processes can work on the same removal.
func TestConcurrentTidy(t *testing.T) {
	s, net, old, _, _ := repairFixture(t)
	delete(net, old.Address)
	_ = s.Revoke(t.Context(), old.ID)
	target := stored(t, s).Paired[0]
	net[old.Address] = old
	if s.finish(t.Context(), target) != nil || s.finish(t.Context(), target) != nil {
		t.Fatal("a finished removal failed")
	}
	fresh := pairing{Scope: "fresh", Device: Device{ID: target.ID, Address: target.Address}, HostKey: target.HostKey, Credential: "fresh"}
	fresh.Alias, fresh.OS, fresh.Arch = target.Alias, target.OS, target.Arch
	macID, _ := s.MacID()
	if err := s.remember(t.Context(), macID, fresh, "", time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := s.finish(t.Context(), target); err != nil {
		t.Fatal(err)
	}
	if cfg := stored(t, s); len(cfg.Paired) != 1 || cfg.Paired[0].Scope != "fresh" {
		t.Fatal("a late removal reached a newer pairing", cfg.Paired)
	}
}
