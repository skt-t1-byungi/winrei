//go:build unix

package devices

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

func TestSelection(t *testing.T) {
	s := testStore(t)
	project := t.TempDir()
	link := filepath.Join(t.TempDir(), "checkout")
	if err := os.Symlink(project, link); err != nil {
		t.Fatal(err)
	}
	expect := func(explicit, project, id string, want error) {
		t.Helper()
		d, err := s.Resolve(explicit, project)
		if d.ID != id || !errors.Is(err, want) {
			t.Fatalf("selection got %q %v, want %q %v", d.ID, err, id, want)
		}
	}
	expect("", "", "", ErrNoDevices)
	a, b := host("first"), host("second")
	enroll(t, s, a)
	expect("", project, a.ID, nil)
	enroll(t, s, b)
	expect("", project, a.ID, nil) // a second PC changes nothing
	if s.Map(project, b.ID) != nil {
		t.Fatal("remembering selection failed")
	}
	if s.SetDefault("missing") != ErrNotFound || s.Map(project, "missing") != ErrNotFound {
		t.Fatal("approved unknown device")
	}
	reopened, err := Open(s.dir)
	if err != nil {
		t.Fatal(err)
	}
	s = reopened
	if id, err := s.Default(); err != nil || id != a.ID {
		t.Fatal("default did not persist")
	}
	expect("", t.TempDir(), a.ID, nil)
	expect("", link, b.ID, nil)
	expect(strings.ToUpper(a.Alias), link, a.ID, nil)
	expect("missing", project, "", ErrNotFound)
	s.host = b
	b.connectErr = ErrOffline
	if d, err := s.Check(t.Context(), b.ID); err != ErrOffline || d.State != "offline" {
		t.Fatal("missing offline state")
	}
	expect("", project, b.ID, nil)
	if s.Map(link, "") != nil || s.SetDefault("") != nil {
		t.Fatal("clearing choices failed")
	}
	expect("", project, "", ErrNoDefault)
}

// A command without a PC says why and offers the ones that are connected.
func TestChoices(t *testing.T) {
	s, a, b, c := testStore(t), host("a"), host("b"), host("c")
	b.Alias, c.Alias = "same", "Same"
	project := t.TempDir()
	expect := func(explicit, project string, reason error, ids ...string) {
		t.Helper()
		d, err := s.Resolve(explicit, project)
		choice, ok := errors.AsType[Choice](err)
		var got []string
		for _, pc := range choice.PCs {
			got = append(got, pc.ID)
		}
		if d.ID != "" || !ok || !errors.Is(err, reason) || !slices.Equal(got, ids) {
			t.Fatal(d.ID, err, got)
		}
	}
	for _, h := range []*fakeHost{a, b, c} {
		enroll(t, s, h)
	}
	if id, err := s.Default(); err != nil || id != a.ID {
		t.Fatal("the first PC is not the default", id, err)
	}
	expect("same", project, ErrAmbiguous, "b", "c")
	expect("nobody", project, ErrNotFound, "a", "b", "c")
	if err := s.Map(project, a.ID); err != nil {
		t.Fatal(err)
	}
	s.host = a
	if err := s.Revoke(t.Context(), a.ID); err != nil {
		t.Fatal(err)
	}
	if id, err := s.Default(); err != nil || id != "" {
		t.Fatal("another PC became the default", id, err)
	}
	expect("", "", ErrNoDefault, "b", "c")
	expect("", project, ErrNotFound, "b", "c")
	s.host = b
	b.connectErr = ErrOffline
	if err := s.Revoke(t.Context(), b.ID); !errors.Is(err, ErrPending) {
		t.Fatal(err)
	}
	if d, err := s.Resolve("", ""); err != nil || d.ID != c.ID {
		t.Fatal("the only PC left is not used", d, err)
	}
	expect("", project, ErrNotFound, "c")
	// Commands went to c without a default, so they stay there.
	enroll(t, s, host("d"))
	if d, err := s.Resolve("", ""); err != nil || d.ID != c.ID {
		t.Fatal("a new PC took over", d, err)
	}
	c.connectErr, c.Credential = errRefused, "new key"
	s.host = c
	if pc, err := s.Pair(t.Context(), c.Address, "003456", nil); pc.ID != c.ID || pc.Kept {
		t.Fatal(pc, err)
	}
	if d, err := s.Resolve("", ""); err != nil || d.ID != c.ID {
		t.Fatal("lost the default by pairing it again", d, err)
	}
}

// Settings of an older version keep a default that is gone.
func TestStaleDefault(t *testing.T) {
	s := testStore(t)
	for _, id := range []string{"a", "b"} {
		enroll(t, s, host(id))
	}
	if err := s.update(func(c *settings) error { c.Default = "gone"; return nil }); err != nil {
		t.Fatal(err)
	}
	if id, err := s.Default(); err != nil || id != "" {
		t.Fatal(id, err)
	}
	if _, err := s.Resolve("", ""); !errors.Is(err, ErrNoDefault) {
		t.Fatal(err)
	}
	enroll(t, s, host("c"))
	if id, err := s.Default(); err != nil || id != "" {
		t.Fatal("guessed", id, err)
	}
}

