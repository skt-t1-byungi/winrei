package devices

import (
	"cmp"
	"context"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"time"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
)

var (
	ErrScreen         = errors.New("the PC is locked or nobody uses it; unlock it and try again")
	ErrSettings       = errors.New("the PC did not open its settings; open Settings > Accounts > Sign-in options there")
	ErrRDP            = errors.New("Remote Desktop is not verified; check this PC again")
	ErrRDPOff         = errors.New("Remote Desktop is turned off on the PC; turn it on in its Windows settings")
	ErrRDPUnsupported = errors.New("this Windows edition does not support Remote Desktop")
	ErrRDPNoAnswer    = errors.New("Remote Desktop is turned on but does not answer from this Mac; check the firewall on the PC and the network")
	ErrLocalNetwork   = errors.New("allow Local Network access in System Settings > Privacy & Security, or enter the PC address")
	errBrowse         = errors.New("Bonjour unavailable; enter the PC address manually")
	ErrDesktop        = errors.New("Windows App did not open; install it from the App Store if it is missing")
)

// Candidate is untrusted, temporary display information. It cannot create
// a Device or set a stored route without successful enrollment.
type Candidate struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	OS      string `json:"os"`
	Arch    string `json:"arch"`
}

// announced prefers the TXT address. Windows answers address queries only for
// its own computer name, which WinRei does not announce on a public network.
// Both are only hints.
func announced(host, ip4 string) string {
	if ip, err := netip.ParseAddr(ip4); err == nil && ip.Is4() && ip.IsGlobalUnicast() {
		return ip.String()
	}
	return host
}

func Browse(ctx context.Context) ([]Candidate, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	found, err := browse(ctx)
	if err != nil {
		return nil, err
	}
	unique := make(map[string]bool)
	out := make([]Candidate, 0, len(found))
	for _, c := range found {
		c.Address = strings.ToLower(strings.TrimSuffix(c.Address, "."))
		if !validAddress(c.Address) || !label(c.Name) || unique[c.Address] {
			continue
		}
		if !label(c.OS) {
			c.OS = "unknown"
		}
		if !label(c.Arch) {
			c.Arch = "unknown"
		}
		unique[c.Address] = true
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b Candidate) int { return strings.Compare(a.Address, b.Address) })
	return out, nil
}

// answersRDP reports whether something listens where Remote Desktop would. It
// sends nothing, so it proves neither the service nor a possible sign-in.
func answersRDP(ctx context.Context, address string) bool {
	conn, err := (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "tcp", net.JoinHostPort(address, "3389"))
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

// OpenDesktop hands off only the address and the account, once Remote Desktop
// answers there. Signing in stays in Windows App. It puts both into d, because
// they may differ from what was shown before. Without a proven account, the one
// in d stays.
func (s *Store) OpenDesktop(ctx context.Context, d *Device) error {
	return openDesktop(ctx, d, answersRDP, s.prove, func(uri string) error {
		if runtime.GOOS != "darwin" {
			return errors.ErrUnsupported
		}
		return exec.CommandContext(ctx, "/usr/bin/open", "-a", "Windows App", uri).Run()
	})
}

// prove lets the account go only to a PC that answers as itself right now, and
// only as it is stored after that. Another machine may have the address by then.
// The address alone tells nothing.
func (s *Store) prove(ctx context.Context, d Device) (Device, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	d.Account = v1.Account{}
	now, err := s.live(ctx, d.ID, d.Enrollment)
	switch {
	case err == nil, errors.Is(err, ErrPaused):
		d.Address = cmp.Or(now.Address, d.Address)
		if now.RDP == "disabled" || now.RDP == "unsupported" {
			d.RDP = now.RDP
		}
		s.learn(&d, "", nil)
	case errors.Is(err, ErrIdentity), errors.Is(err, ErrPending):
		return d, err
	}
	return d, nil
}

func openDesktop(ctx context.Context, d *Device, answers func(context.Context, string) bool, prove func(context.Context, Device) (Device, error), open func(string) error) error {
	if _, err := desktopURI(*d); err != nil { // no need to ask
		return err
	}
	now, err := prove(ctx, *d)
	if err != nil {
		return err
	}
	uri, err := desktopURI(now)
	if err != nil {
		return err
	}
	d.Address, d.Account = now.Address, cmp.Or(now.Account, d.Account)
	if !answers(ctx, d.Address) {
		return cmp.Or(ctx.Err(), ErrRDPNoAnswer)
	}
	if open(uri) != nil {
		return cmp.Or(ctx.Err(), ErrDesktop)
	}
	return nil
}

// escape leaves nothing that could end a value. macOS open treats a colon here
// as a port separator, and a plus sign would stay one.
func escape(value string) string {
	return strings.ReplaceAll(url.QueryEscape(value), "+", "%20")
}

// https://learn.microsoft.com/windows-server/remote/remote-desktop-services/clients/remote-desktop-uri
func desktopURI(d Device) (string, error) {
	if d.State == "identity-changed" {
		return "", ErrIdentity
	}
	switch d.RDP {
	case "ready", "unavailable": // it may answer by now
	case "disabled":
		return "", ErrRDPOff
	case "unsupported":
		return "", ErrRDPUnsupported
	default:
		return "", ErrRDP
	}
	if !validAddress(d.Address) {
		return "", ErrAddress
	}
	address := d.Address
	if ip, err := netip.ParseAddr(address); err == nil && ip.Is6() {
		address = "[" + address + "]"
	}
	uri := "rdp://full%20address=" + escape("s:"+address)
	// Windows App may split the text only after decoding it, so a name with one
	// of these could add a property. The user types such a name.
	if v1.ValidName(d.Account.Name) && !strings.ContainsAny(d.Account.Name, "&%") {
		uri += "&username=" + escape("s:"+d.Account.Name)
	}
	return uri, nil
}
