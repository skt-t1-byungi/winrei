package devices

import (
	"context"
	"errors"
	"net/netip"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"time"
)

var (
	ErrRDP          = errors.New("Remote Desktop not verified; check RDP support and settings on Windows")
	ErrLocalNetwork = errors.New("allow Local Network access in System Settings > Privacy & Security, or enter the PC address")
	errBrowse       = errors.New("Bonjour unavailable; enter the PC address manually")
	ErrDesktop      = errors.New("open Windows App manually and add the PC by address; install Windows App if missing")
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
// its own computer name, which WinRei does not disclose. Both are only hints.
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

// OpenDesktop hands off only the address. A successful launch provides no
// evidence of RDP connectivity or interactive sign-in.
func OpenDesktop(ctx context.Context, d Device) error {
	uri, err := desktopURI(d)
	if err != nil {
		return err
	}
	if runtime.GOOS != "darwin" || exec.CommandContext(ctx, "/usr/bin/open", "-a", "Windows App", uri).Run() != nil {
		return ErrDesktop
	}
	return nil
}

// https://learn.microsoft.com/windows-server/remote/remote-desktop-services/clients/remote-desktop-uri
func desktopURI(d Device) (string, error) {
	if d.State == "identity-changed" {
		return "", ErrIdentity
	}
	if d.State == "revocation-pending" {
		return "", ErrPending
	}
	if d.RDP != "ready" {
		return "", ErrRDP
	}
	if !validAddress(d.Address) {
		return "", ErrAddress
	}
	address := d.Address
	if ip, err := netip.ParseAddr(address); err == nil && ip.Is6() {
		address = "[" + address + "]"
	}
	return "rdp://full%20address=s:" + address, nil
}