func TestRevocationPendingAndStaleMappings(t *testing.T) {
	s, a, b := testStore(t), host("one"), host("two")
	a.Alias, b.Alias = "same", "same"
	enroll(t, s, a)
	enroll(t, s, b)
	if _, err := s.Resolve("same", ""); !errors.Is(err, ErrAmbiguous) {
		t.Fatal("duplicate aliases must not select a PC")
	}
	project := t.TempDir()
	if s.Map(project, b.ID) != nil {
		t.Fatal("map failed")
	}
	b.connectErr = ErrOffline
	if err := s.Revoke(t.Context(), b.ID); !errors.Is(err, ErrPending) || b.revokes != 0 {
		t.Fatal("offline revocation claimed success")
	}
	if _, err := s.Resolve("", project); !errors.Is(err, ErrNotFound) {
		t.Fatal("unpaired PC redirected")
	}
	if _, err := s.Resolve(b.ID, ""); !errors.Is(err, ErrNotFound) {
		t.Fatal("unpaired PC selected")
	}
	if list, err := s.List(); err != nil || len(list) != 1 || list[0].ID != a.ID {
		t.Fatal("unpaired PC still listed", list, err)
	}
	if s.SetDefault("") != nil {
		t.Fatal("clearing default failed")
	}
	if d, err := s.Resolve("", ""); err != nil || d.ID != a.ID {
		t.Fatal("pending revocation counted as eligible")
	}
	if _, err := s.Check(t.Context(), b.ID); err != ErrPending {
		t.Fatal("pending PC authorized")
	}
	b.connectErr = nil
	b.facts.hostKey = "other"
	if err := s.Revoke(t.Context(), b.ID); !errors.Is(err, ErrIdentity) || b.revokes != 0 {
		t.Fatal("unexpected remote removal")
	}
	b.facts.hostKey = b.HostKey
	b.revokeErr = ErrDenied
	if err := s.Revoke(t.Context(), b.ID); !errors.Is(err, ErrPending) {
		t.Fatal("failed remote removal dropped PC")
	}
	b.revokeErr = nil
	if err := s.Revoke(t.Context(), b.ID); err != nil || b.lastKey != b.Credential || b.revokes != 2 {
		t.Fatal("wrong credential revoked")
	}
	if _, err := s.Resolve("", project); !errors.Is(err, ErrNotFound) {
		t.Fatal("missing mapped PC redirected")
	}
	if d, err := s.Resolve("", ""); err != nil || d.ID != a.ID {
		t.Fatal("unrelated PC lost")
	}
}

func TestBindingUniqueness(t *testing.T) {
	for _, change := range []func(*fakeHost){
		func(h *fakeHost) { h.HostKey = "key-one" },
		func(h *fakeHost) { h.Credential = "ref-one" },
		func(h *fakeHost) { h.ID = "one" },
	} {
		s := testStore(t)
		enroll(t, s, host("one"))
		h := host("two")
		change(h)
		s.host = h
		if _, err := s.Pair(t.Context(), h.Address, "003456", nil); err != ErrIdentity || h.commands != 0 {
			t.Fatal("existing binding overwritten")
		}
	}
}

func TestConcurrentMacIDAndSettings(t *testing.T) {
	s := testStore(t)
	var wg sync.WaitGroup
	ids := make([]string, 8)
	for i := range ids {
		wg.Go(func() {
			other, err := Open(s.dir)
			if err == nil {
				ids[i], err = other.MacID()
			}
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	for _, id := range ids {
		if id == "" || id != ids[0] {
			t.Fatal("Mac ID unstable")
		}
	}
	if id, err := testStore(t).MacID(); err != nil || id == ids[0] {
		t.Fatal("Mac ID shared between installations")
	}
	one := enroll(t, s, host("one"))
	projects := make([]string, 8)
	for i := range projects {
		projects[i] = t.TempDir()
		wg.Go(func() {
			if err := s.Map(projects[i], one.ID); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	cfg, err := s.read()
	if err != nil || len(cfg.Projects) != len(projects) {
		t.Fatal("lost concurrent writes")
	}
}

func TestDamagedSettings(t *testing.T) {
	s := testStore(t)
	if err := os.WriteFile(filepath.Join(s.dir, "devices.json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.MacID(); err != errSettings {
		t.Fatal("damaged settings replaced")
	}
	if _, err := s.Resolve("", ""); err != errSettings {
		t.Fatal("damaged settings ignored")
	}
}

func TestExplicitSelectionCannotShadowAlias(t *testing.T) {
	s := testStore(t)
	a, b := host("one"), host("two")
	a.Alias = b.ID
	enroll(t, s, a)
	enroll(t, s, b)
	if _, err := s.Resolve("two", ""); !errors.Is(err, ErrAmbiguous) {
		t.Fatal("ID silently shadowed another PC alias")
	}
	if s.SetDefault(b.ID) != nil {
		t.Fatal("exact approved ID rejected")
	}
	if d, err := s.Resolve("", ""); err != nil || d.ID != b.ID {
		t.Fatal("saved choice did not match ID")
	}
}

func TestCaseAliasNeverChangesTarget(t *testing.T) {
	s := testStore(t)
	a, b := host("a"), host("b")
	enroll(t, s, a)
	enroll(t, s, b)
	dir := t.TempDir()
	lower, upper := filepath.Join(dir, "project"), filepath.Join(dir, "PROJECT")
	if e := os.Mkdir(lower, 0700); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(upper); e != nil {
		t.Skip("case-sensitive filesystem")
	}
	if s.SetDefault(b.ID) != nil || s.Map(lower, a.ID) != nil {
		t.Fatal("map failed")
	}
	d, err := s.Resolve("", upper)
	if err != nil || d.ID != a.ID {
		t.Fatal("case alias rerouted the project", err)
	}
}

func TestApprovalLifetime(t *testing.T) {
	s, h := testStore(t), host("one")
	d := enroll(t, s, h)
	again, e := s.Resolve(d.ID, "")
	if e != nil || d.Enrollment == "" || again.Enrollment != d.Enrollment {
		t.Fatal("missing or unstable enrollment")
	}
	if err := s.Revoke(t.Context(), h.ID); err != nil {
		t.Fatal(err)
	}
	if enroll(t, s, h).Enrollment == d.Enrollment {
		t.Fatal("reused previous enrollment")
	}
}
