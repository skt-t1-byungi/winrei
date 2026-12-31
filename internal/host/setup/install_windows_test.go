package setup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/discovery"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

type fakeControls struct {
	log  *[]string
	fail string
	dir  string
}

func (f fakeControls) step(name string) error {
	*f.log = append(*f.log, name)
	if f.fail == name {
		return errors.New(name)
	}
	return nil
}
func (f fakeControls) Provision(context.Context) error {
	if err := f.ledger(filepath.Join(f.dir, "Machine", "Ledger")); err != nil {
		return err
	}
	return f.step("provision")
}
func (f fakeControls) ledger(ledger string) error {
	if err := os.Mkdir(ledger, 0700); err != nil {
		return err
	}
	for _, name := range []string{access.HostKeyFile, "access.dat", "access.lock", "records.lock"} {
		if err := os.WriteFile(filepath.Join(ledger, name), []byte{1}, 0600); err != nil {
			return err
		}
	}
	return nil
}
func (f fakeControls) Start(context.Context) error  { return f.step("start") }
func (f fakeControls) Automatic() error             { return f.step("automatic") }
func (f fakeControls) Running() (bool, error)       { return true, nil }
func (f fakeControls) Stop(context.Context) error   { return f.step("stop") }
func (f fakeControls) Remove(context.Context) error { return f.step("remove-service") }

// syntheticInstaller writes real files into dir as this account. The service
// manager and Windows Firewall are replaced, so the machine itself is never
// changed. Both accept everything until a test replaces run or stage.
func syntheticInstaller(t *testing.T, dir string, control func(service.Installation) controls) installer {
	t.Helper()
	s, _, _ := isolatedInstall(t)
	apps := appsEntry{registry.CURRENT_USER, s.runKey + `\Apps`}
	t.Cleanup(func() {
		if err := registry.DeleteKey(apps.root, apps.path); err != nil && !errors.Is(err, registry.ErrNotExist) {
			t.Error(err)
		}
	})
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	return installer{
		apps:  apps,
		login: loginEntry{registry.CURRENT_USER, s.runKey},
		run:   func(context.Context, string) (int, error) { return 0, nil },
		stage: func(_ context.Context, d [32]byte, record func(service.Installation) error) error {
			return record(service.Installation{Path: filepath.Join(dir, "WinReiHost.exe"), Digest: d})
		},
		identity: func() (*windows.SID, error) { return windows.CreateWellKnownSid(windows.WinLocalServiceSid) },
		control:  control,
		owner:    user.User.Sid.String(),
	}
}

func syntheticPlan(dir string, hash [32]byte) Plan {
	p := Plan{Selection: synthetic(), Digest: hash, Dir: dir}
	p.Rules = firewallRules(p.Network, "Wi-Fi", p.Image())
	return p
}

func syntheticImage(t *testing.T, content string) (path string, hash [32]byte) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "setup.exe")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	hash, err := digest(path)
	if err != nil {
		t.Fatal(err)
	}
	return path, hash
}

