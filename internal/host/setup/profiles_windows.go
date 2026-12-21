package setup

import (
	"runtime"
	"slices"
	"syscall"
	"unsafe"

	"github.com/skt-t1-byungi/winrei/internal/platform/windows/discovery"
	"golang.org/x/sys/windows"
)

// PrivateRoute is local, transient policy evidence. Never log or transmit it.
// A current Private profile does not constitute consent to listen or enroll.
type PrivateRoute struct {
	Link    discovery.Link
	profile activeProfile
}

const nlmPrivate = 1

type activeProfile struct {
	adapter, network, connection windows.GUID
	category                     uint32
}

// Allowed refreshes all bindings, including the specific NLM connection.
// Callers must independently check user approval and remote peer scope.
func (r PrivateRoute) Allowed(link discovery.Link) bool {
	if link != r.Link || r.profile.category != nlmPrivate {
		return false
	}
	routes, err := PrivateRoutes()
	return err == nil && slices.Contains(routes, r)
}

// ProfileCounts includes only unambiguous, currently mapped candidate
// addresses. Unidentified adapters and domain profiles count toward neither.
type ProfileCounts struct{ Private, Public int }

func RouteCounts() (ProfileCounts, error) {
	routes, err := observedRoutes()
	var counts ProfileCounts
	for _, r := range routes {
		switch r.profile.category {
		case nlmPrivate:
			counts.Private++
		case 0:
			counts.Public++
		}
	}
	return counts, err
}

// PrivateRoutes reads the local adapter table and Network List Manager.
// Report only counts in diagnostics. No DNS, connectivity probe or socket.
func PrivateRoutes() ([]PrivateRoute, error) {
	routes, err := observedRoutes()
	return onlyPrivate(routes), err
}

func onlyPrivate(routes []PrivateRoute) []PrivateRoute {
	return slices.DeleteFunc(routes, func(r PrivateRoute) bool { return r.profile.category != nlmPrivate })
}

func observedRoutes() ([]PrivateRoute, error) {
	before, err := discovery.RouteCandidates()
	if err != nil {
		return nil, discovery.ErrUnavailable
	}
	profiles, err := activeProfiles()
	if err != nil {
		return nil, discovery.ErrUnavailable
	}
	after, err := discovery.RouteCandidates()
	if err != nil {
		return nil, discovery.ErrUnavailable
	}
	return matchProfiles(before, after, profiles, adapterID), nil
}

func adapterID(l discovery.Link) windows.GUID {
	row := windows.MibIfRow2{InterfaceLuid: l.LUID}
	if windows.GetIfEntry2Ex(windows.MibIfEntryNormalWithoutStatistics, &row) != nil ||
		row.InterfaceLuid != l.LUID || row.InterfaceIndex != l.Index || row.NetworkGuid != l.Network || row.OperStatus != windows.IfOperStatusUp {
		return windows.GUID{}
	}
	return row.InterfaceGuid
}

func matchProfiles(before, after []discovery.Link, profiles []activeProfile, lookup func(discovery.Link) windows.GUID) []PrivateRoute {
	var routes []PrivateRoute
	var zero windows.GUID
	for _, l := range before {
		if l.Index == 0 || l.LUID == 0 || l.Network == zero || !privateAddress(l.Address) {
			continue
		}
		unique := func(links []discovery.Link) bool {
			found := false
			for _, other := range links {
				if other.Address == l.Address {
					if found || other != l {
						return false
					}
					found = true
				}
			}
			return found
		}
		if !unique(before) || !unique(after) {
			continue
		}
		adapter := lookup(l)
		if adapter == zero {
			continue
		}
		var selected activeProfile
		count := 0
		for _, p := range profiles {
			if p.adapter == adapter {
				count++
				selected = p
			}
		}
		if count == 1 && selected.network != zero && selected.connection != zero && !slices.ContainsFunc(profiles, func(p activeProfile) bool {
			return p.adapter != adapter && p.connection == selected.connection
		}) {
			routes = append(routes, PrivateRoute{l, selected})
		}
	}
	return routes
}

