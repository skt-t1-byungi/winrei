package main

import (
	"os"
	"syscall"
	"unsafe"
)

func main() {
	box := syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW")
	title, _ := syscall.UTF16PtrFromString("Go dialog")
	body, _ := syscall.UTF16PtrFromString("dialog-A · 테스트")
	result, _, _ := box.Call(0, uintptr(unsafe.Pointer(body)), uintptr(unsafe.Pointer(title)), 0)
	if result == 0 {
		os.Exit(1)
	}
}
