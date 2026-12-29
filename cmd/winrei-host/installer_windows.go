package main

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/skt-t1-byungi/winrei/internal/host/hostui"
	"github.com/skt-t1-byungi/winrei/internal/host/setup"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"golang.org/x/sys/windows"
)

// This read-only check selects a review page, never proof of ownership.
// The elevated installer validates the plan or receipts again before writing.
func installerAction(preview, dir string, present func() (bool, error)) (string, error) {
	if _, err := os.Lstat(preview); !errors.Is(err, os.ErrNotExist) {
		return "", setup.ErrConflict
	}
	found, err := present()
	if err != nil {
		return "", err
	}
	info, err := os.Lstat(dir)
	switch {
	case !found && errors.Is(err, os.ErrNotExist):
		return "--machine-install", nil
	case found && err == nil && info.IsDir() && info.Mode()&os.ModeSymlink == 0:
		return "--machine-update", nil
	default:
		return "", setup.ErrManual
	}
}

func launchInstaller(s setup.Setup) error {
	ko := korean()
	path, err := installedImage()
	if err != nil {
		return report(err, ko, "")
	}
	if windows.GetCurrentProcessToken().IsElevated() {
		box(pick(ko, "Open the setup file normally from File Explorer. Setup will request administrator approval when needed.",
			"파일 탐색기에서 설치 파일을 일반 권한으로 여세요. 필요한 단계에서 관리자 승인을 요청합니다."), windows.MB_ICONWARNING)
		return setup.ErrDeclined
	}
	check := func() (string, error) {
		return installerAction(s.Executable(), filepath.Dir(path), service.Present)
	}
	action, err := check()
	if errors.Is(err, setup.ErrConflict) {
		box(pick(ko, "Check the per-user WinRei preview first. Quit its tray app and use its original installer with --uninstall before setting up the PC. No files were changed.",
			"사용자용 WinRei 미리보기를 확인하세요. 알림 영역에서 미리보기를 종료하고 기존 설치 파일의 --uninstall 옵션으로 제거한 후 다시 시도하세요. 파일은 변경되지 않았습니다."), windows.MB_ICONWARNING)
		return err
	}
	if err != nil {
		return report(err, ko, "")
	}
	review, err := hostui.ReviewSetup(action == "--machine-update")
	if err != nil {
		return report(err, ko, "")
	}
	if !review {
		return setup.ErrDeclined
	}
	if next, err := check(); err != nil || next != action {
		return report(setup.ErrChanged, ko, "")
	}
	return machineSetup(action, os.Stdout)
}
