//go:build e2e

package macui

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/client"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/design"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/setup"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

// Scenes are the arguments that Preview takes.
var Scenes = []string{"setup", "repair", "local", "pick", "pick-empty", "pick-blocked", "code", "ready",
	"settings", "states", "choose", "connect", "reconnect", "tools", "jobs", "jobs-empty", "conflict", "conflict-one", "binary",
	"menu", "menu-empty", "menu-many", "menu-choose", "menu-warning", "menu-local"}

// previewData is everything that a scene shows. Actions change it in memory.
type previewData struct {
	mu          sync.Mutex
	pairing     bool
	data        snapshot
	comparisons []client.Comparison
}

func (f *previewData) PairingAvailable() bool { return f.pairing }

func (*previewData) MacName() (string, error) { return "Mac DEMO", nil }

func (f *previewData) load() (snapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.data, nil
}

func (f *previewData) change(work func(*snapshot)) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.data.pcs, f.data.jobs = slices.Clone(f.data.pcs), slices.Clone(f.data.jobs)
	work(&f.data)
	return nil
}

func (f *previewData) at(id string) int {
	return slices.IndexFunc(f.data.pcs, func(pc devices.Device) bool { return pc.ID == id })
}

func (f *previewData) Stored(address string) (*devices.Former, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, pc := range f.data.pcs {
		if pc.Address == address {
			return &devices.Former{Device: pc, Default: pc.ID == f.data.defaultID, Projects: []string{"/demo/winrei-demo", "/demo/tools"}}, nil
		}
	}
	return nil, nil
}

// Pair refuses the code 000000 and takes a while for any other one.
func (f *previewData) Pair(ctx context.Context, address, code string, old *devices.Former) (devices.Paired, error) {
	select {
	case <-ctx.Done():
		return devices.Paired{}, ctx.Err()
	case <-time.After(2 * time.Second):
	}
	if code == "000000" {
		return devices.Paired{}, devices.ErrCode
	}
	name := strings.TrimSuffix(address, ".local")
	pc := devices.Paired{Device: devices.Device{ID: "demo-" + name, Alias: name, PCName: name, Address: address, OS: "Windows 11 Pro", Arch: "x64", State: "ready", Desktop: "locked", RDP: "ready", Account: v1.Account{Name: "demo"}, Checked: time.Now()}}
	return pc, f.change(func(d *snapshot) {
		if old != nil {
			pc.Replaced = true
			d.pcs = slices.Delete(d.pcs, f.at(old.ID), f.at(old.ID)+1)
			if old.Default {
				d.defaultID = pc.ID
			}
		}
		if d.defaultID == "" && len(d.pcs) == 0 {
			d.defaultID = pc.ID
		}
		d.pcs = append(d.pcs, pc.Device)
	})
}

func (f *previewData) Check(_ context.Context, id string) (devices.Device, error) {
	err := f.change(func(d *snapshot) { d.pcs[f.at(id)].Checked = time.Now() })
	return f.data.find(id), err
}

func (f *previewData) Rename(id, name string) error {
	return f.change(func(d *snapshot) { pc := &d.pcs[f.at(id)]; pc.Alias = cmp.Or(name, pc.PCName) })
}

func (f *previewData) SetDefault(id string) error {
	return f.change(func(d *snapshot) { d.defaultID = id })
}

func (f *previewData) Revoke(_ context.Context, id string) error {
	return f.change(func(d *snapshot) {
		d.pcs = slices.Delete(d.pcs, f.at(id), f.at(id)+1)
		if d.defaultID == id {
			d.defaultID = ""
		}
	})
}

func (f *previewData) Review(ctx context.Context, _ string, index int) (client.Comparison, error) {
	return f.comparisons[index], ctx.Err()
}

func (f *previewData) SaveCopy(_ context.Context, _ string, _ int, path string) error {
	return os.WriteFile(path, []byte("synthetic PC version\n"), 0600)
}

