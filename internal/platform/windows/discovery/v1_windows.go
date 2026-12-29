package discovery

import (
	"context"
	"debug/pe"
	"io"
	"net/netip"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/sys/windows"
)

type record struct {
	instance, target string
	port             uint16
	txt              [4]string // unused entries stay empty
}

func v1Record(display, host string, addr netip.Addr, ver *windows.OsVersionInfoEx, machine uint16) (record, error) {
	// Advertise only platforms represented in the v1 discovery contract.
	if ver == nil || ver.ProductType != 1 || ver.MajorVersion != 10 || ver.MinorVersion != 0 || ver.BuildNumber < 22000 {
		return record{}, ErrUnavailable
	}
	var arch string
	switch machine {
	case pe.IMAGE_FILE_MACHINE_AMD64:
		arch = "x64"
	case pe.IMAGE_FILE_MACHINE_ARM64:
		arch = "arm64"
	default:
		return record{}, ErrUnavailable
	}
	// Accept public labels only. Never derive them from an account, a
	// machine DNS suffix or a peer-supplied name. The caller decides where the
	// computer name is public. Reject ambiguous escapes.
	if len(display) < 1 || len(display) > 63 || !utf8.ValidString(display) || strings.TrimSpace(display) != display ||
		strings.ContainsAny(display, "./\\@") || strings.IndexFunc(display, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 ||
		len(host) < 1 || len(host) > 63 || host[0] == '-' || host[len(host)-1] == '-' {
		return record{}, ErrUnavailable
	}
	for _, ch := range host {
		if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '-') {
			return record{}, ErrUnavailable
		}
	}
	// Windows answers address queries only for its own computer name, which a
	// public network must not learn. Hint the address of the opened route.
	var ip4 string
	if addr.Is4() && (addr.IsPrivate() || addr.IsLinkLocalUnicast()) {
		ip4 = "ip4=" + addr.String()
	}
	return record{
		instance: display + "._winrei._tcp.local.", target: host + ".local.", port: enrollmentPort,
		txt: [4]string{"v=1", "os=Windows 11", "arch=" + arch, ip4},
	}, nil
}

// AnnounceV1 publishes a discovery hint for an already listening enrollment
// endpoint. Both labels must be fit for everyone on that link to see.
// Follow Announce's cancellation and policy rules. Only one registration
// may be active. Treat any unconfirmed withdrawal as requiring service exit.
func AnnounceV1(ctx context.Context, link Link, allowed func(Link) bool, display, host string) error {
	var process, machine uint16
	if err := windows.IsWow64Process2(windows.CurrentProcess(), &process, &machine); err != nil {
		return err
	}
	r, err := v1Record(display, host, link.Address, windows.RtlGetVersion(), machine)
	if err != nil {
		return err
	}
	return Announce(ctx, link, allowed, func(ctx context.Context, link Link) (io.Closer, error) {
		return register(ctx, link, r, nativeDNS{}, registrationTimeout)
	})
}
