package main

import (
	"bytes"
	"errors"
	"net/netip"
	"os"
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

func TestReopens(t *testing.T) {
	for _, err := range []error{errors.Join(service.ErrStart, setup.ErrRestored), setup.ErrCurrent} {
		if !reopens(err) || !strings.Contains(explain(err, false), "WinReiHost.exe") || !strings.Contains(explain(err, true), "WinReiHost.exe") {
			t.Error("service left without its window", err)
		}
	}
	for _, err := range []error{setup.ErrDeclined, setup.ErrIdle, errors.Join(service.ErrStart, setup.ErrHalfway)} {
		if reopens(err) {
			t.Error("nothing to open", err)
		}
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
