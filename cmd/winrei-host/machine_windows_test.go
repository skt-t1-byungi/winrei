package main

import (
	"bytes"
	"errors"
	"net/netip"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/host/setup"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"golang.org/x/sys/windows"
)

// The approval window is the only place these risks appear before setup.
func TestPlanText(t *testing.T) {
	p := setup.Plan{AccountName: "synthetic", Administrator: true, Address: netip.MustParseAddr("192.168.1.2"), Dir: `C:\Program Files\WinRei`,
		Name: "Windows PC", Network: setup.Network{Name: "Office"}}
	p.Rules = [2]setup.Rule{{ID: "WinReiHost-Enrollment", Interface: "Wi-Fi", Profile: "Public", Port: 49731}, {ID: "WinReiHost-SSH", Interface: "Wi-Fi", Profile: "Public", Port: 49732}}
	for _, ko := range []bool{false, true} {
		text := planText(p, ko)
		if !strings.Contains(text, loginText(ko)) {
			t.Error("automatic startup omitted from install consent")
		}
		for _, want := range []string{"synthetic", "Office", "Wi-Fi", "Public", p.Dir, "WinReiHost-Enrollment", "49731", "WinReiHost-SSH", "49732", "SHA-256", "--machine-remove",
			pick(ko, "administrator", "관리자 계정"), pick(ko, "full control", "전체를 제어"), pick(ko, "trust everyone", "신뢰할 때만")} {
			if !strings.Contains(text, want) {
				t.Error(ko, "missing", want)
			}
		}
		if strings.Contains(text, "%!") {
			t.Error("bad format", text)
		}
	}
	p.Administrator, p.Network.Category = false, 1
	if text := planText(p, false); strings.Contains(text, "WARNING") || strings.Contains(text, "trust everyone") {
		t.Error("warning without cause")
	}
}

func TestUpdateText(t *testing.T) {
	old, next := service.Installation{Path: `C:\Program Files\WinRei\WinReiHost.exe`}, service.Installation{}
	old.Digest[0], next.Digest[0] = 0xAB, 0xCD
	for _, ko := range []bool{false, true} {
		text := updateText(old, next, ko)
		if !strings.Contains(text, loginText(ko)) {
			t.Error("automatic startup omitted from update consent")
		}
		for _, want := range []string{old.Path, "AB00", "CD00", "WinReiHost", pick(ko, "Approved Macs", "승인한 Mac"), pick(ko, "Finish running commands", "실행 중인 명령이 없을 때")} {
			if !strings.Contains(text, want) {
				t.Error(ko, "missing", want)
			}
		}
		if strings.Contains(text, "%!") {
			t.Error("bad format", text)
		}
	}
}

func TestSelectedLogin(t *testing.T) {
	const sid = "S-1-5-21-1-2-3-1001"
	selected := func(s *windows.SID) bool { return s.String() == sid }
	if !selectedLogin([]string{"--sign-in", sid}, selected) {
		t.Fatal("selected account refused")
	}
	for _, args := range [][]string{nil, {"--sign-in"}, {"--sign-in", sid, "extra"}, {"--sign-in", "S-1-5-21-1-2-3-1002"}, {"--sign-in", "invalid"}, {"--other", sid}} {
		if selectedLogin(args, selected) {
			t.Fatal("wrong login", args)
		}
	}
}

func TestLoginArgumentsAfterRestart(t *testing.T) {
	const sid = "S-1-5-21-1-2-3-1001"
	selected := func(s *windows.SID) bool { return s.String() == sid }
	login := []string{"--sign-in", sid}
	for _, restart := range []bool{false, true} {
		args := login
		if restart {
			args = append([]string{restarted}, args...)
		}
		got, again := loginArgs(args)
		if !slices.Equal(got, login) || again != restart || !selectedLogin(got, selected) {
			t.Fatal("lost selected login", args)
		}
	}
	for _, args := range [][]string{
		{restarted}, {restarted, "--worker"}, {restarted, "--machine-install"},
		{restarted, restarted, "--sign-in", sid}, {restarted, "--sign-in"},
		{restarted, "--sign-in", sid, "extra"}, {restarted, "--sign-in", "S-1-5-21-1-2-3-1002"},
	} {
		if got, _ := loginArgs(args); selectedLogin(got, selected) {
			t.Fatal("admitted wrong login", args)
		}
	}
}