func TestInstallAndRollback(t *testing.T) {
	source, hash := syntheticImage(t, "synthetic image")
	for _, mode := range []string{"ok", "image", "stage", "firewall", "provision", "start", "automatic", "remove-service", "foreign-file", "exists"} {
		t.Run(mode, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "WinRei")
			var log []string
			in := syntheticInstaller(t, dir, func(service.Installation) controls { return fakeControls{&log, mode, dir} })
			in.run = func(_ context.Context, script string) (int, error) {
				if strings.Contains(script, "New-NetFirewallRule") {
					log = append(log, "firewall")
					if mode == "firewall" {
						return codeRule, nil
					}
				}
				if strings.Contains(script, "Remove-NetFirewallRule") {
					log = append(log, "remove-firewall")
				}
				return 0, nil
			}
			stage := in.stage
			in.stage = func(ctx context.Context, d [32]byte, record func(service.Installation) error) error {
				log = append(log, "stage")
				if mode == "stage" {
					return errors.New("stage")
				}
				return stage(ctx, d, record)
			}
			p := syntheticPlan(dir, hash)
			switch mode {
			case "image":
				p.Digest[0]++
			case "exists":
				if err := errors.Join(os.Mkdir(dir, 0700), os.WriteFile(p.Image(), []byte("mine"), 0600)); err != nil {
					t.Fatal(err)
				}
			}
			err := in.install(t.Context(), p, source)
			installed := []string{"stage", "firewall", "provision", "start", "automatic"}
			switch mode {
			case "ok", "remove-service", "foreign-file":
				if err != nil || !slices.Equal(log, installed) {
					t.Fatal(log, err)
				}
				if m, err := loadMachine(filepath.Join(dir, "Machine")); err != nil || m.Digest != hash {
					t.Fatal(err)
				}
				if mode == "foreign-file" {
					if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("mine"), 0600); err != nil {
						t.Fatal(err)
					}
				}
				err = in.remove(t.Context(), service.Installation{Path: p.Image(), Digest: hash})
				if (err == nil) != (mode == "ok") || mode != "ok" && !errors.Is(err, ErrLeftover) {
					t.Fatal("removal", err)
				}
			case "exists":
				if err == nil || len(log) != 0 {
					t.Fatal("touched an existing directory", log, err)
				}
				if b, _ := os.ReadFile(p.Image()); string(b) != "mine" {
					t.Fatal("changed an existing file")
				}
				return
			default:
				if err == nil {
					t.Fatal("failure hidden")
				}
				if !errors.Is(err, ErrUndone) || errors.Is(err, ErrManual) || stepOf(err) == 0 {
					t.Fatal("outcome", err)
				}
				// The network closes before the service and files go.
				if n := len(log); n < 2 || log[n-2] != "remove-firewall" || log[n-1] != "remove-service" {
					t.Fatal("not undone", log)
				}
			}
			_, statErr := os.Lstat(dir)
			if gone := errors.Is(statErr, os.ErrNotExist); gone != (mode != "remove-service" && mode != "foreign-file") {
				t.Fatal("files", gone, err)
			}
			if mode == "foreign-file" {
				if b, _ := os.ReadFile(filepath.Join(dir, "notes.txt")); string(b) != "mine" {
					t.Fatal("deleted a file setup did not create")
				}
			}
		})
	}
}

func TestSelectionRecord(t *testing.T) {
	for name, change := range map[string]func(*Selection){
		"account": func(s *Selection) { s.Account = "someone" },
		"empty":   func(s *Selection) { s.Name = "" },
		"label":   func(s *Selection) { s.Name = "My PC\u202e" },
		"long":    func(s *Selection) { s.Name = strings.Repeat("a", 64) },
		"space":   func(s *Selection) { s.Name = " PC" },
		"network": func(s *Selection) { s.Network = Network{} },
		"domain":  func(s *Selection) { s.Network.Category = 2 },
	} {
		s := synthetic()
		change(&s)
		if _, err := s.encode(); err == nil {
			t.Error("stored", name)
		}
	}
}

func TestFirewallScripts(t *testing.T) {
	rules := firewallRules(synthetic().Network, "Wi-Fi '2'", `C:\Program Files\WinRei\WinReiHost.exe`)
	var script string
	code := 0
	run := func(_ context.Context, s string) (int, error) { script = s; return code, nil }
	if err := addFirewall(t.Context(), run, rules); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"-LocalPort 49731 ", "-LocalPort 49732 ", "-RemoteAddress LocalSubnet", "-InterfaceAlias 'Wi-Fi ''2'''", "-Service WinReiHost", "-Profile Public", "-EdgeTraversalPolicy Block"} {
		if !strings.Contains(script, want) {
			t.Error("missing", want)
		}
	}
	for _, never := range []string{"Set-NetFirewallProfile", "Set-NetConnectionProfile", "-RemoteAddress Any"} {
		if strings.Contains(script, never) {
			t.Error("changes a machine-wide setting")
		}
	}
	for c, want := range map[int]struct {
		err  error
		step service.Step
	}{codeBlocked: {ErrFirewallBlocked, service.StepBlocked}, codePolicy: {ErrFirewallPolicy, service.StepPolicy}, codeRule: {ErrFirewallRule, service.StepRules}} {
		code = c
		if err := checkFirewall(t.Context(), run, rules); !errors.Is(err, want.err) || stepOf(err) != want.step {
			t.Error(c, err)
		}
	}
	for _, alias := range []string{"", "*", "Wi-Fi[1]", "a\nb", "a\u2019; b"} {
		script = ""
		if addFirewall(t.Context(), run, firewallRules(synthetic().Network, alias, "x")) == nil || script != "" {
			t.Errorf("accepted interface %q", alias)
		}
	}
}

