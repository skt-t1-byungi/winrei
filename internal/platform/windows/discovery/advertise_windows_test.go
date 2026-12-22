package discovery

import (
	"context"
	"errors"
	"io"
	"net/netip"
	"slices"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestNativeCandidateInventory(t *testing.T) {
	got, err := Candidates()
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range got {
		if !l.eligible() {
			t.Fatal("unusable adapter returned")
		}
	}
	t.Log("candidate count", len(got))
}

func TestCandidateSelection(t *testing.T) {
	adapter := windows.IpAdapterAddresses{Luid: 11, IfIndex: 2, Ipv6IfIndex: 3, IfType: windows.IF_TYPE_IEEE80211, OperStatus: windows.IfOperStatusUp}
	for _, sample := range []struct {
		addr  string
		index uint32
	}{
		{"192.168.8.3", 2}, {"169.254.1.3", 2}, {"fc00::3", 3}, {"fe80::7", 3},
		{"::1", 0}, {"127.0.0.1", 0}, {"192.0.2.1", 0}, {"2001:db8::1", 0}, {"::", 0}, {"0.0.0.0", 0},
		{"ff02::1", 0}, {"224.0.0.1", 0}, {"::ffff:192.168.8.3", 0},
	} {
		var raw syscall.RawSockaddrAny
		addr := netip.MustParseAddr(sample.addr)
		if addr.Is4() {
			*(*windows.RawSockaddrInet4)(unsafe.Pointer(&raw)) = windows.RawSockaddrInet4{Family: windows.AF_INET, Addr: addr.As4()}
		} else {
			*(*windows.RawSockaddrInet6)(unsafe.Pointer(&raw)) = windows.RawSockaddrInet6{Family: windows.AF_INET6, Addr: addr.As16()}
		}
		u := windows.IpAdapterUnicastAddress{DadState: windows.IpDadStatePreferred, Address: windows.SocketAddress{Sockaddr: &raw, SockaddrLength: int32(unsafe.Sizeof(raw))}}
		a := adapter
		a.FirstUnicastAddress = &u
		got := collect(&a, false)
		var want []Link
		if sample.index != 0 {
			want = []Link{{Index: sample.index, LUID: 11, Address: addr}}
		}
		if !slices.Equal(got, want) {
			t.Fatal(sample.addr, got)
		}
		for _, change := range []func(*windows.IpAdapterAddresses){
			func(a *windows.IpAdapterAddresses) { a.OperStatus = windows.IfOperStatusDown },
			func(a *windows.IpAdapterAddresses) { a.IfType = windows.IF_TYPE_TUNNEL },
			func(a *windows.IpAdapterAddresses) { a.Flags = 0x10 },
			func(a *windows.IpAdapterAddresses) { a.Luid = 0 },
			func(a *windows.IpAdapterAddresses) { a.FirstUnicastAddress.DadState = windows.IpDadStateDuplicate },
		} {
			b := a
			change(&b)
			if len(collect(&b, false)) != 0 {
				t.Fatal("ineligible link")
			}
		}
	}
}

type withdrawal func() error

func (f withdrawal) Close() error { return f() }

func TestAdvertisementWithdrawal(t *testing.T) {
	selected := Link{Index: 1, LUID: 2, Network: windows.GUID{Data1: 3}, Address: netip.MustParseAddr("10.0.2.3")}
	for _, change := range []string{"initial-denial", "cancel", "pause", "failed-read", "changed-address", "index-reuse", "roam", "partial-start", "withdrawal-error", "lost-during-start"} {
		t.Run(change, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			started, stopped, reads := 0, 0, 0
			fault := errors.New("injected")
			tick := make(chan time.Time, 1)
			tick <- time.Time{}
			read := func() ([]Link, error) {
				reads++
				current := selected
				if reads > 3 {
					t.Fatal("unexpected retry")
				}
				if reads == 2 && change == "lost-during-start" {
					return nil, nil
				}
				if reads == 3 {
					switch change {
					case "cancel", "withdrawal-error":
						cancel()
					case "failed-read":
						return nil, fault
					case "changed-address":
						current.Address = current.Address.Next()
					case "index-reuse":
						current.LUID++
					case "roam":
						current.Network.Data1++
					}
				}
				return []Link{current}, nil
			}
			allow := func(l Link) bool {
				return l == selected && change != "initial-denial" && (reads < 3 || change != "pause")
			}
			publish := func(ctx context.Context, l Link) (io.Closer, error) {
				if l != selected || ctx.Err() != nil {
					t.Fatal("wrong selection")
				}
				started++
				close := withdrawal(func() error {
					stopped++
					if change == "withdrawal-error" {
						return fault
					}
					return nil
				})
				if change == "partial-start" {
					return close, fault
				}
				return close, nil
			}
			err := announce(ctx, selected, allow, publish, read, tick)
			want := 1
			if change == "initial-denial" {
				want = 0
			}
			if started != want || stopped != want {
				t.Fatal(started, stopped)
			}
			switch change {
			case "cancel":
				if !errors.Is(err, context.Canceled) {
					t.Fatal(err)
				}
			case "withdrawal-error", "failed-read", "partial-start":
				if !errors.Is(err, fault) {
					t.Fatal(err)
				}
			default:
				if !errors.Is(err, ErrUnavailable) {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestCancelDuringPublication(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	target := Link{Index: 2, LUID: 4, Address: netip.MustParseAddr("10.0.0.2")}
	read := func() ([]Link, error) { return []Link{target}, nil }
	started, stopped := make(chan struct{}), make(chan struct{})
	publish := func(ctx context.Context, _ Link) (io.Closer, error) {
		close(started)
		<-ctx.Done()
		return withdrawal(func() error { close(stopped); return nil }), ctx.Err()
	}
	done := make(chan error, 1)
	go func() { done <- announce(ctx, target, func(Link) bool { return true }, publish, read, nil) }()
	select {
	case <-started:
	case err := <-done:
		t.Fatalf("unexpected early stop %v", err)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	select {
	case <-stopped:
	default:
		t.Fatal("publisher handle left active")
	}
}

func TestAnnouncementNeedsApprovedLink(t *testing.T) {
	never := func(context.Context, Link) (io.Closer, error) { t.Fatal("unexpected publication"); return nil, nil }
	l := Link{Index: 1, LUID: 1, Address: netip.MustParseAddr("192.168.0.2")}
	if !errors.Is(Announce(t.Context(), l, nil, never), ErrUnavailable) {
		t.Fatal("missing policy")
	}
	yes := func(Link) bool { return true }
	if !errors.Is(Announce(t.Context(), l, yes, nil), ErrUnavailable) {
		t.Fatal("missing publisher")
	}
	if !errors.Is(Announce(t.Context(), Link{}, yes, never), ErrUnavailable) {
		t.Fatal("missing selection")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if !errors.Is(Announce(ctx, l, yes, never), context.Canceled) {
		t.Fatal("cancel ignored")
	}
}
