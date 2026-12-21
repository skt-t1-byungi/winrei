// Package hostui presents local Host controls. Only the backend can grant,
// pause or revoke access. No remote connection is implied by installation.
package hostui

import (
	"errors"
	"reflect"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/locale"
	"github.com/skt-t1-byungi/winrei/internal/host/prereq"
)

// Backend serializes operations including concurrent background refreshes.
// SetLanguage before installation only changes the current preview.
type Backend interface {
	Snapshot() (State, error)
	Install() error
	SetPaused(bool) error
	Revoke(Mac) error
	SetLanguage(lang string) error
}

// Only a backend with an enrollment exchange may offer this surface.
// A non-nil Pair snapshot advertises availability. Neither codes nor
// approval tickets belong in diagnostics, saved preferences or tray text.
type pairingBackend interface {
	StartPairing() error
	DecidePairing(ticket string, approve bool) error
}

type repairBackend interface{ Repair() error }

type State struct {
	Repairable                     bool
	Pair                           *access.PairView `json:"-"`
	Installed, Paused, StartHidden bool
	SSH, SFTP, PowerShell, Git     bool // local binaries only
	Desktop, RDPEnabled, RDP       bool // configuration and verified RDP are distinct
	RDPKnown                       bool
	SSHService, DesktopState       string
	Diagnostics                    *prereq.Report `json:",omitempty"`
	Arch, Language                 string
	Macs                           []Mac
}

type Mac struct {
	ID, Name   string
	Enrollment access.Principal `json:"-"`
}

type screen struct {
	State
	failed bool
	words  *locale.Text
}

type app struct {
	backend                Backend
	data                   *ui.Signal[screen]
	busy, refreshed        *ui.Signal[bool]
	complete, expanded     *ui.Signal[bool]
	hide                   func()
	fitHeight              func(int)
	failure, choice        *ui.Signal[string]
	post                   func(func())
	quit, show, updateTray func()
	defaultLanguage        string
	title                  string
	pausePending           bool
	generation             uint64
	polling                bool
	restoreRefresh         bool
}

func newApp(b Backend, lang string) *app {
	a := &app{title: "WinRei Host", backend: b, defaultLanguage: lang, busy: ui.NewSignal(false), failure: ui.NewSignal(""), refreshed: ui.NewSignal(false)}
	first := a.read("")
	a.complete = ui.NewSignal(false)
	a.expanded = ui.NewSignal(false)
	a.choice = ui.NewSignal(first.Language)
	a.data = ui.NewSignalFunc(first, func(x, y screen) bool { return reflect.DeepEqual(x, y) })
	return a
}

func (a *app) read(previous string) screen {
	d, err := a.backend.Snapshot()
	if err != nil {
		// Show only recovery controls, in the last readable language.
		d = State{Language: previous}
	}
	if d.Repairable {
		if _, ok := a.backend.(repairBackend); !ok {
			err = errors.New("repair unavailable")
			d = State{Language: previous}
		}
	}
	if _, ok := a.backend.(pairingBackend); !ok || d.Paused || !d.Installed {
		d.Pair = nil
	}
	if !locale.Valid(d.Language) {
		d.Language = ""
	}
	tag := d.Language
	if tag == "" {
		tag = a.defaultLanguage
	}
	return screen{State: d, failed: err != nil, words: locale.For(tag)}
}

func (a *app) publish(d screen) {
	if !d.Installed {
		a.complete.Set(false)
		a.expanded.Set(false)
	}
	prev := a.data.Peek()
	a.data.Set(d)
	if a.fitHeight != nil && (prev.pending() != d.pending() || prev.failed != d.failed || prev.Repairable != d.Repairable) {
		a.fitHeight(d.preferredHeight())
	}
	a.choice.Set(d.Language)
	a.updateTray()
}

