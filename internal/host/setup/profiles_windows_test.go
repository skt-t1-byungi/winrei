package setup

import (
	"net/netip"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/platform/windows/discovery"
	"golang.org/x/sys/windows"
)

func TestApprovedRoutes(t *testing.T) {
	link := discovery.Link{Index: 4, LUID: 5, Network: windows.GUID{Data1: 1}, Address: netip.MustParseAddr("192.168.1.2")}
	guid := func(n uint32) windows.GUID { return windows.GUID{Data1: n} }
	good := activeProfile{guid(2), guid(3), guid(4), 1, "Home"}
	original := Route{link, good}
	approved := original.Network()
	for _, mode := range []string{"ok", "renamed", "public", "domain", "missing", "zero", "ambiguous", "duplicate", "reused", "lookup", "profile", "reconnect", "network", "unknown", "connection-alias", "late-duplicate"} {
		t.Run(mode, func(t *testing.T) {
			before, after := []discovery.Link{link}, []discovery.Link{link}
			profiles := []activeProfile{good}
			id := good.adapter
			switch mode {
			case "renamed":
				profiles[0].name = "Office"
			case "public":
				profiles[0].category = 0
			case "domain":
				profiles[0].category = 2
			case "missing":
				profiles = nil
			case "zero":
				profiles[0].network = windows.GUID{}
			case "late-duplicate":
				after = append(after, link)
			case "connection-alias":
				other := good
				other.adapter = guid(8)
				profiles = append(profiles, other)
			case "ambiguous":
				profiles = append(profiles, good)
			case "duplicate":
				before = append(before, link)
			case "reused":
				after[0].LUID++
			case "lookup":
				id = windows.GUID{}
			case "profile":
				profiles[0].network = guid(5)
			case "reconnect":
				profiles[0].connection = guid(5)
			case "network":
				after[0].Network = guid(5)
			case "unknown":
				profiles[0].category = 3
			}
			routes := matchProfiles(before, after, profiles, func(discovery.Link) windows.GUID { return id })
			routes = labeled(routes)
			if (len(routes) == 1) != slices.Contains([]string{"ok", "renamed", "public", "profile", "reconnect"}, mode) {
				t.Fatal("unexpected policy decision")
			}
			// A label or network other than the approved one is refused, as is
			// an open route after a reconnect.
			_, err := approved.choose(routes)
			if (err == nil) != (mode == "ok" || mode == "renamed" || mode == "reconnect") {
				t.Fatal("approval covers the wrong network", err)
			}
			if slices.ContainsFunc(routes, func(r Route) bool { return r.Link == link && r.profile.same(good) }) != (mode == "ok" || mode == "renamed") {
				t.Fatal("stale route or missing profile")
			}
		})
	}
}

func TestApprovedNetwork(t *testing.T) {
	guid := func(n uint32) windows.GUID { return windows.GUID{Data1: n} }
	at := func(ip string, category uint32) Route {
		return Route{discovery.Link{Index: 4, LUID: 5, Network: guid(1), Address: netip.MustParseAddr(ip)}, activeProfile{guid(2), guid(3), guid(4), category, "Cafe"}}
	}
	public := at("192.168.1.2", 0).Network()
	if !public.Public() || public.Name != "Cafe" {
		t.Fatal("label lost")
	}
	if r, err := public.choose([]Route{at("fd10::1", 0), at("192.168.1.9", 0)}); err != nil || r.Link.Address.String() != "192.168.1.9" {
		t.Fatal("a new address on the approved network", err)
	}
	if _, err := public.choose([]Route{at("192.168.1.2", 0), at("192.168.1.9", 0)}); err == nil {
		t.Fatal("ambiguous address")
	}
	if _, err := (Network{}).choose([]Route{at("192.168.1.2", 0)}); err == nil {
		t.Fatal("empty approval")
	}
	subnet := netip.MustParsePrefix("192.168.1.2/24")
	for ip, ok := range map[string]bool{"192.168.1.3": true, "192.168.1.2": false, "192.168.2.3": false, "203.0.113.1": false, "::ffff:192.168.1.3": false} {
		if near(subnet, netip.MustParseAddr(ip)) != ok {
			t.Fatal(ip)
		}
	}
	if near(netip.MustParsePrefix("203.0.113.5/24"), netip.MustParseAddr("203.0.113.6")) {
		t.Fatal("public address")
	}
}

func TestPublicName(t *testing.T) {
	const device = "ABCDEFGHIJ"
	for _, tc := range []struct {
		category       uint32
		computer, want string
	}{
		{nlmPrivate, "DESKTOP-TEST01", "DESKTOP-TEST01"},
		{nlmPrivate, "a-computer-name-beyond-netbios", "a-computer-name-beyond-netbios"},
		{nlmPrivate, "", "Windows PC ABCD"},
		{nlmPrivate, "거실PC", "Windows PC ABCD"},
		{nlmPrivate, "pc.example", "Windows PC ABCD"},
		{nlmPrivate, strings.Repeat("a", 64), "Windows PC ABCD"},
		{nlmPublic, "DESKTOP-TEST01", "Windows PC ABCD"},
		{2, "DESKTOP-TEST01", "Windows PC ABCD"}, // a domain
	} {
		got := Network{Category: tc.category}.PublicName(tc.computer, device)
		if got != tc.want || !publicName.MatchString(got) {
			t.Error(tc, got)
		}
	}
}

func TestNativeProfiles(t *testing.T) {
	if os.Getenv("WINREI_TEST_PROFILES") != "1" {
		t.Skip("requires Network List Manager")
	}
	routes, err := Routes()
	if err != nil {
		t.Fatal(err)
	}
	counts, err := RouteCounts()
	if err != nil || counts.Private+counts.Public != len(routes) {
		t.Fatal("profile inventory changed", err)
	}
	t.Logf("private=%d public=%d", counts.Private, counts.Public)
	for _, r := range routes {
		if !r.Allowed(r.Link) {
			t.Fatal("profile changed")
		}
		if r.Network().Name == "" {
			t.Fatal("unnamed network")
		}
		changed := r.Link
		changed.LUID++
		if r.Allowed(changed) {
			t.Fatal("wrong link")
		}
	}
	current, err := CurrentRoute()
	if err != nil || !current.Allowed(current.Link) || current.Near(current.Link.Address) {
		t.Fatal("current network", err)
	}
}
