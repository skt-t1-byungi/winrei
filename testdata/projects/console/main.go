package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Printf("console-A %q\n", os.Args[1:])
	if len(os.Args) > 1 && os.Args[1] == "--fail" {
		fmt.Fprintln(os.Stderr, "expected failure")
		os.Exit(7)
	}
}
