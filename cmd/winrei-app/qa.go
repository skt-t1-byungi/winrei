//go:build darwin && e2e

package main

import (
	"log"
	"os"
	"strings"

	_ "github.com/egoist/mygo/plugins/automation"
	"github.com/skt-t1-byungi/winrei/internal/macui"
)

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: preview ", strings.Join(macui.Scenes, "|"), " ko|en")
	}
	if err := macui.Preview(os.Args[1], os.Args[2]); err != nil {
		log.Fatal(err)
	}
}
