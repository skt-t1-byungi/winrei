package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/platform/windows/desktop"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"golang.org/x/sys/windows"
)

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
		showFailure(text, err)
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
