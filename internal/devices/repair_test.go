//go:build unix

package devices

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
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

// pairFixture has one PC paired through the exchange, with a real key in the
// vault. pair repeats that and reports what the user was asked.
func pairFixture(t *testing.T) (s *Store, h *fakeHost, vault map[string][]byte, pc *verifiedPC, pair func(answer error) (Device, *Request, error)) {
	s, h, vault, peer := enrollmentFixture(t)
	pc = &peer
	id, err := s.MacID()
	if err != nil {
		t.Fatal(err)
	}
	s.exchange = func(_ context.Context, _, _, _ string, _ []byte, known func(verifiedPC, string) error) (verifiedPC, error) {
		return *pc, known(*pc, "KMR-TWX")
	}
	pair = func(answer error) (d Device, asked *Request, err error) {
		d, err = s.register(t.Context(), id, h.Address, "000017", func(_ context.Context, q Request) error {
			asked = &q
			return answer
		}, func(context.Context, sshwire.Config) error { h.connectErr = nil; return nil })
		return
	}
	if _, asked, err := pair(nil); err != nil || *asked != (Request{Name: macName(id), Check: "KMR-TWX"}) {
		t.Fatal(asked, err)
	}
	return
}

func TestPairAgain(t *testing.T) {
	refuse := func(err error) func(*Store, *fakeHost, *verifiedPC) {
		return func(_ *Store, h *fakeHost, _ *verifiedPC) { h.connectErr = err }
	}
	unpair := func(next error) func(*Store, *fakeHost, *verifiedPC) {
		return func(s *Store, h *fakeHost, _ *verifiedPC) {
			h.connectErr = ErrOffline
			_ = s.Revoke(context.Background(), h.ID)
			h.connectErr = next
		}
	}
	for _, tc := range []struct {
		name    string
		before  func(*Store, *fakeHost, *verifiedPC)
		answer  error
		want    error
		asked   *Request
		newKey  bool // paired again
		revokes int
		keys    int
		rows    int
	}{
		{name: "still accepted", before: refuse(nil), keys: 1, rows: 1},
		{name: "removed on the PC", before: refuse(errRefused), asked: &Request{}, newKey: true, keys: 1, rows: 1},
		// Windows would keep both approvals, so no answer is no permission
		// to forget the first one.
		{name: "no answer", before: refuse(ErrOffline), want: ErrOffline, keys: 1, rows: 1},
		{name: "unclear answer", before: refuse(ErrDenied), want: ErrDenied, keys: 1, rows: 1},
		{name: "key of another build", before: refuse(ErrNoKey), asked: &Request{Leftover: true}, newKey: true, keys: 2, rows: 1},
		{name: "unpaired while offline", before: unpair(nil), asked: &Request{}, newKey: true, revokes: 1, keys: 1, rows: 1},
		{name: "unpaired, still no answer", before: unpair(ErrOffline), want: ErrOffline, keys: 1, rows: 1},
		{name: "installed again", before: reinstall, asked: &Request{Replaces: &Former{}}, newKey: true, keys: 2, rows: 2},
		{name: "installed again, key of another build", asked: &Request{Replaces: &Former{}, Leftover: true}, newKey: true, keys: 2, rows: 2,
			before: func(s *Store, h *fakeHost, pc *verifiedPC) {
				reinstall(s, h, pc)
				read := s.credential
				s.nearby = func(context.Context) ([]Candidate, error) { panic("looked for a PC that it cannot recognize") }
				s.credential = func(ref string) ([]byte, error) {
					if ref == stored(t, s).Paired[0].Credential {
						return nil, ErrDenied
					}
					return read(ref)
				}
			}},
		{name: "damaged key", asked: &Request{Leftover: true}, newKey: true, keys: 2, rows: 1,
			before: func(s *Store, h *fakeHost, _ *verifiedPC) {
				p := stored(t, s).Paired[0]
				add := s.addCredential
				s.addCredential = func(ref string, b []byte) error { s.host = h; return add(ref, b) }
				read := s.credential
				s.credential = func(ref string) ([]byte, error) {
					if ref == p.Credential {
						return []byte("damaged"), nil
					}
					return read(ref)
				}
				s.host = nil // load the key as the real client does
			}},
		{name: "installed again, declined", before: reinstall, asked: &Request{Replaces: &Former{}}, answer: ErrCheck, want: ErrCheck, keys: 1, rows: 1},
		{name: "same key, other ID", before: func(_ *Store, _ *fakeHost, pc *verifiedPC) { pc.id = "other" }, want: ErrIdentity, keys: 1, rows: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, h, vault, pc, pair := pairFixture(t)
			project, _ := projectRoot(t.TempDir())
			if s.SetDefault(h.ID) != nil || s.Map(project, h.ID) != nil {
				t.Fatal("choices")
			}
			first := stored(t, s).Paired[0]
			tc.before(s, h, pc)
			was := stored(t, s)
			d, asked, err := pair(tc.answer)
			if !errors.Is(err, tc.want) || (asked == nil) != (tc.asked == nil) {
				t.Fatal(err, asked)
			}
			if asked != nil {
				tc.asked.Name, tc.asked.Check = asked.Name, "KMR-TWX"
				if tc.asked.Replaces != nil {
					tc.asked.Replaces = &Former{Device: first.Device, Default: true, Projects: []string{project}}
				}
				if !reflect.DeepEqual(asked, tc.asked) {
					t.Fatal("asked", *asked, asked.Replaces)
				}
			}
			after := stored(t, s)
			if len(vault) != tc.keys || len(after.Paired) != tc.rows || h.revokes != tc.revokes {
				t.Fatal("left", len(vault), after.Paired, h.revokes)
			}
			if tc.want != nil && !slices.Equal(after.Paired, was.Paired) {
				t.Fatal("a failed attempt changed a stored PC")
			}
			if tc.want == nil && (d.ID != pc.id || d.State != "ready" || (d.Enrollment != first.Scope) != tc.newKey) {
				t.Fatal("not connected", d)
			}
			// A key may go only after Windows gave it up.
			if gone := vault[first.Credential] == nil; gone != (tc.newKey && tc.keys == 1) {
				t.Fatal("first key gone", gone)
			}
		})
	}
}