// Read-only, against this PC. It proves neither an installation nor a rule.
func TestNativePlan(t *testing.T) {
	if os.Getenv("WINREI_TEST_PROFILES") != "1" {
		t.Skip("reads the local account, network and firewall")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	p, err := NewPlan(ctx)
	if err != nil {
		t.Fatal(err)
	}
	me, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil || p.Account != me.User.Sid.String() || p.AccountName == "" || !p.Address.IsPrivate() {
		t.Fatal("wrong session account or address", err)
	}
	// Bind the parameters of every command without applying them.
	code, err := systemShell(ctx, "$ErrorActionPreference='Stop'\n$WhatIfPreference=$true\nif (Get-NetFirewallRule -Name 'WinReiHost-SSH' -ErrorAction SilentlyContinue) { exit 9 }\n"+
		"$null = New-NetFirewallRule -WhatIf -Name 'WinReiHost-SSH' -DisplayName 'x' -Group 'WinRei Host' -Direction Inbound -Action Allow -Enabled True -Profile "+p.Rules[0].Profile+
		" -Protocol TCP -LocalPort 49732 -RemoteAddress LocalSubnet -InterfaceAlias "+quote(p.Rules[0].Interface)+" -Program "+quote(p.Image())+" -Service WinReiHost -EdgeTraversalPolicy Block\nexit 7\n")
	if err != nil || code != 7 {
		t.Fatal("firewall command", code, err)
	}
	if _, err := os.Lstat(p.Dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("planning changed the machine")
	}
}

// Every interruption leaves enough evidence for the same command to finish.
func TestRemovalRetry(t *testing.T) {
	source, hash := syntheticImage(t, "synthetic image")
	ledger := filepath.Join("Machine", "Ledger")
	// "ledger-only" is the real state after the first removal: no rules and no
	// service, everything else present.
	for _, block := range []string{"ledger-only", "firewall", "service", filepath.Join(ledger, access.HostKeyFile), filepath.Join(ledger, "access.dat"), filepath.Join(ledger, "access.lock"), filepath.Join(ledger, "records.lock"), ledger,
		"WinReiHost.exe", filepath.Join("Machine", selectionFile), filepath.Join("Machine", stageReceipt), "Machine", "."} {
		t.Run(block, func(t *testing.T) {
			t.Parallel()
			dir := filepath.Join(t.TempDir(), "WinRei")
			var log []string
			blocked := true
			in := syntheticInstaller(t, dir, func(service.Installation) controls {
				fake := fakeControls{log: &log, dir: dir}
				if block == "service" && blocked {
					fake.fail = "remove-service"
				}
				return fake
			})
			in.run = func(_ context.Context, script string) (int, error) {
				if strings.Contains(script, "Remove-NetFirewallRule") && block == "firewall" && blocked {
					return 1, nil
				}
				return 0, nil
			}
			if err := in.install(t.Context(), syntheticPlan(dir, hash), source); err != nil {
				t.Fatal(err)
			}
			exists := true // the service, as Windows reports it
			release := func() {}
			if block != "firewall" && block != "service" && block != "ledger-only" {
				// Like a running program, the holder refuses deletion.
				h, err := windows.CreateFile(windows.StringToUTF16Ptr(filepath.Join(dir, block)), windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
				if err != nil {
					t.Fatal(err)
				}
				release = func() { windows.CloseHandle(h) }
			}
			sealLedger(t, filepath.Join(dir, "Machine", "Ledger"))
			root := filepath.Join(dir, "Machine")
			present := func() (bool, error) { return exists, nil }
			image, err := installation(root, present)
			if err != nil || image.Digest != hash {
				t.Fatal(err)
			}
			if block == "ledger-only" {
				exists = false
				if err := in.remove(t.Context(), image); err != nil {
					t.Fatal(err)
				}
				if _, err := os.Lstat(dir); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("files stay", err)
				}
				return
			}
			if err := in.remove(t.Context(), image); !errors.Is(err, ErrLeftover) {
				t.Fatal("hidden failure", err)
			}
			if block != "service" {
				exists = false
			}
			_, gone := os.Lstat(filepath.Join(root, stageReceipt))
			if late := block == "Machine" || block == "."; errors.Is(gone, os.ErrNotExist) != late {
				t.Fatal("receipt order", gone)
			}
			release()
			blocked = false
			if image, err = installation(root, present); err != nil {
				t.Fatal("retry refused", err)
			}
			if err := in.remove(t.Context(), image); err != nil {
				t.Fatal("retry", err)
			}
			if _, err := os.Lstat(dir); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("files stay", err)
			}
		})
	}
}

