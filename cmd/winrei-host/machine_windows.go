package main

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/skt-t1-byungi/winrei/internal/host/locale"
	"github.com/skt-t1-byungi/winrei/internal/host/setup"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"golang.org/x/sys/windows"
)

const (
	planCommand    = "--machine-plan"
	installCommand = "--machine-install"
	updateCommand  = "--machine-update"
	removeCommand  = "--machine-remove"

	// The program adds one of these for the elevated process.
	review   = "--review"  // show every detail and ask first
	reviewIn = "--review-" // and in this language, which another administrator may not use
	quiet    = "--quiet"   // ask only if an update could interrupt work
	quietIn  = "--quiet-"  // and in this language
)

// machineSetup is the command line. It is separate from the per-user preview.
func machineSetup(args []string, out io.Writer) error {
	lang, command, elevated := language(), args[0], windows.GetCurrentProcessToken().IsElevated()
	mode := strings.Join(args[1:], " ")
	if tag, ok := strings.CutPrefix(mode, quietIn); ok && command == updateCommand && slices.Contains(locale.Tags(), tag) {
		lang, mode = tag, quiet
	} else if tag, ok := strings.CutPrefix(mode, reviewIn); ok && slices.Contains(locale.Tags(), tag) {
		lang, mode = tag, review
	}
	switch {
	case command == planCommand && mode == "":
		p, err := setup.NewPlan(context.Background())
		if err != nil {
			return classify(err)
		}
		_, err = io.WriteString(out, planText(p, lang))
		return err
	case !slices.Contains([]string{installCommand, updateCommand, removeCommand}, command), mode != "" && mode != review && mode != quiet, command == removeCommand && mode == quiet:
		return errors.New("invalid-options")
	case command == updateCommand && fromInstalled():
		// An update must come from the new file.
		return errors.New("run a WinRei setup file with this option, not the installed program")
	}
	// Settings can start us with our own installation directory as the
	// working directory. Release it in both processes before removal.
	if command == removeCommand && fromInstalled() {
		sys, err := windows.GetSystemDirectory()
		if err == nil {
			err = os.Chdir(sys)
		}
		if err != nil {
			return finish(command, nil, classify(service.At(service.StepPlan, err)), lang, dialog, openHost)
		}
	}
	if mode != "" {
		return change(command, mode == review, lang)
	}
	var err, opened error
	if elevated {
		err = change(command, true, lang)
	} else {
		var h windows.Handle
		if h, err = elevate(command, reviewIn+lang); err == nil {
			err = result(h)
		}
	}
	if err == nil && command != removeCommand {
		opened = openHost()
	}
	return finish(command, opened, err, lang, dialog, openHost)
}

// change needs elevation and shows nothing but the review. The process that
// waits for it tells the user how it ended.
func change(command string, ask bool, lang string) error {
	// Hold one machine-wide guard through consent and cleanup, including
	// removal retries after the selection record has gone.
	if windows.GetCurrentProcessToken().IsElevated() {
		guard, err := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr(`Global\WinReiHost-MachineSetup`))
		if guard != 0 {
			defer windows.CloseHandle(guard)
		}
		if err != nil {
			return classify(service.At(service.StepUpdating, err))
		}
	}
	agreed := func(text, action string) bool {
		question, details, _ := strings.Cut(text, "\r\n\r\n")
		return !ask || dialog(iconWarning, question, details, action, pick(lang, "Cancel", "취소")) == 0
	}
	ctx := context.Background()
	var err error
	switch command {
	case installCommand:
		err = setup.Install(ctx, func(p setup.Plan) bool { return agreed(planText(p, lang), pick(lang, "Install", "설치")) })
	case updateCommand:
		err = setup.Update(ctx, func(old, next service.Installation, activity setup.Activity) bool {
			return approveUpdate(old, next, activity, ask, lang, dialog)
		})
		// Only a clean, already current installation is a success. A failure
		// joined to it must still reach the user.
		if err == setup.ErrCurrent {
			err = nil
		}
	default:
		err = setup.Remove(ctx, func(dir, backup string, activity setup.Activity) bool {
			return approveRemoval(dir, backup, activity, lang, dialog)
		})
	}
	return classify(err)
}

type show func(icon uint32, heading, text string, buttons ...string) int

// finish says nothing about a success that shows itself: WinRei Host is open.
// opened is the result of that first attempt.
func finish(command string, opened, err error, lang string, show show, open func() error) error {
	f, failed := errors.AsType[*failure](err)
	heading := pick(lang, "WinRei Host was installed", "WinRei Host를 설치했습니다")
	if command == updateCommand {
		heading = pick(lang, "WinRei Host was updated", "WinRei Host를 업데이트했습니다")
	}
	switch {
	case failed:
		title, text := f.text(command, lang)
		show(iconError, title, text, pick(lang, "Close", "닫기"))
		if f.state != restored && f.state != updated && f.state != unlisted {
			return err
		}
		// The service runs again and needs its helpers.
		heading, opened = pick(lang, "WinRei Host isn’t open", "WinRei Host가 닫혀 있습니다"), open()
	case err != nil: // the user said no
		return err
	case command == removeCommand:
		show(iconInfo, pick(lang, "WinRei Host was removed", "WinRei Host를 제거했습니다"), "", pick(lang, "Close", "닫기"))
	}
	for opened != nil && show(iconInfo, heading, pick(lang, "Its window didn’t open by itself. Open it here.", "창이 저절로 열리지 않았습니다. 아래 단추로 여세요."), pick(lang, "Open WinRei Host", "WinRei Host 열기")) == 0 {
		opened = open()
	}
	return errors.Join(err, opened)
}

