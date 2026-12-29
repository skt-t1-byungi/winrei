// Package prereq reports local observations only. No credentials, target
// addresses, account names or paths leave the probes. A running service or a
// local setting proves neither authentication nor end-to-end readiness.
package prereq

import (
	"debug/pe"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

type Report struct {
	Arch                       string
	SSH, SFTP, PowerShell, Git bool // local executable files only
	SSHService                 string
	OpenSSH                    SSHReview
	RDPKnown, RDPEnabled       bool   // local configuration only
	Identity                   string // process token classification, never an SSH authorization
	Plan                       []Action
}

type Action struct {
	ID, Guidance string
}

func Inspect() Report {
	r := Report{
		Arch: "unknown", SSH: Binary("sshd"), SFTP: Binary("sftp-server"),
		PowerShell: Binary("powershell") || Binary("pwsh"), Git: Binary("git"),
		Identity: identity(),
	}
	r.SSHService, r.OpenSSH = inspectSSH()
	var process, native uint16
	if windows.IsWow64Process2(windows.CurrentProcess(), &process, &native) == nil {
		switch native {
		case pe.IMAGE_FILE_MACHINE_AMD64:
			r.Arch = "x64"
		case pe.IMAGE_FILE_MACHINE_ARM64:
			r.Arch = "arm64"
		}
	}
	r.RDPKnown, r.RDPEnabled = rdp()
	r.Plan = plan(r)
	return r
}

// Binary inspects known system locations and absolute, local PATH entries.
// Never invoke a candidate or search the implicit current directory.
func Binary(name string) bool {
	sys, _ := windows.GetSystemDirectory()
	var dirs []string
	switch name {
	case "sshd", "sftp-server":
		dirs = append(dirs, filepath.Join(sys, "OpenSSH"))
	case "powershell":
		dirs = append(dirs, filepath.Join(sys, "WindowsPowerShell", "v1.0"))
	case "pwsh", "git":
	default:
		return false
	}
	for _, dir := range append(dirs, filepath.SplitList(os.Getenv("PATH"))...) {
		volume := filepath.VolumeName(dir)
		if len(volume) != 2 || !filepath.IsAbs(dir) {
			continue
		}
		root, err := windows.UTF16PtrFromString(volume + "\\")
		if err != nil || windows.GetDriveType(root) != windows.DRIVE_FIXED {
			continue
		}
		if f, err := os.Lstat(filepath.Join(dir, name+".exe")); err == nil && f.Mode().IsRegular() {
			return true
		}
	}
	return false
}

func serviceState(state uint32, err error) string {
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return "missing"
	}
	if err != nil {
		return "unknown"
	}
	switch state {
	case windows.SERVICE_RUNNING:
		return "running"
	case windows.SERVICE_STOPPED:
		return "stopped"
	case windows.SERVICE_PAUSED:
		return "paused"
	case windows.SERVICE_START_PENDING, windows.SERVICE_STOP_PENDING, windows.SERVICE_CONTINUE_PENDING, windows.SERVICE_PAUSE_PENDING:
		return "pending"
	default:
		return "unknown"
	}
}

// RemoteDesktop reports the Windows edition and setting as a v1 status. It
// opens no connection, so ready does not prove that a client gets through.
func RemoteDesktop() string {
	known, enabled := rdp()
	return rdpStatus(edition(), known, enabled)
}

func rdpStatus(edition string, known, enabled bool) string {
	switch {
	case strings.HasPrefix(edition, "Core"): // every Home edition
		return "unsupported"
	case !known:
		return "unknown"
	case enabled:
		return "ready"
	}
	return "disabled"
}

func edition() string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, "SOFTWARE\\Microsoft\\Windows NT\\CurrentVersion", registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return ""
	}
	defer k.Close()
	id, _, _ := k.GetStringValue("EditionID")
	return id
}

func rdp() (known, enabled bool) {
	for _, path := range []string{
		"SOFTWARE\\Policies\\Microsoft\\Windows NT\\Terminal Services",
		"SYSTEM\\CurrentControlSet\\Control\\Terminal Server",
	} {
		k, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE|registry.WOW64_64KEY)
		if errors.Is(err, registry.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, false
		}
		v, typ, err := k.GetIntegerValue("fDenyTSConnections")
		k.Close()
		if errors.Is(err, registry.ErrNotExist) {
			continue
		}
		return rdpSetting(v, typ, err)
	}
	return false, false
}

func rdpSetting(v uint64, typ uint32, err error) (known, enabled bool) {
	known = err == nil && typ == registry.DWORD && v <= 1
	return known, known && v == 0
}

func identity() string {
	token := windows.GetCurrentProcessToken()
	user, err := token.GetTokenUser()
	if err != nil {
		return "unknown"
	}
	sid := user.User.Sid
	if sid.IsWellKnown(windows.WinLocalSystemSid) || sid.IsWellKnown(windows.WinLocalServiceSid) || sid.IsWellKnown(windows.WinNetworkServiceSid) {
		return "system"
	}
	groups, err := token.GetTokenGroups()
	if err != nil {
		return "unknown"
	}
	return classify(groups.AllGroups())
}

