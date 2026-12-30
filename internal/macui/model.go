// Package macui presents the Mac client's device, setup and activity services.
package macui

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/activity"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/setup"
)

type page string

const (
	tools    page = "setup"
	pick     page = "pick"
	code     page = "code"
	ready    page = "ready"
	settings page = "settings"
	conflict page = "conflict"
	jobs     page = "jobs"
)

type service interface {
	MacName() (string, error)
	Stored(address string) (*devices.Former, error)
	Pair(ctx context.Context, address, code string, shown *devices.Former) (devices.Paired, error)
	Check(context.Context, string) (devices.Device, error)
	Rename(id, name string) error
	Revoke(context.Context, string) error
	SetDefault(string) error
}

type snapshot struct {
	pcs       []devices.Device
	defaultID string
	jobs      []activity.Entry
	setup     setup.Status
}

// goal is the PC that the code page asks for. It stays the same if another
// one is picked while its address is checked.
type goal struct {
	name, address string
	former        *devices.Former // the stored PC that a new connection may replace
}

type app struct {
	store     service
	reveal    func(string) error
	openTrash func() error
	preview   func(string) error // shows a file without running it
	reviewFor func(activity.Entry) reviewer
	load      func() (snapshot, error)
	install   func(bool, bool, bool) (setup.Status, error)
	browse    func(context.Context) ([]devices.Candidate, error)
	desktop   func(context.Context, *devices.Device) error
	// signInOptions opens the page for the password on the screen of the PC.
	signInOptions func(context.Context, devices.Device) error
	openURL       func(string)
	tried, next   *ui.Signal[string] // the attempt in Windows App, and what to do about the password
	// ask records which of these jobs have ended on their PC.
	ask func(context.Context, devices.Device, []activity.Entry) error

	lang                     string
	screen                   *ui.Signal[page]
	selected                 *ui.Signal[string]
	data                     *ui.Signal[snapshot]
	clock, today             *ui.Signal[time.Time]
	nearby                   *ui.Signal[[]devices.Candidate]
	picked                   *ui.Signal[devices.Candidate] // of the ones nearby, instead of an address
	blocked                  *ui.Signal[bool]              // macOS keeps this app off the local network
	address, pin, note, busy *ui.Signal[string]
	doing                    *ui.Signal[string] // like busy, but only once it takes long enough to say so
	job, macName             *ui.Signal[string]
	goal                     *ui.Signal[goal]
	naming, newName          *ui.Signal[string] // the PC that is getting a new name

	more         bool // connecting while a PC is there already: part of the devices, not a setup step
	connected    int  // codes that worked, to tell a late result that it is outdated
	renamed      bool // the focus goes back to the button that opened the name
	cancel       context.CancelFunc
	generation   uint64
	failedChecks map[string]string
	silent       map[string]time.Time // when a PC last failed to say how its jobs are doing
	copies       string               // the folder with the versions that a review opened

	hide, quit func()
	show       func()       // brings the window to the front, in place of the menu
	within     func(func()) // runs in the window, which outlives the menu
}

func newApp(lang string, data snapshot) *app {
	data = data.current(nil)
	a := &app{lang: lang, screen: ui.NewSignal(tools), selected: ui.NewSignal(data.target().ID),
		// Times read from a file differ in ==, because each has its own zone.
		data:    ui.NewSignalFunc(data, func(x, y snapshot) bool { return reflect.DeepEqual(x, y) }),
		clock:   ui.NewSignal(time.Now()),
		today:   ui.NewSignal(midnight(time.Now())),
		nearby:  ui.NewSignalFunc([]devices.Candidate(nil), slices.Equal[[]devices.Candidate]),
		picked:  ui.NewSignal(devices.Candidate{}),
		blocked: ui.NewSignal(false),
		address: ui.NewSignal(""), pin: ui.NewSignal(""), note: ui.NewSignal(""), busy: ui.NewSignal(""), doing: ui.NewSignal(""),
		job: ui.NewSignal(""), macName: ui.NewSignal(""), goal: ui.NewSignal(goal{}),
		tried: ui.NewSignal(""), next: ui.NewSignal(""), naming: ui.NewSignal(""), newName: ui.NewSignal(""),
		failedChecks: map[string]string{},
		hide:         func() {}, quit: func() {}, show: func() {}, within: func(f func()) { f() }}
	if len(data.pcs) > 0 {
		a.screen.Set(settings)
	}
	return a
}