// openHost waits until the program has started. From then on it reports its
// own failures.
func openHost() error {
	before := hosts()
	if err := openInstalled(); err != nil {
		return err
	}
	for range 100 {
		time.Sleep(200 * time.Millisecond)
		if slices.ContainsFunc(hosts(), func(id uint32) bool { return !slices.Contains(before, id) }) {
			return nil
		}
	}
	return errors.New("WinRei Host did not start")
}

// hosts lists the running programs of the installed Host in this session.
func hosts() (ids []uint32) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snapshot)
	session := func(id uint32) (n uint32) { windows.ProcessIdToSessionId(id, &n); return n }
	e := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snapshot, &e); err == nil; err = windows.Process32Next(snapshot, &e) {
		if strings.EqualFold(windows.UTF16ToString(e.ExeFile[:]), "WinReiHost.exe") && session(e.ProcessID) == session(windows.GetCurrentProcessId()) {
			ids = append(ids, e.ProcessID)
		}
	}
	return ids
}

//go:embed words.json
var translations []byte

// words has the texts of this program by their English, for the languages
// that don't stand beside it in the code.
var words = sync.OnceValue(func() (m map[string]map[string]string) {
	if err := json.Unmarshal(translations, &m); err != nil {
		panic(err)
	}
	return m
})

// language is the one the Host's window shows. The elevated process has no
// window.
func language() string {
	tags, _ := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	return locale.For(tags...).Tag
}

func pick(lang, en, ko string) string {
	switch lang {
	case "en":
		return en
	case "ko":
		return ko
	}
	return cmp.Or(words()[en][lang], en)
}

