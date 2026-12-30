package main

import (
	"bytes"
	"errors"
	"io"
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

func TestUpdateApproval(t *testing.T) {
	old, next := service.Installation{}, service.Installation{}
	old.Digest[0], next.Digest[0] = 0xAB, 0xCD
	for _, ko := range []bool{false, true} {
		for _, review := range []bool{false, true} {
			for _, activity := range []setup.Activity{setup.ActivityIdle, setup.ActivityBusy, setup.ActivityUnknown} {
				for _, answer := range []int{-1, 1, 0} {
					asked := false
					show := func(_ uint32, heading, text string, buttons ...string) int {
						if asked || !slices.Equal(buttons, []string{pick(ko, "Update", "업데이트"), pick(ko, "Cancel", "취소")}) {
							t.Fatal("expected a single question with Cancel last")
						}
						asked = true
						if !strings.Contains(text, pick(ko, "open WinRei Host again", "WinRei Host를 다시 열")) ||
							review && (!strings.Contains(text, "AB00") || !strings.Contains(text, "CD00")) {
							t.Fatal("missing update consequences or digests", text)
						}
						busy := strings.Contains(heading+text, pick(ko, "A command is still running", "실행 중인 명령이 있습니다"))
						unknown := strings.Contains(heading+text, pick(ko, "couldn’t check", "확인하지 못했습니다"))
						if busy != (activity == setup.ActivityBusy) || unknown != (activity == setup.ActivityUnknown) {
							t.Fatal("wrong activity warning", activity, heading, text)
						}
						return answer
					}
					got := approveUpdate(old, next, activity, review, ko, show)
					if asked != (review || activity != setup.ActivityIdle) || got != (!asked || answer == 0) {
						t.Fatal("unexpected approval", activity, review, answer, asked, got)
					}
				}
			}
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

// Every outcome has to survive the exit code, because the elevated process
// says nothing else, and has to lead to the right advice in both languages.
func TestFailure(t *testing.T) {
	start := service.At(service.StepStart, errors.Join(service.ErrStart, windows.ERROR_SERVICE_REQUEST_TIMEOUT))
	port := service.At(service.StepPorts, errors.Join(setup.ErrPorts, windows.WSAEADDRINUSE))
	records := service.At(service.StepRecords, service.ErrPreserved)
	for _, tc := range []struct {
		name, command string
		err           error
		state         state
		number        string
		en, ko        []string
	}{
		{"port", installCommand, port, unchanged, "25-10048", []string{"wasn’t installed", "49731", "Nothing on this PC was changed"}, []string{"설치하지 못했습니다", "49731", "바뀐 것은 없습니다"}},
		{"undone", installCommand, errors.Join(start, setup.ErrUndone), unchanged, "11-1053", []string{"Restart this PC", "Nothing on this PC was changed"}, []string{"다시 시작", "바뀐 것은 없습니다"}},
		{"leftover", installCommand, errors.Join(port, setup.ErrLeftover), partial, "25-10048", []string{"still on this PC", "--machine-remove"}, []string{"남아 있습니다", "--machine-remove"}},
		{"unowned leftover", installCommand, errors.Join(records, setup.ErrLeftover), unverified, "32-0", []string{"Don’t install again", "README.txt"}, []string{"다시 설치하지 말고", "README.txt"}},
		{"manual", removeCommand, errors.Join(records, setup.ErrLeftover, setup.ErrManual), unverified, "32-0", []string{"wasn’t removed", "README.txt"}, []string{"제거하지 못했습니다", "README.txt"}},
		{"kept", updateCommand, errors.Join(start, setup.ErrKept), unchanged, "11-1053", []string{"wasn’t updated", "Nothing on this PC was changed"}, []string{"업데이트하지 못했습니다", "바뀐 것은 없습니다"}},
		{"restored", updateCommand, errors.Join(start, setup.ErrRestored), restored, "11-1053", []string{"previous version is back"}, []string{"이전 버전으로 되돌렸습니다"}},
		{"halfway", updateCommand, errors.Join(start, setup.ErrHalfway, service.ErrPreserved), partial, "11-1053", []string{"stopped halfway", "--machine-remove"}, []string{"중간에 멈췄습니다", "--machine-remove"}},
		{"idle", updateCommand, errors.Join(start, setup.ErrIdle), idle, "11-1053", []string{"already installed", "--machine-remove"}, []string{"이미 설치된", "--machine-remove"}},
		{"startup", updateCommand, errors.Join(setup.ErrCurrent, setup.ErrLogin, service.At(service.StepStartup, windows.ERROR_ACCESS_DENIED)), updated, "29-5", []string{"won’t open by itself", "update is done"}, []string{"저절로 열리지 않습니다", "업데이트는 끝났지만"}},
		{"unknown", installCommand, errors.New("private detail"), unchanged, "21-0", nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := classify(tc.err)
			back := fromExit(uint32(exitCode(err)))
			for _, err := range []error{err, back} {
				f, failed := errors.AsType[*failure](err)
				if !failed || f.state != tc.state || number(f.step, false) != "Error number "+tc.number || number(f.step, true) != "오류 번호 "+tc.number {
					t.Fatalf("%#v", err)
				}
				for ko, wants := range map[bool][]string{false: tc.en, true: tc.ko} {
					heading, text := f.text(tc.command, ko)
					for _, want := range append(wants, tc.number) {
						if !strings.Contains(heading+"\n"+text, want) {
							t.Errorf("%q missing in %s: %s", want, heading, text)
						}
					}
					if strings.Contains(heading+text, "private") || strings.Contains(heading+text, "%!") {
						t.Error(text)
					}
				}
			}
			if strings.Contains(back.Error(), "private") {
				t.Error("detail left the elevated process")
			}
		})
	}
	if err := classify(setup.ErrDeclined); fromExit(uint32(exitCode(err))) != setup.ErrDeclined || fromExit(uint32(exitCode(nil))) != nil {
		t.Error("no failure")
	}
}

// Only our own codes may say what is left on the PC.
func TestForeignExit(t *testing.T) {
	for _, code := range []uint32{1, 2, service.HelperBusy, 0xC0000005, 0xC000013A, 0xFFFFFFFF, uint32(windows.ERROR_ACCESS_DENIED)} {
		f, _ := errors.AsType[*failure](fromExit(code))
		if f == nil || f.state != lost || f.step.Step != service.StepResult || f.step.Code != uint16(code) {
			t.Fatalf("%#x: %#v", code, f)
		}
		for _, ko := range []bool{false, true} {
			if _, text := f.text(installCommand, ko); strings.Contains(text, pick(ko, "changed", "바뀐 것은")) {
				t.Error("claims an unknown result", text)
			}
		}
	}
}

// A person who opened the setup file sees nothing after a success and one
// dialog after a failure. Only a Host that stopped is opened again.
func TestFinish(t *testing.T) {
	restarted := classify(errors.Join(service.ErrStart, setup.ErrRestored))
	for _, tc := range []struct {
		name, command string
		opened, err   error
		retries       []error // results of opening it again
		answers       []int
		wantErr       bool
	}{
		{"installed", installCommand, nil, nil, nil, nil, false},
		{"updated", updateCommand, nil, nil, nil, nil, false},
		{"declined", installCommand, nil, setup.ErrDeclined, nil, nil, true},
		{"removed", removeCommand, nil, nil, nil, []int{0}, false},
		{"failed", installCommand, nil, classify(setup.ErrPorts), nil, []int{0}, true},
		{"restored", updateCommand, nil, restarted, []error{nil}, []int{0}, true},
		{"restored but closed", updateCommand, nil, restarted, []error{windows.ERROR_FILE_NOT_FOUND, nil}, []int{0, 0}, true},
		{"didn't open", installCommand, windows.ERROR_FILE_NOT_FOUND, nil, []error{windows.ERROR_FILE_NOT_FOUND, nil}, []int{0, 0}, false},
		{"didn't open, closed", installCommand, windows.ERROR_FILE_NOT_FOUND, nil, nil, []int{-1}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			retries, answers := tc.retries, tc.answers
			show := func(uint32, string, string, ...string) int {
				if len(answers) == 0 {
					t.Fatal("unexpected dialog")
				}
				n := answers[0]
				answers = answers[1:]
				return n
			}
			open := func() error {
				if len(retries) == 0 {
					t.Fatal("unexpected start")
				}
				err := retries[0]
				retries = retries[1:]
				return err
			}
			err := finish(tc.command, tc.opened, tc.err, false, show, open)
			if (err != nil) != tc.wantErr || (exitCode(err) != 0) != tc.wantErr || len(answers)+len(retries) != 0 {
				t.Fatal(err, "dialogs left", len(answers), "starts left", len(retries))
			}
		})
	}
}

// The elevated options are for the program itself, and nothing works without
// elevation.
func TestMachineOptions(t *testing.T) {
	for _, args := range [][]string{{"--machine-other"}, {installCommand, "--other"}, {installCommand, review, quiet}, {removeCommand, quiet}, {planCommand, quiet}, {removeCommand, quietKO}, {installCommand, quietKO}, {updateCommand, quietKO, review}} {
		if err := machineSetup(args, io.Discard); err == nil || err.Error() != "invalid-options" {
			t.Error(args, err)
		}
	}
	if windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("needs an account without elevation")
	}
	for _, command := range []string{installCommand, updateCommand, removeCommand} {
		f, _ := errors.AsType[*failure](change(command, false, false))
		if f == nil || f.state != unchanged || f.step.Step != service.StepElevate {
			t.Error(command, f)
		}
	}
}

// Without this resource Windows may run the program in a compatibility job,
// where the service refuses to open the approval window, and has no task
// dialogs or sharp text.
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
		t.Fatal("rebuild rsrc_windows_amd64.syso with go run manifest_gen.go", err)
	}
}