func (a *app) tick(now time.Time) {
	a.clock.Set(now)
	a.today.Set(midnight(now))
}

func (a *app) t(ko, en string) string {
	switch a.lang {
	case "en":
		return en
	case "ko":
		return ko
	}
	if text, ok := words()[en][a.lang]; ok {
		return text
	}
	return en
}

// count is t for a number. Only English has a form of its own for one.
func (a *app) count(n int, ko, one, more string) string {
	if n == 1 && a.lang == "en" {
		return one
	}
	return fmt.Sprintf(a.t(ko, more), n)
}

func (a *app) working() bool { return a.busy.Get() != "" }

// Discovery and code entry must be opt-in. Never ask for a secret when
// the configured store cannot complete enrollment.
func (a *app) canPair() bool {
	s, ok := a.store.(interface{ PairingAvailable() bool })
	return ok && s.PairingAvailable()
}

func (a *app) navigate(p page) {
	if a.busy.Peek() != "" {
		return
	}
	a.pin.Set("")
	d := a.data.Peek()
	if p == settings && len(d.pcs) == 0 {
		p = pick
	}
	if (p == pick || p == code) && !a.canPair() {
		p = tools
	}
	if p != pick && p != code && len(d.pcs) > 0 {
		a.address.Set("")
	}
	a.note.Set("")
	a.tried.Set("")
	switch p {
	case settings:
		if d.find(a.selected.Peek()).ID == "" {
			a.selected.Set(d.target().ID)
		}
	case pick:
		a.more = len(d.pcs) > 0
	}
	if p != settings || a.naming.Peek() != a.selected.Peek() {
		a.naming.Set("")
	}
	a.screen.Set(p)
	if p == pick {
		a.search()
	}
}

// open goes to a page from the menu.
func (a *app) open(p page) {
	a.show()
	a.within(func() { a.elsewhere(p) })
}

// leave gives up connecting, at any time.
func (a *app) leave() {
	back := settings
	switch p := a.screen.Peek(); {
	case p != pick && p != code:
		return
	case a.more:
	case p == code:
		back = pick
	default:
		back = tools
	}
	a.cancelWork()
	a.navigate(back)
}

func (d snapshot) find(id string) devices.Device {
	for _, pc := range d.pcs {
		if pc.ID == id {
			return pc
		}
	}
	return devices.Device{}
}

// target is the PC the menu speaks for: the default, or the only one while no
// default is set. A default that is missing never falls back to another PC.
func (d snapshot) target() devices.Device {
	if d.defaultID == "" && len(d.pcs) == 1 {
		return d.pcs[0]
	}
	return d.find(d.defaultID)
}

// heard is the last time that something came from a PC.
func (d snapshot) heard(id string) time.Time {
	last := d.find(id).Checked
	for _, j := range d.jobs {
		if j.DeviceID == id && j.Updated.After(last) {
			last = j.Updated
		}
	}
	return last
}

// current calls a job running only while its PC can be asked about it. The
// receipt keeps what was last known.
func (d snapshot) current(silent map[string]time.Time) snapshot {
	list := slices.Clone(d.jobs)
	for i, j := range list {
		if j.State == "running" && (d.find(j.DeviceID).State != "ready" || silent[j.DeviceID].After(d.heard(j.DeviceID))) {
			list[i].State = "unknown"
		}
	}
	d.jobs = list
	return d
}

// age tells when a PC was checked, once that is too long ago to rely on.
func (a *app) age(pc devices.Device) string {
	if pc.State == "unknown" {
		return ""
	}
	if pc.Checked.IsZero() { // from before the time was kept
		return a.t("오래전", "a while ago")
	}
	switch d := a.clock.Get().Sub(pc.Checked); {
	case d < 10*time.Minute:
		return ""
	case d < time.Hour:
		n := int(d / time.Minute)
		return a.count(n, "%d분 전", "1 minute ago", "%d minutes ago")
	case d < 24*time.Hour:
		n := int(d / time.Hour)
		return a.count(n, "%d시간 전", "1 hour ago", "%d hours ago")
	default:
		n := int(d / (24 * time.Hour))
		return a.count(n, "%d일 전", "1 day ago", "%d days ago")
	}
}

