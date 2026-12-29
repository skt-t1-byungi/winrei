package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"github.com/skt-t1-byungi/winrei/internal/host/setup"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/desktop"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"golang.org/x/sys/windows"
)

// Machine setup is separate from the per-user preview. The plan is the same
// text on the console and in the one approval window.
func machineSetup(command string, out io.Writer) error {
	ctx := context.Background()
	ko := korean()
	elevated := windows.GetCurrentProcessToken().IsElevated()
	switch {
	case command == "--machine-plan":
		p, err := setup.NewPlan(ctx)
		if err != nil {
			return errors.New(explain(err, ko))
		}
		_, err = io.WriteString(out, planText(p, ko))
		return err
	case command != "--machine-install" && fromInstalled():
		// A running program cannot delete or replace its own file.
		return errors.New(pick(ko, "Run a WinRei setup file with this option, not the installed program.", "설치된 프로그램이 아니라 WinRei 설치 파일을 이 옵션으로 실행하세요."))
	case !elevated:
		code, err := elevate(command)
		return afterElevation(command, code, err, ko, openInstalled)
	case command == "--machine-install":
		err := setup.Install(ctx, func(p setup.Plan) bool { return ask(planText(p, ko)) })
		return report(err, ko, pick(ko, "WinRei Host is installed and paused. If its window does not open, double-click C:\\Program Files\\WinRei\\WinReiHost.exe in File Explorer. Resume it there to pair a Mac.", "WinRei Host를 일시 중지 상태로 설치했습니다. 창이 열리지 않으면 파일 탐색기에서 C:\\Program Files\\WinRei\\WinReiHost.exe를 더블클릭하세요. 창에서 다시 시작하면 Mac을 연결할 수 있습니다."))
	case command == "--machine-update":
		err := setup.Update(ctx, func(old, next service.Installation) bool { return ask(updateText(old, next, ko)) })
		return report(err, ko, pick(ko, "WinRei Host was updated. Approved Macs stay connected, and access is paused or resumed as before. If its window does not open, double-click C:\\Program Files\\WinRei\\WinReiHost.exe in File Explorer.", "WinRei Host를 업데이트했습니다. 승인한 Mac과 일시 중지 상태는 그대로입니다. 창이 열리지 않으면 파일 탐색기에서 C:\\Program Files\\WinRei\\WinReiHost.exe를 더블클릭하세요."))
	default:
		err := setup.Remove(ctx, func(dir string) bool { return ask(removalText(dir, ko)) })
		return report(err, ko, pick(ko, "WinRei Host was removed.", "WinRei Host를 제거했습니다."))
	}
}

func korean() bool {
	tags, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	return err == nil && len(tags) > 0 && strings.HasPrefix(strings.ToLower(tags[0]), "ko")
}

func pick(ko bool, en, kr string) string {
	if ko {
		return kr
	}
	return en
}

