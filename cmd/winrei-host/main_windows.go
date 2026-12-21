package main

import (
	"fmt"
	"os"

	"github.com/skt-t1-byungi/winrei/internal/host/hostui"
)

func main() {
	args := os.Args[1:]
	if len(args) > 0 && (args[0] == "--worker" || args[0] == "--service-panel") {
		if runHelper(args) != nil {
			fmt.Fprintln(os.Stderr, "helper-unavailable")
			os.Exit(1)
		}
		return
	}
	b, err := backend(args)
	if err == nil && b != nil {
		if hostui.Run(b, "WinRei Host") != nil {
			fmt.Fprintln(os.Stderr, "host-ui-unavailable")
			os.Exit(1)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
