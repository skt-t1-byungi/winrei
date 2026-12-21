// Package discovery scopes Windows Host advertisements to a selected link.
// Discovery grants no access. Enrollment is owned by the transport.
package discovery

import (
	"context"
	"errors"
	"io"
	"net/netip"
	"slices"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Link is a transient local snapshot. An interface index alone can be reused.
// Never send the adapter or network identifiers in a discovery record.
type Link struct {
	Index   uint32
	LUID    uint64
	Network windows.GUID
	Address netip.Addr
}

func (l Link) eligible() bool {
	return l.Index != 0 && l.LUID != 0 && (l.Address.IsPrivate() || l.Address.IsLinkLocalUnicast())
}

// Candidates reads the local Windows adapter table once. A private IP
// does not imply a trusted network. The caller must also check policy.
func Candidates() ([]Link, error) { return inventory(false) }

func inventory(routes bool) ([]Link, error) {
	const flags = windows.GAA_FLAG_SKIP_ANYCAST | windows.GAA_FLAG_SKIP_MULTICAST | windows.GAA_FLAG_SKIP_DNS_SERVER | windows.GAA_FLAG_SKIP_FRIENDLY_NAME
	size := uint32(15000)
	for range 3 {
		buf := make([]byte, size)
		first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0]))
		err := windows.GetAdaptersAddresses(windows.AF_UNSPEC, flags, 0, first, &size)
		if err == windows.ERROR_BUFFER_OVERFLOW && size > uint32(len(buf)) && size <= 4<<20 {
			continue
		}
		if err == windows.ERROR_NO_DATA || err == nil && size == 0 {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return collect(first, routes), nil
	}
	return nil, ErrUnavailable
}

func candidates(first *windows.IpAdapterAddresses) []Link { return collect(first, false) }

func collect(first *windows.IpAdapterAddresses, routes bool) []Link {
	var links []Link
	const noMulticast = 0x10 // IP_ADAPTER_NO_MULTICAST
	for a := first; a != nil; a = a.Next {
		lan := a.IfType == windows.IF_TYPE_ETHERNET_CSMACD || a.IfType == windows.IF_TYPE_IEEE80211
		const virtual = 53 // IF_TYPE_PROP_VIRTUAL
		vpn := a.IfType == windows.IF_TYPE_PPP || a.IfType == windows.IF_TYPE_TUNNEL || a.IfType == virtual
		if a.OperStatus != windows.IfOperStatusUp || (!routes && (!lan || a.Flags&noMulticast != 0)) || (routes && !lan && !vpn) {
			continue
		}
		for u := a.FirstUnicastAddress; u != nil; u = u.Next {
			if u.DadState != windows.IpDadStatePreferred || u.Address.Sockaddr == nil {
				continue
			}
			ip, ok := netip.AddrFromSlice(u.Address.IP())
			if !ok || ip.Is4In6() {
				continue
			}
			index := a.IfIndex
			if ip.Is6() {
				index = a.Ipv6IfIndex
			}
			l := Link{Index: index, LUID: a.Luid, Network: a.NetworkGuid, Address: ip}
			if (!routes && l.eligible()) || (routes && l.routeEligible()) {
				links = append(links, l)
			}
		}
	}
	return links
}

var ErrUnavailable = errors.New("discovery link unavailable or not approved")

// Publish must advertise only on the given link, honor context cancellation
// during setup and return a handle that withdraws the record on Close.
type Publish func(context.Context, Link) (io.Closer, error)

// Announce holds one registration while the exact link and approval persist.
// The caller cancels on pause, profile change, listener loss or shutdown.
// allowed must check current network profile and Host policy, denying unknowns.
// A periodic check catches dropped notifications. No fallback or auto-retry.
func Announce(ctx context.Context, link Link, allowed func(Link) bool, publish Publish) error {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	return announce(ctx, link, allowed, publish, Candidates, tick.C)
}

func announce(ctx context.Context, link Link, allowed func(Link) bool, publish Publish, read func() ([]Link, error), ticks <-chan time.Time) (err error) {
	if !link.eligible() || allowed == nil || publish == nil {
		return ErrUnavailable
	}
	check := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		links, err := read()
		if err != nil {
			return err
		}
		if !slices.Contains(links, link) || !allowed(link) {
			return ErrUnavailable
		}
		return ctx.Err()
	}
	if err := check(); err != nil {
		return err
	}
	h, err := publish(ctx, link)
	if h != nil {
		defer func() { err = errors.Join(err, h.Close()) }()
	}
	if err != nil {
		return err
	}
	if h == nil {
		return ErrUnavailable
	}
	for {
		if err := check(); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticks:
		}
	}
}
