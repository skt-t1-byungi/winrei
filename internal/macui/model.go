// Package macui presents the Mac client's device, setup and activity services.
package macui

import (
	"context"
	"errors"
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
	Pair(ctx context.Context, address, code string, confirm devices.Confirm) (devices.Device, error)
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

// request is what Windows must display before the user approves this Mac.
// same is open until the user has compared it here.
type request struct {
	devices.Request
	same chan struct{}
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
	request                  *ui.Signal[request]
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
		address: ui.NewSignal(""), pin: ui.NewSignal(""), note: ui.NewSignal(""), busy: ui.NewSignal(""), job: ui.NewSignal(""), request: ui.NewSignal(request{}),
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
		return a.t("다른 기기가 응답해 등록을 멈췄습니다. PC 목록에 이 Mac이 있으면 해제하고 PC의 기기 ID를 확인하세요.", "A different device responded, so pairing stopped. If the PC lists this Mac, remove it there, then verify its device ID.")
	case errors.Is(err, devices.ErrUntracked):
		return a.t("등록을 마치지 못했습니다. PC 목록에 이 Mac이 있으면 해제한 뒤 새 코드로 다시 시도하세요.", "Pairing didn’t finish. If the PC lists this Mac, remove it there, then try a new code.")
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
		return a.t("코드를 확인한 후 다시 입력하세요.", "Check the code on the PC and enter it again.")
	case errors.Is(err, devices.ErrExpired):
		return a.t("코드가 만료됐습니다. PC에서 새 코드를 받으세요.", "Code expired. Request a new one on the PC.")
	case errors.Is(err, devices.ErrAddress):
		return a.t("PC의 호스트 이름이나 IP 주소를 입력하세요.", "Enter the PC’s hostname or IP address.")
	case errors.Is(err, devices.ErrIdentity):
		return a.t("다른 기기가 응답했습니다. PC를 다시 설치했다면 다시 연결하세요.", "A different device responded. If you reinstalled the PC, reconnect it.")
	case errors.Is(err, devices.ErrNoKey):
		return a.t("이 앱은 이 PC의 키를 쓸 수 없습니다. PC의 Mac 목록에서 이 Mac을 지우고 다시 연결하세요.", "This app can’t use its key for this PC. Remove this Mac from the list there and reconnect.")
	case errors.Is(err, devices.ErrDenied):
		return a.t("접근이 거부됐습니다. PC에서 승인을 확인하세요.", "Access denied. Check approval on the PC.")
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
	a.runFor(90*time.Second, label, work)
}

func (a *app) runFor(limit time.Duration, label string, work func(context.Context) (func(), error)) {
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
				// Windows may have approved just before the user canceled.
				// After a later success the advice would name the good approval.
				if s := a.screen.Peek(); errors.Is(err, devices.ErrUntracked) && (s == pick || s == code) {
					a.note.Set(a.message(devices.ErrUntracked))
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
				a.note.Set(a.message(err))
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
	a.request.Set(request{})
}

func (a *app) search() {
	a.nearby.Set(nil)
	a.run(a.t("주변 PC 찾는 중…", "Looking for PCs…"), func(ctx context.Context) (func(), error) {
		found, err := a.browse(ctx)
		return func() { a.nearby.Set(found) }, err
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
	c := ui.Current()
	// The two-minute approval window, then the first readiness check.
	a.runFor(3*time.Minute, a.t("PC에 연결하는 중…", "Connecting to the PC…"), func(ctx context.Context) (func(), error) {
		d, err := a.store.Pair(ctx, address, pin, func(attempt context.Context, q devices.Request) error {
			same := make(chan struct{})
			c.Post(func() {
				if ctx.Err() == nil {
					a.request.Set(request{q, same})
					a.busy.Set(a.t("PC 화면과 비교해 주세요…", "Compare with the PC…"))
				}
			})
			select {
			case <-same:
			case <-attempt.Done():
			}
			return attempt.Err()
		})
		return func() {
			a.request.Set(request{})
			if d.ID != "" {
				a.selected.Set(d.ID)
				a.navigate(ready)
				a.address.Set("")
			}
		}, err
	})
}

// same records that the user has seen these letters on the PC.
func (a *app) same() {
	q := a.request.Peek()
	if q.same == nil {
		return
	}
	close(q.same)
	q.same = nil
	a.request.Set(q)
	a.busy.Set(a.t("PC의 승인을 기다리는 중…", "Waiting for PC approval…"))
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