func (a *app) message(err error) string {
	t := a.t
	switch {
	case err == nil:
		return ""
	// First, because they also carry the reason why the PC did not confirm.
	case errors.Is(err, devices.ErrPending) && errors.Is(err, devices.ErrNoKey):
		return t("이 Mac에서는 연결을 해제했습니다. PC의 WinRei Host에서도 이 Mac의 연결을 해제하세요.", "Disconnected on this Mac. Disconnect this Mac in WinRei Host on the PC as well.")
	case errors.Is(err, devices.ErrPending):
		return t("연결을 해제했습니다. PC가 응답하지 않아, PC에 남은 권한은 다시 연결될 때 자동으로 지웁니다.", "Disconnected. The PC didn’t answer, so WinRei removes the access left on it once the PC is back.")
	case errors.Is(err, devices.ErrLocalRemoval):
		return t("연결을 해제했습니다.", "Disconnected.")
	case errors.Is(err, devices.ErrLocalNetwork):
		return t("로컬 네트워크 접근을 허용한 뒤 다시 찾아보세요.", "Allow Local Network access, then search again.")
	case errors.Is(err, devices.ErrUntracked) && errors.Is(err, devices.ErrIdentity):
		return t("다른 PC가 응답했습니다. PC의 목록에 방금 추가된 이 Mac이 있으면 연결을 해제하세요.", "A different PC responded. If its list now shows this Mac, disconnect it there.")
	case errors.Is(err, devices.ErrUntracked):
		return t("연결을 마치지 못했습니다. PC의 목록에 방금 추가된 이 Mac이 있으면 연결을 해제하고, 새 코드로 다시 시도하세요.", "Couldn’t finish connecting. If the PC’s list now shows this Mac, disconnect it there and try a new code.")
	case errors.Is(err, devices.ErrProtocol):
		return t("이 미리보기에서는 아직 Windows PC에 연결할 수 없습니다.", "This preview can’t connect to a Windows PC yet.")
	case errors.Is(err, devices.ErrCleanup):
		return t("PC의 임시 파일을 지우지 못했습니다. PC의 임시 폴더와 권한을 확인하세요.", "Couldn’t delete a temporary file on the PC. Check its temporary folder and permissions.")
	case errors.Is(err, devices.ErrProbeUnknown):
		return t("PC에서 확인 명령이 끝났는지 알 수 없습니다. 연결 상태를 확인하세요.", "Couldn’t tell whether the test command finished. Check the connection.")
	case errors.Is(err, devices.ErrCheckRequired):
		return t("이 PC의 연결을 다시 확인하세요.", "Check this PC’s connection again.")
	case errors.Is(err, devices.ErrCommand):
		return t("PC에서 명령을 실행하지 못했습니다. Windows 계정의 실행 권한을 확인하세요.", "Couldn’t run a command on the PC. Check what its Windows account may run.")
	case errors.Is(err, devices.ErrTransfer):
		return t("PC와 파일을 주고받지 못했습니다. PC의 쓰기 권한과 남은 저장 공간을 확인하세요.", "Couldn’t exchange files with the PC. Check its write permissions and free space.")
	case errors.Is(err, devices.ErrDesktop):
		return t("App Store에서 Windows App을 설치한 뒤 다시 여세요.", "Install Windows App from the App Store, then open it again.")
	case errors.Is(err, devices.ErrRDPNoAnswer):
		return t("원격 데스크톱이 켜져 있지만 응답하지 않습니다. PC의 방화벽과 네트워크를 확인하세요.", "Remote Desktop is on but doesn’t answer. Check the PC’s firewall and the network.")
	case errors.Is(err, devices.ErrRDPOff):
		return t("PC의 Windows 설정에서 원격 데스크톱을 켜세요.", "Turn on Remote Desktop in the Windows settings of the PC.")
	case errors.Is(err, devices.ErrRDPUnsupported):
		return t("이 Windows 에디션은 원격 데스크톱을 지원하지 않습니다.", "This Windows edition doesn’t support Remote Desktop.")
	case errors.Is(err, devices.ErrRDP):
		return t("PC에서 원격 데스크톱 설정을 확인하세요.", "Check the Remote Desktop settings on the PC.")
	case errors.Is(err, devices.ErrSettings):
		return t("Windows PC에서 설정을 열지 못했습니다. PC에서 설정 > 계정 > 로그인 옵션을 여세요.", "Couldn’t open Settings on the Windows PC. Open Settings > Accounts > Sign-in options there.")
	case errors.Is(err, devices.ErrUnknown):
		return t("이 Mac의 권한을 확인하지 못했습니다. PC에서 WinRei Host를 연 뒤 다시 확인하세요.", "Couldn’t check this Mac’s access. Open WinRei Host on the PC, then check again.")
	case errors.Is(err, devices.ErrCode):
		return t("코드가 맞지 않습니다. PC에 보이는 코드를 다시 입력하세요. PC에 모르는 Mac이 나타났다면 연결을 해제하세요.", "Wrong code. Enter the one on the PC again. If the PC now shows a Mac you don’t know, disconnect it there.")
	case errors.Is(err, devices.ErrExpired):
		return t("코드가 만료됐습니다. PC에서 새 코드를 받으세요.", "The code has expired. Get a new one on the PC.")
	case errors.Is(err, devices.ErrAddress):
		return t("PC의 호스트 이름이나 IP 주소를 입력하세요.", "Enter the PC’s hostname or IP address.")
	case errors.Is(err, devices.ErrIdentity):
		return t("다른 PC가 응답했습니다. PC를 다시 설치했다면 다시 연결하세요.", "A different PC responded. If you reinstalled yours, connect it again.")
	case errors.Is(err, devices.ErrNoKey):
		return t("이 앱은 이 PC의 키를 쓸 수 없습니다. PC에서 이 Mac의 연결을 해제하고 다시 연결하세요.", "This app can’t use its key for this PC. Disconnect this Mac on the PC, then connect again.")
	case errors.Is(err, devices.ErrDenied):
		return t("접근이 거부됐습니다. PC의 목록에 이 Mac이 있는지 확인하세요.", "Access denied. Check that the PC lists this Mac.")
	case errors.Is(err, devices.ErrPairPaused):
		return t("PC가 일시 중지됐습니다. PC에서 ‘접근 재개’를 누르고 새 코드로 다시 연결하세요.", "The PC is paused. Choose Resume access there, then connect with a new code.")
	case errors.Is(err, devices.ErrPaused):
		return t("PC에서 ‘접근 재개’를 누르세요. 실행 중인 작업은 계속됩니다.", "Choose Resume access on the PC. Running jobs continue.")
	case errors.Is(err, devices.ErrOffline), errors.Is(err, context.DeadlineExceeded):
		return t("PC의 전원과 네트워크를 확인한 뒤 다시 시도하세요.", "Check the PC’s power and network, then try again.")
	default:
		return t("작업을 마치지 못했습니다. 설치 위치와 접근 권한을 확인하세요.", "Couldn’t finish. Check the installation and permissions.")
	}
}

