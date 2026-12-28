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
	Revoke(context.Context, string) error
	SetDefault(string) error
}

type snapshot struct {
	pcs       []devices.Device
	defaultID string
	jobs      []activity.Entry
	setup     setup.Status
}

type app struct {
	store                    service
	reveal                   func(string) error
	reviewFor                func(activity.Entry) reviewer
	savePath                 func(string) (string, error)
	load                     func() (snapshot, error)
	install                  func(bool, bool, bool) (setup.Status, error)
	browse                   func(context.Context) ([]devices.Candidate, error)
	desktop                  func(context.Context, devices.Device) error
	ko                       bool
	screen                   *ui.Signal[page]
	selected                 *ui.Signal[string]
	data                     *ui.Signal[snapshot]
	nearby                   *ui.Signal[[]devices.Candidate]
	address, pin, note, busy *ui.Signal[string]
	job                      *ui.Signal[string]
	former                   *ui.Signal[*devices.Former] // shown on the code page
	macName                  *ui.Signal[string]          // there too
	cancel                   context.CancelFunc
	generation               uint64
	failedChecks             map[string]string
	hide, quit               func()
	open                     func(page)
}

func newApp(ko bool, data snapshot) *app {
	a := &app{ko: ko, screen: ui.NewSignal(tools), selected: ui.NewSignal(data.defaultID),
		data: ui.NewSignalFunc(data, func(x, y snapshot) bool {
			return x.defaultID == y.defaultID && x.setup == y.setup && slices.Equal(x.pcs, y.pcs) && reflect.DeepEqual(x.jobs, y.jobs)
		}),
		nearby:  ui.NewSignalFunc([]devices.Candidate(nil), slices.Equal[[]devices.Candidate]),
		address: ui.NewSignal(""), pin: ui.NewSignal(""), note: ui.NewSignal(""), busy: ui.NewSignal(""), job: ui.NewSignal(""), former: ui.NewSignal[*devices.Former](nil), macName: ui.NewSignal(""),
		failedChecks: map[string]string{}, hide: func() {}, quit: func() {}}
	if len(data.pcs) > 0 {
		a.screen.Set(settings)
		if data.defaultID == "" {
			a.selected.Set(data.target().ID)
		}
	}
	a.open = a.navigate
	return a
}

