//go:build e2e

// Host preview runs only against synthetic state and a disposable policy.
package main

import (
	"errors"
	"os"
	"slices"
	"strings"
	"sync"

	_ "github.com/egoist/mygo/plugins/automation"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/hostui"
)

type fixture struct {
	mu    sync.Mutex
	pair  *access.Pairing
	state hostui.State
	err   error
}

func (f *fixture) Snapshot() (hostui.State, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.pair != nil {
		p := f.pair.View()
		f.state.Pair = &p
	}
	return f.state, f.err
}

func (f *fixture) Repair() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.state.Repairable = false
	f.state.Installed = true
	return nil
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
	if f.pair != nil {
		if err := f.pair.Policy.Pause(p); err != nil {
			return err
		}
	}
	f.state.Paused = p
	return nil
}

func (f *fixture) Revoke(mac hostui.Mac) error {
	id := mac.ID
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.pair != nil {
		if err := f.pair.Policy.RevokeEnrollment(mac.Enrollment); err != nil {
			return err
		}
	}
	f.state.Macs = slices.DeleteFunc(slices.Clone(f.state.Macs), func(m hostui.Mac) bool { return m.ID == id })
	return nil
}

func (f *fixture) StartPairing() error {
	if f.pair == nil {
		return errors.New("unavailable")
	}
	return f.pair.Start("000000")
}
func (f *fixture) DecidePairing(ticket string, approve bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.pair == nil {
		return errors.New("unavailable")
	}
	v := f.pair.View()
	who, err := f.pair.Decide(ticket, approve)
	if err == nil && approve {
		f.state.Macs = append(slices.Clone(f.state.Macs), hostui.Mac{ID: who.Mac, Name: v.Name, Enrollment: who, Waiting: v.Expires})
	}
	return err
}

func (f *fixture) Rename(mac hostui.Mac, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.state.Macs = slices.Clone(f.state.Macs)
	for i := range f.state.Macs {
		if f.state.Macs[i].ID == mac.ID {
			f.state.Macs[i].Alias = name
		}
	}
	return nil
}

func main() {
	if len(os.Args) != 3 {
		os.Exit(2)
	}
	s := hostui.State{Arch: "x64", Language: os.Args[2], PowerShell: true, Git: true, SSH: true, SFTP: true, Desktop: true}
	f := &fixture{}
	switch os.Args[1] {
	case "pair", "approval", "long-approval":
		s.Installed = true
		dir, err := os.MkdirTemp("", "winrei-view-")
		if err != nil {
			panic("preview unavailable")
		}
		defer os.RemoveAll(dir)
		f.pair = &access.Pairing{Policy: access.Policy{Dir: dir}}
		if f.pair.Policy.Initialize() != nil {
			panic("policy unavailable")
		}
		if os.Args[1] != "pair" {
			if f.StartPairing() != nil {
				panic("pairing unavailable")
			}
			err = f.pair.Attempt(f.pair.View().Ticket, func() (string, string, string, string, error) {
				name := "Studio Mac"
				if os.Args[1] == "long-approval" {
					name = strings.Repeat("워크스테이션", 10)
					if s.Language == "en" {
						name = strings.Repeat("W", 256)
					}
				}
				return name, "lab-01", "SHA256:ExampleOnly0123456789abcdefghijklmnopqrstuv", "HKT-RWX", nil
			})
			if err != nil {
				panic("sample unavailable")
			}
		}
	case "settings", "paused", "long":
		s.Installed = true
		s.Paused = os.Args[1] == "paused"
		print := "SHA256:ExampleOnly0123456789abcdefghijklmnopqrstuv"
		s.Macs = []hostui.Mac{
			{ID: "lab-01", Name: "Mac AB2C", Label: "Studio Mac", Enrollment: access.Principal{Mac: "lab-01", Fingerprint: print}},
			{ID: "lab-02", Name: "Mac XY7Z", Enrollment: access.Principal{Mac: "lab-02", Fingerprint: print}},
		}
		if os.Args[1] == "settings" {
			s.Pair = &access.PairView{} // offers the action, which has no exchange here
		}
		if os.Args[1] == "long" {
			s.Macs[0].Label = strings.Repeat("가", 64)
			s.Desktop = false
		}
	case "repair":
		s.Repairable = true
	case "setup":
		s.SSH = false
		s.SFTP = false
	case "error":
		f.err = errors.New("unavailable")
	default:
		os.Exit(2)
	}
	f.state = s
	if hostui.Run(f, "WinRei Host QA", "WinRei Host QA") != nil {
		panic("preview failed")
	}
}