func planText(p setup.Plan, ko bool) string {
	var b strings.Builder
	line := func(en, kr string, args ...any) { fmt.Fprintf(&b, pick(ko, en, kr)+"\r\n", args...) }
	label := pick(ko, "Private", "개인")
	if p.Network.Public() {
		label = pick(ko, "Public", "공용")
	}
	line("Set up WinRei Host on this PC?", "이 PC에 WinRei Host를 설치할까요?")
	line("", "")
	line("Account: %s (commands from an approved Mac run as this account)", "계정: %s (승인한 Mac의 명령을 이 계정으로 실행)", p.AccountName)
	if p.Administrator {
		line("WARNING: this account is an administrator. An approved Mac may gain full control of this PC. Pause and removal cannot contain a hostile Mac.",
			"주의: 관리자 계정입니다. 승인한 Mac이 이 PC 전체를 제어할 수 있습니다. 악의적인 Mac은 일시 중지나 삭제로 막을 수 없습니다.")
	}
	line("Network: %s (%s), connections accepted here only", "네트워크: %s (%s), 이 네트워크에서만 연결 허용", p.Network.Name, p.Rules[0].Interface)
	line("Windows labels this network %s. The label stays as it is.", "Windows에 '%s' 네트워크로 설정되어 있으며, 설정은 바꾸지 않습니다.", label)
	if p.Network.Public() {
		line("Continue only if you trust everyone on this network.", "이 네트워크의 다른 사용자를 신뢰할 때만 계속하세요.")
	}
	line("", "")
	line("Setup adds:", "추가되는 항목:")
	line("- Program folder %s", "- 프로그램 폴더 %s", p.Dir)
	line("- Windows service WinReiHost with its own limited account and profile folder", "- Windows 서비스 WinReiHost (전용 제한 계정과 프로필 폴더 사용)")
	line("%s", "%s", loginText(ko))
	for _, r := range p.Rules {
		line("- Firewall rule %s: inbound TCP %d, this service, %s, %s profile, local subnet only", "- 방화벽 규칙 %s: 인바운드 TCP %d, 이 서비스만, %s, %s 프로필, 같은 로컬 네트워크만", r.ID, r.Port, r.Interface, r.Profile)
	}
	line("- Discovery on this network under the name \"%s\"", "- 이 네트워크에 \"%s\"라는 이름으로 표시", p.Name)
	line("", "")
	line("Unsigned preview. Program SHA-256: %X", "서명되지 않은 미리보기입니다. 프로그램 SHA-256: %X", p.Digest)
	line("To undo everything, run this program with --machine-remove.", "모두 되돌리려면 이 프로그램을 --machine-remove 옵션으로 실행하세요.")
	return b.String()
}

func loginText(ko bool) string {
	return pick(ko, "WinReiHost starts with Windows. A machine startup entry checks the account at sign-in and opens the worker and tray only for the selected account. A paused Host stays paused.",
		"Windows 시작 시 WinReiHost 서비스가 실행됩니다. PC 시작 프로그램이 로그인 계정을 확인하고 선택한 계정에서만 작업 프로세스와 트레이 앱을 엽니다. 일시 중지 상태는 유지됩니다.")
}

func removalText(dir string, ko bool) string {
	return pick(ko, "Remove WinRei Host?\r\n\r\nFirst quit WinRei Host from its tray icon.\r\n\r\nThis permanently deletes the WinReiHost service, its startup entry, its two firewall rules, "+dir+", this PC's WinRei identity and every approved Mac. Workspaces stay in your profile. Windows may keep the empty profile folder of the service account.",
		"WinRei Host를 제거할까요?\r\n\r\n먼저 알림 영역의 WinRei Host를 종료하세요.\r\n\r\nWinReiHost 서비스, 시작 항목, 방화벽 규칙 2개, "+dir+", 이 PC의 WinRei 식별 정보와 승인한 모든 Mac을 영구 삭제합니다. 작업 폴더는 사용자 프로필에 남습니다. 서비스 계정의 프로필 폴더는 Windows에 남을 수 있습니다.")
}

func updateText(old, next service.Installation, ko bool) string {
	return fmt.Sprintf(pick(ko, "Update WinRei Host?\r\n\r\nThis replaces %s and restarts the WinReiHost service. Approved Macs, the pause state, firewall rules and workspaces stay. Finish running commands first. One that is still running continues, but Macs can’t connect until it ends and you open WinRei Host again.\r\n\r\nIf the new version doesn’t start, the previous one is put back.\r\n\r\nUnsigned preview.\r\nInstalled SHA-256: %X\r\nNew SHA-256: %X",
		"WinRei Host를 업데이트할까요?\r\n\r\n%s 파일을 바꾸고 WinReiHost 서비스를 다시 시작합니다. 승인한 Mac, 일시 중지 상태, 방화벽 규칙, 작업 폴더는 그대로 유지됩니다. 실행 중인 명령이 없을 때 진행하세요. 남은 명령은 계속 실행되지만, 끝난 뒤 WinRei Host를 다시 열어야 Mac이 연결할 수 있습니다.\r\n\r\n새 버전이 시작되지 않으면 이전 버전으로 되돌립니다.\r\n\r\n서명되지 않은 미리보기입니다.\r\n설치된 SHA-256: %X\r\n새 SHA-256: %X"), old.Path, old.Digest, next.Digest) + "\r\n\r\n" + loginText(ko)
}

