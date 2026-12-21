package setup

import (
	"net/netip"
	"os"
	"slices"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/platform/windows/discovery"
	"golang.org/x/sys/windows"
)

func TestPrivateRoutes(t *testing.T) {
	link := discovery.Link{Index: 4, LUID: 5, Network: windows.GUID{Data1: 1}, Address: netip.MustParseAddr("192.168.1.2")}
	guid := func(n uint32) windows.GUID { return windows.GUID{Data1: n} }
	good := activeProfile{guid(2), guid(3), guid(4), 1}
	original := PrivateRoute{link, good}
	for _, mode := range []string{"ok", "public", "domain", "missing", "zero", "ambiguous", "duplicate", "reused", "lookup", "profile", "reconnect", "network", "unknown", "connection-alias", "late-duplicate"} {
		t.Run(mode, func(t *testing.T) {
			before, after := []discovery.Link{link}, []discovery.Link{link}
			profiles := []activeProfile{good}
			id := good.adapter
			switch mode {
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
			routes = onlyPrivate(routes)
			if (len(routes) == 1) != (mode == "ok" || mode == "profile" || mode == "reconnect") {
				t.Fatal("unexpected policy decision")
			}
			if slices.Contains(routes, original) != (mode == "ok") {
				t.Fatal("stale route or missing profile")
			}
		})
	}
}

func TestNativePrivateProfiles(t *testing.T) {
	if os.Getenv("WINREI_TEST_PROFILES") != "1" {
		t.Skip("requires Network List Manager")
	}
	routes, err := PrivateRoutes()
	if err != nil {
		t.Fatal(err)
	}
	counts, err := RouteCounts()
	if err != nil || counts.Private != len(routes) {
		t.Fatal("profile inventory changed", err)
	}
	t.Logf("private=%d public=%d", counts.Private, counts.Public)
	for _, r := range routes {
		if !r.Allowed(r.Link) {
			t.Fatal("profile changed")
		}
		changed := r.Link
		changed.LUID++
		if r.Allowed(changed) {
			t.Fatal("wrong link")
		}
	}
}
