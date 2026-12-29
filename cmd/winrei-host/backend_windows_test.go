package main

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/hostui"
	"github.com/skt-t1-byungi/winrei/internal/host/prereq"
	"github.com/skt-t1-byungi/winrei/internal/host/setup"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
)

func TestSetupState(t *testing.T) {
	c := &controls{setup: setup.Setup{Dir: filepath.Join(t.TempDir(), "host")}}
	d, err := c.Snapshot()
	if err != nil || d.Installed || d.Repairable || len(d.Macs) != 0 || d.Name == "" {
		t.Fatal(d, err)
	}
}

// Next to a code the window must never understate what a Mac can do.
func TestUnknownAccountGetsStrongerWarning(t *testing.T) {
	for identity, want := range map[string]bool{"standard": false, "administrator": true, "unknown": true, "": true} {
		if administrator(prereq.Report{Identity: identity}) != want {
			t.Error(identity)
		}
	}
}

// Only the panel can start without its window.
func TestHiddenPanelStart(t *testing.T) {
	for line, want := range map[string]service.Step{
		"--service-panel pipe 0":            service.StepBroker,
		"--service-panel --tray pipe 0":     service.StepBroker,
		"--worker pipe 0":                   service.StepBroker,
		"--worker --tray pipe 0":            0,
		"--service-panel --other pipe 0":    0,
		"--service-panel pipe 0 --tray":     0,
		"--service-panel --tray --tray p 0": 0,
	} {
		e, _ := errors.AsType[*service.StepError](runHelper(strings.Fields(line)))
		if e == nil && want != 0 || e != nil && e.Step != want {
			t.Error(line, e)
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