func explain(err error, ko bool) string {
	text := pick(ko, "Setup could not continue.", "설치를 계속할 수 없습니다.")
	for _, e := range []struct {
		err    error
		en, kr string
	}{
		{setup.ErrUpdating, "An update is already in progress. Wait for it to finish.", "이미 업데이트 중입니다. 완료될 때까지 기다려 주세요."},
		{setup.ErrLogin, "The service is running. Automatic startup is incomplete. Check the WinReiHost startup entry and run --machine-update again.", "서비스가 실행 중이지만 자동 시작 설정을 완료하지 못했습니다. WinReiHost 시작 항목을 확인한 뒤 --machine-update를 다시 실행하세요."},
		{setup.ErrLoginConflict, "Setup left the WinReiHost startup entry unchanged. Check who owns it before trying again.", "기존 WinReiHost 시작 항목을 그대로 두었습니다. 다시 시도하기 전에 이 항목을 등록한 프로그램을 확인하세요."},
		{setup.ErrKept, "Nothing was updated. The installed version keeps running.", "업데이트하지 않았습니다. 설치된 버전이 계속 실행 중입니다."},
		{setup.ErrRestored, "The update failed. The previous version is running again. If its window does not open, double-click C:\\Program Files\\WinRei\\WinReiHost.exe in File Explorer. Until then Macs can’t connect.", "업데이트하지 못해 이전 버전으로 되돌렸습니다. 창이 열리지 않으면 파일 탐색기에서 C:\\Program Files\\WinRei\\WinReiHost.exe를 더블클릭하세요. 창을 열어야 Mac이 연결할 수 있습니다."},
		{setup.ErrHalfway, "The update stopped halfway. Run it again. If that fails too, remove WinRei Host with --machine-remove and install it again.", "업데이트가 중간에 멈췄습니다. 다시 실행하세요. 또 실패하면 --machine-remove 옵션으로 제거한 뒤 다시 설치하세요."},
		{setup.ErrAbsent, "WinRei Host is not installed on this PC.", "이 PC에 WinRei Host가 설치되어 있지 않습니다."},
		{setup.ErrIdle, "This version is already installed, but its service doesn’t start. Remove WinRei Host with --machine-remove and install it again.", "이미 설치된 버전이지만 서비스가 시작되지 않습니다. --machine-remove 옵션으로 제거한 뒤 다시 설치하세요."},
		{setup.ErrCurrent, "This version is already installed and its service is running. If its window does not open, double-click C:\\Program Files\\WinRei\\WinReiHost.exe in File Explorer.", "이미 설치된 버전이고 서비스가 실행 중입니다. 창이 열리지 않으면 파일 탐색기에서 C:\\Program Files\\WinRei\\WinReiHost.exe를 더블클릭하세요."},
		{setup.ErrUndone, "Setup failed and was undone.", "설치에 실패해 되돌렸습니다."},
		{setup.ErrManual, "Something was left in place because setup can’t prove it is WinRei’s. Don’t run setup again. Follow Manual cleanup in packaging/windows/README.md.", "WinRei의 항목인지 확인할 수 없어 일부를 그대로 두었습니다. 설치를 다시 실행하지 말고 packaging/windows/README.md의 Manual cleanup을 따르세요."},
		{service.ErrPreserved, "Something was left in place because setup can’t prove it is WinRei’s. Don’t run setup again. Follow Manual cleanup in packaging/windows/README.md.", "WinRei의 항목인지 확인할 수 없어 일부를 그대로 두었습니다. 설치를 다시 실행하지 말고 packaging/windows/README.md의 Manual cleanup을 따르세요."},
		{setup.ErrLeftover, "Some items could not be removed. Check the error below for access restrictions or files still in use. After resolving it, run --machine-remove again.", "일부 항목을 제거하지 못했습니다. 아래 오류에서 접근 권한이나 사용 중인 파일을 확인하세요. 원인을 해결한 뒤 --machine-remove를 다시 실행하세요."},
		{setup.ErrDeclined, "Nothing was changed.", "변경한 내용이 없습니다."},
		{setup.ErrInstalled, "WinRei Host, or another service with its name, is already on this PC.", "WinRei Host 또는 같은 이름의 서비스가 이미 있습니다."},
		{setup.ErrPorts, "Another program uses port 49731 or 49732.", "다른 프로그램이 49731 또는 49732 포트를 사용 중입니다."},
		{setup.ErrFirewallBlocked, "Windows Firewall is set to block all incoming connections. WinRei does not change that.", "Windows 방화벽이 들어오는 연결을 모두 차단하도록 설정되어 있습니다. WinRei는 이 설정을 바꾸지 않습니다."},
		{setup.ErrFirewallPolicy, "This PC's policy ignores local firewall rules.", "이 PC의 정책이 로컬 방화벽 규칙을 허용하지 않습니다."},
		{setup.ErrChanged, "The account, network or program changed. Start again.", "계정, 네트워크 또는 프로그램이 바뀌었습니다. 다시 시작하세요."},
	} {
		if errors.Is(err, e.err) {
			text = pick(ko, e.en, e.kr)
			break
		}
	}
	return text + "\r\n\r\n" + strings.ReplaceAll(err.Error(), "\n", "\r\n")
}

