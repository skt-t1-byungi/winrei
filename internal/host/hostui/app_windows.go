// Package hostui presents local Host controls. Only the backend can grant,
// pause or revoke access. No remote connection is implied by installation.
package hostui

import (
	"reflect"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Backend serializes operations including concurrent background refreshes.
// SetLanguage before installation only changes the current preview.
type Backend interface {
	Snapshot() (State, error)
	Install() error
	SetPaused(bool) error
	Revoke(id string) error
	SetLanguage(lang string) error
}

type State struct {
	Installed, Paused, StartHidden bool
	SSH, SFTP, PowerShell, Git     bool // local binaries only
	Desktop, RDPEnabled, RDP       bool // configuration and verified RDP are distinct
	Arch, Language                 string
	Macs                           []Mac
}

type Mac struct{ ID, Name string }

type screen struct {
	State
	failed bool
}

type app struct {
	backend                Backend
	data                   *ui.Signal[screen]
	busy, rejected         *ui.Signal[bool]
	post                   func(func())
	quit, show, updateTray func()
	defaultLanguage        string
	title                  string
	generation             uint64
	polling                bool
}

func newApp(b Backend, lang string) *app {
	a := &app{title: "WinRei Host", backend: b, defaultLanguage: lang, busy: ui.NewSignal(false), rejected: ui.NewSignal(false)}
	a.data = ui.NewSignalFunc(a.read(), func(x, y screen) bool { return reflect.DeepEqual(x, y) })
	return a
}

func (a *app) read() screen {
	d, err := a.backend.Snapshot()
	if err != nil {
		d = State{}
	}
	if d.Language == "" {
		d.Language = a.defaultLanguage
	}
	return screen{d, err != nil}
}

// Poll results that predate an action must never undo its displayed outcome.
func (a *app) poll() {
	if a.polling || a.busy.Peek() {
		return
	}
	a.polling = true
	gen := a.generation
	go func() {
		d := a.read()
		a.post(func() {
			a.polling = false
			if a.generation != gen || a.busy.Peek() {
				return
			}
			a.data.Set(d)
			a.updateTray()
		})
	}()
}

func (a *app) apply(action func() error) {
	if a.busy.Peek() {
		return
	}
	a.generation++
	a.busy.Set(true)
	go func() {
		err := action()
		d := a.read()
		a.post(func() {
			a.data.Set(d)
			a.busy.Set(false)
			a.rejected.Set(err != nil)
			a.updateTray()
			if d.failed || err != nil {
				a.show()
			}
		})
	}()
}

func (a *app) pause(paused bool) {
	a.apply(func() error { return a.backend.SetPaused(paused) })
}

func (d screen) t(ko, en string) string {
	if d.Language == "ko" {
		return ko
	}
	return en
}

func (d screen) status() (glyph, title, detail string) {
	t := d.t
	switch {
	case d.failed:
		return "needs-you", t("상태 확인 필요", "Check Host status"), t("설정을 읽지 못해 변경을 막았습니다. 접근 권한을 확인하고 다시 시도하세요.", "Changes blocked. Check access to your settings and try again.")
	case !d.Installed:
		return "attention", t("win:rei 설치", "Install win:rei"), t("현재 계정에만 설치합니다. 서명되지 않아 Windows에서 실행을 차단할 수 있습니다.", "Unsigned preview for this account. Windows may warn or block installation.")
	case d.Paused:
		return "paused", t("일시 중지됨", "Access paused"), t("새 명령, 파일 전송과 화면 캡처를 차단했습니다. 실행 중인 작업은 계속됩니다.", "New commands, transfers and captures are blocked. Running jobs continue.")
	default:
		return "attention", t("호스트 설정", "Host settings"), t("이 버전에서는 Mac에서 원격으로 연결할 수 없습니다.", "Remote access from a Mac is unavailable in this preview.")
	}
}

func (d screen) toggle() string {
	if d.Paused {
		return d.t("접근 재개", "Resume access")
	}
	return d.t("일시 중지", "Pause access")
}

func (a *app) menu(d screen) *mygo.Menu {
	_, status, _ := d.status()
	items := []*mygo.MenuItem{
		{Label: a.title + " · " + status, Disabled: true},
		{Label: d.t("호스트 열기", "Open Host"), Click: func(*mygo.MenuItem, *mygo.Window) { a.show() }},
	}
	if d.Installed {
		items = append(items, &mygo.MenuItem{Label: d.toggle(), Click: func(*mygo.MenuItem, *mygo.Window) { a.pause(!d.Paused) }})
	}
	items = append(items, mygo.Separator(), &mygo.MenuItem{Label: d.t("호스트 종료", "Quit Host"), Click: func(*mygo.MenuItem, *mygo.Window) { a.quit() }})
	return mygo.NewMenu(items)
}

const width, height = 584, 700

func Run(b Backend, title string) error {
	mygo.App.SetName(title)
	mygo.App.SetLanguages("en", "ko")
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
		w := mygo.NewWindow(mygo.WindowOptions{
			Title: title, TitleBarStyle: mygo.TitleBarHidden,
			Width: width, Height: height, MinWidth: 500, MinHeight: 420,
			Hidden:  d.Installed && d.StartHidden && err == nil,
			Content: ui.View(a.view),
		})
		a.post = w.Update
		a.show = func() { w.Show(); w.Focus() }
		mygo.App.OnSecondInstance(func([]string, string) { a.show() })
		w.OnClose(func(e *mygo.CloseEvent) {
			if e.Quitting {
				return
			}
			e.PreventDefault()
			if a.data.Peek().Installed && err == nil {
				w.Hide()
			} else {
				a.quit()
			}
		})
		a.updateTray = func() {}
		if err == nil {
			tray.OnClick(a.show)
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
				tray.SetMenu(a.menu(s))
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
			tick := time.NewTicker(15 * time.Second)
			defer tick.Stop()
			for {
				select {
				case <-stop:
					return
				case <-tick.C:
					w.Update(a.poll)
				}
			}
		}()
	})
	return mygo.App.Run()
}
