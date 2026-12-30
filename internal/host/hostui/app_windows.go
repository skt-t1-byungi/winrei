// Package hostui presents local Host controls. Only the backend can grant,
// pause or revoke access. No remote connection is implied by installation.
package hostui

import (
	"errors"
	"reflect"
	"slices"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/design"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/locale"
	"golang.org/x/sys/windows"
)

// Backend serializes operations including concurrent background refreshes.
type Backend interface {
	Snapshot() (State, error)
	Install() error
	SetPaused(bool) error
	Revoke(Mac) error
}

// Only a backend with an enrollment exchange may offer this surface.
// A non-nil Pair snapshot advertises availability. Neither codes nor
// their tickets belong in diagnostics, saved preferences or tray text.
//
// Entering the code on a Mac is the only confirmation. So a nil error from
// CancelPairing does not mean that no Mac got in. Only the next snapshot
// tells, and Dismiss ends the notice about exactly that Mac.
type pairingBackend interface {
	StartPairing() error
	CancelPairing(ticket string) error
	Dismiss(Mac) error
}

// namingBackend stores the owner's own name for a Mac. Empty clears it.
type namingBackend interface{ Rename(Mac, string) error }

type repairBackend interface{ Repair() error }

// lostBackend reports the permanent end of its connection. The window can
// do nothing useful then, so the program ends.
type lostBackend interface{ Lost() <-chan struct{} }

// ErrLost means that the program ended because its backend was lost.
var ErrLost = errors.New("host connection lost")

type State struct {
	Repairable                     bool
	Pair                           *access.PairView `json:"-"`
	Installed, Paused, StartHidden bool
	Administrator                  bool     // commands run as an administrator account
	Name, Announced                string   // this PC, and what the list on a Mac shows if it isn't the same
	Route, Address                 string   // installed service only, never logged
	Public                         bool     // Windows calls the approved network public
	Macs                           []Mac    // newest first
	Notices                        []Notice `json:"-"`
}

// Name is generated and always shown. Label comes from the approved Mac and
// Alias from the owner. Neither identifies a Mac, and names may repeat.
type Mac struct {
	ID, Name     string
	Label, Alias string           `json:"-"`
	Enrollment   access.Principal `json:"-"`
	// Made is when the grant was stored. Zero is older than any date.
	Made time.Time `json:"-"`
	// The Mac must sign in before this time, or the grant lapses unused.
	Waiting time.Time `json:"-"`
}

// Notice says that a code let this Mac in. It stays until the owner of this
// PC dismisses it, even if the Mac is gone by then.
type Notice struct {
	Mac  Mac
	Used bool // the Mac has signed in
	Live bool // the grant still exists
}

type screen struct {
	State
	failed bool
	pairs  bool // the backend can let a Mac in
	words  *locale.Text
}

type app struct {
	backend   Backend
	words     *locale.Text
	data      *ui.Signal[screen]
	busy      *ui.Signal[bool]
	complete  *ui.Signal[bool]
	hide      func()
	fitHeight func(int)
	// What the last action could not do. kept is what an action that starts
	// by itself must not wipe out.
	failures               *ui.Signal[[]string]
	kept                   []string
	post                   func(func())
	quit, show, updateTray func()
	title                  string
	pausePending           bool
	// shown reports whether the window can be seen. codeHidden remembers that
	// it could not while an action ran, which may have opened a code.
	shown      func() bool
	codeHidden bool
	told       map[access.Principal]bool // notices that brought the window up
	urged      bool                      // Quit has shown the window for them
	moved      time.Time                 // when a button may last have come under a resting pointer
	pressed    time.Time                 // the last press on the page
	giving     string                    // ticket of the last cancel
	generation uint64
	polling    bool
	// The row whose name is being edited and the unsaved name survive a changed
	// snapshot. The focus goes back to the row in refocus.
	opened, draft *ui.Signal[string]
	refocus       string
}

func newApp(b Backend, lang string) *app {
	a := &app{title: "WinRei Host", backend: b, words: locale.For(lang),
		shown: func() bool { return true }, told: map[access.Principal]bool{},
		busy: ui.NewSignal(false), complete: ui.NewSignal(false),
		failures: ui.NewSignalFunc(nil, slices.Equal[[]string]), opened: ui.NewSignal(""), draft: ui.NewSignal("")}
	first := a.read()
	a.data = ui.NewSignalFunc(first, func(x, y screen) bool { return reflect.DeepEqual(x, y) })
	a.news(first) // Run opens the window for these
	return a
}

func (a *app) read() screen {
	d, err := a.backend.Snapshot()
	if _, ok := a.backend.(repairBackend); err == nil && d.Repairable && !ok {
		err = errors.New("repair unavailable")
	}
	if err != nil {
		d = State{} // show only recovery controls
	}
	_, pairs := a.backend.(pairingBackend)
	if !pairs || !d.Installed {
		d.Pair, d.Notices = nil, nil
	}
	if d.Paused {
		d.Pair = nil
	}
	return screen{State: d, failed: err != nil, pairs: pairs, words: a.words}
}

