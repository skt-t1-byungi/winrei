package setup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"golang.org/x/sys/windows"
)

func synthetic() Selection {
	return Selection{Account: "S-1-5-21-1-2-3-1001", Name: "Windows PC", Network: Network{windows.GUID{Data1: 2}, windows.GUID{Data1: 3}, nlmPublic, "Office \u2116 '1'"}}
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
			err := stageMachine(ctx, root, digest, synthetic(), approve, fake, identity, owner)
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
				if m, err := loadMachine(root); err != nil || m.Selection != synthetic() || m.Digest != digest || m.SID.String() != synthetic().Account {
					t.Fatal("stored selection", err)
				}
				staged = false
				if e := stageMachine(ctx, root, digest, synthetic(), approve, fake, identity, owner); !errors.Is(e, service.ErrPreserved) || staged {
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
			if err := writeRecord(root, stageReceipt, digest[:], "D:P(A;;FA;;;"+id.String()+")"); err != nil {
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
