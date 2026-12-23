//go:build e2e

// Host preview runs only against synthetic state and a disposable policy.
package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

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
	f.state.Macs = slices.DeleteFunc(slices.Clone(f.state.Macs), func(m hostui.Mac) bool { return m.ID == id })
	f.state.Notices = slices.DeleteFunc(slices.Clone(f.state.Notices), func(n hostui.Notice) bool { return n.Mac.Enrollment == mac.Enrollment })
	return nil
}

func (f *fixture) StartPairing() error {
	if f.pair == nil {
		return errors.New("unavailable")
	}
	return f.pair.Start("000000")
}

// CancelPairing ends the sample code. No Mac can use it in this fixture.
func (f *fixture) CancelPairing(ticket string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.pair == nil {
		return errors.New("unavailable")
	}
	_, err := f.pair.Decide(ticket, false)
	return err
}

func (f *fixture) Dismiss(mac hostui.Mac) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.state.Notices = slices.DeleteFunc(slices.Clone(f.state.Notices), func(n hostui.Notice) bool { return n.Mac.Enrollment == mac.Enrollment })
	return nil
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
	case "pair", "pair-admin":
		s.Installed = true
		s.Administrator = os.Args[1] == "pair-admin"
		s.Address = "192.0.2.10"
		dir, err := os.MkdirTemp("", "winrei-view-")
		if err != nil {
			panic("preview unavailable")
		}
		defer os.RemoveAll(dir)
		f.pair = &access.Pairing{Policy: access.Policy{Dir: dir}}
		if f.pair.Policy.Initialize() != nil {
			panic("policy unavailable")
		}
	case "notice", "notices":
		s.Installed = true
		s.Pair = &access.PairView{} // offers the action, which has no exchange here
		mac := func(n int, name, label string, age time.Duration) hostui.Mac {
			id := fmt.Sprintf("lab-%02d", n)
			return hostui.Mac{ID: id, Name: name, Label: label, Made: time.Now().Add(-age), Enrollment: access.Principal{Mac: id, Fingerprint: "SHA256:ExampleOnly0123456789abcdefghijklmnopqrstuv", Generation: id}}
		}
		fresh := mac(1, "Mac AB2C", "Studio Mac", time.Minute)
		older := mac(2, "Mac AB2C", "Studio Mac", 240*time.Hour)
		undated := mac(3, "Mac XY7Z", "", 0)
		undated.Made = time.Time{}
		s.Macs = []hostui.Mac{fresh, older, undated}
		s.Notices = []hostui.Notice{{Mac: fresh, Used: true, Live: true}}
		if os.Args[1] == "notices" {
			waiting := mac(4, "Mac QR5T", "", 0)
			waiting.Waiting = time.Now().Add(100 * time.Second)
			s.Macs = append([]hostui.Mac{waiting}, s.Macs...)
			s.Notices = []hostui.Notice{{Mac: waiting, Live: true}, s.Notices[0], {Mac: mac(5, "Mac EF8G", "", time.Hour), Used: true}, {Mac: mac(6, "Mac HJ9K", "", 2*time.Hour)}}
		}
	case "settings", "paused", "long":
		s.Installed = true
		s.Paused = os.Args[1] == "paused"
		print := "SHA256:ExampleOnly0123456789abcdefghijklmnopqrstuv"
		s.Macs = []hostui.Mac{
			{ID: "lab-01", Name: "Mac AB2C", Label: "Studio Mac", Made: time.Now(), Enrollment: access.Principal{Mac: "lab-01", Fingerprint: print}},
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