func (a *app) publish(d screen) {
	if !d.Installed {
		a.complete.Set(false)
	}
	prev := a.data.Peek()
	a.data.Set(d)
	if a.fitHeight != nil && (prev.failed != d.failed || prev.Repairable != d.Repairable) {
		a.fitHeight(d.preferredHeight())
	}
	a.updateTray()
	if a.news(d) {
		a.show()
		ui.Current().Announce(d.words.Check)
	}
}

// news reports a notice that has not brought the window up yet.
func (a *app) news(d screen) (found bool) {
	for _, n := range d.Notices {
		if !a.told[n.Mac.Enrollment] {
			a.told[n.Mac.Enrollment] = true
			a.urged = false
			found = true
		}
	}
	return found
}

// settling is the moment after a page appeared or moved. A click in it was
// meant for what was there before, such as the second half of a double click.
const settling = 500 * time.Millisecond

// early reports a click that nobody can have meant for the button it hits,
// because the window has only just come up or the page has only just moved.
// Opening a code and answering a notice ask for it.
func (a *app) early() bool { return time.Since(a.moved) < settling }

// observe sees every press on the page before its button does. The first half
// of a double click may have moved the page, whatever it hit.
func (a *app) observe(ev ui.InputEvent) {
	if ev.Kind != ui.InputPointerDown {
		return
	}
	now := time.Now()
	if now.Sub(a.pressed) < settling {
		a.moved = now
	}
	a.pressed = now
}

// leave ends the program, but not with a Mac that nobody could see. A hidden
// window comes up first, and the next attempt ends it in any case. An open
// code ends first, because a Mac may be using it right now. A pause that was
// chosen meanwhile also goes first, and Quit has to be chosen again.
func (a *app) leave(quit func()) {
	d := a.data.Peek()
	switch {
	case a.busy.Peek():
	case d.pending() && d.Pair.Ticket != a.giving:
		a.cancelThen(d.Pair.Ticket, func(now screen) {
			if len(now.Notices) <= len(d.Notices) && !a.pausePending {
				quit()
			}
		})
	case len(d.Notices) > 0 && !a.shown() && !a.urged:
		a.urged = true
		a.show()
	default:
		quit()
	}
}

// startHidden follows the preference, except when a Mac waits to be seen.
func (d screen) startHidden() bool {
	return d.Installed && d.StartHidden && len(d.Notices) == 0
}

// due reports whether this second needs a new state. Follow a code and a Mac
// on its way closely, because the page depends on them.
func (d screen) due(now time.Time) bool {
	return now.Unix()%15 == 0 || d.pending() || d.connecting()
}

// A Mac can revoke itself without an action in this window. While a
// list is visible, check its entries on every tick. Leave idle, hidden
// windows on the slower schedule.
func (a *app) pollDue(d screen, now time.Time) bool {
	return d.due(now) || len(d.Macs) > 0 && a.shown()
}

func (d screen) connecting() bool {
	return slices.ContainsFunc(d.Macs, func(m Mac) bool { return !m.Waiting.IsZero() })
}

// hideCode ends a code as soon as nobody can see it. Whoever reads it later
// or elsewhere must not get in unnoticed. An action that is still running can
// have opened one, so remember it until that action has ended.
func (a *app) hideCode() {
	if a.busy.Peek() {
		a.codeHidden = true
		return
	}
	if d := a.data.Peek(); d.pending() {
		a.cancelPairing(d.Pair.Ticket)
	}
}

// checkCode runs after every new snapshot. A failed read hides the code too.
func (a *app) checkCode(prev screen) {
	hidden := a.codeHidden || !a.shown() || a.complete.Peek()
	a.codeHidden = false
	d := a.data.Peek()
	switch {
	case d.pending() && hidden && d.Pair.Ticket != a.giving:
		a.hideCode() // after a failed cancel the next second tries again
	case d.failed && prev.pending() && !a.busy.Peek():
		a.cancelPairing(prev.Pair.Ticket)
	}
}

// cancelPairing reads the state again in any case. It then shows either no
// code and no new Mac, or the Mac that was faster than the cancel.
func (a *app) cancelPairing(ticket string) { a.cancelThen(ticket, nil) }

func (a *app) cancelThen(ticket string, done func(screen)) {
	if b, ok := a.backend.(pairingBackend); ok && !a.busy.Peek() {
		a.giving = ticket
		a.perform(or(a.words.CancelFailure, func() error { return b.CancelPairing(ticket) }), done)
	}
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
			prev := a.data.Peek()
			a.publish(d)
			a.checkCode(prev)
		})
	}()
}

