package main

import (
	"errors"
	"fmt"

	"github.com/skt-t1-byungi/winrei/internal/host/setup"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"golang.org/x/sys/windows"
)

// state is what a failed change left on the PC.
type state uint8

const (
	unchanged  state = iota // also after everything was undone
	restored                // the previous version runs again
	updated                 // the new version runs, but not after a sign-in
	idle                    // installed, but its service doesn't run
	partial                 // the same command can finish
	unverified              // a person has to look
	lost                    // the elevated process gave no answer
	unlisted                // update succeeded but Installed apps registration failed
)

var stateNames = [...]string{"nothing was changed", "the previous version is back", "updated without automatic startup", "the installed service doesn't run", "left unfinished", "items left for review", "unknown result", "updated without Installed apps registration"}

// failure is all that the elevated process reports, as its exit code. No
// program without elevation can change that, and the process that waits for
// it knows the user's language.
type failure struct {
	state state
	step  *service.StepError
}

func (f *failure) Unwrap() error { return f.step }

// Error is for the command line. People see text.
func (f *failure) Error() string {
	s := fmt.Sprintf("%s: %v", stateNames[f.state], f.step)
	if cause := f.step.Unwrap(); cause != nil {
		s += ": " + cause.Error()
	}
	return s
}

func classify(err error) error {
	if err == nil || errors.Is(err, setup.ErrDeclined) {
		return err
	}
	f := &failure{}
	f.step, _ = errors.AsType[*service.StepError](service.At(service.StepResult, err))
	switch is := func(target error) bool { return errors.Is(err, target) }; {
	case is(setup.ErrManual), is(setup.ErrLeftover) && is(service.ErrPreserved):
		f.state = unverified
	case is(setup.ErrLeftover), is(setup.ErrHalfway):
		f.state = partial
	case is(setup.ErrIdle):
		f.state = idle
	case is(setup.ErrApps):
		f.state = unlisted
	case is(setup.ErrLogin):
		f.state = updated
	case is(setup.ErrRestored):
		f.state = restored
	}
	return f
}

func exitCode(err error) int {
	f, failed := errors.AsType[*failure](err)
	switch {
	case err == nil:
		return 0
	case failed:
		return int(f.state)<<24 | int(f.step.Step)<<16 | int(f.step.Code)
	case errors.Is(err, setup.ErrDeclined):
		return int(windows.ERROR_CANCELLED)
	}
	return 1
}

// fromExit reverses exitCode. A crash or a kill has a code of its own.
func fromExit(code uint32) error {
	step, state := service.Step(code>>16), state(code>>24)
	switch {
	case code == 0:
		return nil
	case code == uint32(windows.ERROR_CANCELLED):
		return setup.ErrDeclined
	case step == 0 || state == lost || state > unlisted:
		step, state = service.StepResult, lost
	}
	return &failure{state, &service.StepError{Step: step, Code: uint16(code)}}
}

