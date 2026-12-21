package main

import (
	"fmt"
	"os"

	"github.com/skt-t1-byungi/winrei/internal/host/hostui"
)

func main() {
	b, err := backend(os.Args[1:])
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