func (f *previewData) Settle(_ context.Context, _ string, sides []client.Side) error {
	return f.change(func(d *snapshot) {
		e := &d.jobs[0]
		e.State, e.Trash = "resolved", "~/.Trash/WinRei 2026-12-01 12.00.00"
		for i, side := range sides {
			e.Resolved = append(e.Resolved, e.Conflicts[i].Path)
			if side == client.KeepPC {
				e.UsedPC = append(e.UsedPC, e.Conflicts[i].Path)
			}
		}
	})
}

// conflicts has one file of every kind.
func (f *previewData) conflicts(binary bool, n int) {
	file := func(name, hash string, size int64) *workspace.File {
		return &workspace.File{Path: name, SHA256: hash, Size: size}
	}
	list := []workspace.Conflict{
		{Path: "src/App/Settings.cs", Owned: file("", "old", 96), Mac: file("", "mac", 98), Windows: file("", "pc", 97)},
		{Path: "appsettings.json", Owned: file("", "mac", 34), Mac: file("", "mac", 34), Windows: file("", "pc", 34)},
		{Path: "src/App/Legacy.cs", Owned: file("", "old", 40), Mac: file("", "old", 40)},
		{Path: "docs/notes.txt", Owned: file("", "old", 20), Windows: file("", "pc", 26)},
		{Path: "global.json", Mac: file("", "mac", 44), Windows: file("", "pc", 44)},
	}
	f.comparisons = []client.Comparison{
		{Mac: "public class Settings\n{\n  string Theme = \"dark\";\n  bool Compact = false;\n}\n", Windows: "public class Settings\n{\n  string Theme = \"light\";\n  bool Compact = true;\n}\n"},
		{Mac: "{\n  \"locale\": \"ko\",\n  \"zoom\": 100\n}\n", Windows: "{\n  \"locale\": \"ko\",\n  \"zoom\": 125\n}\n"},
		{Mac: "public class Legacy\n{\n}\n"},
		{Windows: "Check the printer first.\n"},
		{Mac: "{\n  \"sdk\": { \"version\": \"10.0.100\" }\n}\n", Windows: "{\n  \"sdk\": { \"version\": \"9.0.300\" }\n}\n"},
	}
	if binary {
		list[0] = workspace.Conflict{Path: "assets/demo.png", Owned: file("", "old", 18000), Mac: file("", "mac", 18432), Windows: file("", "pc", 21504)}
		list[1] = workspace.Conflict{Path: "data/records.csv", Owned: file("", "old", 3<<20), Windows: file("", "pc", 4<<20)}
		f.comparisons[0], f.comparisons[1] = client.Comparison{Binary: true}, client.Comparison{TooLarge: true}
	}
	root := filepath.Join(os.TempDir(), "winrei-demo")
	if binary { // the only files of this project that are ever read
		os.MkdirAll(filepath.Join(root, "assets"), 0700)
		os.WriteFile(filepath.Join(root, "assets", "demo.png"), design.Glyph("normal", 48, false), 0600)
	}
	f.data.jobs = append([]activity.Entry{{DeviceID: f.data.defaultID, RequestID: "request-C9901", ProjectRoot: root, State: "conflict", Conflicts: list[:n], Updated: time.Now()}}, f.data.jobs...)
}