// Without a receipt, anything that could belong to someone is preserved.
func TestRemovalWithoutReceipt(t *testing.T) {
	for _, mode := range []string{"empty", "service", "unknown", "image", "ledger", "damaged"} {
		root := filepath.Join(t.TempDir(), "WinRei", "Machine")
		if err := os.MkdirAll(root, 0700); err != nil {
			t.Fatal(err)
		}
		var err error
		switch mode {
		case "image":
			err = os.WriteFile(filepath.Join(filepath.Dir(root), "WinReiHost.exe"), nil, 0600)
		case "ledger":
			err = os.Mkdir(filepath.Join(root, "Ledger"), 0700)
		case "damaged":
			err = os.WriteFile(filepath.Join(root, stageReceipt), []byte("x"), 0600)
		}
		if err != nil {
			t.Fatal(err)
		}
		_, err = installation(root, func() (bool, error) {
			if mode == "unknown" {
				return false, windows.ERROR_ACCESS_DENIED
			}
			return mode == "service", nil
		})
		if (err == nil) != (mode == "empty") || err != nil && !errors.Is(err, service.ErrPreserved) {
			t.Fatal(mode, err)
		}
	}
}

// A hung command ends with its own limit, even without a caller deadline.
func TestFirewallLimit(t *testing.T) {
	err := removeFirewall(context.Background(), func(ctx context.Context, _ string) (int, error) {
		if d, ok := ctx.Deadline(); !ok || time.Until(d) > time.Minute {
			t.Error("no limit")
		}
		return 0, context.DeadlineExceeded
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}

// The advice must match what --machine-remove can still do.
func TestStrandedInstall(t *testing.T) {
	source, hash := syntheticImage(t, "synthetic image")
	for _, recorded := range []bool{false, true} {
		dir := filepath.Join(t.TempDir(), "WinRei")
		var log []string
		in := syntheticInstaller(t, dir, func(service.Installation) controls { return fakeControls{&log, "remove-service", dir} })
		in.run = func(_ context.Context, script string) (int, error) {
			if strings.Contains(script, "New-NetFirewallRule") {
				return codeRule, nil
			}
			return 0, nil
		}
		if !recorded {
			in.stage = func(context.Context, [32]byte, func(service.Installation) error) error {
				return service.Mismatch("Type")
			}
		}
		if err := in.install(t.Context(), syntheticPlan(dir, hash), source); !errors.Is(err, ErrLeftover) || errors.Is(err, ErrManual) == recorded || errors.Is(err, ErrUndone) {
			t.Fatal(recorded, err)
		}
	}
}

func TestSettle(t *testing.T) {
	calls := 0
	find := func() (Route, error) {
		if calls++; calls < 3 {
			return Route{}, discovery.ErrRouteLost
		}
		return Route{}, nil
	}
	if err := settle(time.Second, time.Millisecond, find); err != nil || calls != 3 {
		t.Fatal(calls, err)
	}
	begin := time.Now()
	if err := settle(20*time.Millisecond, time.Millisecond, func() (Route, error) { return Route{}, discovery.ErrRouteLost }); !errors.Is(err, discovery.ErrRouteLost) || time.Since(begin) > time.Second {
		t.Fatal(err)
	}
}

// grantOnly replaces every permission of path. The owner keeps READ_CONTROL
// and WRITE_DAC, never the right to read attributes.
func grantOnly(t *testing.T, path string, rights uint32) {
	t.Helper()
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	sd, err := windows.SecurityDescriptorFromString(fmt.Sprintf("D:P(A;;0x%x;;;%s)", rights, user.User.Sid))
	if err != nil {
		t.Fatal(err)
	}
	acl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err = windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil); err != nil {
		t.Fatal(err)
	}
}

// sealLedger leaves what the restore privilege gives an administrator over
// the ledger of a real install: deletion, without reading or listing.
func sealLedger(t *testing.T, ledger string) (files []string) {
	t.Helper()
	entries, err := os.ReadDir(ledger)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		files = append(files, filepath.Join(ledger, e.Name()))
	}
	files = append(files, ledger)
	for _, name := range files {
		grantOnly(t, name, windows.DELETE|windows.SYNCHRONIZE)
	}
	t.Cleanup(func() {
		for _, name := range slices.Backward(files) {
			if _, err := os.Lstat(name); err == nil {
				grantOnly(t, name, 0x1f01ff)
			}
		}
	})
	return files
}