// Work never mutates signals. Only the active request may publish a result.
// Reload even after failure: a revocation may now be pending on the Host.
func (a *app) run(label string, work func(context.Context) (func(), error)) {
	a.runFor(90*time.Second, label, work, nil)
}

// runFor also asks late, if there is one, what to say about a result that came
// after the user had canceled.
func (a *app) runFor(limit time.Duration, label string, work func(context.Context) (func(), error), late func(error) string) {
	if a.busy.Peek() != "" {
		return
	}
	c := ui.Current()
	a.busy.Set(label)
	a.note.Set("")
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	a.cancel = cancel
	a.generation++
	current := a.generation
	c.After(160*time.Millisecond, func() {
		if a.generation == current {
			a.doing.Set(a.busy.Peek())
		}
	})
	go func() {
		defer cancel()
		done, err := work(ctx)
		data, loadErr := a.load()
		c.Post(func() {
			if a.generation != current {
				if s := a.screen.Peek(); late != nil && s != ready && s != conflict {
					if note := late(err); note != "" {
						a.note.Set(note)
					}
				}
				return
			}
			a.done()
			if loadErr == nil {
				a.refresh(data)
			}
			if done != nil {
				done()
			}
			if err == nil {
				err = loadErr
			}
			if err != nil {
				a.note.Set(strings.TrimSpace(a.note.Peek() + a.t(" ", " ") + a.message(err)))
			}
		})
	}()
}