// scene prepares the real views over synthetic data. No device, account,
// installation or activity storage is opened.
func scene(name, lang string) (*app, func(), error) {
	if !slices.Contains(Scenes, name) {
		return nil, nil, fmt.Errorf("scenes: %s", strings.Join(Scenes, " "))
	}
	now := time.Now()
	f := &previewData{pairing: name != "local" && name != "menu-local"}
	d := &f.data
	d.setup = setup.Status{CLIState: setup.Installed, ClaudeState: setup.Installed, CodexState: setup.Missing, CLI: true, OnPath: true, CodexDetected: true, Claude: true, ClaudeDetected: true}
	nearby := []devices.Candidate{{Name: "lab-pc", OS: "Windows 11 Pro", Address: "lab-pc.local", Arch: "x64"}, {Name: "test-arm", OS: "Windows 11 Home", Address: "test-arm.local", Arch: "ARM64"}, {Name: "DESKTOP-DEMO", OS: "Windows 11 Pro", Address: "192.0.2.20", Arch: "x64"}, {Name: "DESKTOP-DEMO", OS: "Windows 11 Pro", Address: "192.0.2.21", Arch: "x64"}}
	pc := func(name, state, desktop, rdp string, age time.Duration) devices.Device {
		return devices.Device{ID: "demo-" + name, Alias: name, PCName: name, OS: "Windows 11 Pro", Address: name + ".local", Arch: "x64", State: state, Desktop: desktop, RDP: rdp, Account: v1.Account{Name: "demo@example.com", Microsoft: true}, Checked: now.Add(-age)}
	}
	exit := func(code uint32) *uint32 { return &code }
	first := pc("lab-pc", "ready", "locked", "ready", time.Minute)
	names := map[string]string{"ko": "작업용 PC", "ja": "仕事用PC", "zh-Hans": "工作 PC", "zh-Hant": "工作 PC"}
	first.Alias, first.Account = cmp.Or(names[lang], "Work PC"), v1.Account{Name: "demo"}
	switch name {
	case "setup", "repair", "local", "pick", "pick-empty", "pick-blocked", "code", "menu-empty", "menu-local":
	case "ready", "conflict-one":
		d.pcs, d.defaultID = []devices.Device{first}, first.ID
	default:
		d.pcs = []devices.Device{first, pc("test-arm", "offline", "", "", 3*time.Hour), pc("media-pc", "paused", "", "", 12*time.Minute)}
		d.defaultID = first.ID
		d.jobs = []activity.Entry{
			{DeviceID: first.ID, RequestID: "request-01", RunID: "run-01", ProjectRoot: "/demo/winrei-demo", State: "running", Updated: now.Add(-time.Minute)},
			{DeviceID: first.ID, RequestID: "request-02", ProjectRoot: "/demo/winrei-demo", State: "exited", ExitCode: exit(3), Updated: now.Add(-time.Hour)},
			{DeviceID: "demo-media-pc", RequestID: "request-03", ProjectRoot: "/demo/tools", State: "exited", ExitCode: exit(0), Updated: now.Add(-26 * time.Hour)},
		}
	}
	screen := map[string]page{"setup": tools, "repair": tools, "local": tools, "tools": tools, "pick": pick, "pick-empty": pick, "pick-blocked": pick, "code": code, "ready": ready,
		"connect": pick, "reconnect": code, "jobs": jobs, "jobs-empty": jobs, "conflict": conflict, "conflict-one": conflict, "binary": conflict}[name]
	switch name {
	case "repair":
		d.setup.CLI = false
		d.setup.CLIState, d.setup.CodexState, d.setup.ClaudeState = setup.Repair, setup.Blocked, setup.Update
	case "pick-empty", "pick-blocked":
		nearby = nil
	case "settings":
		d.pcs = d.pcs[:1]
	case "states":
		d.pcs = append(d.pcs, pc("studio-pc", "ready", "ready", "ready", time.Minute))
		for _, rdp := range []string{"disabled", "unsupported", "unavailable", "unknown"} {
			d.pcs = append(d.pcs, pc("rdp-"+rdp, "ready", "ready", rdp, time.Minute))
		}
		d.pcs = append(d.pcs, pc("changed", "identity-changed", "", "", time.Minute), pc("removed", "denied", "", "", time.Minute), pc("unknown", "unknown", "", "", 0))
	case "choose", "menu-choose":
		d.defaultID = ""
	case "jobs":
		for i, state := range []string{"submitting", "unknown", "interrupted", "canceled", "transfer-failed", "launch-failed", "transport-failed"} {
			d.jobs = append(d.jobs, activity.Entry{DeviceID: first.ID, RequestID: fmt.Sprintf("request-1%d", i), ProjectRoot: "/demo/winrei-demo", State: state, Updated: now.AddDate(0, 0, -i-2)})
		}
		d.jobs = append(d.jobs, activity.Entry{DeviceID: "demo-gone", RequestID: "request-old", State: "exited", ExitCode: exit(0), Updated: now.AddDate(-1, 0, 0)})
		f.conflicts(false, 5)
	case "jobs-empty":
		d.jobs = nil
	case "conflict", "binary":
		f.conflicts(name == "binary", 5)
	case "conflict-one":
		f.conflicts(false, 1)
	case "menu-warning":
		d.pcs[0].State = "identity-changed"
	case "menu-many":
		d.pcs[0].Alias = "production-desktop-for-long-Windows-names-and-architectures"
		for _, name := range []string{"studio-pc", "build-laptop", "test-desktop-with-a-long-name", "remote-06", "last-pc"} {
			d.pcs = append(d.pcs, pc(name, "offline", "", "", time.Minute))
		}
		d.jobs[1] = activity.Entry{DeviceID: first.ID, RequestID: "request-04", ProjectRoot: "/demo/winrei-demo", State: "conflict", Updated: now.Add(-time.Hour)}
		d.jobs[2] = activity.Entry{DeviceID: "demo-last-pc", RequestID: "request-05", ProjectRoot: "/demo/a-project-with-a-long-name", State: "unknown", Updated: now.Add(-50 * time.Hour)}
	}
	a := newApp(lang, f.data)
	a.store, a.load = f, f.load
	a.macName.Set("Mac DEMO")
	a.reviewFor = func(activity.Entry) reviewer { return f }
	a.reveal = mygo.Shell.RevealItem
	a.preview = mygo.Shell.PreviewItem
	a.openTrash = func() error { return devices.ErrProtocol }
	a.install = func(bool, bool, bool) (setup.Status, error) { return f.data.setup, devices.ErrProtocol }
	a.browse = func(context.Context) ([]devices.Candidate, error) {
		if name == "pick-blocked" {
			return nil, devices.ErrLocalNetwork
		}
		return nearby, nil
	}
	// Opens nothing, but answers as a PC would.
	a.desktop, a.openURL = func(context.Context, *devices.Device) error { return nil }, func(string) {}
	a.signInOptions = func(_ context.Context, pc devices.Device) error {
		if pc.Desktop != "ready" {
			return devices.ErrScreen
		}
		return nil
	}
	a.nearby.Set(nearby)
	a.blocked.Set(name == "pick-blocked")
	a.more = name == "connect" || name == "reconnect"
	a.goal.Set(goal{name: "lab-pc", address: "lab-pc.local"})
	if name == "reconnect" {
		old, _ := f.Stored(first.Address)
		a.goal.Set(goal{old.Alias, old.Address, old})
	}
	if name == "choose" {
		a.selected.Set("")
	}
	if strings.HasPrefix(name, "menu") {
		return a, a.menu, nil
	}
	a.screen.Set(cmp.Or(screen, settings))
	return a, a.window, nil
}

// Preview opens a scene. A menu scene is in a window of its own, where it
// can be captured.
func Preview(name, lang string) error {
	a, view, err := scene(name, lang)
	if err != nil {
		return err
	}
	mygo.App.SetName("WinRei Preview")
	mygo.App.SetLanguages(lang)
	if !strings.HasPrefix(name, "menu") {
		return a.launch()
	}
	if err := design.RegisterFont(lang); err != nil {
		return err
	}
	mygo.App.WhenReady(func() {
		a.quit = mygo.App.Quit
		mygo.NewWindow(mygo.WindowOptions{Title: "WinRei Menu", Width: menuWidth, Height: a.flyoutHeight(), Frameless: true, Content: ui.View(view)})
	})
	return mygo.App.Run()
}
