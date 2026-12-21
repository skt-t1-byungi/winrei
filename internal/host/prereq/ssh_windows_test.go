package prereq

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc/mgr"
)

func TestSSHReview(t *testing.T) {
	// Only the system service metadata and binary presence. No user paths.
	state, review := inspectSSH()
	if state == "" || review.Account == "" || review.Startup == "" || review.Image == "" {
		t.Fatal("missing redacted service state")
	}
	t.Logf("service=%s review=%+v", state, review)
}

func TestSSHServicePlans(t *testing.T) {
	const sys = "C:\\Windows\\System32"
	inbox := filepath.Join(sys, "OpenSSH", "sshd.exe")
	for _, tc := range []struct {
		name, cmd, acct       string
		startup               uint32
		image, account, start string
	}{
		{"default", inbox, "LocalSystem", windows.SERVICE_AUTO_START, "system-path", "local-system", "automatic"},
		{"quoted", "\"" + strings.ToUpper(inbox) + "\"", "LocalSystem", windows.SERVICE_DEMAND_START, "system-path", "local-system", "manual"},
		{"custom config", inbox + " -f private-fixture.conf", "LocalSystem", windows.SERVICE_DISABLED, "custom", "local-system", "disabled"},
		{"other program", "C:\\private-fixture\\sshd.exe", "private-fixture", windows.SERVICE_AUTO_START, "custom", "custom", "automatic"},
		{"other account", inbox, "private-fixture", 0, "system-path", "custom", "unknown"},
		{"bare name", "sshd.exe", "", 0, "custom", "unknown", "unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := Report{Arch: "x64", SSH: true, SFTP: true, SSHService: "running", Identity: "standard", OpenSSH: systemBinaries("")}
			r.OpenSSH.SystemSSHD = true
			r.OpenSSH.classifyService(sys, mgr.Config{ServiceType: windows.SERVICE_WIN32_OWN_PROCESS, BinaryPathName: tc.cmd, ServiceStartName: tc.acct, StartType: tc.startup})
			if r.OpenSSH.Image != tc.image || r.OpenSSH.Startup != tc.start || r.OpenSSH.Account != tc.account {
				t.Fatal(r.OpenSSH)
			}
			r.Plan = plan(r)
			for action, want := range map[string]bool{
				"sshd-config-review":  tc.image != "system-path" || tc.account != "local-system",
				"sshd-disabled":       tc.start == "disabled",
				"sftp-path-only":      tc.image == "system-path",
				"identity-unverified": true,
			} {
				if slices.ContainsFunc(r.Plan, func(a Action) bool { return a.ID == action }) != want {
					t.Error("unexpected plan for", action)
				}
			}
			b, err := json.Marshal(r)
			if err != nil || strings.Contains(string(b), "private-fixture") || strings.Contains(string(b), "System32") {
				t.Fatal("disclosed service configuration")
			}
		})
	}
}

func TestSystemSSHIsolation(t *testing.T) {
	sys := t.TempDir()
	dir := filepath.Join(sys, "OpenSSH")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", sys)
	for _, name := range []string{"sftp-server.exe", "sshd.exe", "OpenSSH/sshd.exe", "OpenSSH/sshd_config"} {
		if err := os.WriteFile(filepath.Join(sys, name), []byte("preserve"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if !Binary("sftp-server") {
		t.Fatal("binary presence")
	}
	if r := systemBinaries(sys); !r.SystemSSHD || r.SystemSFTP {
		t.Fatal("mistook PATH for inbox subsystem")
	}
	if err := os.Mkdir(filepath.Join(dir, "sftp-server.exe"), 0700); err != nil {
		t.Fatal(err)
	}
	if systemBinaries(sys).SystemSFTP {
		t.Fatal("directory mistaken for subsystem")
	}
	if b, err := os.ReadFile(filepath.Join(dir, "sshd_config")); err != nil || string(b) != "preserve" {
		t.Fatal("modified unrelated configuration")
	}
}
