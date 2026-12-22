package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/skt-t1-byungi/winrei/internal/host"
	"github.com/skt-t1-byungi/winrei/internal/host/hostui"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"golang.org/x/sys/windows/svc"
)

func main() {
	args := os.Args[1:]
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
			if errors.Is(err, errReopen) {
				os.Exit(exitReopen)
			}
			os.Exit(1)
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
