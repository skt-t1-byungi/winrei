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

// fixture opens sample codes that no Mac can use.
type fixture struct {
	mu     sync.Mutex
	pair   access.Pairing
	opened bool // state has no code of its own any more
	state  hostui.State
	read   error
	write  func() error
}

func (f *fixture) Snapshot() (hostui.State, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.opened {
		p := f.pair.View()
		f.state.Pair = &p
	}
	return f.state, f.read
}

// change runs like an action of the service: it can fail or take long.
func (f *fixture) change(action func() error) error {
	if f.write != nil {
		if err := f.write(); err != nil {
			return err
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return action()
}

func (f *fixture) Install() error {
	return f.change(func() error { f.state.Installed, f.state.Repairable = true, false; return nil })
}

func (f *fixture) Repair() error { return f.Install() }

func (f *fixture) SetPaused(paused bool) error {
	return f.change(func() error {
		f.state.Paused = paused
		return f.pair.Policy.Pause(paused)
	})
}

func (f *fixture) Revoke(mac hostui.Mac) error {
	return f.change(func() error {
		f.state.Macs = slices.DeleteFunc(slices.Clone(f.state.Macs), func(m hostui.Mac) bool { return m.Enrollment == mac.Enrollment })
		f.dismiss(mac)
		return nil
	})
}

func (f *fixture) Dismiss(mac hostui.Mac) error {
	return f.change(func() error { f.dismiss(mac); return nil })
}

func (f *fixture) dismiss(mac hostui.Mac) {
	f.state.Notices = slices.DeleteFunc(slices.Clone(f.state.Notices), func(n hostui.Notice) bool { return n.Mac.Enrollment == mac.Enrollment })
}

func (f *fixture) StartPairing() error {
	return f.change(func() error { f.opened = true; return f.pair.Start("000000") })
}

func (f *fixture) CancelPairing(ticket string) error {
	return f.change(func() error { _, err := f.pair.Decide(ticket, false); return err })
}

func (f *fixture) Rename(mac hostui.Mac, name string) error {
	return f.change(func() error {
		f.state.Macs = slices.Clone(f.state.Macs)
		for i := range f.state.Macs {
			if f.state.Macs[i].Enrollment == mac.Enrollment {
				f.state.Macs[i].Alias = name
			}
		}
		return nil
	})
}

func mac(n int, name, label string, age time.Duration) hostui.Mac {
	id := fmt.Sprintf("lab-%02d", n)
	return hostui.Mac{ID: id, Name: name, Label: label, Made: time.Now().Add(-age), Enrollment: access.Principal{Mac: id, Generation: id}}
}

const day = 24 * time.Hour

var (
	studio = mac(1, "Mac AB2C", "Studio Mac", day)
	work   = mac(2, "Mac XY7Z", "", 9*day)
	fresh  = mac(3, "Mac QR5T", "Dev MacBook", time.Minute)
)

// scenes change a Host that is installed, open and used by two Macs.
var scenes = map[string]func(*fixture){
	"settings": func(*fixture) {},
	"first":    func(f *fixture) { f.state.Paused, f.state.Macs = true, nil },
	"empty":    func(f *fixture) { f.state.Macs = nil },
	"paused":   func(f *fixture) { f.state.Paused = true },
	"many": func(f *fixture) {
		for i := range 8 {
			f.state.Macs = append(f.state.Macs, mac(10+i, fmt.Sprintf("Mac AA%dB", i+2), "", 20*day))
		}
	},
	"long": func(f *fixture) {
		f.state.Name = strings.Repeat("W", 15)
		f.state.Macs[0].Label = strings.Repeat("가", 64)
		f.state.Macs[1].Alias = strings.Repeat("W", 64)
	},
	"twice": func(f *fixture) { // one Mac that connected twice
		again := mac(4, studio.Name, studio.Label, day+time.Hour)
		undated := mac(5, studio.Name, studio.Label, 0)
		undated.Made = time.Time{}
		f.state.Macs = append(f.state.Macs, again, undated)
	},

	"port":    func(f *fixture) { f.state.Route = "port-conflict" },
	"network": func(f *fixture) { f.state.Route = "other-network" },
	"route":   func(f *fixture) { f.state.Route = "failed" },
	"port-first": func(f *fixture) {
		f.state.Route, f.state.Paused, f.state.Macs = "port-conflict", true, nil
	},
	"error": func(f *fixture) { f.read = errors.New("unavailable") },
	"fail":  func(f *fixture) { f.write = func() error { return errors.New("unavailable") } },
	"busy":  func(f *fixture) { f.write = func() error { time.Sleep(10 * time.Second); return nil } },

	"pair":        func(f *fixture) { code(f) },
	"pair-admin":  func(f *fixture) { code(f); f.state.Administrator = true },
	"pair-public": func(f *fixture) { code(f); public(f) },
	"pair-both":   func(f *fixture) { code(f); public(f); f.state.Administrator = true },
	"pair-unread": func(f *fixture) { code(f); joined(f, true, true) },
	"expired":     func(f *fixture) { f.state.Pair = &access.PairView{Expired: true} },
	"tries":       func(f *fixture) { f.state.Pair = &access.PairView{Exhausted: true} },
	"notadded":    func(f *fixture) { f.state.Pair = &access.PairView{Failed: true} },

	"notice":        func(f *fixture) { joined(f, true, true) },
	"notice-admin":  func(f *fixture) { joined(f, true, true); f.state.Administrator = true },
	"notice-coming": func(f *fixture) { joined(f, true, false) },
	"notice-ended":  func(f *fixture) { joined(f, false, true) },
	"notice-unused": func(f *fixture) { joined(f, false, false) },
	"notices": func(f *fixture) {
		joined(f, true, true)
		f.state.Notices = append(f.state.Notices, hostui.Notice{Mac: studio, Used: true, Live: true}, hostui.Notice{Mac: mac(6, "Mac HJ9K", "", 2*time.Hour)})
	},

	"setup":  func(f *fixture) { f.state = hostui.State{Name: f.state.Name} },
	"repair": func(f *fixture) { f.state = hostui.State{Name: f.state.Name, Repairable: true} },
}

func code(f *fixture) {
	if err := f.StartPairing(); err != nil {
		panic("no sample code")
	}
}

func public(f *fixture) { f.state.Public, f.state.Announced = true, "Windows PC AB2C" }

func joined(f *fixture, live, used bool) {
	m := fresh
	if live && !used {
		m.Waiting = time.Now().Add(100 * time.Second)
	}
	f.state.Notices = []hostui.Notice{{Mac: m, Live: live, Used: used}}
	if live {
		f.state.Macs = append([]hostui.Mac{m}, f.state.Macs...)
	}
}

func main() {
	if len(os.Args) != 3 || scenes[os.Args[1]] == nil {
		os.Exit(2)
	}
	if lang := os.Args[2]; lang != "system" {
		os.Setenv("MYGO_LOCALE", lang)
	}
	dir, err := os.MkdirTemp("", "winrei-view-")
	if err != nil {
		panic("preview unavailable")
	}
	defer os.RemoveAll(dir)
	f := &fixture{pair: access.Pairing{Policy: access.Policy{Dir: dir}}, state: hostui.State{
		Installed: true, Pair: &access.PairView{}, Route: "listening", Address: "192.0.2.10",
		Name: "DESKTOP-SAMPLE", Announced: "DESKTOP-SAMPLE", Macs: []hostui.Mac{studio, work},
	}}
	if f.pair.Policy.Initialize() != nil {
		panic("policy unavailable")
	}
	scenes[os.Args[1]](f)
	if hostui.Run(f, "WinRei Host QA", "WinRei Host QA") != nil {
		panic("preview failed")
	}
}
