package setup

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/discovery"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"golang.org/x/sys/windows"
)

func TestMachineFirewallPlan(t *testing.T) {
	for _, tc := range []struct {
		ip, peer string
		ok       bool
	}{
		{"192.168.1.2", "192.168.1.3", true},
		{"100.75.1.2", "100.75.1.3", true},
		{"fd10::1", "fd10::2", true},
		{"fd10::1", "fd10::2%3", false},
		{"fd10::1", "192.168.1.3", false},
		{"10.1.2.3", "10.1.2.3", false},
		{"10.1.2.3", "203.0.113.1", false},
		{"10.1.2.3", "0.0.0.0", false},
		{"10.1.2.3", "127.0.0.1", false},
		{"10.1.2.3", "::ffff:10.1.2.4", false},
		{"203.0.113.1", "10.1.2.4", false},
	} {
		l := discovery.Link{Index: 5, LUID: 6, Network: windows.GUID{Data1: 7}, Address: netip.MustParseAddr(tc.ip)}
		p := netip.MustParseAddr(tc.peer)
		rules, err := FirewallPlan(l, p)
		if (err == nil) != tc.ok {
			t.Fatal(tc, err)
		}
		if err == nil {
			for i, rule := range rules {
				if rule.Link != l || rule.Peer != p || rule.Service != "WinReiHost" || rule.Profile != "Private" || rule.Protocol != "TCP" || rule.LocalPort != uint16(49731+i) {
					t.Fatal("rule scope changed")
				}
			}
			l.Network = windows.GUID{}
			if _, err := FirewallPlan(l, p); err == nil {
				t.Fatal("missing network accepted")
			}
		}
	}
}

func TestMachineStage(t *testing.T) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	owner := user.User.Sid.String()
	identity := func() (*windows.SID, error) { return windows.CreateWellKnownSid(windows.WinLocalServiceSid) }
	const image = "WinReiHost.exe"
	digest := [32]byte{1}
	for _, mode := range []string{"normal", "deny", "cancel", "drift", "collision", "partial"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			root := filepath.Join(dir, "Machine")
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			staged, rollback := false, false
			fake := func(ctx context.Context, d [32]byte, record func(service.Installation) error) error {
				staged = true
				if mode == "collision" {
					if err := os.Mkdir(root, 0700); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(root, stageReceipt), []byte("mine"), 0600); err != nil {
						t.Fatal(err)
					}
				}
				if mode == "drift" {
					d[1]++
				}
				if err := record(service.Installation{Path: filepath.Join(dir, image), Digest: d}); err != nil {
					rollback = true
					return err
				}
				if mode == "partial" {
					return service.ErrPreserved
				}
				return nil
			}
			approve := func() bool {
				if mode == "cancel" {
					cancel()
				}
				return mode != "deny"
			}
			err := stageMachine(ctx, root, digest, approve, fake, identity, owner)
			if staged != (mode != "deny" && mode != "cancel") || rollback != (mode == "collision" || mode == "drift") || (err == nil) != (mode == "normal") {
				t.Fatal(staged, rollback, err)
			}
			if mode == "collision" {
				if data, _ := os.ReadFile(filepath.Join(root, stageReceipt)); string(data) != "mine" {
					t.Fatal("overwrote existing state")
				}
			}
			if mode == "normal" || mode == "partial" {
				if err := inspectReceipt(root, digest); err != nil {
					t.Fatal(err)
				}
				staged = false
				if e := stageMachine(ctx, root, digest, approve, fake, identity, owner); !errors.Is(e, service.ErrPreserved) || staged {
					t.Fatal("adopted existing stage", e)
				}
			}
		})
	}
}

func TestMachineLedger(t *testing.T) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	id := u.User.Sid
	digest := [32]byte{1}
	for _, mode := range []string{"ok", "changed", "extra", "link", "stream", "occupied", "crash"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			if err := writeReceipt(root, digest, "D:P(A;;FA;;;"+id.String()+")"); err != nil {
				t.Fatal(err)
			}
			p := filepath.Join(root, stageReceipt)
			dir := filepath.Join(root, "Ledger")
			switch mode {
			case "changed":
				digest[2]++
			case "extra":
				err = os.WriteFile(p, append(digest[:], 0), 0600)
			case "link":
				err = os.Link(p, filepath.Join(root, "other"))
			case "stream":
				err = os.WriteFile(p+":personal", []byte("mine"), 0600)
			case "occupied":
				err = os.Mkdir(dir, 0700)
			}
			if err != nil {
				t.Fatal(err)
			}
			called := 0
			provision := func(path string) error {
				called++
				s, e := (access.Policy{Dir: path}).Snapshot()
				if e != nil || !s.Paused || s.Device == "" || len(s.Macs) != 0 || path != dir {
					t.Fatal("unsafe new policy", e)
				}
				if mode == "crash" {
					return os.ErrInvalid
				}
				return nil
			}
			e := initLedger(root, digest, id, provision)
			if (e == nil) != (mode == "ok") || (called == 1) != (mode == "ok" || mode == "crash") {
				t.Fatal(called, e)
			}
			if e = initLedger(root, digest, id, provision); e == nil || called > 1 {
				t.Fatal("adopted stage or recreated key", e)
			}
		})
	}
}
