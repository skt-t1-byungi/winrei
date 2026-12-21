//go:build e2e

// Host preview runs only against synthetic, in-memory state.
package main

import (
	"errors"
	"os"
	"slices"
	"strings"
	"sync"

	_ "github.com/egoist/mygo/plugins/automation"
	"github.com/skt-t1-byungi/winrei/internal/host/hostui"
)

type fixture struct {
	mu    sync.Mutex
	state hostui.State
	err   error
}

func (f *fixture) Snapshot() (hostui.State, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.state, f.err
}

func (f *fixture) Install() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.state.Installed = true
	return nil
}

func (f *fixture) SetLanguage(lang string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.state.Language = lang
	return nil
}

func (f *fixture) SetPaused(p bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.state.Paused = p
	return nil
}

func (f *fixture) Revoke(id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.state.Macs = slices.DeleteFunc(slices.Clone(f.state.Macs), func(m hostui.Mac) bool { return m.ID == id })
	return nil
}

func main() {
	if len(os.Args) != 3 {
		os.Exit(2)
	}
	s := hostui.State{Arch: "x64", Language: os.Args[2], PowerShell: true, Git: true, SSH: true, SFTP: true, Desktop: true}
	f := &fixture{}
	switch os.Args[1] {
	case "settings", "paused", "long":
		s.Installed = true
		s.Paused = os.Args[1] == "paused"
		s.Macs = []hostui.Mac{{Name: "studio-mac", ID: "lab-01"}, {Name: "work-mac", ID: "lab-02"}}
		if os.Args[1] == "long" {
			s.Macs[0].Name = strings.Repeat("가", 80)
			s.Desktop = false
		}
	case "setup":
		s.SSH = false
		s.SFTP = false
	case "error":
		f.err = errors.New("unavailable")
	default:
		os.Exit(2)
	}
	f.state = s
	if hostui.Run(f, "WinRei Host QA") != nil {
		os.Exit(1)
	}
}