// advice says what went wrong and what to do about it, by step. Everything
// else is about the service, which has steps of its own.
var advice = map[service.Step][2]string{
	service.StepElevate:   {"Setup didn’t get administrator rights. Try again.", "관리자 권한을 받지 못했습니다. 다시 시도하세요."},
	service.StepResult:    {"Setup ended before it was done. Try again.", "끝나기 전에 멈췄습니다. 다시 시도하세요."},
	service.StepPlan:      {"Setup couldn’t read this PC’s account or its own file. Restart this PC and try again.", "이 PC의 계정이나 설치 파일을 확인하지 못했습니다. PC를 다시 시작한 뒤 다시 시도하세요."},
	service.StepRoute:     {"Setup found no network to use. Turn off any VPN, connect this PC to the same network as your Mac and try again.", "쓸 수 있는 네트워크를 찾지 못했습니다. VPN을 끄고 Mac과 같은 네트워크에 연결한 뒤 다시 시도하세요."},
	service.StepInstalled: {"WinRei Host is already on this PC. Open the setup file to update it.", "WinRei Host가 이미 있습니다. 설치 파일을 열면 업데이트합니다."},
	service.StepPorts:     {"Another program uses port 49731 or 49732. Close it and try again.", "다른 프로그램이 포트 49731이나 49732를 쓰고 있습니다. 그 프로그램을 끝낸 뒤 다시 시도하세요."},
	service.StepBlocked:   {"Windows Firewall blocks all incoming connections, so no Mac could connect. Change that setting and try again.", "Windows 방화벽이 들어오는 연결을 모두 막고 있어 Mac이 연결할 수 없습니다. 이 설정을 바꾼 뒤 다시 시도하세요."},
	service.StepPolicy:    {"A policy on this PC ignores new firewall rules. Ask the person who manages this PC.", "이 PC의 정책이 새 방화벽 규칙을 막고 있습니다. PC 관리자에게 문의하세요."},
	service.StepRules:     {"Setup couldn’t add its firewall rules. Look for “WinRei Host” in Windows Firewall, then try again.", "방화벽 규칙을 추가하지 못했습니다. Windows 방화벽에 ‘WinRei Host’ 규칙이 남아 있는지 확인한 뒤 다시 시도하세요."},
	service.StepStartup:   {"Setup couldn’t use the startup entry “WinReiHost”. Check whether another program added it, then try again.", "시작 항목 ‘WinReiHost’를 쓸 수 없습니다. 다른 프로그램이 등록한 것인지 확인한 뒤 다시 시도하세요."},
	service.StepBusy:      {"A command is running. Wait until it finishes, then try removing WinRei Host again.", "명령을 실행 중입니다. 끝난 뒤 WinRei Host를 다시 제거하세요."},
	service.StepUpdating:  {"Another installation, update or removal is in progress. Try again when it finishes.", "설치, 업데이트 또는 제거가 진행 중입니다. 끝나면 다시 시도하세요."},
	service.StepAbsent:    {"WinRei Host isn’t on this PC. Open the setup file to install it.", "이 PC에 WinRei Host가 없습니다. 설치 파일을 열면 설치합니다."},
	service.StepRecords:   {"WinRei Host on this PC is incomplete or was changed. See “If setup can’t continue” in README.txt or NOTICES.txt.", "이 PC의 WinRei Host가 온전하지 않거나 바뀌었습니다. README.txt나 NOTICES.txt의 ‘설치할 수 없을 때’를 보세요."},
	service.StepFiles:     {"Setup couldn’t write its files. Check the free space and your security software, then try again.", "파일을 쓰지 못했습니다. 남은 공간과 보안 프로그램을 확인한 뒤 다시 시도하세요."},
	service.StepChanged:   {"The account, the network or the setup file changed meanwhile. Try again.", "그사이 계정이나 네트워크, 설치 파일이 바뀌었습니다. 다시 시도하세요."},
	service.StepPreview:   {"The earlier WinRei preview is still installed for this account. Quit it, run its setup file with --uninstall and try again.", "이 계정에 예전 WinRei 미리보기가 남아 있습니다. 종료하고 그 설치 파일을 --uninstall 옵션으로 실행한 뒤 다시 시도하세요."},
	service.StepOrdinary:  {"Open the setup file without “Run as administrator”. Windows asks for approval when it is needed.", "설치 파일을 ‘관리자 권한으로 실행’하지 말고 그냥 여세요. 필요할 때 Windows가 승인을 묻습니다."},
}

