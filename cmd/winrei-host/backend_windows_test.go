package main

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/hostui"
	"github.com/skt-t1-byungi/winrei/internal/host/prereq"
	"github.com/skt-t1-byungi/winrei/internal/host/setup"
)

func TestSetupDefersEnvironmentInspection(t *testing.T) {
	c := &controls{setup: setup.Setup{Dir: filepath.Join(t.TempDir(), "host")}, language: "ko"}
	before, err := c.Snapshot()
	if err != nil || before.Installed || before.Language != "ko" || before.PowerShell || before.Git || before.SSH || before.SFTP || before.Desktop || before.RDPEnabled || before.Arch != "" {
		t.Fatal("setup snapshot included diagnostics", before, err)
	}
	check, err := c.snapshot(true)
	if err != nil || check.Installed || check.Diagnostics == nil || check.Diagnostics.SSHService != check.SSHService || check.Arch == "" || check.PowerShell != (prereq.Binary("powershell") || prereq.Binary("pwsh")) || check.Git != prereq.Binary("git") {
		t.Fatal("explicit diagnostic failed", check, err)
	}
}

// Next to a code the window must never understate what a Mac can do.
func TestUnknownAccountGetsStrongerWarning(t *testing.T) {
	for identity, want := range map[string]bool{"standard": false, "administrator": true, "unknown": true, "": true} {
		if withReport(hostui.State{}, prereq.Report{Identity: identity}).Administrator != want {
			t.Error(identity)
		}
	}
}

// A Mac that paired again has the same names as its older entry. The newest
// comes first, and an entry without a date is the oldest.
func TestNewestGrantFirst(t *testing.T) {
	day := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	grant := func(id string, made time.Time) access.Grant {
		return access.Grant{Name: "Mac AAAA", Label: "Studio", Fingerprint: "f-" + id, Generation: "g-" + id, Made: made}
	}
	who := func(id string) access.Principal {
		return access.Principal{Device: "pc", Mac: id, Fingerprint: "f-" + id, Generation: "g-" + id}
	}
	state := access.State{Device: "pc", Macs: map[string]access.Grant{
		"a": grant("a", time.Time{}), "b": grant("b", day), "c": grant("c", day.Add(time.Hour)), "d": grant("d", time.Time{}),
	}}
	replaced := who("b")
	replaced.Generation = "earlier"
	state.Notices = []access.Notice{{Mac: replaced, Name: "Mac OLD", Made: day.Add(-time.Hour)}, {Mac: who("c"), Name: "Mac AAAA", Made: day.Add(time.Hour), Used: true}}
	d := withGrants(hostui.State{}, state)
	order := ""
	for _, m := range d.Macs {
		order += m.ID
		if m.Enrollment != who(m.ID) {
			t.Fatal("wrong grant", m.ID)
		}
	}
	if order != "cbad" {
		t.Fatal(order)
	}
	if len(d.Notices) != 2 || !d.Notices[0].Live || !d.Notices[0].Used || d.Notices[0].Mac.Label != "Studio" || d.Notices[0].Mac.Enrollment != who("c") {
		t.Fatal("newest notice")
	}
	// A later grant of the same Mac ID is another grant.
	if n := d.Notices[1]; n.Live || n.Used || n.Mac.Name != "Mac OLD" || n.Mac.Enrollment != replaced {
		t.Fatal("notice took over another grant")
	}
}
