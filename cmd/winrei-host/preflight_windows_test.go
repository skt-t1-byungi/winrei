package main

import (
	"errors"
	"slices"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/host/setup"
)

func TestPairReportFailClosed(t *testing.T) {
	for _, tc := range []struct {
		counts setup.ProfileCounts
		err    error
		want   string
	}{
		{setup.ProfileCounts{}, nil, "unavailable"},
		{setup.ProfileCounts{Public: 1}, nil, "public"},
		{setup.ProfileCounts{Private: 2, Public: 1}, nil, "private-candidate"},
		{setup.ProfileCounts{Private: 1}, errors.New("private diagnostic"), "unknown"},
	} {
		r := preflight("x64", "administrator", true, "available", "present-unverified", tc.counts, tc.err)
		if r.Ready || r.Network != tc.want || r.Enrollment != "unsupported" || !slices.Contains(r.Blockers, "enrollment-review-pending") || slices.Contains(r.Blockers, "network-route-required") != (tc.want == "unavailable" || tc.want == "unknown") {
			t.Fatal("false readiness")
		}
	}
	r := preflight("x64", "administrator", false, "locked-or-secure", "absent", setup.ProfileCounts{}, nil)
	for _, want := range []string{"machine-setup-required", "interactive-desktop-required", "ordinary-login-required"} {
		if !slices.Contains(r.Blockers, want) {
			t.Fatal(want)
		}
	}
}
func TestHelperRejectsInvalidLaunch(t *testing.T) {
	for _, args := range [][]string{nil, {"--worker"}, {"--service-panel", "fake", "0"}, {"--worker", "fake", "-1"}, {"--other", "fake", "0"}} {
		if runHelper(args) == nil {
			t.Fatal("missing inherited broker")
		}
	}
}