func planText(p setup.Plan, lang string) string {
	var b strings.Builder
	line := func(en, kr string, args ...any) { fmt.Fprintf(&b, pick(lang, en, kr)+"\r\n", args...) }
	label := pick(lang, "Private", "개인")
	if p.Network.Public() {
		label = pick(lang, "Public", "공용")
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
	b.WriteString("- " + loginText(lang) + "\r\n")
	b.WriteString("- " + appsText(lang) + "\r\n")
	for _, r := range p.Rules {
		line("- Firewall rule %s: inbound TCP %d, this service, %s, %s profile, local subnet only", "- 방화벽 규칙 %s: 인바운드 TCP %d, 이 서비스만, %s, %s 프로필, 같은 로컬 네트워크만", r.ID, r.Port, r.Interface, r.Profile)
	}
	// The rest of a neutral name comes from an ID that does not exist yet.
	computer, _ := os.Hostname()
	line("- Discovery on this network under the name \"%s\"", "- 이 네트워크에 \"%s\"라는 이름으로 표시", p.Network.PublicName(computer, "…"))
	line("", "")
	line("Unsigned preview. Program SHA-256: %X", "서명되지 않은 미리보기입니다. 프로그램 SHA-256: %X", p.Digest)
	line("Remove WinRei Host from Installed apps in Windows Settings or run this program with --machine-remove.", "Windows 설정의 설치된 앱에서 WinRei Host를 제거하거나 이 프로그램을 --machine-remove 옵션으로 실행하세요.")
	return b.String()
}

func appsText(lang string) string {
	return pick(lang, "Setup lists WinRei Host in Installed apps for all users on this PC.", "이 PC의 모든 사용자가 ‘설치된 앱’에서 WinRei Host를 볼 수 있도록 등록합니다.")
}

func loginText(lang string) string {
	return pick(lang, "WinReiHost starts with Windows. A machine startup entry checks the account at sign-in and opens the worker and tray only for the selected account. A paused Host stays paused.",
		"Windows 시작 시 WinReiHost 서비스가 실행됩니다. PC 시작 프로그램이 로그인 계정을 확인하고 선택한 계정에서만 작업 프로세스와 트레이 앱을 엽니다. 일시 중지 상태는 유지됩니다.")
}

func approveRemoval(dir, backup string, activity setup.Activity, lang string, show show) bool {
	if activity == setup.ActivityBusy {
		return false
	}
	title := pick(lang, "Remove WinRei Host?", "WinRei Host를 제거할까요?")
	details := fmt.Sprintf(pick(lang, "This disconnects all Macs and deletes this PC’s WinRei identity, the WinReiHost service, its startup entry, two firewall rules and %s.\r\n\r\nProject copies stay on this PC. Windows may delete the last program file on the next restart.", "모든 Mac의 연결이 해제됩니다. 이 PC의 WinRei 식별 정보, WinReiHost 서비스, 시작 항목, 방화벽 규칙 2개와 %s 폴더가 삭제됩니다.\r\n\r\n프로젝트 사본은 PC에 남습니다. 마지막 프로그램 파일은 Windows를 다시 시작할 때 삭제될 수 있습니다."), dir)
	if backup != "" {
		details += "\r\n\r\n" + fmt.Sprintf(pick(lang, "Setup couldn’t verify the replacement program. It will be kept at %s.", "교체된 프로그램을 확인하지 못했습니다. 이 파일은 %s에 보관합니다."), backup)
	}
	if activity != setup.ActivityIdle {
		details = pick(lang, "Setup couldn’t check for running commands", "실행 중인 명령이 있는지 확인하지 못했습니다") + "\r\n\r\n" + details
	}
	return show(iconWarning, title, details, pick(lang, "Remove", "제거"), pick(lang, "Cancel", "취소")) == 0
}

// The command line always asks once with both digests. Double-click setup
// can skip the question only if the selected worker is known to be idle.
func approveUpdate(old, next service.Installation, activity setup.Activity, review bool, lang string, show show) bool {
	if !review && activity == setup.ActivityIdle {
		return true
	}
	heading := pick(lang, "Setup couldn’t check for running commands", "실행 중인 명령이 있는지 확인하지 못했습니다")
	if activity == setup.ActivityBusy {
		heading = pick(lang, "A command is still running", "실행 중인 명령이 있습니다")
	}
	text := pick(lang, "If you update now, any running command continues, but Macs can’t use this PC until it ends and you open WinRei Host again.",
		"지금 업데이트해도 실행 중인 명령은 계속됩니다. 하지만 명령이 끝나고 WinRei Host를 다시 열 때까지 Mac이 이 PC를 쓸 수 없습니다.")
	if review {
		question, details, _ := strings.Cut(updateText(old, next, lang), "\r\n\r\n")
		if activity != setup.ActivityIdle {
			details = heading + "\r\n\r\n" + details
		}
		heading, text = question, details
	}
	return show(iconWarning, heading, text, pick(lang, "Update", "업데이트"), pick(lang, "Cancel", "취소")) == 0
}

func updateText(old, next service.Installation, lang string) string {
	return fmt.Sprintf(pick(lang, "Update WinRei Host?\r\n\r\nThis replaces %s and restarts the WinReiHost service. Approved Macs, the pause state, firewall rules and workspaces stay. Finish running commands first. One that is still running continues, but Macs can’t connect until it ends and you open WinRei Host again.\r\n\r\nIf the new version doesn’t start, the previous one is put back.\r\n\r\nUnsigned preview.\r\nInstalled SHA-256: %X\r\nNew SHA-256: %X",
		"WinRei Host를 업데이트할까요?\r\n\r\n%s 파일을 바꾸고 WinReiHost 서비스를 다시 시작합니다. 승인한 Mac, 일시 중지 상태, 방화벽 규칙, 작업 폴더는 그대로 유지됩니다. 실행 중인 명령이 없을 때 진행하세요. 남은 명령은 계속 실행되지만, 끝난 뒤 WinRei Host를 다시 열어야 Mac이 연결할 수 있습니다.\r\n\r\n새 버전이 시작되지 않으면 이전 버전으로 되돌립니다.\r\n\r\n서명되지 않은 미리보기입니다.\r\n설치된 SHA-256: %X\r\n새 SHA-256: %X"), old.Path, old.Digest, next.Digest) + "\r\n\r\n" + loginText(lang) + "\r\n" + appsText(lang)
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

// elevate asks Windows for consent and starts this same file. It passes fixed
// options and no other data.
func elevate(command, mode string) (windows.Handle, error) {
	exe, err := os.Executable()
	if err != nil {
		return 0, classify(service.At(service.StepElevate, err))
	}
	const noClose, normal = 0x40, 1 // SEE_MASK_NOCLOSEPROCESS, SW_SHOWNORMAL
	info := shellExecuteInfo{mask: noClose, verb: windows.StringToUTF16Ptr("runas"), file: windows.StringToUTF16Ptr(exe), parameters: windows.StringToUTF16Ptr(command + " " + mode), show: normal}
	info.size = uint32(unsafe.Sizeof(info))
	ok, _, err := windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW").Call(uintptr(unsafe.Pointer(&info)))
	switch {
	case ok != 0 && info.process != 0:
		return info.process, nil
	case errors.Is(err, windows.ERROR_CANCELLED):
		return 0, setup.ErrDeclined
	}
	return 0, classify(service.At(service.StepElevate, err))
}

// result waits for the elevated process and closes its handle.
func result(h windows.Handle) error {
	defer windows.CloseHandle(h)
	var code uint32
	_, err := windows.WaitForSingleObject(h, windows.INFINITE)
	if err == nil {
		err = windows.GetExitCodeProcess(h, &code)
	}
	if err != nil {
		return &failure{lost, service.At(service.StepResult, err).(*service.StepError)}
	}
	return fromExit(code)
}
