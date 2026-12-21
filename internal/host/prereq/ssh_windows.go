//go:build windows

package prereq

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc/mgr"
)

// SSHReview deliberately carries no command lines, account names, keys or
// configuration contents. Even a matching service path proves neither
// ownership by WinRei nor the effective SFTP subsystem or account mapping.
type SSHReview struct {
	Image, Account, Startup string
	SystemSSHD, SystemSFTP  bool
}

func inspectSSH() (string, SSHReview) {
	sys, _ := windows.GetSystemDirectory()
	review := systemBinaries(sys)
	scm, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return "unknown", review
	}
	defer windows.CloseServiceHandle(scm)
	name, _ := windows.UTF16PtrFromString("sshd")
	// Query permissions are independent. Preserve the status observation
	// when the current user cannot read the service configuration.
	service, err := windows.OpenService(scm, name, windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return serviceState(0, err), review
	}
	defer windows.CloseServiceHandle(service)
	var status windows.SERVICE_STATUS
	err = windows.QueryServiceStatus(service, &status)
	if h, e := windows.OpenService(scm, name, windows.SERVICE_QUERY_CONFIG); e == nil {
		defer windows.CloseServiceHandle(h)
		s := mgr.Service{Name: "sshd", Handle: h}
		if cfg, e := s.Config(); e == nil {
			review.classifyService(sys, cfg)
		}
	}
	return serviceState(status.CurrentState, err), review
}

// Never probe an arbitrary command from the SCM, expand user-controlled
// variables, parse personal keys or invoke SSH. Inspect the system directory
// independently of any similarly named files on PATH.
func systemBinaries(sys string) SSHReview {
	r := SSHReview{Image: "unknown", Account: "unknown", Startup: "unknown"}
	if !filepath.IsAbs(sys) {
		return r
	}
	dir := filepath.Join(sys, "OpenSSH")
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return r
	}
	regular := func(name string) bool {
		info, err := os.Lstat(filepath.Join(dir, name))
		return err == nil && info.Mode().IsRegular()
	}
	r.SystemSSHD = regular("sshd.exe")
	r.SystemSFTP = regular("sftp-server.exe")
	return r
}

func (r *SSHReview) classifyService(sys string, cfg mgr.Config) {
	r.Image = "custom"
	expected := filepath.Join(sys, "OpenSSH", "sshd.exe")
	cmd := cfg.BinaryPathName
	if filepath.IsAbs(sys) && cfg.ServiceType == windows.SERVICE_WIN32_OWN_PROCESS &&
		(strings.EqualFold(cmd, "\""+expected+"\"") || (!strings.ContainsAny(expected, " \t") && strings.EqualFold(cmd, expected))) {
		r.Image = "system-path"
	}
	switch {
	case strings.EqualFold(cfg.ServiceStartName, "LocalSystem"):
		r.Account = "local-system"
	case cfg.ServiceStartName != "":
		r.Account = "custom"
	}
	switch cfg.StartType {
	case windows.SERVICE_AUTO_START:
		r.Startup = "automatic"
	case windows.SERVICE_DEMAND_START:
		r.Startup = "manual"
	case windows.SERVICE_DISABLED:
		r.Startup = "disabled"
	}
}
