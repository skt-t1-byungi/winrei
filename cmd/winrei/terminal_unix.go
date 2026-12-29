//go:build unix

package main

import (
	"cmp"
	"io"
	"os"

	"golang.org/x/sys/unix"
)

// terminalColumns is 0 unless w is a terminal that can erase a line.
func terminalColumns(w io.Writer) int {
	f, ok := w.(*os.File)
	if !ok || os.Getenv("TERM") == "" || os.Getenv("TERM") == "dumb" {
		return 0
	}
	size, err := unix.IoctlGetWinsize(int(f.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		return 0
	}
	return cmp.Or(int(size.Col), 80)
}