func box(text string, flags uint32) int32 {
	n, _ := windows.MessageBox(0, windows.StringToUTF16Ptr(strings.ReplaceAll(text, "\x00", "")), windows.StringToUTF16Ptr("WinRei Host"), flags|windows.MB_SETFOREGROUND)
	return n
}

func ask(text string) bool {
	const ok = 1
	return box(text, windows.MB_OKCANCEL|windows.MB_ICONWARNING|windows.MB_DEFBUTTON2) == ok
}

// exitReopen is a failure. The running service still needs its helpers.
const exitReopen = 3

var errReopen = errors.New("update-incomplete")

func afterElevation(command string, code uint32, err error, ko bool, open func() error) error {
	if err != nil || code != 0 {
		failure := errors.New(pick(ko, "The change was not completed.", "변경을 완료하지 못했습니다."))
		if err == nil && command == "--machine-update" && code == exitReopen {
			return errors.Join(failure, open())
		}
		return failure
	}
	if command == "--machine-remove" {
		return nil
	}
	return open()
}

// Only a clean, already-current installation is a successful no-op.
// A joined failure must still reach the caller, even after a rollback.
func setupResult(err error) error {
	switch {
	case err == nil || err == setup.ErrCurrent:
		return nil
	case errors.Is(err, setup.ErrRestored), errors.Is(err, setup.ErrLogin):
		return errReopen
	default:
		return errors.New("machine-setup-failed")
	}
}

func report(err error, ko bool, done string) error {
	if err != nil {
		done = explain(err, ko)
	}
	if result := setupResult(err); result != nil {
		box(done, windows.MB_ICONERROR)
		return result
	}
	box(done, windows.MB_ICONINFORMATION)
	return nil
}

type shellExecuteInfo struct {
	size, mask                        uint32
	window                            windows.HWND
	verb, file, parameters, directory *uint16
	show                              int32
	instance, list                    uintptr
	class                             *uint16
	key                               windows.Handle
	hotkey                            uint32
	icon, process                     windows.Handle
}

