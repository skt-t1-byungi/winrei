package prereq

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func TestInspect(t *testing.T) {
	r := Inspect()
	if r.Arch == "" || r.Identity == "" || r.SSHService == "" || len(r.Plan) == 0 || r.RDPEnabled && !r.RDPKnown {
		t.Fatal("incomplete diagnostics")
	}
	for _, a := range r.Plan {
		if a.ID == "" || a.Guidance == "" {
			t.Fatal("action without recovery guidance")
		}
	}
}

func TestBinary(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.WriteFile(filepath.Join(dir, "git.exe"), []byte("synthetic"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", ";.;")
	if Binary("git") {
		t.Fatal("searched relative path")
	}
	t.Setenv("PATH", dir)
	if !Binary("git") || Binary("git.exe") {
		t.Fatal("local executable not detected or unrecognized name accepted")
	}
}

func TestService(t *testing.T) {
	for _, tc := range []struct {
		state uint32
		err   error
		want  string
	}{
		{windows.SERVICE_STOPPED, nil, "stopped"},
		{windows.SERVICE_RUNNING, nil, "running"},
		{windows.SERVICE_PAUSED, nil, "paused"},
		{windows.SERVICE_STOP_PENDING, nil, "pending"},
		{0, windows.ERROR_SERVICE_DOES_NOT_EXIST, "missing"},
		{windows.SERVICE_RUNNING, windows.ERROR_ACCESS_DENIED, "unknown"},
		{0, nil, "unknown"},
	} {
		if got := serviceState(tc.state, tc.err); got != tc.want {
			t.Fatal(tc.want, got)
		}
	}
}

func TestRDP(t *testing.T) {
	for _, tc := range []struct {
		v              uint64
		typ            uint32
		err            error
		known, enabled bool
	}{
		{0, registry.DWORD, nil, true, true},
		{1, registry.DWORD, nil, true, false},
		{2, registry.DWORD, nil, false, false},
		{0, registry.QWORD, nil, false, false},
		{0, registry.DWORD, windows.ERROR_ACCESS_DENIED, false, false},
	} {
		if known, enabled := rdpSetting(tc.v, tc.typ, tc.err); known != tc.known || enabled != tc.enabled {
			t.Fatal(tc, known, enabled)
		}
	}
}

func TestRemoteDesktopStatus(t *testing.T) {
	for _, tc := range []struct {
		edition        string
		known, enabled bool
		want           string
	}{
		{"Professional", true, true, "ready"},
		{"Professional", true, false, "disabled"},
		{"Professional", false, false, "unknown"},
		{"Core", true, true, "unsupported"}, // the setting exists, but nothing listens
		{"CoreSingleLanguage", false, false, "unsupported"},
		{"", true, true, "ready"},
		{"", false, false, "unknown"},
	} {
		if got := rdpStatus(tc.edition, tc.known, tc.enabled); got != tc.want {
			t.Error(tc, got)
		}
	}
	if edition() == "" || !slices.Contains([]string{"ready", "disabled", "unsupported", "unknown"}, RemoteDesktop()) {
		t.Fatal("cannot read this PC")
	}
}

func TestFilteredAdministrator(t *testing.T) {
	interactive, err := windows.CreateWellKnownSid(windows.WinInteractiveSid)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		t.Fatal(err)
	}
	groups := []windows.SIDAndAttributes{{Sid: interactive, Attributes: windows.SE_GROUP_ENABLED}, {Sid: admin, Attributes: windows.SE_GROUP_USE_FOR_DENY_ONLY}}
	if classify(nil) != "unknown" || classify(groups[:1]) != "standard" || classify(groups) != "administrator" {
		t.Fatal("token classification")
	}
}

func TestIndependentActions(t *testing.T) {
	r := Report{Arch: "x64", Identity: "standard", SSH: true, SFTP: true, Git: true, PowerShell: true, SSHService: "running", RDPKnown: true}
	check := func(want ...string) {
		t.Helper()
		var got []string
		for _, a := range plan(r) {
			got = append(got, a.ID)
		}
		if !slices.Equal(got, want) {
			t.Fatal("got", got, "want", want)
		}
	}
	check("identity-unverified")
	r.RDPEnabled = true
	check("identity-unverified")
	r.SSHService = "stopped"
	r.Identity = "administrator"
	check("administrator-account", "sshd-stopped")
	r.SFTP = false
	r.Identity = "unknown"
	check("identity-unknown", "sshd-stopped", "sftp-not-detected")
}

func TestOrdinaryToken(t *testing.T) {
	token := windows.GetCurrentProcessToken()
	user, err := token.GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	if token.IsElevated() {
		if Ordinary(token) || SignedIn(user.User.Sid) {
			t.Fatal("elevated token accepted")
		}
		t.Skip("run again without elevation")
	}
	if !Ordinary(token) || !SignedIn(user.User.Sid) {
		t.Fatal("ordinary sign-in refused")
	}
	other, err := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	if err != nil {
		t.Fatal(err)
	}
	if SignedIn(other) || SignedIn(nil) {
		t.Fatal("another account accepted")
	}
	// The same account at low integrity.
	var self, low windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_DUPLICATE|windows.TOKEN_QUERY, &self); err != nil {
		t.Fatal(err)
	}
	defer self.Close()
	if err := windows.DuplicateTokenEx(self, windows.MAXIMUM_ALLOWED, nil, windows.SecurityImpersonation, windows.TokenPrimary, &low); err != nil {
		t.Fatal(err)
	}
	defer low.Close()
	sid, err := windows.StringToSid("S-1-16-4096")
	if err != nil {
		t.Fatal(err)
	}
	label := windows.Tokenmandatorylabel{Label: windows.SIDAndAttributes{Sid: sid, Attributes: windows.SE_GROUP_INTEGRITY}}
	if err := windows.SetTokenInformation(low, windows.TokenIntegrityLevel, (*byte)(unsafe.Pointer(&label)), label.Size()); err != nil {
		t.Fatal(err)
	}
	if Ordinary(low) {
		t.Fatal("low integrity accepted")
	}
}
