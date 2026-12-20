//go:build e2e

package macui

import (
	"context"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/setup"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

type previewStore struct{}

func (previewStore) Pair(context.Context, string, string) (devices.Device, error) {
	return devices.Device{}, devices.ErrProtocol
}

func (previewStore) Check(context.Context, string) (devices.Device, error) {
	return devices.Device{}, devices.ErrProtocol
}

func (previewStore) Revoke(context.Context, string) error { return devices.ErrProtocol }

func (previewStore) SetDefault(string) error { return devices.ErrProtocol }

// Preview starts the real views over an isolated, read-only fixture. No
// device, account, installation, or activity storage is opened.
func Preview(screen, lang string) error {
	mygo.App.SetName("WinRei Preview")
	mygo.App.SetLanguages(lang)
	d := snapshot{setup: setup.Status{CLI: true, OnPath: true, CodexDetected: true, Claude: true, ClaudeDetected: true}}
	nearby := []devices.Candidate{{Name: "lab-pc", OS: "Windows 11 Pro", Address: "lab-pc.local", Arch: "x64"}, {Name: "test-arm", OS: "Windows 11 Home", Address: "test-arm.local", Arch: "ARM64"}, {Name: "media-pc", OS: "Windows 11 Pro", Address: "media-pc.local", Arch: "x64"}}
	if screen != "setup" && screen != "pick" && screen != "code" {
		d.defaultID = "wr-3f9c-e21"
		d.pcs = []devices.Device{{ID: d.defaultID, Alias: "lab-pc", OS: "Windows 11 Pro", Address: "lab-pc.local", Arch: "x64", State: "ready", Desktop: "locked", RDP: "disabled"}, {ID: "wr-1201-222", Alias: "test-arm", Arch: "ARM64", State: "offline", OS: "Windows 11 Home", Address: "test-arm.local"}, {ID: "wr-a71e-09b", Alias: "media-pc", Arch: "x64", State: "revocation-pending", OS: "Windows 11 Pro", Address: "media-pc.local"}}
		d.jobs = []activity.Entry{{DeviceID: d.defaultID, RequestID: "request-3B250E", RunID: "run-7f3a2", State: "running", Updated: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)}}
		if screen == "conflict" {
			d.jobs = append([]activity.Entry{{DeviceID: d.defaultID, RequestID: "request-C9901", Path: "src/App/Settings.cs", State: "conflict", Conflict: &workspace.Conflict{Mac: &workspace.File{SHA256: "197fc8f9c930e850403b4d3fc06b517e3febd0e2392e03ff690dd87ab25c2981", Size: 912}, Windows: &workspace.File{SHA256: "56de5c8328d400f177ff777dbe233de593ddac6249cd76a9080c211e61e7fcbd", Size: 943}}}}, d.jobs...)
		}
	}
	a := newApp(lang == "ko", d)
	a.store = previewStore{}
	a.install = func(bool, bool, bool) (setup.Status, error) { return d.setup, devices.ErrProtocol }
	a.load = func() (snapshot, error) { return d, nil }
	a.browse = func(context.Context) ([]devices.Candidate, error) { return nearby, nil }
	a.desktop = func(context.Context, devices.Device) error { return devices.ErrProtocol }
	a.nearby.Set(nearby)
	a.address.Set("lab-pc.local")
	a.screen.Set(page(screen))
	if screen == "menu" {
		if err := ui.RegisterFont(asset("display.ttf"), face); err != nil {
			return err
		}
		mygo.App.WhenReady(func() {
			a.quit = mygo.App.Quit
			mygo.NewWindow(mygo.WindowOptions{Title: "WinRei Menu", Width: menuWidth, Height: menuHeight, Frameless: true, Content: ui.View(a.menu)})
		})
		return mygo.App.Run()
	}
	return a.launch()
}