// The new approval is safe in the settings before the finished key goes.
func TestPairAgainFailedSave(t *testing.T) {
	s, h, vault, _, pair := pairFixture(t)
	first := stored(t, s).Paired[0]
	h.connectErr = errRefused
	add, dir := s.addCredential, s.dir
	s.addCredential = func(ref string, b []byte) error {
		defer os.Chmod(dir, 0o500)
		return add(ref, b)
	}
	_, _, err := pair(nil)
	if os.Chmod(dir, 0o700) != nil || !errors.Is(err, ErrUntracked) {
		t.Fatal(err)
	}
	if after := stored(t, s).Paired; len(after) != 1 || after[0] != first || len(vault) != 1 || vault[first.Credential] == nil {
		t.Fatal("lost the stored PC", after)
	}
}

// Two attempts at once can both be approved on the PC. The later one must not
// silently drop the other, whose approval stays active there.
func TestOverlappingPairings(t *testing.T) {
	s, h, _, pc, pair := pairFixture(t)
	if err := s.Revoke(t.Context(), h.ID); err != nil {
		t.Fatal(err)
	}
	inner := s.exchange
	s.exchange = func(ctx context.Context, a, b, c string, key []byte, known func(verifiedPC, string) error) (verifiedPC, error) {
		s.exchange = inner
		if err := known(*pc, "KMR-TWX"); err != nil {
			return *pc, err
		}
		_, _, err := pair(nil)
		return *pc, err
	}
	if _, _, err := pair(nil); !errors.Is(err, ErrIdentity) || !errors.Is(err, ErrUntracked) {
		t.Fatal(err)
	}
	if cfg := stored(t, s); len(cfg.Paired) != 1 {
		t.Fatal(cfg.Paired)
	}
}

// B took over the address of A, which is only off, and is then installed
// again. Nobody can tell which of the two the new installation was.
func TestSharedAddressReplacesNobody(t *testing.T) {
	for _, order := range [][]string{{"A", "B"}, {"B", "A"}} {
		s, hosts := testStore(t), map[string]*fakeHost{"A": host("A"), "B": host("B")}
		for _, id := range order {
			enroll(t, s, hosts[id])
		}
		if err := s.SetDefault("A"); err != nil {
			t.Fatal(err)
		}
		at := hosts["A"].Address
		net := lan{at: hosts["B"]}
		s.host, s.nearby = net, net.candidates
		hosts["B"].Address = at
		if d, err := s.Pair(t.Context(), at, "003456", nil); err != nil || d.ID != "B" {
			t.Fatal(d, err)
		}
		fresh := host("C")
		fresh.Address = at
		net[at] = fresh
		if d, err := s.Pair(t.Context(), at, "003456", nil); err != nil || d.ID != "C" {
			t.Fatal(d, err)
		}
		if list, _ := s.List(); len(list) != 3 {
			t.Fatal("dropped a PC", order, list)
		}
		if d, err := s.Resolve("", ""); err != nil || d.ID != "A" {
			t.Fatal("moved the default", order, d, err)
		}
		net["back.local"] = hosts["A"]
		s.Tidy(t.Context())
		if hosts["A"].revokes+hosts["B"].revokes != 0 {
			t.Fatal("revoked a PC that the user kept")
		}
	}
}

