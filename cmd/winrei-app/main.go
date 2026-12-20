//go:build darwin && !e2e

package main

import (
	"log"

	"github.com/skt-t1-byungi/winrei/internal/macui"
)

func main() {
	if err := macui.Run(); err != nil {
		log.Fatal(err)
	}
}