// Poll results that predate an action must never undo its displayed outcome.
func (a *app) poll() {
	if a.polling || a.busy.Peek() {
		return
	}
	a.polling = true
	gen := a.generation
	previous := a.data.Peek().Language
	go func() {
		d := a.read(previous)
		a.post(func() {
			a.polling = false
			if a.generation != gen || a.busy.Peek() {
				return
			}
			a.publish(d)
		})
	}()
}

func (a *app) apply(failure string, action func() error) {
	a.perform(failure, action, nil)
}

func (a *app) install() {
	a.perform(a.data.Peek().words.InstallFailure, a.backend.Install, func(d screen) {
		if d.Installed {
			a.complete.Set(true)
			if a.fitHeight != nil {
				a.fitHeight(420)
			}
			ui.Current().Announce(d.words.Completed)
		} else {
			a.failure.Set(d.words.InstallFailure)
		}
	})
}

func (a *app) perform(failure string, action func() error, success func(screen)) {
	if a.busy.Peek() {
		return
	}
	a.generation++
	gen := a.generation
	previous := a.data.Peek().Language
	a.failure.Set("")
	a.refreshed.Set(false)
	a.busy.Set(true)
	go func() {
		var err error
		if action != nil {
			err = action()
		}
		d := a.read(previous)
		a.post(func() {
			a.publish(d)
			a.busy.Set(false)
			if a.pausePending {
				a.pausePending = false
				if !d.Paused {
					defer func() {
						// A queued pause must not erase a failed revoke or settings write.
						prior := a.failure.Peek()
						a.pause(true)
						a.failure.Set(prior)
					}()
				}
			}
			if !d.failed && err != nil {
				if prior := a.failure.Peek(); prior != "" {
					failure = prior + " " + failure
				}
				a.failure.Set(failure)
			}
			if d.failed || err != nil {
				a.restoreRefresh = false
				a.show()
				return
			}
			if success != nil {
				success(d)
			}
			if action == nil {
				a.refreshed.Set(true)
				ui.Current().Announce(d.words.Refreshed)
				ui.Current().After(1500*time.Millisecond, func() {
					if gen == a.generation {
						a.refreshed.Set(false)
					}
				})
			}
		})
	}()
}

func (a *app) refresh() { a.apply("", nil) }

func (a *app) openSettings() {
	a.complete.Set(false)
	if a.fitHeight != nil {
		a.fitHeight(a.data.Peek().preferredHeight())
	}
}

func (a *app) pause(paused bool) {
	if a.busy.Peek() && paused {
		a.pausePending = true
		return
	}
	m := a.data.Peek().words
	failure := m.PauseFailure
	if !paused {
		failure = m.ResumeFailure
	}
	a.apply(failure, func() error { return a.backend.SetPaused(paused) })
}

func (d screen) status() (glyph, title, detail string) {
	m := d.words
	switch {
	case d.failed:
		return "needs-you", m.ReadFailure, m.ReadHint
	case d.Repairable:
		return "needs-you", m.RepairTitle, m.RepairDetail
	case !d.Installed:
		return "attention", m.SetupTitle, m.SetupDetail
	case d.Pair != nil && d.Pair.Ticket != "":
		if d.Pair.Fingerprint != "" {
			return "needs-you", m.ConfirmMac, ""
		}
		return "attention", m.PairMac, ""
	case d.Paused:
		return "paused", m.PausedTitle, m.PausedDetail
	default:
		return "attention", m.SettingsTitle, ""
	}
}
func (d screen) toggle() string {
	if d.Paused {
		return d.words.Resume
	}
	return d.words.Pause
}

func (a *app) menu(d screen) *mygo.Menu {
	_, status, _ := d.status()
	items := []*mygo.MenuItem{
		{Label: a.title + " · " + status, Disabled: true},
		{Label: d.words.Open, Click: func(*mygo.MenuItem, *mygo.Window) { a.show() }},
	}
	if d.Installed {
		items = append(items, &mygo.MenuItem{Label: d.toggle(), Click: func(*mygo.MenuItem, *mygo.Window) { a.pause(!d.Paused) }})
	}
	items = append(items, mygo.Separator(), &mygo.MenuItem{Label: d.words.Quit, Click: func(*mygo.MenuItem, *mygo.Window) { a.quit() }})
	return mygo.NewMenu(items)
}

