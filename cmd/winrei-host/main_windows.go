package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/skt-t1-byungi/winrei/internal/host"
	"github.com/skt-t1-byungi/winrei/internal/host/hostui"
	"github.com/skt-t1-byungi/winrei/internal/host/prereq"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
)

func main() {
	args := os.Args[1:]
	if login, again := loginArgs(args); login != nil {
		if fromInstalled() && selectedLogin(login, prereq.SignedIn) {
			if err := startAtLogin(again, login); err != nil {
				os.Exit(1)
			}
		}
		return
	}
	if len(args) > 0 && (args[0] == "--worker" || args[0] == "--service-panel") {
		// The launcher shows the exit code. A helper has no console.
		if err := runHelper(args); errors.Is(err, host.ErrBusy) {
			os.Exit(service.HelperBusy)
		} else if err != nil {
			fmt.Fprintln(os.Stderr, "helper-unavailable")
			os.Exit(service.HelperExit(err))
		}
		return
	}
	if len(args) == 0 {
		if yes, err := svc.IsWindowsService(); err == nil && yes {
			if serve() != nil {
				os.Exit(1)
			}
			return
		}
		if fromInstalled() {
			if connectHost(false) != nil {
				os.Exit(1)
			}
			return
		}
	}
	// Set by connectHost for its one restart. It skips no check.
	if len(args) == 1 && args[0] == restarted && fromInstalled() {
		if connectHost(true) != nil {
			os.Exit(1)
		}
		return
	}
	if len(args) == 1 && strings.HasPrefix(args[0], "--machine-") {
		var err error
		switch args[0] {
		case "--machine-plan", "--machine-install", "--machine-update", "--machine-remove":
			err = machineSetup(args[0], os.Stdout)
		default:
			err = errors.New("invalid-options")
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(setupExit(err))
		}
		return
	}
	b, err := backend(args)
	if err == nil && b != nil {
		if hostui.Run(b, "WinRei Host", "WinRei Host") != nil {
			fmt.Fprintln(os.Stderr, "host-ui-unavailable")
			os.Exit(1)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func setupExit(err error) int {
	if err == nil {
		return 0
	}
	if errors.Is(err, errReopen) {
		return exitReopen
	}
	return 1
}

// Preserve the sign-in checks across the launcher's one restart outside
// a job. Never strip this prefix for worker, setup or other commands.
func loginArgs(args []string) (login []string, again bool) {
	again = len(args) > 0 && args[0] == restarted
	if again {
		args = args[1:]
	}
	if len(args) == 0 || args[0] != "--sign-in" {
		return nil, false
	}
	return args, again
}

// The machine Run entry is visible to all accounts. Other sessions
// must exit silently, before any service or desktop interaction.
func selectedLogin(args []string, signedIn func(*windows.SID) bool) bool {
	if len(args) != 2 || args[0] != "--sign-in" {
		return false
	}
	sid, err := windows.StringToSid(args[1])
	return err == nil && sid.String() == args[1] && signedIn(sid)
}
