package setup

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"

	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"golang.org/x/sys/windows"
)

var (
	ErrFirewallBlocked = errors.New("Windows Firewall blocks all incoming connections")
	ErrFirewallPolicy  = errors.New("policy ignores local firewall rules")
	ErrFirewallRule    = errors.New("firewall rule missing, changed or already present")
)

const (
	ruleGroup      = "WinRei Host"
	enrollmentRule = "WinReiHost-Enrollment"
	sshRule        = "WinReiHost-SSH"
)

// Rule is one inbound allowance for the service alone. Peers are limited to
// the local subnet of one adapter. The Host also checks the network and the
// address itself, because a rule stays in place on any later network.
type Rule struct {
	ID, Title, Interface, Profile, Program string
	Port                                   uint16
}

func firewallRules(n Network, alias, image string) [2]Rule {
	profile := "Private"
	if n.Public() {
		profile = "Public"
	}
	return [2]Rule{
		{enrollmentRule, "WinRei Host (connection code)", alias, profile, image, 49731},
		{sshRule, "WinRei Host (connection)", alias, profile, image, 49732},
	}
}

// Windows Firewall has no Go interface. The NetSecurity commands ship with
// Windows. Each script contains only quoted constants and local names.
type powershell func(ctx context.Context, script string) (int, error)

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func (r Rule) valid() bool {
	// The commands treat an alias as a wildcard pattern.
	return r.Interface != "" && !strings.ContainsAny(r.Interface, "*?[]`\r\n\x00\u2018\u2019\u201a\u201b") && (r.Profile == "Private" || r.Profile == "Public")
}

const (
	codeBlocked = 21 + iota
	codePolicy
	codeRule
)

// checkFirewall changes nothing. It runs with or without elevation.
func checkFirewall(ctx context.Context, run powershell, rules [2]Rule) error {
	if !rules[0].valid() {
		return at(service.StepRules, ErrFirewallRule)
	}
	return firewall(ctx, run, "$p = Get-NetFirewallProfile -Name "+rules[0].Profile+" -PolicyStore ActiveStore\n"+
		"if (\"$($p.AllowInboundRules)\" -eq 'False') { exit "+strconv.Itoa(codeBlocked)+" }\n"+
		"if (\"$($p.AllowLocalFirewallRules)\" -eq 'False') { exit "+strconv.Itoa(codePolicy)+" }\n"+
		"if (Get-NetFirewallRule -Name "+quote(rules[0].ID)+","+quote(rules[1].ID)+" -ErrorAction SilentlyContinue) { exit "+strconv.Itoa(codeRule)+" }\n")
}

func addFirewall(ctx context.Context, run powershell, rules [2]Rule) error {
	var b strings.Builder
	for _, r := range rules {
		if !r.valid() {
			return at(service.StepRules, ErrFirewallRule)
		}
		b.WriteString("$null = New-NetFirewallRule -Name " + quote(r.ID) + " -DisplayName " + quote(r.Title) + " -Group " + quote(ruleGroup) +
			" -Direction Inbound -Action Allow -Enabled True -Profile " + r.Profile + " -Protocol TCP -LocalPort " + strconv.Itoa(int(r.Port)) +
			" -RemoteAddress LocalSubnet -InterfaceAlias " + quote(r.Interface) + " -Program " + quote(r.Program) + " -Service " + service.Name +
			" -EdgeTraversalPolicy Block\n")
	}
	// Read both rules back. A rule wider than requested must not stay.
	for _, r := range rules {
		b.WriteString("$r = Get-NetFirewallRule -Name " + quote(r.ID) + "\n" +
			"$ok = \"$($r.Enabled) $($r.Direction) $($r.Action) $($r.Profile)\" -eq 'True Inbound Allow " + r.Profile + "'\n" +
			"$f = $r | Get-NetFirewallPortFilter; $ok = $ok -and \"$($f.Protocol) $($f.LocalPort)\" -eq 'TCP " + strconv.Itoa(int(r.Port)) + "'\n" +
			"$f = $r | Get-NetFirewallAddressFilter; $ok = $ok -and \"$($f.RemoteAddress)\" -like 'LocalSubnet*'\n" +
			"$f = $r | Get-NetFirewallInterfaceFilter; $ok = $ok -and \"$($f.InterfaceAlias)\" -eq " + quote(r.Interface) + "\n" +
			"$f = $r | Get-NetFirewallServiceFilter; $ok = $ok -and \"$($f.Service)\" -eq " + quote(service.Name) + "\n" +
			"$f = $r | Get-NetFirewallApplicationFilter; $ok = $ok -and \"$($f.Program)\" -eq " + quote(r.Program) + "\n" +
			"if (-not $ok) { exit " + strconv.Itoa(codeRule) + " }\n")
	}
	return firewall(ctx, run, b.String())
}