func (a *app) cancelWork() {
	if a.cancel == nil {
		return
	}
	a.generation++
	a.cancel()
	a.done()
}

func (a *app) done() {
	a.cancel = nil
	a.busy.Set("")
	a.doing.Set("")
}

func (a *app) search() {
	a.nearby.Set(nil)
	a.picked.Set(devices.Candidate{})
	a.blocked.Set(false)
	a.run(a.t("주변 PC 찾는 중…", "Looking for PCs…"), func(ctx context.Context) (func(), error) {
		found, err := a.browse(ctx)
		blocked := errors.Is(err, devices.ErrLocalNetwork)
		if blocked {
			err = nil // the empty list says it
		}
		return func() { a.nearby.Set(found); a.blocked.Set(blocked) }, err
	})
}

func (a *app) chosen() devices.Candidate {
	if c := a.picked.Get(); c.Address != "" {
		return c
	}
	address := strings.TrimSpace(a.address.Get())
	return devices.Candidate{Name: address, Address: address}
}

// enter opens the code page. The stored PC that the new one may replace and
// the name of this Mac have to be on it before the code is used.
func (a *app) enter() {
	to := a.chosen()
	if to.Address == "" || !a.canPair() {
		return
	}
	a.run(a.t("주소 확인 중…", "Checking the address…"), func(context.Context) (func(), error) {
		old, err := a.store.Stored(to.Address)
		if err != nil {
			return nil, err
		}
		name, err := a.store.MacName()
		if err != nil {
			return nil, err
		}
		if old != nil {
			to.Name = old.Alias
		}
		return func() {
			a.goal.Set(goal{to.Name, to.Address, old})
			a.macName.Set(name)
			a.navigate(code)
		}, nil
	})
}

func (a *app) pair() {
	if !a.canPair() {
		a.pin.Set("")
		return
	}
	pin, to, before := a.pin.Peek(), a.goal.Peek(), a.connected
	if len(pin) != 6 || to.address == "" || a.busy.Peek() != "" {
		return
	}
	a.pin.Set("")
	var pc devices.Paired // set before the result is posted
	// The code lasts two minutes, then the first readiness check follows.
	a.runFor(3*time.Minute, a.t("PC에 연결하는 중…", "Connecting to the PC…"), func(ctx context.Context) (_ func(), err error) {
		pc, err = a.store.Pair(ctx, to.address, pin, to.former)
		if pc.ID == "" {
			return nil, err
		}
		return func() {
			a.connected++
			a.selected.Set(pc.ID)
			a.address.Set("")
			note := a.outcome(pc, to.former)
			if a.more {
				a.navigate(settings) // its own page tells everything, there is no setup to finish
				note = strings.TrimSpace(a.t("연결했습니다. ", "Connected. ") + note)
			} else {
				a.navigate(ready)
			}
			a.note.Set(note)
		}, err
	}, func(err error) string {
		switch {
		case a.connected != before:
			return "" // The advice would name the good connection.
		case errors.Is(err, devices.ErrUntracked):
			return a.message(devices.ErrUntracked)
		case pc.ID == "" || pc.Kept:
			return ""
		}
		return strings.TrimSpace(fmt.Sprintf(a.t("취소하기 전에 ‘%s’에 이미 연결됐습니다. 원하지 않으면 기기에서 연결을 해제하세요. ", "“%s” was connected before you canceled. If you don’t want it, disconnect it in Devices. "), pc.Alias) + a.outcome(pc, to.former))
	})
}

// moves names what a stored PC hands on to the connection that replaces it.
func (a *app) moves(old *devices.Former) string {
	var list []string
	if old.Default && len(a.data.Peek().pcs) > 1 { // a single PC is not called the default
		list = append(list, a.t("기본 PC 설정", "the default"))
	}
	if n := len(old.Projects); n > 0 {
		list = append(list, a.count(n, "프로젝트 %d개", "1 project", "%d projects"))
	}
	return strings.Join(list, a.t("과 ", " and "))
}

