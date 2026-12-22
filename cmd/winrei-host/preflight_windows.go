package main

import (
	"encoding/json"
	"github.com/skt-t1-byungi/winrei/internal/host/prereq"
	"github.com/skt-t1-byungi/winrei/internal/host/setup"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/desktop"
	"golang.org/x/sys/windows"
	"io"
)

// Deliberately omit account names, interface IDs, hostnames, addresses,
// pairing prompts, keys and filesystem paths. A matching service name is
// an installation conflict until ownership is independently established.
type pairReport struct {
	Scope, Arch, Identity, Desktop, Network, Service, Enrollment string
	Ready                                                        bool
	Blockers                                                     []string
}

func servicePresence() string {
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return "unknown"
	}
	defer windows.CloseServiceHandle(m)
	h, err := windows.OpenService(m, windows.StringToUTF16Ptr("WinReiHost"), windows.SERVICE_QUERY_STATUS)
	if err == windows.ERROR_SERVICE_DOES_NOT_EXIST {
		return "absent"
	}
	if err != nil {
		return "unknown"
	}
	windows.CloseServiceHandle(h)
	return "present-unverified"
}

func checkPair(w io.Writer) error {
	r := prereq.Inspect()
	counts, err := setup.RouteCounts()
	return json.NewEncoder(w).Encode(preflight(r.Arch, r.Identity, prereq.Ordinary(windows.GetCurrentProcessToken()), desktop.Status(), servicePresence(), counts, err))
}

func preflight(arch, identity string, ordinary bool, desk, service string, counts setup.ProfileCounts, err error) pairReport {
	out := pairReport{Scope: "local-only", Arch: arch, Identity: identity, Desktop: desk, Service: service, Network: "unavailable", Enrollment: "unsupported"}
	add := func(reason string) { out.Blockers = append(out.Blockers, reason) }
	if arch != "x64" && arch != "arm64" {
		add("unsupported-architecture")
	}
	if !ordinary || identity != "standard" && identity != "administrator" {
		add("ordinary-login-required")
	}
	if desk != "available" {
		add("interactive-desktop-required")
	}
	switch {
	case err != nil:
		out.Network = "unknown"
	case counts.Private > 0:
		out.Network = "private-candidate"
	case counts.Public > 0:
		out.Network = "public"
	}
	// Setup may approve either label, but only for the exact network.
	if out.Network != "private-candidate" && out.Network != "public" {
		add("network-route-required")
	}
	if service == "absent" {
		add("machine-setup-required")
	} else {
		add("service-ownership-unverified")
	}
	add("account-and-route-approval-required")
	add("enrollment-review-pending")
	return out
}