// elevate asks Windows for consent and waits for that one process. It
// passes a fixed option and no other data.
func elevate(command string) (uint32, error) {
	exe, err := os.Executable()
	if err != nil {
		return 0, err
	}
	const noClose, normal = 0x40, 1 // SEE_MASK_NOCLOSEPROCESS, SW_SHOWNORMAL
	info := shellExecuteInfo{mask: noClose, verb: windows.StringToUTF16Ptr("runas"), file: windows.StringToUTF16Ptr(exe), parameters: windows.StringToUTF16Ptr(command), show: normal}
	info.size = uint32(unsafe.Sizeof(info))
	if ok, _, err := windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW").Call(uintptr(unsafe.Pointer(&info))); ok == 0 || info.process == 0 {
		return 0, err
	}
	defer windows.CloseHandle(info.process)
	if _, err := windows.WaitForSingleObject(info.process, windows.INFINITE); err != nil {
		return 0, err
	}
	var code uint32
	err = windows.GetExitCodeProcess(info.process, &code)
	return code, err
}

func installedImage() (string, error) {
	root, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	return filepath.Join(root, "WinRei", "WinReiHost.exe"), err
}

func fromInstalled() bool {
	exe, err := os.Executable()
	image, e := installedImage()
	return err == nil && e == nil && strings.EqualFold(exe, image)
}

// openInstalled lets Explorer start the program, so it does not inherit
// this process's elevation, environment or job.
func openInstalled() error {
	path, err := installedImage()
	if err != nil {
		return err
	}
	win, err := windows.GetSystemWindowsDirectory()
	if err != nil {
		return err
	}
	cmd := exec.Command(filepath.Join(win, "explorer.exe"), path)
	if err = cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

const restarted = "--outside-job"

func startAtLogin(again bool, login []string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := service.WaitForStartup(ctx); err != nil {
		box(pick(korean(), "WinReiHost did not start with Windows. Check the service before opening WinRei Host.",
			"Windows 시작 시 WinReiHost 서비스가 실행되지 않았습니다. 서비스를 확인한 뒤 WinRei Host를 여세요."), windows.MB_ICONERROR)
		return err
	}
	return connectHost(again, login...)
}

// connectHost is what the installed program does when a person opens it.
// Windows may wrap a double-clicked program in a job, where the service
// refuses the window with the code. Leave that job at most once.
func connectHost(again bool, login ...string) error {
	ko := korean()
	fail := func(text string, err error) error {
		box(text+"\r\n\r\n"+strings.ReplaceAll(err.Error(), "\n", "\r\n"), windows.MB_ICONERROR)
		return err
	}
	if service.InJob() {
		err := error(windows.ERROR_ACCESS_DENIED)
		if !again && !windows.GetCurrentProcessToken().IsElevated() {
			var path string
			if path, err = installedImage(); err == nil {
				err = service.StartOutsideJob(path, append([]string{restarted}, login...)...)
			}
			if err == nil {
				return nil
			}
		}
		return fail(pick(ko, "Another program started WinRei Host, so it can’t show the window that connects Macs. Double-click C:\\Program Files\\WinRei\\WinReiHost.exe in File Explorer.",
			"다른 프로그램이 WinRei Host를 실행해 Mac을 연결하는 창을 열 수 없습니다. 파일 탐색기에서 C:\\Program Files\\WinRei\\WinReiHost.exe를 더블클릭하세요."), service.At(service.StepStart, err))
	}
	var ready func() error
	if len(login) != 0 {
		ready = desktop.Ready
	}
	watch, err := service.LaunchHelpers(ready)
	if err != nil {
		return fail(pick(ko, "WinRei Host isn’t ready. Check that the WinReiHost service is running and that you are signed in with the account chosen during setup, without \"Run as administrator\".",
			"WinRei Host를 열 수 없습니다. WinReiHost 서비스가 실행 중인지, 설치할 때 선택한 계정으로 로그인했는지 확인하세요. '관리자 권한으로 실행'은 사용하지 마세요."), err)
	}
	// Helpers have no console. Stay long enough to show an early failure.
	ctx, cancel := context.WithTimeout(context.Background(), service.EarlyWindow)
	defer cancel()
	ended := make(chan error, len(watch))
	for _, w := range watch {
		go func() { ended <- w.Early(ctx) }()
	}
	for range watch {
		if err := <-ended; err != nil {
			return fail(pick(ko, "WinRei Host started but closed again.", "WinRei Host가 시작했다가 종료되었습니다."), err)
		}
	}
	return nil
}