// or names the failure of a single step.
func or(failure string, step func() error) func() []string {
	return func() []string {
		if step() != nil {
			return []string{failure}
		}
		return nil
	}
}

func (a *app) apply(failure string, step func() error) { a.perform(or(failure, step), nil) }

func (a *app) install() {
	a.perform(or(a.words.InstallFailure, a.backend.Install), func(d screen) {
		if d.Installed {
			a.complete.Set(true)
			if a.fitHeight != nil {
				a.fitHeight(420)
			}
			ui.Current().Announce(d.words.Completed)
		} else {
			a.failures.Set([]string{d.words.InstallFailure})
		}
	})
}

// perform runs action, which returns what it could not do, and then shows the
// state that the backend reports.
func (a *app) perform(action func() []string, success func(screen)) {
	if a.busy.Peek() {
		return
	}
	a.generation++
	kept := a.kept
	a.busy.Set(true)
	go func() {
		failed := action()
		d := a.read()
		a.post(func() {
			prev := a.data.Peek()
			a.failures.Set(slices.Concat(kept, failed))
			a.publish(d)
			a.busy.Set(false)
			// Last, so that a queued pause goes first. It ends a code as well.
			defer a.keeping(func() { a.checkCode(prev) })
			if a.pausePending {
				defer a.keeping(func() {
					a.pausePending = false
					if !d.Paused {
						a.pause(true)
					}
				})
			}
			if d.failed || len(failed) > 0 {
				a.show()
				return
			}
			if success != nil {
				success(d)
			}
		})
	}()
}

// keeping starts something that must not erase what an earlier action failed
// to do, such as disconnecting a Mac.
func (a *app) keeping(next func()) {
	a.kept = a.failures.Peek()
	next()
	a.kept = nil
}

func (a *app) refresh() { a.perform(func() []string { return nil }, nil) }

// offers reports whether a click may open a code. With a Mac connected, a
// paused Host has to be resumed first, because that lets this Mac in as well.
func (d screen) offers() bool {
	return !d.unreachable() && (d.Pair != nil || d.Paused && len(d.Macs) == 0)
}

// connect opens a code. Before the first Mac it also ends the pause that every
// installation starts with.
func (a *app) connect() {
	b, ok := a.backend.(pairingBackend)
	d := a.data.Peek()
	switch {
	case !ok || !d.offers() || a.early(): // a page that just moved must not open a code by accident
	case len(d.Notices) >= access.MaxNotices:
		a.failures.Set([]string{a.words.NoticesFirst})
	default:
		a.perform(func() []string {
			if d.Paused && a.backend.SetPaused(false) != nil {
				return []string{a.words.ResumeFailure}
			}
			if b.StartPairing() == nil {
				return nil
			}
			failed := []string{a.words.PairFailure}
			// Nobody asked for open access without a code.
			if d.Paused && a.backend.SetPaused(true) != nil {
				failed = append(failed, a.words.PauseFailure)
			}
			return failed
		}, nil)
	}
}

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
	failure := a.words.PauseFailure
	if !paused {
		failure = a.words.ResumeFailure
	}
	a.apply(failure, func() error { return a.backend.SetPaused(paused) })
}

// trouble is what keeps every Mac out, and what helps.
func (d screen) trouble() (title, detail string) {
	switch d.Route {
	case "port-conflict":
		return d.words.PortTitle, d.words.PortBusy
	case "other-network":
		return d.words.NetworkTitle, d.words.OtherNetwork
	case "failed":
		return d.words.RouteTitle, d.words.RouteFailure
	}
	return "", ""
}

// unreachable leaves a pause that keeps Macs out in the first place, because
// the owner chose it.
func (d screen) unreachable() bool {
	title, _ := d.trouble()
	return (title != "" || !d.pairs) && (!d.Paused || len(d.Macs) == 0)
}

// status is one of three states once the Host is installed, the same in the
// window, the tray and its menu. The glyph has an exclamation mark only if the
// owner has to act.
func (d screen) status() (glyph, state string) {
	m := d.words
	switch {
	case d.failed:
		return "needs-you", m.ReadFailure
	case d.Repairable:
		return "needs-you", m.RepairTitle
	case !d.Installed:
		return "offline", m.SetupTitle
	case d.unreachable():
		glyph, state = "offline", m.Unreachable
	case d.Paused:
		glyph, state = "paused", m.Paused
	default:
		glyph, state = "normal", m.Available
	}
	if len(d.Notices) > 0 || d.unreachable() && d.Route == "port-conflict" {
		glyph = "needs-you"
	}
	return glyph, state
}