func (f *failure) text(command, lang string) (heading, text string) {
	switch {
	case f.state == updated:
		heading = pick(lang, "WinRei Host won’t open by itself", "WinRei Host가 저절로 열리지 않습니다")
	case f.state == unlisted:
		heading = pick(lang, "WinRei Host was updated", "WinRei Host를 업데이트했습니다")
	case command == updateCommand:
		heading = pick(lang, "WinRei Host wasn’t updated", "업데이트하지 못했습니다")
	case command == removeCommand:
		heading = pick(lang, "WinRei Host wasn’t removed", "제거하지 못했습니다")
	default:
		heading = pick(lang, "WinRei Host wasn’t installed", "설치하지 못했습니다")
	}
	step := f.step.Step
	if step == service.StepSelection || step == service.StepReceipt {
		step = service.StepRecords
	}
	why, known := advice[step]
	if !known {
		why = [2]string{"The WinRei service isn’t responding. Restart this PC and try again.", "WinRei 서비스가 응답하지 않습니다. PC를 다시 시작한 뒤 다시 시도하세요."}
	}
	reason := pick(lang, why[0], why[1])
	switch {
	case f.state == unchanged:
		text = reason + "\r\n\r\n" + pick(lang, "Nothing on this PC was changed.", "이 PC에서 바뀐 것은 없습니다.")
	case f.state == restored:
		text = reason + "\r\n\r\n" + pick(lang, "The previous version is back.", "이전 버전으로 되돌렸습니다.")
	case f.state == updated:
		text = pick(lang, "The update is done, but WinRei Host won’t open when you sign in. Open the setup file again to finish.", "업데이트는 끝났지만 로그인할 때 WinRei Host가 열리지 않습니다. 설치 파일을 다시 열어 마무리하세요.")
	case f.state == idle:
		text = pick(lang, "This version is already installed, but its service doesn’t start. Restart this PC. If that doesn’t help, run the setup file with --machine-remove and install again.",
			"이미 설치된 버전이지만 서비스가 시작되지 않습니다. PC를 다시 시작하세요. 그래도 안 되면 설치 파일을 --machine-remove 옵션으로 실행해 제거한 뒤 다시 설치하세요.")
	case f.state == partial && command == updateCommand:
		text = pick(lang, "The update stopped halfway. Open the setup file again. If that fails too, run it with --machine-remove and install again.",
			"업데이트가 중간에 멈췄습니다. 설치 파일을 다시 여세요. 또 실패하면 --machine-remove 옵션으로 실행해 제거한 뒤 다시 설치하세요.")
	case f.state == unlisted:
		text = pick(lang, "WinRei Host was updated but Windows couldn’t list it in Installed apps. Open the setup file again to finish.", "업데이트는 끝났지만 Windows의 설치된 앱에 등록하지 못했습니다. 설치 파일을 다시 열어 마무리하세요.")
	case f.state == partial && command == removeCommand:
		text = pick(lang, "Restart this PC and try removing WinRei Host again from Installed apps. If it isn’t listed, run the setup file with --machine-remove.", "PC를 다시 시작하고 설치된 앱에서 WinRei Host를 다시 제거하세요. 목록에 없으면 설치 파일을 --machine-remove 옵션으로 실행하세요.")
	case f.state == partial:
		text = pick(lang, "Some items are still on this PC. Restart it, then run the setup file with --machine-remove.",
			"일부 항목이 이 PC에 남아 있습니다. PC를 다시 시작한 뒤 설치 파일을 --machine-remove 옵션으로 실행하세요.")
	case f.state == unverified:
		text = pick(lang, "Some items stayed, because they may not be WinRei’s. Don’t install again yet. See “If setup can’t continue” in README.txt or NOTICES.txt.",
			"WinRei의 것인지 확실하지 않은 항목은 그대로 두었습니다. 아직 다시 설치하지 말고 README.txt나 NOTICES.txt의 ‘설치할 수 없을 때’를 보세요.")
	default:
		text = reason
	}
	return heading, text + "\r\n\r\n" + number(f.step, lang)
}

// number is what a person passes on when asking for help. The table is in
// packaging/windows/README.md.
func number(e *service.StepError, lang string) string {
	return fmt.Sprintf(pick(lang, "Error number %d-%d", "오류 번호 %d-%d"), e.Step, e.Code)
}

// showFailure tells a person why WinRei Host did not open. text is a complete
// sentence that says what to do.
func showFailure(text string, err error) {
	lang := language()
	// The service manager marks no step itself.
	e, _ := errors.AsType[*service.StepError](service.At(service.StepConnect, err))
	dialog(iconError, pick(lang, "WinRei Host can’t open", "WinRei Host를 열 수 없습니다"), text+"\r\n\r\n"+number(e, lang), pick(lang, "Close", "닫기"))
}