// removeFirewall deletes only rules with both our name and our group.
func removeFirewall(ctx context.Context, run powershell) error {
	names := quote(enrollmentRule) + "," + quote(sshRule)
	return firewall(ctx, run, "$r = @(Get-NetFirewallRule -Name "+names+" -ErrorAction SilentlyContinue)\n"+
		"if ($r | Where-Object Group -ne "+quote(ruleGroup)+") { exit "+strconv.Itoa(codeRule)+" }\n"+
		"$r | Remove-NetFirewallRule\n"+
		"if (Get-NetFirewallRule -Name "+names+" -ErrorAction SilentlyContinue) { exit "+strconv.Itoa(codeRule)+" }\n")
}

func firewall(ctx context.Context, run powershell, script string) error {
	// Rollback has no caller deadline, so each command has its own.
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	code, err := run(ctx, "$ErrorActionPreference = 'Stop'\ntry {\n"+script+"exit 0\n} catch { exit 1 }\n")
	switch {
	case err != nil:
	case code == 0:
		return nil
	case code == codeBlocked:
		return at(service.StepBlocked, ErrFirewallBlocked)
	case code == codePolicy:
		return at(service.StepPolicy, ErrFirewallPolicy)
	case code == codeRule:
		err = ErrFirewallRule
	default:
		err = errors.New("firewall command failed")
	}
	return at(service.StepRules, err)
}

// systemShell starts the inbox PowerShell with a fixed environment. An
// elevated process must not load modules from a path the user can edit.
func systemShell(ctx context.Context, script string) (int, error) {
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		return 0, err
	}
	win, err := windows.GetSystemWindowsDirectory()
	if err != nil {
		return 0, err
	}
	home := filepath.Join(sys, "WindowsPowerShell", "v1.0")
	var raw []byte
	for _, u := range utf16.Encode([]rune(script)) {
		raw = binary.LittleEndian.AppendUint16(raw, u)
	}
	cmd := exec.CommandContext(ctx, filepath.Join(home, "powershell.exe"), "-NoLogo", "-NoProfile", "-NonInteractive", "-EncodedCommand", base64.StdEncoding.EncodeToString(raw))
	cmd.WaitDelay = 2 * time.Second
	cmd.Dir = sys
	cmd.Env = []string{"SystemRoot=" + win, "windir=" + win, "SystemDrive=" + filepath.VolumeName(win), "PATH=" + sys, "PATHEXT=.EXE",
		"PSModulePath=" + filepath.Join(home, "Modules"), "TEMP=" + filepath.Join(win, "Temp"), "TMP=" + filepath.Join(win, "Temp")}
	if !windows.GetCurrentProcessToken().IsElevated() {
		cmd.Env = append(cmd.Env[:len(cmd.Env)-2], "TEMP="+os.TempDir(), "TMP="+os.TempDir())
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	err = cmd.Run()
	if exit, ok := errors.AsType[*exec.ExitError](err); ok && ctx.Err() == nil {
		return exit.ExitCode(), nil
	}
	return 0, err
}