// Windows SDK netlistmgr.h. All four interfaces inherit IDispatch (7
// methods). Keep the enumerator and every returned interface on this thread.
type nlm struct{ vt *[19]uintptr }

func (n *nlm) release() {
	syscall.SyscallN(n.vt[2], uintptr(unsafe.Pointer(n)))
}
func (n *nlm) read(slot int, out unsafe.Pointer) bool {
	hr, _, _ := syscall.SyscallN(n.vt[slot], uintptr(unsafe.Pointer(n)), uintptr(out))
	return uint32(hr) == 0
}

var coCreate = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")

func activeProfiles() ([]activeProfile, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// x/sys also reports S_FALSE for an existing compatible apartment.
	if err := windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED); err != nil && err != syscall.Errno(1) {
		return nil, discovery.ErrUnavailable
	}
	defer windows.CoUninitialize()
	managerID := windows.GUID{Data1: 0xdcb00c01, Data2: 0x570f, Data3: 0x4a9b, Data4: [8]byte{0x8d, 0x69, 0x19, 0x9f, 0xdb, 0xa5, 0x72, 0x3b}}
	iid := managerID
	iid.Data1 = 0xdcb00000
	var manager *nlm
	const local = windows.CLSCTX_INPROC_SERVER | windows.CLSCTX_LOCAL_SERVER | windows.CLSCTX_DISABLE_AAA
	hr, _, _ := coCreate.Call(uintptr(unsafe.Pointer(&managerID)), 0, local, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&manager)))
	if uint32(hr) != 0 || manager == nil {
		return nil, discovery.ErrUnavailable
	}
	defer manager.release()
	var connections *nlm
	// INetworkListManager.GetNetworkConnections
	if !manager.read(9, unsafe.Pointer(&connections)) || connections == nil {
		return nil, discovery.ErrUnavailable
	}
	defer connections.release()
	var result []activeProfile
	for range 1024 {
		var conn *nlm
		var fetched uint32
		// IEnumNetworkConnections.Next
		hr, _, _ = syscall.SyscallN(connections.vt[8], uintptr(unsafe.Pointer(connections)), 1, uintptr(unsafe.Pointer(&conn)), uintptr(unsafe.Pointer(&fetched)))
		if uint32(hr) == 1 && fetched == 0 && conn == nil {
			return result, nil
		}
		if uint32(hr) != 0 || fetched != 1 || conn == nil {
			return nil, discovery.ErrUnavailable
		}
		profile, active, err := conn.profile()
		conn.release()
		if err != nil {
			return nil, err
		}
		if active {
			result = append(result, profile)
		}
	}
	return nil, discovery.ErrUnavailable
}

func (c *nlm) profile() (activeProfile, bool, error) {
	var profile activeProfile
	// INetworkConnection.get_IsConnected, GetAdapterId, GetConnectionId,
	// GetNetwork. A VARIANT_BOOL represents true with all bits set.
	var connected int16
	if !c.read(9, unsafe.Pointer(&connected)) {
		return profile, false, discovery.ErrUnavailable
	}
	if connected == 0 {
		return profile, false, nil
	}
	var network *nlm
	if connected != -1 || !c.read(12, unsafe.Pointer(&profile.adapter)) || !c.read(11, unsafe.Pointer(&profile.connection)) ||
		!c.read(7, unsafe.Pointer(&network)) || network == nil {
		return profile, false, discovery.ErrUnavailable
	}
	defer network.release()
	// INetwork.get_IsConnected, GetNetworkId and GetCategory.
	if !network.read(16, unsafe.Pointer(&connected)) || connected != -1 ||
		!network.read(11, unsafe.Pointer(&profile.network)) || !network.read(18, unsafe.Pointer(&profile.category)) {
		return profile, false, discovery.ErrUnavailable
	}
	return profile, true, nil
}