func TestDiscardSealed(t *testing.T) {
	ledger := filepath.Join(t.TempDir(), "Ledger")
	if err := (fakeControls{log: new([]string), dir: filepath.Dir(ledger)}).ledger(ledger); err != nil {
		t.Fatal(err)
	}
	files := sealLedger(t, ledger)
	for _, name := range files[:len(files)-1] {
		h, err := windows.CreateFile(windows.StringToUTF16Ptr(name), windows.DELETE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
		if !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			windows.CloseHandle(h)
			t.Fatal("the seal does not match the real ledger", err)
		}
	}
	for _, name := range files {
		if err := discard(t.Context(), name); err != nil {
			t.Fatal(err)
		}
		if err := discard(t.Context(), name); err != nil {
			t.Fatal("absent file", err)
		}
	}
	if _, err := os.Lstat(ledger); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("ledger stays", err)
	}
}

// A file that setup does not know keeps its folder, and trying again can't
// help.
func TestRemovalUnknownFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "WinRei")
	ledger := filepath.Join(dir, "Machine", "Ledger")
	if err := os.MkdirAll(ledger, 0700); err != nil {
		t.Fatal(err)
	}
	pending := filepath.Join(ledger, ".pending-1")
	if err := os.WriteFile(pending, nil, 0600); err != nil {
		t.Fatal(err)
	}
	in := installer{control: func(service.Installation) controls { return fakeControls{log: new([]string), dir: dir} },
		run: func(context.Context, string) (int, error) { return 0, nil }}
	if err := in.remove(t.Context(), service.Installation{Path: filepath.Join(dir, "WinReiHost.exe")}); !errors.Is(err, ErrManual) {
		t.Fatal(err)
	}
	if _, err := os.Lstat(pending); err != nil {
		t.Fatal("unknown file deleted", err)
	}
}

func TestPrivilegeReadBack(t *testing.T) {
	token := windows.GetCurrentProcessToken()
	var usual, absent windows.LUID
	if err := errors.Join(windows.LookupPrivilegeValue(nil, windows.StringToUTF16Ptr("SeChangeNotifyPrivilege"), &usual),
		windows.LookupPrivilegeValue(nil, windows.StringToUTF16Ptr("SeCreateTokenPrivilege"), &absent)); err != nil {
		t.Fatal(err)
	}
	if !enabled(token, usual) || enabled(token, absent) {
		t.Fatal("wrong privilege state")
	}
}

// stepOf is the first half of the error number, or 0 without one.
func stepOf(err error) service.Step {
	if e, ok := errors.AsType[*service.StepError](err); ok {
		return e.Step
	}
	return 0
}
