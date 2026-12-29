package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/host/setup"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
)

func TestInstallerAction(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		preview, dir, service bool
		queryErr              error
		command               string
		failure               error
	}{
		{"fresh", false, false, false, nil, "--machine-install", nil},
		{"installed or interrupted", false, true, true, nil, "--machine-update", nil},
		{"settings preview", true, false, false, nil, "", setup.ErrConflict},
		{"two copies", true, true, true, nil, "", setup.ErrConflict},
		{"unowned service", false, false, true, nil, "", service.ErrPreserved},
		{"unowned folder", false, true, false, nil, "", service.ErrPreserved},
		{"unknown service", false, false, false, os.ErrPermission, "", os.ErrPermission},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			preview := setup.Setup{Dir: root}
			dir := filepath.Join(root, "WinRei")
			if tc.preview {
				if err := os.WriteFile(preview.Executable(), nil, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if tc.dir {
				if err := os.Mkdir(dir, 0700); err != nil {
					t.Fatal(err)
				}
			}
			action, err := installerAction(preview, dir, func() (bool, error) { return tc.service, tc.queryErr })
			if action != tc.command || !errors.Is(err, tc.failure) {
				t.Fatalf("got %q, %v", action, err)
			}
			if f, _ := errors.AsType[*failure](classify(err)); err != nil && f.state != unchanged {
				t.Fatal("a refused start changes nothing", f)
			}
		})
	}
}

func TestInstallerPreservesPreviewReceipt(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "install.dat"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	action, err := installerAction(setup.Setup{Dir: root}, filepath.Join(root, "WinRei"), func() (bool, error) { return false, nil })
	if action != "" || !errors.Is(err, setup.ErrConflict) {
		t.Fatalf("got %q, %v", action, err)
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 1 || entries[0].Name() != "install.dat" {
		t.Fatalf("preview files changed: %v %v", entries, err)
	}
}
