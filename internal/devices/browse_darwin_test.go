//go:build darwin && cgo

package devices

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"time"
)

// This optional native smoke test registers on the local-only interface.
// It does not contact a Host, open a port or advertise on the LAN.
func TestLocalBonjour(t *testing.T) {
	if os.Getenv("WINREI_TEST_BONJOUR") != "1" {
		t.Skip("set WINREI_TEST_BONJOUR=1 to exercise macOS DNS-SD")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/dns-sd", "-lo", "-P", "WinRei Test", "_winrei._tcp", "local.", "1234", "winrei-test.local.", "127.0.0.1", "os=Windows 11", "arch=x64")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); cmd.Wait() }()
	found, err := Browse(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range found {
		if c == (Candidate{"WinRei Test", "winrei-test.local", "Windows 11", "x64"}) {
			return
		}
	}
	t.Fatal("local synthetic DNS-SD entry not discovered")
}