const width, height, setupHeight = 624, 640, 504

func (d screen) preferredHeight() int {
	switch {
	case d.failed || d.Repairable:
		return 420
	case !d.Installed:
		return setupHeight
	case d.pending():
		return 552
	default:
		return height
	}
}

func Run(b Backend, title string) error {
	mygo.App.SetName(title)
	mygo.App.SetLanguages(locale.Tags()...)
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	if err := ui.RegisterFont(asset("display.ttf"), face); err != nil {
		return err
	}
	a := newApp(b, mygo.App.Locale())
	a.title = title
	a.quit = func() {
		if !a.busy.Peek() {
			mygo.App.Quit()
		}
	}
	mygo.App.WhenReady(func() {
		tray, err := mygo.NewTray(mygo.TrayOptions{ID: "winrei-host", Icon: asset("glyph-16-attention.png"), IconIsTemplate: true, ToolTip: title})
		d := a.data.Peek()
		h := d.preferredHeight()
		if available := mygo.Screen.PrimaryDisplay().WorkArea.Height; available > 0 {
			h = min(h, max(420, available-24))
		}
		w := mygo.NewWindow(mygo.WindowOptions{
			Title: title, TitleBarStyle: mygo.TitleBarHidden,
			Width: width, Height: h, MinWidth: 500, MinHeight: 420,
			Hidden:  d.Installed && d.StartHidden && err == nil,
			Content: ui.View(a.view),
		})
		a.post = w.Update
		a.show = func() { w.Show(); w.Focus() }
		a.fitHeight = func(want int) {
			// Leave a user-resized or maximized window alone.
			r := w.Bounds()
			if w.IsMaximized() || r.Height != h || r.Width != width {
				return
			}
			work := mygo.Screen.DisplayMatching(r).WorkArea
			target := max(420, min(want, work.Height-24))
			if target != r.Height {
				h = target
				r.Y = max(work.Y, min(r.Y-(target-r.Height)/2, work.Y+work.Height-target))
				r.Height = target
				w.SetBounds(r)
			}
		}
		if err == nil {
			a.hide = func() {
				w.Hide()
				if a.complete.Peek() {
					a.openSettings()
				}
				a.expanded.Set(false)
			}
		}
		mygo.App.OnSecondInstance(func([]string, string) { a.show() })
		w.OnClose(func(e *mygo.CloseEvent) {
			if e.Quitting {
				return
			}
			e.PreventDefault()
			if a.data.Peek().Installed && err == nil {
				a.hide()
			} else {
				a.quit()
			}
		})
		a.updateTray = func() {}
		if err == nil {
			a.attachTray(tray)
			var previous screen
			a.updateTray = func() {
				s := a.data.Peek()
				if reflect.DeepEqual(previous, s) {
					return
				}
				previous = s
				glyph, title, _ := s.status()
				_ = tray.SetIcon(asset("glyph-16-"+glyph+".png"), glyph != "needs-you")
				tray.SetToolTip(a.title + " · " + title)
				tray.SetAccessibilityLabel(a.title + " · " + title)
			}
			a.updateTray()
		}
		stop := make(chan struct{})
		mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
			close(stop)
			if err == nil {
				tray.Destroy()
			}
		})
		go func() {
			tick := time.NewTicker(time.Second)
			defer tick.Stop()
			for {
				select {
				case <-stop:
					return
				case now := <-tick.C:
					w.Update(func() {
						p := a.data.Peek().Pair
						if now.Unix()%15 == 0 || (p != nil && p.Ticket != "") {
							a.poll()
						}
					})
				}
			}
		}()
	})
	return mygo.App.Run()
}