// outcome tells what a new connection did to the stored PCs. The code page
// could only say what may happen.
func (a *app) outcome(pc devices.Paired, old *devices.Former) string {
	t := a.t
	var note string
	if pc.Replaced {
		if moves := a.moves(old); moves != "" {
			note = fmt.Sprintf(t("%s도 이어받았습니다. ", "It took over %s. "), moves)
		}
	} else if old != nil && old.ID != pc.ID {
		note = fmt.Sprintf(t("저장된 ‘%s’도 그대로 남아 있습니다. ", "The stored “%s” stays as well. "), old.Alias)
	}
	if pc.Kept {
		note += t("이미 연결한 PC라 기존 연결을 유지했습니다. ", "This PC was connected already, so nothing changed. ")
	}
	if pc.Twice {
		note += t("PC의 목록에 이 Mac이 두 번 나오면 오래된 항목의 연결을 해제하세요.", "If the PC lists this Mac twice, disconnect the older entry there.")
	}
	return strings.TrimSpace(note)
}

// A failed check can leave the last stored observation unchanged (for
// example when persisting the result failed). Never re-enable Done on
// the next periodic reload without evidence for this enrollment.
func (a *app) refresh(d snapshot) {
	d = d.current(a.silent)
	if len(a.failedChecks) > 0 {
		d.pcs = slices.Clone(d.pcs)
		for i, pc := range d.pcs {
			if generation, failed := a.failedChecks[pc.ID]; failed && pc.Enrollment == generation && pc.State == "ready" {
				d.pcs[i].State = "unknown"
				d.pcs[i].Desktop = "unknown"
				d.pcs[i].RDP = "unknown"
			}
		}
	}
	a.data.Set(d)
	// With no PC left, the only next step is to connect one.
	if len(d.pcs) == 0 {
		a.more = false
		if p := a.screen.Peek(); p == settings || p == ready {
			a.navigate(pick)
		}
	}
}

func (a *app) check(id string) {
	generation := a.data.Peek().find(id).Enrollment
	a.run(a.t("연결 확인 중…", "Checking connection…"), func(ctx context.Context) (func(), error) {
		checked, err := a.store.Check(ctx, id)
		return func() {
			d := a.data.Peek()
			if d.find(id).Enrollment != generation {
				return
			}
			if err != nil || checked.ID != id || checked.State != "ready" || checked.Enrollment != generation {
				a.failedChecks[id] = generation
			} else {
				delete(a.failedChecks, id)
				d.pcs = slices.Clone(d.pcs)
				for i, pc := range d.pcs {
					if pc.ID == id && pc.State == "unknown" {
						d.pcs[i] = checked
					}
				}
			}
			a.refresh(d)
			// The page of a PC that can't be used says why, with the step that helps.
			if err != nil && !(a.screen.Peek() == settings && held(d.find(id).State)) {
				a.note.Set(a.message(err))
			}
		}, nil
	})
}

// rename gives a PC the name that this Mac shows. An empty one, or the PC's
// own, follows the PC again.
func (a *app) rename(pc devices.Device, name string, done func()) {
	name = strings.TrimSpace(name)
	if name == pc.PCName {
		name = ""
	}
	if name != "" && !v1.ValidName(name) {
		a.note.Set(a.t("이름에 쓸 수 없는 글자가 있습니다.", "The name contains a character that can’t be used."))
		return
	}
	a.run(a.t("저장 중…", "Saving…"), func(context.Context) (func(), error) {
		if err := a.store.Rename(pc.ID, name); err != nil {
			return nil, err
		}
		return done, nil
	})
}

// The menu has no room for a reason, so what failed there goes on in the
// window.
func (a *app) makeDefault(id string, failed func()) {
	a.try(a.t("저장 중…", "Saving…"), func(context.Context) error { return a.store.SetDefault(id) }, failed)
}

func (a *app) handOff(pc devices.Device, failed func()) {
	a.run(a.t("Windows App 여는 중…", "Opening Windows App…"), func(ctx context.Context) (func(), error) {
		if err := a.desktop(ctx, &pc); err != nil {
			return failed, err
		}
		return func() { a.next.Set(""); a.tried.Set(attempt(pc)) }, nil
	})
}

func (a *app) try(label string, work func(context.Context) error, failed func()) {
	a.run(label, func(ctx context.Context) (func(), error) {
		if err := work(ctx); err != nil {
			return failed, err
		}
		return nil, nil
	})
}