func classify(groups []windows.SIDAndAttributes) string {
	interactive := false
	for _, g := range groups {
		// A filtered UAC token can still map to administrator-wide SSH keys.
		// Count even a deny-only Administrators SID as an administrator.
		if g.Sid.IsWellKnown(windows.WinBuiltinAdministratorsSid) || g.Sid.IsWellKnown(windows.WinLocalAccountAndAdministratorSid) {
			return "administrator"
		}
		if g.Sid.IsWellKnown(windows.WinInteractiveSid) && g.Attributes&windows.SE_GROUP_ENABLED != 0 {
			interactive = true
		}
	}
	if !interactive {
		return "unknown"
	}
	return "standard"
}

func plan(r Report) []Action {
	var actions []Action
	add := func(id, guidance string) { actions = append(actions, Action{id, guidance}) }
	if r.Arch == "unknown" {
		add("architecture-unknown", "Check the native CPU type in Windows Settings before choosing a build.")
	}
	switch r.Identity {
	case "standard":
		add("identity-unverified", "Verify the selected account and isolated WinRei endpoint before enrollment.")
	case "administrator":
		add("administrator-account", "WinRei can use this account. An approved Mac may then control the whole PC. Do not register a key in an administrator-wide file.")
	default:
		add("identity-unknown", "Stop enrollment and check the intended interactive Windows sign-in.")
	}
	switch r.SSHService {
	case "running":
	case "missing":
		add("sshd-missing", "WinRei uses a separate SSH endpoint. No system OpenSSH Server installation is required.")
	case "stopped", "paused":
		add("sshd-"+r.SSHService, "Leave the existing SSH service in its current state. WinRei uses a separate endpoint.")
	case "pending":
		add("sshd-pending", "Recheck after the SSH service finishes changing state.")
	default:
		add("sshd-unknown", "Ask the administrator to check the SSH service status and query permissions.")
	}
	if r.SSHService != "missing" && r.SSHService != "unknown" {
		switch r.OpenSSH.Image {
		case "unknown", "custom":
			add("sshd-config-review", "Preserve the existing SSH service. Ask its administrator to verify the configured program, account and key scope.")
		case "system-path":
			if r.OpenSSH.Account != "local-system" || !r.OpenSSH.SystemSSHD {
				add("sshd-config-review", "Check the service account and the configured Windows OpenSSH binary. Do not substitute another executable from PATH.")
			}
		}
		if r.OpenSSH.Startup == "disabled" {
			add("sshd-disabled", "The system SSH service is disabled. Leave it disabled for WinRei.")
		}
	}
	if !r.SSH && r.SSHService != "missing" {
		add("sshd-not-detected", "Preserve the existing service configuration. WinRei uses a separate endpoint.")
	}
	if r.SFTP && !r.OpenSSH.SystemSFTP && r.OpenSSH.Image == "system-path" {
		add("sftp-path-only", "Verify the actual SFTP subsystem. A file on PATH does not establish which subsystem the SSH service uses.")
	}
	if !r.SFTP {
		add("sftp-not-detected", "WinRei handles scoped transfers internally. No system SFTP server is required.")
	}
	if !r.PowerShell {
		add("powershell-not-detected", "Check the local PowerShell installation and PATH before running scripts.")
	}
	if !r.Git {
		add("git-not-detected", "Check Git and PATH if the project requires Git.")
	}
	if !r.RDPKnown {
		add("rdp-unknown", "For optional Remote Desktop, check Windows edition and policy in Settings.")
	}
	return actions
}

// SignedIn requires the selected account's own interactive sign-in with its
// ordinary token. Session zero, elevated processes and unknowns fail.
func SignedIn(sid *windows.SID) bool {
	t := windows.GetCurrentProcessToken()
	if sid == nil || !sid.IsValid() || !Ordinary(t) {
		return false
	}
	var session uint32
	if windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &session) != nil || session == 0 || session == ^uint32(0) {
		return false
	}
	user, err := t.GetTokenUser()
	if err != nil || !user.User.Sid.Equals(sid) {
		return false
	}
	groups, err := t.GetTokenGroups()
	return err == nil && slices.ContainsFunc(groups.AllGroups(), func(g windows.SIDAndAttributes) bool {
		return g.Sid.IsWellKnown(windows.WinInteractiveSid) && g.Attributes&windows.SE_GROUP_ENABLED != 0
	})
}

// Ordinary accepts the token Windows gives desktop programs by default. For
// an administrator that is the limited half of the pair from User Account
// Control. A full token is refused, elevated or not, and never looked up.
func Ordinary(t windows.Token) bool {
	elevated, kind := uint32(1), uint32(0)
	for class, out := range map[uint32]*uint32{windows.TokenElevation: &elevated, windows.TokenElevationType: &kind} {
		var n uint32
		if windows.GetTokenInformation(t, class, (*byte)(unsafe.Pointer(out)), 4, &n) != nil || n != 4 {
			return false
		}
	}
	const plain, limited = 1, 3 // TokenElevationTypeDefault, TokenElevationTypeLimited
	return elevated == 0 && (kind == plain || kind == limited) && mediumIntegrity(t)
}

func mediumIntegrity(t windows.Token) bool {
	// TOKEN_MANDATORY_LABEL and its one-part SID, aligned for the pointer.
	var label struct {
		windows.Tokenmandatorylabel
		sid [16]byte
	}
	var n uint32
	if windows.GetTokenInformation(t, windows.TokenIntegrityLevel, (*byte)(unsafe.Pointer(&label)), uint32(unsafe.Sizeof(label)), &n) != nil {
		return false
	}
	return label.Label.Sid.String() == "S-1-16-8192"
}