func (a *app) t(ko, en string) string {
	if a.ko {
		return ko
	}
	return en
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
	if (p == pick || p == code) && !a.canPair() {
		p = tools
	}
	a.note.Set("")
	a.screen.Set(p)
	if p == pick {
		a.search()
	}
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

func (a *app) message(err error) string {
	switch {
	case err == nil:
		return ""
	// First, because they also carry the reason why the PC did not confirm.
	case errors.Is(err, devices.ErrPending) && errors.Is(err, devices.ErrNoKey):
		return a.t("이 Mac에서 연결을 끊었습니다. 이 앱으로는 PC에 남은 권한을 지울 수 없으니 PC의 Mac 목록에서 이 Mac을 지우세요.", "Unpaired on this Mac. This app can’t remove the access left on the PC. Remove this Mac from the list there.")
	case errors.Is(err, devices.ErrPending):
		return a.t("이 Mac에서 연결을 끊었습니다. PC가 다시 보이면 PC에 남은 권한도 자동으로 지웁니다.", "Unpaired on this Mac. When the PC is back, WinRei removes the access left on it.")
	case errors.Is(err, devices.ErrLocalRemoval):
		return a.t("페어링을 해제했습니다. 이 Mac에 남은 키는 자동으로 지웁니다.", "Unpaired. WinRei will delete the key left on this Mac.")
	case errors.Is(err, devices.ErrLocalNetwork):
		return a.t("로컬 네트워크 접근을 허용한 뒤 다시 찾아보세요.", "Allow Local Network access, then search again.")
	case errors.Is(err, devices.ErrUntracked) && errors.Is(err, devices.ErrIdentity):
		return a.t("다른 기기가 응답했습니다. PC에서 이번 시도로 추가된 항목만 해제하고 기기 ID를 확인하세요.", "A different device responded. On the PC, remove only the entry from this attempt and verify the device ID.")
	case errors.Is(err, devices.ErrUntracked):
		return a.t("연결을 마치지 못했습니다. PC에서 이번 시도로 추가된 항목만 해제한 뒤 새 코드로 다시 시도하세요.", "Pairing didn’t finish. On the PC, remove only the entry from this attempt, then try a new code.")
	case errors.Is(err, devices.ErrProtocol):
		return a.t("이 미리보기에서는 아직 Windows PC에 연결할 수 없습니다.", "This preview can’t connect to a Windows PC yet.")
	case errors.Is(err, devices.ErrCleanup):
		return a.t("임시 파일 삭제 실패 · PC의 임시 폴더와 권한을 확인하세요.", "Probe cleanup failed. Check the PC’s temporary directory and permissions.")
	case errors.Is(err, devices.ErrProbeUnknown):
		return a.t("PC에서 확인 명령이 끝났는지 알 수 없습니다. 연결 상태를 확인하세요.", "Couldn’t confirm whether the test command finished. Check the connection.")
	case errors.Is(err, devices.ErrCheckRequired):
		return a.t("이 PC의 연결을 다시 확인하세요.", "Check this PC’s connection again.")
	case errors.Is(err, devices.ErrCommand):
		return a.t("명령 실행 실패 · Windows 계정의 실행 권한을 확인하세요.", "Command check failed. Check execution permissions on Windows.")
	case errors.Is(err, devices.ErrTransfer):
		return a.t("파일 검증 실패 · PC의 쓰기 권한과 저장 공간을 확인하세요.", "File check failed. Check write permissions and free space on the PC.")
	case errors.Is(err, devices.ErrDesktop):
		return a.t("Windows App을 설치한 뒤 PC 주소를 직접 추가하세요.", "Install Windows App and add the PC by address.")
	case errors.Is(err, devices.ErrRDP):
		return a.t("PC에서 원격 데스크톱 설정을 확인하세요.", "Check Remote Desktop settings on the PC.")
	case errors.Is(err, devices.ErrUnknown):
		return a.t("접근 권한 미확인 · PC에서 WinRei를 열어 다시 확인하세요.", "Access unknown. Open WinRei on the PC and recheck.")
	case errors.Is(err, devices.ErrCode):
		return a.t("코드를 확인한 후 다시 입력하세요. PC에 모르는 Mac이 연결됐다고 나오면 그 연결을 끊으세요.", "Check the code on the PC and enter it again. If the PC says that a Mac you don’t know connected, disconnect that one there.")
	case errors.Is(err, devices.ErrExpired):
		return a.t("코드가 만료됐습니다. PC에서 새 코드를 받으세요.", "Code expired. Request a new one on the PC.")
	case errors.Is(err, devices.ErrAddress):
		return a.t("PC의 호스트 이름이나 IP 주소를 입력하세요.", "Enter the PC’s hostname or IP address.")
	case errors.Is(err, devices.ErrIdentity):
		return a.t("다른 기기가 응답했습니다. PC를 다시 설치했다면 다시 연결하세요.", "A different device responded. If you reinstalled the PC, reconnect it.")
	case errors.Is(err, devices.ErrNoKey):
		return a.t("이 앱은 이 PC의 키를 쓸 수 없습니다. PC의 Mac 목록에서 이 Mac을 지우고 다시 연결하세요.", "This app can’t use its key for this PC. Remove this Mac from the list there and reconnect.")
	case errors.Is(err, devices.ErrDenied):
		return a.t("접근이 거부됐습니다. PC의 Mac 목록에 이 Mac이 있는지 확인하세요.", "Access denied. Check that the PC lists this Mac.")
	case errors.Is(err, devices.ErrPairPaused):
		return a.t("PC에서 WinRei를 재개한 뒤 새 코드로 다시 연결하세요.", "Resume WinRei on the PC, then pair again with a new code.")
	case errors.Is(err, devices.ErrPaused):
		return a.t("PC에서 WinRei를 재개하세요. 실행 중인 작업은 계속됩니다.", "Resume WinRei on the PC. Running jobs continue.")
	case errors.Is(err, devices.ErrOffline), errors.Is(err, context.DeadlineExceeded):
		return a.t("PC의 전원과 네트워크를 확인한 뒤 다시 시도하세요.", "Check PC power and network, then try again.")
	default:
		return a.t("작업을 마치지 못했습니다. 설치 위치와 접근 권한을 확인하세요.", "Couldn’t finish. Check the installation and permissions.")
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
	go func() {
		defer cancel()
		done, err := work(ctx)
		data, loadErr := a.load()
		c.Post(func() {
			if a.generation != current {
				// After a later success the advice would name the good one.
				if s := a.screen.Peek(); late != nil && (s == pick || s == code) {
					if note := late(err); note != "" {
						a.note.Set(note)
					}
				}
				return
			}
			a.cancel = nil
			a.busy.Set("")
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
				a.note.Set(strings.TrimSpace(a.note.Peek() + " " + a.message(err)))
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
	a.cancel = nil
	a.busy.Set("")
}

func (a *app) search() {
	a.nearby.Set(nil)
	a.run(a.t("주변 PC 찾는 중…", "Looking for PCs…"), func(ctx context.Context) (func(), error) {
		found, err := a.browse(ctx)
		return func() { a.nearby.Set(found) }, err
	})
}

// enter opens the code page. The stored PC that the new one may replace and
// the name of this Mac have to be on it before the code is used.
func (a *app) enter() {
	address := strings.TrimSpace(a.address.Peek())
	if address == "" || !a.canPair() {
		return
	}
	a.run(a.t("주소 확인 중…", "Checking the address…"), func(context.Context) (func(), error) {
		old, err := a.store.Stored(address)
		if err != nil {
			return nil, err
		}
		name, err := a.store.MacName()
		if err != nil {
			return nil, err
		}
		return func() {
			a.address.Set(address) // another PC may have been picked meanwhile
			a.former.Set(old)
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
	pin, address := a.pin.Peek(), strings.TrimSpace(a.address.Peek())
	if len(pin) != 6 || address == "" || a.busy.Peek() != "" {
		return
	}
	a.pin.Set("")
	old := a.former.Peek()
	var pc devices.Paired // set before the result is posted
	// The code lasts two minutes, then the first readiness check follows.
	a.runFor(3*time.Minute, a.t("PC에 연결하는 중…", "Connecting to the PC…"), func(ctx context.Context) (_ func(), err error) {
		pc, err = a.store.Pair(ctx, address, pin, old)
		if pc.ID == "" {
			return nil, err
		}
		return func() {
			a.selected.Set(pc.ID)
			a.navigate(ready)
			a.address.Set("")
			a.note.Set(a.outcome(pc, old))
		}, err
	}, func(err error) string {
		switch {
		case errors.Is(err, devices.ErrUntracked):
			return a.message(devices.ErrUntracked)
		case pc.ID == "" || pc.Kept:
			return ""
		}
		return strings.TrimSpace(fmt.Sprintf(a.t("취소하기 전에 ‘%s’(%s)에 이미 연결됐습니다. 원하지 않으면 설정에서 페어링을 해제하세요. ", "“%s” (%s) was connected before you canceled. Unpair it in Settings if you don’t want it. "), pc.Alias, pc.ID) + a.outcome(pc, old))
	})
}

// outcome tells what a new connection did to the stored PCs. The code page
// could only say what may happen.
func (a *app) outcome(pc devices.Paired, old *devices.Former) string {
	var note string
	if pc.Replaced {
		note = fmt.Sprintf(a.t("‘%s’(%s)의 자리를 이어받았습니다. ", "It took the place of “%s” (%s). "), old.Alias, old.ID)
	} else if old != nil && old.ID != pc.ID {
		note = fmt.Sprintf(a.t("저장된 ‘%s’(%s)도 그대로 남아 있습니다. ", "The stored “%s” (%s) stays as well. "), old.Alias, old.ID)
	}
	if pc.Kept {
		note += a.t("이 PC와의 기존 페어링을 유지했습니다.", "Kept the existing pairing with this PC.")
	}
	if pc.Twice {
		note += a.t("PC의 Mac 목록에 이 Mac이 두 번 나오면 오래된 항목을 지우세요.", "If the PC lists this Mac twice, remove the older entry there.")
	}
	return strings.TrimSpace(note)
}

// A failed check can leave the last stored observation unchanged (for
// example when persisting the result failed). Never re-enable Done on
// the next periodic reload without evidence for this enrollment.
func (a *app) refresh(d snapshot) {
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
		}, err
	})
}
