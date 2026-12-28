//go:build e2e

package macui

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/client"
	"github.com/skt-t1-byungi/winrei/internal/design"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/setup"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

type previewStore struct{ pairing bool }

func (s previewStore) PairingAvailable() bool { return s.pairing }

func (previewStore) MacName() (string, error) { return "Mac DEMO", nil }

func (previewStore) Stored(string) (*devices.Former, error) { return nil, nil }

func (previewStore) Pair(ctx context.Context, _, _ string, _ *devices.Former) (devices.Paired, error) {
	<-ctx.Done()
	return devices.Paired{}, devices.ErrUntracked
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
	d := snapshot{setup: setup.Status{CLIState: setup.Installed, ClaudeState: setup.Installed, CodexState: setup.Missing, CLI: true, OnPath: true, CodexDetected: true, Claude: true, ClaudeDetected: true}}
	pairing := screen != "local" && screen != "menu-local"
	if screen == "local" {
		screen = "setup"
	}
	if screen == "repair" {
		screen = "setup"
		d.setup.CLI = false
		d.setup.CLIState = setup.Repair
		d.setup.CodexState = setup.Blocked
		d.setup.ClaudeState = setup.Update
	}
	nearby := []devices.Candidate{{Name: "lab-pc", OS: "Windows 11 Pro", Address: "lab-pc.local", Arch: "x64"}, {Name: "test-arm", OS: "Windows 11 Home", Address: "test-arm.local", Arch: "ARM64"}, {Name: "media-pc", OS: "Windows 11 Pro", Address: "media-pc.local", Arch: "x64"}}
	if screen != "setup" && screen != "pick" && screen != "code" {
		d.defaultID = "wr-3f9c-e21"
		d.pcs = []devices.Device{{ID: d.defaultID, Alias: "lab-pc", OS: "Windows 11 Pro", Address: "lab-pc.local", Arch: "x64", State: "ready", Desktop: "locked", RDP: "disabled"}, {ID: "wr-1201-222", Alias: "test-arm", Arch: "ARM64", State: "offline", OS: "Windows 11 Home", Address: "test-arm.local"}, {ID: "wr-a71e-09b", Alias: "media-pc", Arch: "x64", State: "paused", OS: "Windows 11 Pro", Address: "media-pc.local"}}
		d.jobs = []activity.Entry{{DeviceID: d.defaultID, RequestID: "request-3B250E", RunID: "run-7f3a2", State: "running", Updated: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)}}
	}
	switch screen {
	case "menu-warning":
		screen = "menu"
		d.pcs[0].State = "identity-changed"
	case "menu-empty", "menu-local":
		screen = "menu"
		d = snapshot{}
	case "menu-many":
		screen = "menu"
		d.pcs[0].Alias = "production-desktop-for-long-Windows-names-and-architectures"
		for _, name := range []string{"studio-pc", "build-laptop", "test-desktop-with-a-long-name", "remote-06", "last-pc"} {
			d.pcs = append(d.pcs, devices.Device{ID: name, Alias: name, Arch: "x64", State: "offline"})
		}
		d.jobs = append(d.jobs, activity.Entry{DeviceID: d.defaultID, RequestID: "request-a2", State: "conflict"}, activity.Entry{DeviceID: "last-pc", RequestID: "request-last", State: "unknown"})
	}
	var fixture *previewReview
	if screen == "conflict" || screen == "binary" {
		fixture = &previewReview{data: &d}
		fixture.comparisons = []client.Comparison{
			{Mac: "public class Settings\n{\n  string Theme = \"dark\";\n  bool Compact = false;\n}\n", Windows: "public class Settings\n{\n  string Theme = \"light\";\n  bool Compact = true;\n}\n"},
			{Mac: "{\n  \"locale\": \"ko\",\n  \"zoom\": 100\n}\n", Windows: "{\n  \"locale\": \"ko\",\n  \"zoom\": 125\n}\n"},
		}
		names := []string{"src/App/Settings.cs", "appsettings.json"}
		if screen == "binary" {
			screen = "conflict"
			names[0] = "assets/demo.png"
			fixture.comparisons[0] = client.Comparison{Binary: true}
		}
		list := []workspace.Conflict{}
		for i, path := range names {
			mac := &workspace.File{Path: path, SHA256: "mac"}
			previous := &workspace.File{Path: path, SHA256: "original"}
			if i == 1 {
				previous = mac
			}
			list = append(list, workspace.Conflict{Path: path, Mac: mac, Windows: &workspace.File{Path: path, SHA256: "pc"}, Owned: previous})
		}
		d.jobs = append([]activity.Entry{{DeviceID: d.defaultID, RequestID: "request-C9901", Path: names[0], ProjectRoot: "/demo/winrei-demo", State: "conflict", Conflict: &list[0], Conflicts: list}}, d.jobs...)
	}
	a := newApp(lang == "ko", d)
	a.store = previewStore{pairing: pairing}
	a.macName.Set("Mac DEMO")
	if fixture != nil {
		a.reviewFor = func(activity.Entry) reviewer { return fixture }
		a.savePath = func(name string) (string, error) { return name, nil }
	}
	a.install = func(bool, bool, bool) (setup.Status, error) { return d.setup, devices.ErrProtocol }
	a.load = func() (snapshot, error) {
		if fixture != nil {
			fixture.mu.Lock()
			defer fixture.mu.Unlock()
		}
		return d, nil
	}
	a.browse = func(context.Context) ([]devices.Candidate, error) { return nearby, nil }
	a.desktop = func(context.Context, devices.Device) error { return devices.ErrProtocol }
	a.nearby.Set(nearby)
	a.address.Set("lab-pc.local")
	a.screen.Set(page(screen))
	if screen == "menu" {
		if err := design.RegisterFont(); err != nil {
			return err
		}
		mygo.App.WhenReady(func() {
			a.quit = mygo.App.Quit
			mygo.NewWindow(mygo.WindowOptions{Title: "WinRei Menu", Width: menuWidth, Height: a.flyoutHeight(), Frameless: true, Content: ui.View(a.menu)})
		})
		return mygo.App.Run()
	}
	return a.launch()
}

// QA mutates only the synthetic receipt, never a real file or device.
type previewReview struct {
	mu          sync.Mutex
	data        *snapshot
	comparisons []client.Comparison
}

func (f *previewReview) Review(ctx context.Context, id string, index int) (client.Comparison, error) {
	return f.comparisons[index], ctx.Err()
}
func (f *previewReview) SaveCopy(ctx context.Context, id string, index int, path string) error {
	return ctx.Err()
}
func (f *previewReview) ApplyMac(ctx context.Context, id string, indices []int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	jobs := slices.Clone(f.data.jobs)
	e := &jobs[0]
	e.Resolved = slices.Clone(e.Resolved)
	for _, index := range indices {
		e.Resolved = append(e.Resolved, e.Conflicts[index].Path)
	}
	if len(e.Resolved) == len(e.Conflicts) {
		e.State = "resolved"
	}
	f.data.jobs = jobs
	return nil
}
