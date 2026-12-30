package main

import (
	"errors"
	"os"
	"path/filepath"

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
	lang := language()
	command, opened, err := runInstaller(s, lang)
	return finish(command, opened, err, lang, dialog, openHost)
}

// The elevated process checks for running commands under the update lock.
func runInstaller(s setup.Setup, lang string) (command string, opened, err error) {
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
	mode := quiet
	if command == updateCommand {
		mode = quietIn + lang
	}
	h, err := elevate(command, mode)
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
