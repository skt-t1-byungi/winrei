package setup

import (
	"errors"
	"net"
	"net/netip"
	"runtime"
	"slices"
	"syscall"
	"time"
	"unsafe"

	"github.com/skt-t1-byungi/winrei/internal/platform/windows/discovery"
	"golang.org/x/sys/windows"
)

// Route is local, transient evidence of one connected network. Never log or
// transmit it. Being connected is not consent to listen or enroll.
type Route struct {
	Link    discovery.Link
	profile activeProfile
}

const (
	nlmPublic  = 0
	nlmPrivate = 1
)

// Network is what setup approves and stores: one network on one adapter,
// under the label Windows gave it then. Name is for display only.
type Network struct {
	Adapter, ID windows.GUID
	Category    uint32
	Name        string
}

// Network describes the route for approval.
func (r Route) Network() Network {
	return Network{r.profile.adapter, r.profile.network, r.profile.category, r.profile.name}
}

// Public reports the label Windows shows. It is never changed here.
func (n Network) Public() bool { return n.Category == nlmPublic }

func (n Network) valid() bool {
	return n.Adapter != (windows.GUID{}) && n.ID != (windows.GUID{}) && n.Category <= nlmPrivate
}

func (n Network) covers(r Route) bool {
	o := r.Network()
	return n.valid() && n.Adapter == o.Adapter && n.ID == o.ID && n.Category == o.Category
}

// Find returns the route on the approved network now. IPv4 comes first,
// because people may have to type it on the Mac. Several addresses of one
// kind are ambiguous.
func (n Network) Find() (Route, error) {
	routes, err := Routes()
	if err != nil {
		return Route{}, err
	}
	return n.choose(routes)
}

// Settle waits a little for an adapter that is just changing.
func (n Network) Settle() error { return settle(5*time.Second, 250*time.Millisecond, n.Find) }

func settle(limit, every time.Duration, find func() (Route, error)) error {
	for end := time.Now().Add(limit); ; time.Sleep(every) {
		if _, err := find(); err == nil || !time.Now().Add(every).Before(end) {
			return err
		}
	}
}

func (n Network) choose(routes []Route) (Route, error) {
	for _, v4 := range []bool{true, false} {
		var found []Route
		for _, r := range routes {
			if n.covers(r) && r.Link.Address.Is4() == v4 {
				found = append(found, r)
			}
		}
		if len(found) == 1 {
			return found[0], nil
		}
		if len(found) > 1 {
			break
		}
	}
	return Route{}, discovery.ErrRouteLost
}

// CurrentRoute is the network this PC would use to reach others now. The
// probe socket only asks for a local address. It sends nothing.
func CurrentRoute() (Route, error) {
	c, err := net.Dial("udp4", "192.0.2.1:9")
	if err != nil {
		return Route{}, discovery.ErrRouteLost
	}
	defer c.Close()
	ip := c.LocalAddr().(*net.UDPAddr).AddrPort().Addr().Unmap()
	routes, err := Routes()
	if err != nil {
		return Route{}, err
	}
	for _, r := range routes {
		if r.Link.Address == ip {
			return r.Network().choose(routes)
		}
	}
	return Route{}, discovery.ErrRouteLost
}

type activeProfile struct {
	adapter, network, connection windows.GUID
	category                     uint32
	name                         string
}

// The user may rename a network at any time.
func (p activeProfile) same(o activeProfile) bool {
	p.name, o.name = "", ""
	return p == o
}

// Allowed refreshes all bindings, including the specific NLM connection.
// Callers must independently check user approval and remote peer scope.
func (r Route) Allowed(link discovery.Link) bool {
	if link != r.Link {
		return false
	}
	routes, err := Routes()
	return err == nil && slices.ContainsFunc(routes, func(now Route) bool { return now.Link == r.Link && now.profile.same(r.profile) })
}

// Near reports whether ip is a private address inside this link's subnet.
func (r Route) Near(ip netip.Addr) bool {
	iface, err := net.InterfaceByIndex(int(r.Link.Index))
	if err != nil {
		return false
	}
	addrs, err := iface.Addrs()
	if err != nil {
		return false
	}
	for _, a := range addrs {
		if p, err := netip.ParsePrefix(a.String()); err == nil && p.Addr().WithZone("") == r.Link.Address {
			return near(p, ip)
		}
	}
	return false
}

func near(subnet netip.Prefix, ip netip.Addr) bool {
	return privateAddress(ip) && subnet.Bits() > 0 && subnet.Contains(ip) && ip != subnet.Addr()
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
		case nlmPublic:
			counts.Public++
		}
	}
	return counts, err
}

// Routes reads the local adapter table and Network List Manager. Report
// only counts in diagnostics. Domain and unknown categories are left out.
func Routes() ([]Route, error) {
	routes, err := observedRoutes()
	return labeled(routes), err
}

func labeled(routes []Route) []Route {
	return slices.DeleteFunc(routes, func(r Route) bool { return r.profile.category > nlmPrivate })
}

func observedRoutes() ([]Route, error) {
	before, err := discovery.RouteCandidates()
	if err != nil {
		return nil, discovery.ErrUnavailable
	}
	profiles, err := activeProfiles()
	if err != nil {
		return nil, err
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

func matchProfiles(before, after []discovery.Link, profiles []activeProfile, lookup func(discovery.Link) windows.GUID) []Route {
	var routes []Route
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
			routes = append(routes, Route{l, selected})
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

var freeString = windows.NewLazySystemDLL("oleaut32.dll").NewProc("SysFreeString")

func (n *nlm) text(slot int) string {
	var s *uint16
	if !n.read(slot, unsafe.Pointer(&s)) || s == nil {
		return ""
	}
	defer freeString.Call(uintptr(unsafe.Pointer(s)))
	return windows.UTF16PtrToString(s)
}

var coCreate = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")

func activeProfiles() ([]activeProfile, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// x/sys also reports S_FALSE for an existing compatible apartment.
	if err := windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED); err != nil && err != syscall.Errno(1) {
		return nil, errors.Join(discovery.ErrUnavailable, err)
	}
	defer windows.CoUninitialize()
	managerID := windows.GUID{Data1: 0xdcb00c01, Data2: 0x570f, Data3: 0x4a9b, Data4: [8]byte{0x8d, 0x69, 0x19, 0x9f, 0xdb, 0xa5, 0x72, 0x3b}}
	iid := managerID
	iid.Data1 = 0xdcb00000
	var manager *nlm
	const local = windows.CLSCTX_INPROC_SERVER | windows.CLSCTX_LOCAL_SERVER | windows.CLSCTX_DISABLE_AAA
	hr, _, _ := coCreate.Call(uintptr(unsafe.Pointer(&managerID)), 0, local, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&manager)))
	if uint32(hr) != 0 || manager == nil {
		return nil, errors.Join(discovery.ErrUnavailable, syscall.Errno(uint32(hr)))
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
	profile.name = network.text(7) // INetwork.GetName, display only
	return profile, true, nil
}
