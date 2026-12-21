package main

import (
	"path/filepath"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/host/setup"
)

func TestSetupDefersEnvironmentInspection(t *testing.T) {
	c := &controls{setup: setup.Setup{Dir: filepath.Join(t.TempDir(), "host")}, language: "ko"}
	before, err := c.Snapshot()
	if err != nil || before.Installed || before.Language != "ko" || before.PowerShell || before.Git || before.SSH || before.SFTP || before.Desktop || before.RDPEnabled || before.Arch != "" {
		t.Fatal("setup snapshot included diagnostics", before, err)
	}
	check, err := c.snapshot(true)
	if err != nil || check.Installed || check.Arch == "" || check.PowerShell != (binary("powershell") || binary("pwsh")) || check.Git != binary("git") {
		t.Fatal("explicit diagnostic failed", check, err)
	}
}
