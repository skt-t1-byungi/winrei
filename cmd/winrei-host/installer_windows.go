package main

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/skt-t1-byungi/winrei/internal/host"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/hostui"
	"github.com/skt-t1-byungi/winrei/internal/host/setup"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"golang.org/x/sys/windows"
)

// This read-only check selects what to do, never proof of ownership. The
// elevated installer validates the plan or receipts again before writing.
func installerAction(preview setup.Setup, dir string, present func() (bool, error)) (string, error) {
	if err := preview.CheckNoPreview(); err != nil {
		return "", service.At(service.StepPreview, err)
	}
	found, err := present()
	if err != nil {
		return "", service.At(service.StepService, err)
	}
	info, err := os.Lstat(dir)
	switch {
	case !found && errors.Is(err, os.ErrNotExist):
		return installCommand, nil
	case found && err == nil && info.IsDir() && info.Mode()&os.ModeSymlink == 0:
		return updateCommand, nil
	default:
		return "", service.At(service.StepRecords, service.ErrPreserved)
	}
}

// launchInstaller is what opening the setup file does.
func launchInstaller(s setup.Setup) error {
	ko := korean()
	command, opened, err := runInstaller(s, ko)
	return finish(command, opened, err, ko, dialog, openHost)
}

// runInstaller has no question of its own except before an update that would
// keep Macs out. The approval by Windows is the only other one.
func runInstaller(s setup.Setup, ko bool) (command string, opened, err error) {
	// A second copy would find a half-finished installation.
	one, err := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr(`Local\WinRei-Setup`))
	defer windows.CloseHandle(one)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return "", nil, setup.ErrDeclined
	}
	if windows.GetCurrentProcessToken().IsElevated() {
		return "", nil, classify(service.At(service.StepOrdinary, access.ErrDenied))
	}
	path, err := installedImage()
	if err == nil {
		command, err = installerAction(s, filepath.Dir(path), service.Present)
	}
	if err != nil {
		return "", nil, classify(err)
	}
	if command == updateCommand && host.InUse() && !updateAnyway(ko) {
		return command, nil, setup.ErrDeclined
	}
	h, err := elevate(command, quiet)
	if err != nil {
		return command, nil, err
	}
	hostui.ShowProgress(command == updateCommand, func() {
		if err = result(h); err == nil {
			opened = openHost()
		}
	})
	return command, opened, err
}

func updateAnyway(ko bool) bool {
	return dialog(iconInfo, pick(ko, "A command is still running", "실행 중인 명령이 있습니다"),
		pick(ko, "If you update now, the command keeps running, but Macs can’t use this PC until it ends and you open WinRei Host again.",
			"지금 업데이트해도 그 명령은 계속 실행됩니다. 하지만 명령이 끝나고 WinRei Host를 다시 열 때까지 Mac이 이 PC를 쓸 수 없습니다."),
		pick(ko, "Update", "업데이트"), pick(ko, "Cancel", "취소")) == 0
}
