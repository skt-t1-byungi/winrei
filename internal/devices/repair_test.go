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

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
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
	if s.Map(project, old.ID) != nil {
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

// pairAt pairs like the app: first tell which stored PC may go, then the code.
func pairAt(t *testing.T, s *Store, address string) (Paired, error) {
	t.Helper()
	shown, err := s.Stored(address)
	if err != nil {
		t.Fatal(err)
	}
	return s.Pair(t.Context(), address, "003456", shown)
}

func TestReinstalledPCReplaces(t *testing.T) {
	s, net, old, fresh, project := repairFixture(t)
	if d, err := s.Check(t.Context(), old.ID); !errors.Is(err, ErrIdentity) || d.State != "identity-changed" {
		t.Fatal(d, err)
	}
	d, err := pairAt(t, s, old.Address)
	if err != nil || d.ID != fresh.ID || d.State != "ready" || !d.Replaced || d.Twice {
		t.Fatal("no repair", d, err)
	}
	if list, _ := s.List(); len(list) != 1 || list[0] != d.Device {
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

// Only the PC that the user saw before the code gives up its place.
func TestUnseenPCStays(t *testing.T) {
	s, net, old, fresh, project := repairFixture(t)
	third := host("third")
	third.Address = "third.local"
	net[third.Address] = third
	other, err := s.Pair(t.Context(), third.Address, "003456", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, shown := range []*Former{nil, {Device: other.Device}} {
		if _, err := s.Pair(t.Context(), old.Address, "003456", shown); err != nil {
			t.Fatal(err)
		}
		list, _ := s.List()
		if got, err := s.Resolve("", project); err != nil || got.ID != old.ID || len(list) != 3 {
			t.Fatal("replaced a PC that was not shown", got, err, list)
		}
		if err := s.Revoke(t.Context(), fresh.ID); err != nil {
			t.Fatal(err)
		}
	}
	if shown, err := s.Stored("https://pc"); shown != nil || err != ErrAddress {
		t.Fatal(shown, err)
	}
}

// A different CLI or the app may change the choices while pairing is in flight.
func TestReplacementRechecksChoicesAtSave(t *testing.T) {
	for _, change := range []string{"project", "default", "moved", "shared"} {
		t.Run(change, func(t *testing.T) {
			s, net, old, fresh, project := repairFixture(t)
			shown, err := s.Stored(old.Address)
			if err != nil || shown == nil {
				t.Fatal(shown, err)
			}
			cfg := stored(t, s)
			next, err := s.settle(t.Context(), fresh.pairing, shown)
			if err != nil {
				t.Fatal(err)
			}
			switch change {
			case "project":
				// Even the same number of mappings may refer to different projects.
				if err = s.Map(project, ""); err == nil {
					err = s.Map(t.TempDir(), old.ID)
				}
			case "default":
				err = s.SetDefault("")
			case "moved":
				net["moved.local"] = old
				old.Address = "moved.local"
				_, err = pairAt(t, s, old.Address)
			case "shared":
				other := host("other")
				other.Address, other.facts.address = old.Address, old.Address
				enroll(t, s, other)
				s.host = net
			}
			if err != nil {
				t.Fatal(err)
			}
			before := stored(t, s)
			if change == "default" {
				before.Default = old.ID // where commands went already
			}
			fresh.Scope = "fresh"
			got, err := s.remember(t.Context(), cfg.MacID, fresh.pairing, next, fresh.expires)
			if err != nil || got.Replaced || got.ID != fresh.ID {
				t.Fatal(got, err)
			}
			net["back.local"] = old
			s.Tidy(t.Context())
			after := stored(t, s)
			if after.Default != before.Default || !reflect.DeepEqual(after.Projects, before.Projects) ||
				len(after.Paired) != len(before.Paired)+1 || after.Paired[0].pending() || old.revokes != 0 {
				t.Fatal("changed an earlier pairing or its choices", after)
			}
		})
	}
}

func TestReusedAddressKeepsBoth(t *testing.T) {
	s, net, old, fresh, project := repairFixture(t)
	net["moved.local"] = old
	if d, err := pairAt(t, s, old.Address); err != nil || d.Replaced {
		t.Fatal(d, err)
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
	if _, err := s.Resolve("", ""); err != ErrNoDevices {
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
// vault. pair repeats that and reports which PC was shown before the code.
func pairFixture(t *testing.T) (s *Store, h *fakeHost, vault map[string][]byte, pc *verifiedPC, pair func() (Paired, *Former, error)) {
	s, h, vault, peer := enrollmentFixture(t)
	pc = &peer
	id, err := s.MacID()
	if err != nil {
		t.Fatal(err)
	}
	s.exchange = func(_ context.Context, _, _, _ string, _ []byte, known func(verifiedPC) error) (verifiedPC, error) {
		return *pc, known(*pc)
	}
	pair = func() (Paired, *Former, error) {
		shown, err := s.Stored(h.Address)
		if err != nil {
			t.Fatal(err)
		}
		d, err := s.register(t.Context(), id, h.Address, "000017", shown, func(context.Context, sshwire.Config) error { h.connectErr = nil; return nil })
		return d, shown, err
	}
	if _, shown, err := pair(); err != nil || shown != nil {
		t.Fatal(shown, err)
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
		want    error
		hidden  bool // unpaired before
		noKey   bool
		newKey  bool // paired again
		revokes int
		keys    int
		rows    int
	}{
		{name: "still accepted", before: refuse(nil), keys: 1, rows: 1},
		{name: "removed on the PC", before: refuse(errRefused), newKey: true, keys: 1, rows: 1},
		// Windows would keep both approvals, so no answer is no permission
		// to forget the first one.
		{name: "no answer", before: refuse(ErrOffline), want: ErrOffline, keys: 1, rows: 1},
		{name: "unclear answer", before: refuse(ErrDenied), want: ErrDenied, keys: 1, rows: 1},
		{name: "key of another build", before: refuse(ErrNoKey), newKey: true, keys: 2, rows: 1},
		{name: "unpaired while offline", before: unpair(nil), hidden: true, newKey: true, revokes: 1, keys: 1, rows: 1},
		{name: "unpaired, still no answer", before: unpair(ErrOffline), hidden: true, want: ErrOffline, keys: 1, rows: 1},
		{name: "installed again", before: reinstall, newKey: true, keys: 2, rows: 2},
		{name: "installed again, key of another build", noKey: true, newKey: true, keys: 2, rows: 2,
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
		{name: "damaged key", noKey: true, newKey: true, keys: 2, rows: 1,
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
		{name: "same key, other ID", before: func(_ *Store, _ *fakeHost, pc *verifiedPC) { pc.id = "other" }, want: ErrIdentity, keys: 1, rows: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, h, vault, pc, pair := pairFixture(t)
			project, _ := projectRoot(t.TempDir())
			if s.Map(project, h.ID) != nil {
				t.Fatal("choices")
			}
			known := stored(t, s).Paired[0].shown()
			s.learn(&known, "", &v1.Account{Name: "demo"})
			first := stored(t, s).Paired[0]
			tc.before(s, h, pc)
			was := stored(t, s)
			d, shown, err := pair()
			if !errors.Is(err, tc.want) {
				t.Fatal(err)
			}
			want := &Former{Device: first.shown(), Default: true, Projects: []string{project}, NoKey: tc.noKey}
			if tc.hidden {
				want = nil
			}
			if !reflect.DeepEqual(shown, want) {
				t.Fatal("shown", shown)
			}
			after := stored(t, s)
			if len(vault) != tc.keys || len(after.Paired) != tc.rows || h.revokes != tc.revokes {
				t.Fatal("left", len(vault), after.Paired, h.revokes)
			}
			for _, p := range after.Paired {
				if (p.Login.Name != "") != (p.Scope == first.Scope && !p.pending()) {
					t.Fatal("wrong account", p.Login, p.State)
				}
			}
			if tc.want != nil && !slices.Equal(after.Paired, was.Paired) {
				t.Fatal("a failed attempt changed a stored PC")
			}
			if d.Kept != (tc.want == nil && !tc.newKey) || d.Replaced != (tc.rows == 2) || d.Twice != (tc.rows == 1 && tc.keys == 2) {
				t.Fatal("told", d)
			}
			if tc.want == nil && (d.ID != pc.id || d.State != "ready" || (d.Enrollment != first.Scope) != tc.newKey) {
				t.Fatal("not connected", d)
			}
			if got, err := s.Resolve("", project); tc.want == nil && (err != nil || got.ID != pc.id) {
				t.Fatal("lost a choice", got, err)
			}
			// A key may go only after Windows gave it up.
			if gone := vault[first.Credential] == nil; gone != (tc.newKey && tc.keys == 1) {
				t.Fatal("first key gone", gone)
			}
		})
	}
}

// otherBuild makes the stored key unusable, as another build of WinRei does.
func otherBuild(s *Store, ref string) {
	read := s.credential
	s.credential = func(r string) ([]byte, error) {
		if r == ref {
			return nil, ErrDenied
		}
		return read(r)
	}
	net, add := s.host, s.addCredential
	s.host = nil // load the key as the real client does
	s.addCredential = func(r string, b []byte) error { s.host = net; return add(r, b) }
}

// Nothing before the code can tell that the PC which answers holds an older
// key, unless it is stored at that address.
func TestOlderKeyIsTold(t *testing.T) {
	for _, unpaired := range []bool{false, true} {
		s, h, vault, _, pair := pairFixture(t)
		first := stored(t, s).Paired[0]
		if unpaired {
			h.connectErr = ErrOffline
			_ = s.Revoke(t.Context(), h.ID)
			h.connectErr = nil
		} else {
			h.Address, h.facts.address = "192.0.2.9", "192.0.2.9"
		}
		otherBuild(s, first.Credential)
		d, shown, err := pair()
		if err != nil || shown != nil || !d.Twice || d.Replaced || vault[first.Credential] == nil || h.revokes != 0 {
			t.Fatal(unpaired, d, shown, err)
		}
	}
}

// Without a usable key nobody can tell a different PC from the stored one, so
// it does take the place. That has to be said before the code and after it.
func TestOtherPCWithoutKeyIsTold(t *testing.T) {
	s, a, _, pc, pair := pairFixture(t)
	first := stored(t, s).Paired[0]
	b := host("B")
	b.Address, b.facts.address = a.Address, a.Address
	reinstall(s, b, pc)
	net := lan{b.Address: b, "moved.local": a}
	s.host, s.nearby = net, net.candidates
	otherBuild(s, first.Credential)
	d, shown, err := pair()
	if err != nil || d.ID != b.ID || shown == nil || !shown.NoKey || !d.Replaced || a.revokes != 0 {
		t.Fatal(d, shown, err)
	}
}

// interrupted lets something happen during the first readiness check.
type interrupted struct {
	*fakeHost
	during func()
}

func (i interrupted) connect(context.Context, pairing) (session, error) { return i, nil }
func (i interrupted) command(ctx context.Context) error                 { i.during(); return ctx.Err() }

// The PC is stored by then, so the caller has to learn which one.
func TestUnfinishedCheckNamesThePC(t *testing.T) {
	for _, want := range []error{context.Canceled, ErrUnknown} {
		s, h, _, pc, _ := pairFixture(t)
		reinstall(s, h, pc)
		shown, err := s.Stored(h.Address)
		if err != nil {
			t.Fatal(err)
		}
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		s.nearby = nil
		s.host = interrupted{h, func() {
			if want == context.Canceled {
				stop()
			} else if err := s.update(func(c *settings) error { c.Paired[len(c.Paired)-1].Alias = "renamed"; return nil }); err != nil {
				t.Error(err)
			}
		}}
		id, _ := s.MacID()
		d, err := s.register(ctx, id, h.Address, "000017", shown, func(context.Context, sshwire.Config) error { return nil })
		if !errors.Is(err, want) || errors.Is(err, ErrUntracked) || d.ID != pc.id || d.Enrollment == "" || !d.Replaced {
			t.Fatal(want, d, err)
		}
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
	_, _, err := pair()
	if os.Chmod(dir, 0o700) != nil || !errors.Is(err, ErrUntracked) {
		t.Fatal(err)
	}
	if after := stored(t, s).Paired; len(after) != 1 || after[0] != first || len(vault) != 1 || vault[first.Credential] == nil {
		t.Fatal("lost the stored PC", after)
	}
}

// Two attempts at once can both be granted on the PC. The later one must not
// silently drop the other, whose approval stays active there.
func TestOverlappingPairings(t *testing.T) {
	s, h, _, pc, pair := pairFixture(t)
	if err := s.Revoke(t.Context(), h.ID); err != nil {
		t.Fatal(err)
	}
	inner := s.exchange
	s.exchange = func(ctx context.Context, a, b, c string, key []byte, known func(verifiedPC) error) (verifiedPC, error) {
		s.exchange = inner
		if err := known(*pc); err != nil {
			return *pc, err
		}
		_, _, err := pair()
		return *pc, err
	}
	if _, _, err := pair(); !errors.Is(err, ErrIdentity) || !errors.Is(err, ErrUntracked) {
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
		if shown, err := s.Stored(at); err != nil || shown == nil || shown.ID != "A" {
			t.Fatal(shown, err)
		}
		if d, err := pairAt(t, s, at); err != nil || d.ID != "B" {
			t.Fatal(d, err)
		}
		if shown, err := s.Stored(at); err != nil || shown != nil {
			t.Fatal("named one of two", shown, err)
		}
		fresh := host("C")
		fresh.Address = at
		net[at] = fresh
		if d, err := pairAt(t, s, at); err != nil || d.ID != "C" {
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
	_, _ = pairAt(t, s, a.Address)
	if list, _ := s.List(); len(list) != 2 || list[0].ID != "A" {
		t.Fatal(list)
	}
}

// The pinned PC answers at a new address but has removed this Mac.
func TestRefusalElsewhere(t *testing.T) {
	s, net, old, _, project := repairFixture(t)
	old.connectErr = errRefused
	net["moved.local"] = old
	if _, err := pairAt(t, s, old.Address); err != nil {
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
		if _, err := pairAt(t, s, old.Address); err != nil {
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
	if _, err := s.remember(t.Context(), macID, fresh, succession{repeats: target.Scope}, time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := s.finish(t.Context(), target); err != nil {
		t.Fatal(err)
	}
	if cfg := stored(t, s); len(cfg.Paired) != 1 || cfg.Paired[0].Scope != "fresh" {
		t.Fatal("a late removal reached a newer pairing", cfg.Paired)
	}
}
