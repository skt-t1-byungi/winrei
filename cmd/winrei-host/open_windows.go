package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/host/hostui"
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
		showFailure(pick(language(), "The WinRei service did not start with Windows. Restart this PC.",
			"WinRei 서비스가 Windows와 함께 시작되지 않았습니다. PC를 다시 시작하세요."), err)
		return err
	}
	return connectHost(again, login...)
}

// connectHost is what the installed program does when a person opens it or
// signs in. Windows may wrap a double-clicked program in a job, where the
// service refuses the window with the code. Leave that job at most once.
// This process then stays until the user quits the window. See service.Keep.
func connectHost(again bool, login ...string) error {
	lang := language()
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
		return fail(pick(lang, "Another program started WinRei Host, so it can’t show the window that connects Macs. Double-click C:\\Program Files\\WinRei\\WinReiHost.exe in File Explorer.",
			"다른 프로그램이 WinRei Host를 실행해 Mac을 연결하는 창을 열 수 없습니다. 파일 탐색기에서 C:\\Program Files\\WinRei\\WinReiHost.exe를 더블클릭하세요."), service.At(service.StepStart, err))
	}
	// Nobody asked for the window at sign-in, so only the icon appears.
	var ready func() error
	var shown []string
	if len(login) != 0 {
		ready, shown = desktop.Ready, []string{hostui.TrayOnly}
	}
	// Helpers have no console. Stay long enough to show an early failure.
	early, cancel := context.WithTimeout(context.Background(), service.EarlyWindow)
	defer cancel()
	worker, panel, err := service.LaunchHelpers(ready, shown...)
	if err != nil {
		return fail(pick(lang, "WinRei Host couldn’t reach its service. Sign in with the account chosen during setup and open it without “Run as administrator”. If that doesn’t help, restart this PC.",
			"WinRei 서비스에 연결하지 못했습니다. 설치할 때 고른 계정으로 로그인해 ‘관리자 권한으로 실행’하지 말고 여세요. 그래도 열리지 않으면 PC를 다시 시작하세요."), err)
	}
	var once sync.Once
	closed := func(err error) {
		once.Do(func() {
			fail(pick(lang, "WinRei Host opened and closed again. Open it once more. If that doesn’t help, restart this PC.",
				"WinRei Host가 열렸다가 바로 닫혔습니다. 다시 여세요. 그래도 닫히면 PC를 다시 시작하세요."), err)
		})
	}
	var watching sync.WaitGroup
	defer watching.Wait()
	if worker != nil {
		watching.Go(func() {
			if err := worker.Early(early); err != nil {
				closed(err)
			}
		})
	}
	if err = service.Keep(desktop.Ready, worker, panel, shown, hostui.TrayOnly); err != nil {
		closed(err)
	}
	return err
}