func TestRemovalAdvice(t *testing.T) {
	for _, ko := range []bool{false, true} {
		err := errors.Join(setup.ErrLeftover, windows.ERROR_ACCESS_DENIED)
		got := explain(err, ko)
		if strings.Contains(got, pick(ko, "tray", "알림 영역")) || !strings.Contains(got, pick(ko, "access restrictions", "접근 권한")) {
			t.Fatal(got)
		}
	}
}

func TestExplain(t *testing.T) {
	// The state that needs action comes before its cause.
	for want, err := range map[string]error{
		"left in place":         errors.Join(service.ErrStart, service.ErrPreserved, setup.ErrLeftover),
		"could not be removed":  errors.Join(setup.ErrFirewallRule, setup.ErrLeftover),
		"Manual cleanup":        errors.Join(service.Mismatch("Type"), setup.ErrLeftover, setup.ErrManual),
		"failed and was undone": errors.Join(service.ErrStart, service.ErrPreserved, setup.ErrUndone),
		"49731":                 setup.ErrPorts,
		"block all incoming":    setup.ErrFirewallBlocked,
		"could not continue":    errors.New("other"),
		"Nothing was changed":   setup.ErrDeclined,
		"already on this PC":    errors.Join(setup.ErrInstalled, nil),
		"running again":         errors.Join(service.ErrStart, setup.ErrRestored),
		"keeps running":         errors.Join(service.ErrPreserved, setup.ErrKept),
		"stopped halfway":       errors.Join(service.ErrStart, setup.ErrHalfway, service.ErrPreserved),
	} {
		if got := explain(err, false); !strings.Contains(got, want) {
			t.Errorf("%q: %s", want, got)
		}
	}
}

func TestUpdateResult(t *testing.T) {
	for _, tc := range []struct {
		name     string
		outcome  error
		wantCode int
		reopen   bool
	}{
		{"updated", nil, 0, true},
		{"current", setup.ErrCurrent, 0, true},
		{"restored", errors.Join(service.ErrStart, setup.ErrRestored), exitReopen, true},
		{"login", errors.Join(setup.ErrLogin, service.ErrPreserved), exitReopen, true},
		{"partial", errors.Join(setup.ErrCurrent, setup.ErrLogin), exitReopen, true},
		{"declined", setup.ErrDeclined, 1, false},
		{"idle", setup.ErrIdle, 1, false},
		{"halfway", errors.Join(service.ErrStart, setup.ErrHalfway), 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := setupResult(tc.outcome)
			code := setupExit(result)
			if code != tc.wantCode {
				t.Fatalf("elevated exit %d, want %d", code, tc.wantCode)
			}
			for _, launchErr := range []error{nil, windows.ERROR_FILE_NOT_FOUND} {
				calls := 0
				err := afterElevation("--machine-update", uint32(code), nil, false, func() error {
					calls++
					return launchErr
				})
				if (setupExit(err) == 0) != (tc.wantCode == 0 && launchErr == nil) || calls > 1 || (calls == 1) != tc.reopen {
					t.Fatal("parent", err, "launches", calls)
				}
				if launchErr != nil && tc.reopen && !errors.Is(err, launchErr) {
					t.Fatal("lost launch error", err)
				}
			}
		})
	}
	for _, err := range []error{setup.ErrRestored, setup.ErrCurrent} {
		for _, ko := range []bool{false, true} {
			if !strings.Contains(explain(err, ko), "WinReiHost.exe") {
				t.Error("missing recovery path", err)
			}
		}
	}
}

func TestElevationFailureDoesNotLaunch(t *testing.T) {
	never := func() error {
		t.Fatal("unexpected launch")
		return nil
	}
	if afterElevation("--machine-update", exitReopen, windows.ERROR_CANCELLED, false, never) == nil ||
		afterElevation("--machine-remove", exitReopen, nil, false, never) == nil ||
		afterElevation("--machine-remove", 0, nil, false, never) != nil {
		t.Fatal("wrong elevation or removal result")
	}
}

// Without this resource Windows may run the program in a compatibility job,
// where the service refuses to open the approval window.
func TestManifest(t *testing.T) {
	const manifest = 24 // RT_MANIFEST
	info, err := windows.FindResource(0, windows.CREATEPROCESS_MANIFEST_RESOURCE_ID, windows.ResourceID(manifest))
	if err != nil {
		t.Fatal(err)
	}
	got, err := windows.LoadResourceData(0, info)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("app.manifest")
	if err != nil || !bytes.Equal(got, bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n"))) {
		t.Fatal("rebuild rsrc_windows_amd64.syso from app.rc", err)
	}
}
