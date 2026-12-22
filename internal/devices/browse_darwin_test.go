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
	register := func(name, port, version, target string, extra ...string) {
		cmd := exec.CommandContext(ctx, "/usr/bin/dns-sd", append([]string{"-lo", "-P", name, "_winrei._tcp", "local.", port, target + ".local.", "127.0.0.1", version, "os=Windows 11", "arch=x64"}, extra...)...)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { cancel(); cmd.Wait() })
	}
	register("WinRei Test", "49731", "v=1", "winrei-test")
	register("WinRei Wrong Port", "1234", "v=1", "winrei-test-wrong-port")
	register("WinRei Wrong Version", "49731", "v=2", "winrei-test-wrong-version")
	register("WinRei Address", "49731", "v=1", "winrei-test-address", "ip4=192.0.2.7")
	found, err := Browse(ctx)
	if err != nil {
		t.Fatal(err)
	}
	valid, address := false, false
	for _, c := range found {
		if c.Address == "winrei-test-wrong-port.local" || c.Address == "winrei-test-wrong-version.local" {
			t.Fatalf("incompatible announcement %v", c)
		}
		if c == (Candidate{"WinRei Test", "winrei-test.local", "Windows 11", "x64"}) {
			valid = true
		}
		if c == (Candidate{"WinRei Address", "192.0.2.7", "Windows 11", "x64"}) {
			address = true
		}
	}
	if !valid || !address {
		t.Fatal("local synthetic DNS-SD entry not discovered")
	}
}
