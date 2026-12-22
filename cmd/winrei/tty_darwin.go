package main

import (
	"os"

	"golang.org/x/sys/unix"
)

func discardInput(tty *os.File) error {
	return unix.IoctlSetPointerInt(int(tty.Fd()), unix.TIOCFLUSH, unix.TCIFLUSH)
}