// toggle names the pause button. Without a Mac there is nothing to resume, and
// connecting one ends the pause.
func (d screen) toggle() string {
	switch {
	case !d.Paused:
		return d.words.Pause
	case len(d.Macs) > 0 || !d.pairs:
		return d.words.Resume
	}
	return ""
}

func (a *app) menu(d screen) *mygo.Menu {
	_, state := d.status()
	open := d.words.Open
	if len(d.Notices) > 0 {
		open = d.words.Check
	}
	items := []*mygo.MenuItem{
		{Label: a.title + " · " + state, Disabled: true},
		{Label: open, Click: func(*mygo.MenuItem, *mygo.Window) { a.show() }},
	}
	if label := d.toggle(); d.Installed && label != "" {
		items = append(items, &mygo.MenuItem{Label: label, Click: func(*mygo.MenuItem, *mygo.Window) { a.pause(!d.Paused) }})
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
	default:
		return height
	}
}

// cloaked reports a window that Windows calls visible but doesn't draw, most
// often because the user has switched to another virtual desktop.
func cloaked(h uintptr) bool {
	var by uint32
	err := windows.DwmGetWindowAttribute(windows.HWND(h), windows.DWMWA_CLOAKED, unsafe.Pointer(&by), 4)
	return err == nil && by != 0
}

// TrayOnly among the arguments of a start leaves the window closed. A program
// that already runs gets the arguments of a later start and obeys it as well.
const TrayOnly = "--tray"

// Run shows one window per id. The preview and the installed service use
// different ids, so an open preview never swallows the window with the code.
func Run(b Backend, id, title string) error {
	var gone <-chan struct{}
	if l, ok := b.(lostBackend); ok {
		gone = l.Lost()
	}
	var lost atomic.Bool
	mygo.App.SetName(id)
	mygo.App.SetLanguages(locale.Tags()...)
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	mygo.App.SetName(title)
	if err := design.RegisterFont(mygo.App.Locale()); err != nil {
		return err
	}
	a := newApp(b, mygo.App.Locale())
	a.title = title
	a.quit = func() { a.leave(mygo.App.Quit) }
	mygo.App.WhenReady(func() {
		tray, err := mygo.NewTray(mygo.TrayOptions{ID: "winrei-host", Icon: design.Glyph("offline", 16, false), ToolTip: title})
		d := a.data.Peek()
		scale := mygo.Theme.Preferences().TextScale
		work := mygo.Screen.PrimaryDisplay().WorkArea
		initialWidth := windowExtent(width, 500, work.Width, scale)
		h := windowExtent(d.preferredHeight(), 420, work.Height, scale)
		w := mygo.NewWindow(mygo.WindowOptions{
			Title: title, TitleBarStyle: mygo.TitleBarHidden,
			Width: initialWidth, Height: h, MinWidth: 500, MinHeight: 420,
			Hidden:  d.startHidden() && err == nil,
			Content: ui.View(a.view),
		})
		a.post = w.Update
		// The first frame can take up to a second.
		a.moved = time.Now().Add(time.Second)
		a.show = func() {
			if !w.IsFocused() {
				a.moved = time.Now()
			}
			if w.IsMinimized() {
				w.Restore()
			}
			w.Show()
			w.Focus()
			a.poll()
		}
		a.shown = func() bool { return w.IsVisible() && !w.IsMinimized() && !cloaked(w.NativeHandle()) }
		w.OnHide(a.hideCode)
		w.OnMinimize(a.hideCode)
		a.fitHeight = func(want int) {
			// Leave a user-resized or maximized window alone.
			r := w.Bounds()
			if w.IsMaximized() || r.Height != h || r.Width != initialWidth {
				return
			}
			work := mygo.Screen.DisplayMatching(r).WorkArea
			target := windowExtent(want, 420, work.Height, mygo.Theme.Preferences().TextScale)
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
			}
		}
		mygo.App.OnSecondInstance(func(args []string, _ string) {
			if !slices.Contains(args, TrayOnly) {
				a.show()
			}
		})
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
			a.attachTray(tray, w)
			// Explorer retains the very first tooltip as the accessible
			// name and can append subsequent tooltips to it. Keep the name
			// stable. The glyph and the menu carry the current status.
			tray.SetAccessibilityLabel(title)
			show := design.Glyphs(tray)
			a.updateTray = func() {
				glyph, _ := a.data.Peek().status()
				show(glyph)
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
				case <-gone:
					// A dead window would also block a new one.
					lost.Store(true)
					gone = nil
					mygo.App.Quit()
				case now := <-tick.C:
					w.Update(func() {
						d := a.data.Peek()
						if d.pending() && !a.shown() {
							a.hideCode()
						}
						if a.pollDue(d, now) {
							a.poll()
						}
					})
				}
			}
		}()
	})
	if err := mygo.App.Run(); err != nil {
		return err
	}
	if lost.Load() {
		return ErrLost
	}
	return nil
}
