package macui

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/client"
	"github.com/skt-t1-byungi/winrei/internal/design"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/setup"
)

//go:embed ko.json en.json ja.json zh-Hans.json zh-Hant.json
var translations embed.FS

//go:embed words.json
var translated []byte

var languages = []string{"en", "ko", "ja", "zh-Hans", "zh-Hant"}

// words has the texts by their English, for the languages that don't stand
// beside it in the code.
var words = sync.OnceValue(func() (m map[string]map[string]string) {
	if err := json.Unmarshal(translated, &m); err != nil {
		panic(err)
	}
	return m
})

func init() {
	catalog, err := i18n.NewCatalog(translations, "en")
	if err != nil {
		panic(err)
	}
	i18n.Register(catalog)
}

func Run() error {
	mygo.App.SetName("WinRei")
	mygo.App.SetLanguages(languages...)
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	store, err := devices.Open("")
	if err != nil {
		return err
	}
	load := func() (snapshot, error) {
		pcs, e1 := store.List()
		id, e2 := store.Default()
		tools, e3 := setup.Inspect()
		jobs, e4 := activity.Recent()
		return snapshot{pcs: pcs, defaultID: id, jobs: jobs, setup: tools}, errors.Join(e1, e2, e3, e4)
	}
	data, loadErr := load()
	a := newApp(mygo.App.Locale(), data)
	a.store = store
	a.load = load
	a.install = setup.Install
	if len(data.pcs) > 0 {
		name, err := store.MacName()
		if err != nil {
			return err
		}
		a.macName.Set(name)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	a.reveal = func(path string) error {
		return mygo.Shell.RevealItem(filepath.Join(home, strings.TrimPrefix(path, "~/")))
	}
	a.openTrash = func() error { return mygo.Shell.OpenPath(filepath.Join(home, ".Trash")) }
	a.preview = mygo.Shell.PreviewItem
	a.reviewFor = func(entry activity.Entry) reviewer {
		return client.New(store, entry.ProjectRoot, entry.DeviceID)
	}
	a.ask = func(ctx context.Context, pc devices.Device, jobs []activity.Entry) error {
		return client.Refresh(ctx, store, pc, jobs)
	}
	a.browse = devices.Browse
	a.desktop, a.signInOptions = store.OpenDesktop, store.OpenSignInOptions
	a.openURL = func(url string) { ui.Current().OpenURL(url) }
	a.note.Set(a.message(loadErr))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		for ctx.Err() == nil {
			store.Tidy(ctx)
			select {
			case <-ctx.Done():
			case <-time.After(5 * time.Minute):
			}
		}
	}()
	return a.launch()
}

func (a *app) glyph(d snapshot) (string, string) {
	t := a.t
	for _, pc := range d.pcs {
		if pc.State == "identity-changed" {
			return "needs-you", a.state(pc.State)
		}
	}
	if len(d.jobs) > 0 && d.jobs[0].State == "conflict" {
		return "needs-you", t("파일 충돌", "File conflict")
	}
	for _, j := range d.jobs {
		if j.State == "running" {
			return "running", t("실행 중", "Running")
		}
	}
	pc := d.target()
	if pc.ID == "" {
		if len(d.pcs) == 0 && !a.canPair() {
			return "normal", t("연결한 PC 없음", "No PCs yet")
		}
		return "attention", t("PC 선택", "Choose a PC")
	}
	switch pc.State {
	case "ready":
		return "normal", a.state(pc.State)
	case "offline":
		return "offline", a.state(pc.State)
	case "paused":
		return "paused", a.state(pc.State)
	default:
		return "attention", a.state(pc.State)
	}
}

const (
	width, height       = 800, 660
	minWidth, minHeight = 760, 540
	menuWidth           = 342
)

func (a *app) launch() error {
	if err := design.RegisterFont(a.lang); err != nil {
		return err
	}
	mygo.App.WhenReady(func() {
		a.quit = mygo.App.Quit
		var w *mygo.Window
		var panel *mygo.Window
		a.hide = func() {
			a.pin.Set("")
			if a.screen.Peek() == conflict {
				a.navigate(jobs)
			}
			w.Hide()
		}
		a.show = func() {
			if panel != nil {
				panel.Close()
			}
			w.Show()
			w.Focus()
		}
		a.within = func(f func()) { w.Update(f) }
		w = mygo.NewWindow(mygo.WindowOptions{Title: "WinRei", Width: width, Height: height, MinWidth: minWidth, MinHeight: minHeight, TitleBarStyle: mygo.TitleBarHidden, TrafficLightPosition: &mygo.Point{X: 16, Y: 16}, Content: ui.View(a.window)})
		w.OnClose(func(e *mygo.CloseEvent) {
			if !e.Quitting {
				e.PreventDefault()
				a.hide()
			}
		})
		mygo.App.OnActivate(func(visible bool) {
			if !visible && panel == nil {
				w.Show()
				w.Focus()
			}
		})
		mygo.App.OnSecondInstance(func([]string, string) { w.Show(); w.Focus() })
		tray, err := mygo.NewTray(mygo.TrayOptions{ID: "winrei", Icon: design.Glyph("normal", 32, false), ToolTip: "WinRei"})
		if err != nil {
			a.note.Set(a.t("메뉴 막대를 사용할 수 없습니다.", "Menu bar unavailable."))
			a.hide = a.quit
			return
		}
		look := make(chan struct{}, 1)
		tray.OnClick(func() {
			if panel != nil {
				panel.Close()
				return
			}
			select {
			case look <- struct{}{}:
			default:
			}
			panel = mygo.NewFlyout(mygo.FlyoutOptions{Tray: tray, Placement: mygo.PlacementBottom, Gap: 4, Width: menuWidth, Height: a.flyoutHeight(), Focusable: true, Shadow: true, Popover: true, Content: ui.View(a.menu)})
			panel.OnClosed(func() { panel = nil })
		})
		ctx, stop := context.WithCancel(context.Background())
		mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
			stop()
			if a.cancel != nil {
				a.cancel()
			}
			a.dropCopies()
			tray.Destroy()
		})
		show := design.Glyphs(tray)
		update := func() {
			glyph, label := a.glyph(a.data.Peek())
			show(glyph)
			tray.SetToolTip("WinRei · " + label)
		}
		update()
		reload := func(first func()) {
			data, err := a.load()
			w.Update(func() {
				first()
				if a.busy.Peek() == "" {
					if err == nil {
						a.refresh(data)
					} else {
						a.note.Set(a.message(err))
					}
					update()
				}
			})
		}
		go func() {
			ticker := time.NewTicker(5 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					reload(func() { a.tick(time.Now()) })
				}
			}
		}()
		if a.ask != nil {
			go a.watch(ctx, look, func(silent map[string]time.Time) { reload(func() { a.silent = silent }) })
		}
	})
	return mygo.App.Run()
}