// A PC that is stored already cannot be another one installed again.
func TestKnownPCReplacesNobody(t *testing.T) {
	s, a, b := testStore(t), host("A"), host("B")
	enroll(t, s, a)
	enroll(t, s, b)
	b.Address, b.connectErr, b.Credential = a.Address, errRefused, "new"
	net := lan{a.Address: b}
	s.host, s.nearby = net, net.candidates
	_, _ = s.Pair(t.Context(), a.Address, "003456", nil)
	if list, _ := s.List(); len(list) != 2 || list[0].ID != "A" {
		t.Fatal(list)
	}
}

// The pinned PC answers at a new address but has removed this Mac.
func TestRefusalElsewhere(t *testing.T) {
	s, net, old, _, project := repairFixture(t)
	old.connectErr = errRefused
	net["moved.local"] = old
	if _, err := s.Pair(t.Context(), old.Address, "003456", nil); err != nil {
		t.Fatal(err)
	}
	if d, err := s.Resolve("", project); err != nil || d.ID != old.ID || d.Address != "moved.local" {
		t.Fatal("replaced a PC that proved its pin", d, err)
	}
	if err := s.update(func(c *settings) error { c.Paired[0].Address = "OLD.local"; return nil }); err != nil {
		t.Fatal(err)
	}
	net["OLD.local"] = host("other")
	if err := s.Revoke(t.Context(), old.ID); err != nil || len(stored(t, s).Paired) != 1 {
		t.Fatal("ignored a confirmed removal", err)
	}
}

// silent adds addresses that accept a connection and never answer.
type silent struct{ lan }

func (l silent) connect(ctx context.Context, p pairing) (session, error) {
	if l.lan[p.Address] != nil {
		return l.lan.connect(ctx, p)
	}
	<-ctx.Done()
	return nil, ErrOffline
}

func TestSilentPCsHideNobody(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, net, old, _, _ := repairFixture(t)
		net["z-moved.local"] = old
		s.host = silent{net}
		s.nearby = func(ctx context.Context) ([]Candidate, error) {
			found, _ := net.candidates(ctx)
			for _, address := range []string{"a.local", "b.local", "c.local"} {
				found = append([]Candidate{{Name: "Windows PC", Address: address, Arch: "x64"}}, found...)
			}
			return found, nil
		}
		if _, err := s.Pair(t.Context(), old.Address, "003456", nil); err != nil {
			t.Fatal(err)
		}
		if list, _ := s.List(); len(list) != 2 {
			t.Fatal("dropped a healthy PC", list)
		}
	})
}

// This copy of WinRei can't read a key that another build stored.
func TestUnreadableKey(t *testing.T) {
	s, h, _, _, _ := pairFixture(t)
	s.host, s.credential = nil, func(string) ([]byte, error) { return nil, ErrDenied }
	if err := s.Revoke(t.Context(), h.ID); !errors.Is(err, ErrPending) || !errors.Is(err, ErrNoKey) {
		t.Fatal(err)
	}
	s.Tidy(t.Context())
	if cfg := stored(t, s); len(cfg.Paired) != 1 || cfg.Paired[0].RemoteRevoked {
		t.Fatal("claimed a removal", cfg.Paired)
	}
}

// One PC can announce several names. Only one connection is used.
func TestElsewhereClosesTheRest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, net, old, _, _ := repairFixture(t)
		p := stored(t, s).Paired[0]
		var open atomic.Int32
		s.host = counting{net, &open}
		for _, address := range []string{"one.local", "two.local", "three.local"} {
			h := *old
			net[address] = &h
		}
		address, conn, err := s.elsewhere(t.Context(), p)
		synctest.Wait()
		if err != nil || address == "" || open.Load() != 1 {
			t.Fatal(address, err, open.Load())
		}
		conn.close()
	})
}

type counting struct {
	lan
	open *atomic.Int32
}

type counted struct {
	session
	open *atomic.Int32
}

func (c counted) close() { c.open.Add(-1) }

func (l counting) connect(ctx context.Context, p pairing) (session, error) {
	conn, err := l.lan.connect(ctx, p)
	if err != nil {
		return nil, err
	}
	l.open.Add(1)
	return counted{conn, l.open}, nil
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
	if err := s.remember(t.Context(), macID, fresh, succession{repeats: target.Scope}, time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := s.finish(t.Context(), target); err != nil {
		t.Fatal(err)
	}
	if cfg := stored(t, s); len(cfg.Paired) != 1 || cfg.Paired[0].Scope != "fresh" {
		t.Fatal("a late removal reached a newer pairing", cfg.Paired)
	}
}
