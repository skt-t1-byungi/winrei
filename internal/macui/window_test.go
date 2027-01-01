package macui

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/activity"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/design"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/setup"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

type testStore struct {
	service
	pair       func(context.Context, string, string, *devices.Former) (devices.Paired, error)
	stored     func(string) (*devices.Former, error)
	revoke     func(context.Context, string) error
	rename     func(id, name string) error
	setDefault func(string) error
}

func (s testStore) Revoke(c context.Context, id string) error { return s.revoke(c, id) }

func (s testStore) Rename(id, name string) error { return s.rename(id, name) }

func (s testStore) SetDefault(id string) error { return s.setDefault(id) }

func (testStore) PairingAvailable() bool { return true }

func (testStore) MacName() (string, error) { return "Mac K7QX", nil }

func (s testStore) Stored(address string) (*devices.Former, error) {
	if s.stored == nil {
		return nil, nil
	}
	return s.stored(address)
}

func (s testStore) Pair(c context.Context, addr, pin string, shown *devices.Former) (devices.Paired, error) {
	return s.pair(c, addr, pin, shown)
}

// phrase is a part of a text, given in the order of languages.
func phrase(a *app, texts ...string) string { return texts[slices.Index(languages, a.lang)] }

func render(t *testing.T, view func()) *ui.Tester {
	t.Helper()
	return renderAt(t, view, width, height)
}

func renderAt(t *testing.T, view func(), width, height float32) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(view, width, height)
	t.Cleanup(func() {
		if bad := tt.Untracked(); len(bad) > 0 {
			t.Errorf("untracked %v", bad)
		}
		if bad := tt.StaticEffects(); len(bad) > 0 {
			t.Errorf("static %v", bad)
		}
		tt.Close()
	})
	return tt
}

func click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("%s: %v", label, err)
	}
}

// codeEntered is an app whose user only has to press Connect.
func codeEntered() *app {
	a := newApp("en", snapshot{})
	a.screen.Set(code)
	a.goal.Set(goal{name: "pc.local", address: "pc.local"})
	a.pin.Set("012345")
	return a
}

func TestSetupAndManualAddress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := snapshot{setup: setup.Status{ClaudeDetected: true, CLIState: setup.Missing, CodexState: setup.Missing, ClaudeState: setup.Missing}}
		a := newApp("en", d)
		a.load = func() (snapshot, error) { return d, nil }
		a.install = func(cli, codex, claude bool) (setup.Status, error) {
			if !cli || codex || !claude {
				t.Error("unexpected selection")
			}
			d.setup.CLI, d.setup.Claude = true, true
			d.setup.CLIState, d.setup.ClaudeState = setup.Installed, setup.Installed
			return d.setup, nil
		}
		a.browse = func(context.Context) ([]devices.Candidate, error) { return nil, devices.ErrLocalNetwork }
		a.store = testStore{pair: func(_ context.Context, addr, pin string, _ *devices.Former) (devices.Paired, error) {
			if addr != "pc.local" || pin != "012345" {
				t.Error("wrong pairing submission")
			}
			return devices.Paired{}, devices.ErrProtocol
		}}
		tt := render(t, a.window)
		click(t, tt, "Install selected")
		settle(tt)
		if !tt.HasText("If your terminal") {
			t.Fatalf("missing PATH recovery: %v", tt.Texts())
		}
		click(t, tt, "Continue")
		settle(tt)
		if !tt.HasText("Allow Local Network") || !tt.HasText("Local Network settings") {
			t.Error("permission recovery missing")
		}
		click(t, tt, "PC address")
		tt.Type("pc.local")
		click(t, tt, "Continue")
		settle(tt)
		click(t, tt, "Connection code")
		tt.Type("012345")
		click(t, tt, "Connect")
		settle(tt)
		if a.screen.Peek() != code || a.pin.Peek() != "" || !tt.HasText("can’t connect to a Windows PC") {
			t.Fatalf("unsupported pairing advanced or retained input: %v", tt.Texts())
		}
	})
}

func TestLateApprovalDoesNotReplaceNewSearch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := codeEntered()
		release := make(chan struct{})
		a.store = testStore{pair: func(context.Context, string, string, *devices.Former) (devices.Paired, error) {
			<-release
			return devices.Paired{Device: devices.Device{ID: "late"}}, nil
		}}
		a.load = func() (snapshot, error) { return snapshot{}, nil }
		a.browse = func(context.Context) ([]devices.Candidate, error) {
			return []devices.Candidate{{Name: "found", Address: "new.local"}}, nil
		}
		tt := render(t, a.window)
		click(t, tt, "Connect")
		synctest.Wait()
		click(t, tt, "Cancel")
		settle(tt)
		close(release)
		settle(tt)
		if a.screen.Peek() != pick || a.selected.Peek() != "" || len(a.nearby.Peek()) != 1 {
			t.Fatal("late result replaced the new screen")
		}
	})
}

func TestScreensAndReview(t *testing.T) {
	pc, job := "PC23456789ABCDEFGHIJKLMNOPQRSTUV", "JOB23456789ABCDEFGHIJKLMNOPQRSTU"
	for _, lang := range languages {
		d := snapshot{defaultID: pc, pcs: []devices.Device{{ID: pc, Alias: "desk", State: "ready", Desktop: "locked", RDP: "disabled"}, {ID: pc + "2", Alias: "other", State: "offline"}},
			jobs: []activity.Entry{{DeviceID: pc, RequestID: job, RunID: job + "2", State: "conflict", Path: "src/a", Conflict: &workspace.Conflict{Mac: &workspace.File{Size: 1}}}, {DeviceID: "GONE" + pc, RequestID: job + "3", State: "unknown", ProjectRoot: "/src/tools"}}}
		for _, p := range []page{tools, pick, code, ready, settings, conflict, jobs, "menu"} {
			t.Run(string(p), func(t *testing.T) {
				a := newApp(lang, d)
				a.store = testStore{}
				a.screen.Set(p)
				a.reviewFor = func(activity.Entry) reviewer { return nil }
				view := a.window
				if p == "menu" {
					view = a.menu
				}
				tt := render(t, view)
				tt.Advance(30 * time.Millisecond)
				switch p {
				case settings:
					click(t, tt, a.t("연결 해제…", "Disconnect…"))
					click(t, tt, a.t("취소", "Cancel"))
					if !tt.HasText(a.t("PC 잠김", "PC locked")) {
						t.Fatal("lost separate desktop state")
					}
				case ready:
					if !tt.HasText(a.t("개발 준비 완료", "Ready to develop")) || !tt.HasText(a.t("PC 잠김", "PC locked")) {
						t.Fatal("missing readiness evidence")
					}
				case conflict:
					if !tt.HasText(a.t("비교할 수 없는 기록", "Nothing to compare")) || tt.HasText(a.t("Mac 버전 사용", "Use Mac version")) {
						t.Fatal("legacy receipt must not allow replacement")
					}
					click(t, tt, a.t("작업 기록으로", "Back to activity"))
					a.job.Set(job + "3")
					tt.Frame()
					click(t, tt, a.t("현재 상태 확인", "Check current status")+" · "+a.t("명령 복사", "Copy command"))
					if !tt.HasText(a.t("복사했습니다. 터미널에 붙여 넣으세요.", "Copied. Paste it into a terminal.")) || tt.Clipboard() != "winrei status --target GONE"+pc+" "+job+"3" {
						t.Fatal("command copy missing", tt.Clipboard(), tt.Texts())
					}
				}
				// IDs help nobody who looks at a window.
				for _, text := range tt.Texts() {
					if strings.Contains(text, "23456789") {
						t.Error("shows an ID", text)
					}
				}
			})
		}
	}
}

func TestNoFallbackOrInjectedShellArguments(t *testing.T) {
	a := newApp("en", snapshot{})
	icon, _ := a.glyph(snapshot{defaultID: "absent", pcs: []devices.Device{{ID: "other", State: "ready"}}})
	if icon != "attention" {
		t.Fatal("missing target silently switched")
	}
	for _, id := range []string{"-h", "x;command", "\n", "host name", "$(command)", strings.Repeat("x", 129)} {
		if safeID.MatchString(id) {
			t.Fatal("unsafe shell argument")
		}
	}
}

// The question takes the place of the text in its row, and Cancel that of the
// button that asked.
func TestRepeatedClickCannotDisconnect(t *testing.T) {
	for _, lang := range languages {
		a := newApp(lang, snapshot{pcs: []devices.Device{{ID: "pc", Alias: "desk", State: "ready"}}})
		a.macName.Set("Mac K7QX")
		tt := render(t, a.window)
		label := a.t("연결 해제…", "Disconnect…")
		trigger, ok := tt.Find(label)
		if !ok || !tt.HasText("Mac K7QX") {
			t.Fatal("missing action", tt.Texts())
		}
		below, _ := tt.Find(a.t("다시 확인", "Check again"))
		tt.ClickAt(trigger.Center())
		confirm, ok := tt.Find(a.t("연결 해제", "Disconnect"))
		if !ok || !confirm.Intersect(trigger).Empty() {
			t.Fatal("confirmation overlaps original action")
		}
		if cancel, ok := tt.Find(a.t("취소", "Cancel")); !ok || cancel != trigger {
			t.Fatal("cancel is not where the button was", cancel, trigger)
		}
		if after, _ := tt.Find(a.t("다시 확인", "Check again")); after != below {
			t.Fatal("the question moved the page", tt.Texts())
		}
		var follows string
		for _, text := range tt.Texts() {
			if strings.Contains(text, phrase(a, "needs a new code", "새 코드가 필요합니다", "新しいコードが必要です", "需要新的连接码", "需要新的連線碼")) {
				follows = text
			}
		}
		for _, text := range []string{
			phrase(a, "commands", "명령", "コマンド", "命令", "指令"),
			phrase(a, "file transfer", "파일 전송", "転送", "传输文件", "傳輸檔案"),
			phrase(a, "captures", "화면 캡처", "撮影", "截图", "截圖"),
		} {
			if !strings.Contains(follows, text) {
				t.Errorf("does not say that %s end: %q", text, follows)
			}
		}
		tt.ClickAt(trigger.Center())
		if !tt.HasText(label) {
			t.Fatal("a second click must cancel")
		}
		if err := tt.Focus(label); err != nil {
			t.Fatal(err)
		}
		tt.Key(0, ui.KeySpace)
		if !tt.Focused(a.t("취소", "Cancel")) {
			t.Fatal("trigger lost keyboard focus")
		}
		tt.Key(0, ui.KeySpace)
		if !tt.HasText(label) {
			t.Fatal("Space twice must cancel")
		}
		tt.Key(0, ui.KeySpace)
		tt.Key(0, ui.KeyEscape)
		if !tt.HasText(label) || !tt.Focused(label) {
			t.Fatal("Escape must cancel")
		}
	}
}

func TestQuestionFades(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		a := newApp("en", snapshot{pcs: []devices.Device{{ID: "pc", Alias: "desk", State: "ready"}}})
		tt := ui.NewTesterWith(a.window, width, height, ui.TesterOptions{ReduceMotion: reduced})
		tt.Advance(time.Second)
		click(t, tt, "Disconnect…")
		if tt.Animating() == reduced {
			t.Error("reduced motion", reduced, "animating", tt.Animating())
		}
		tt.Advance(150 * time.Millisecond)
		if tt.Animating() {
			t.Error("still fading")
		}
		tt.Close()
	}
}

// One step for the user, whether or not the PC can answer.
func TestDisconnectInOneStep(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		note string
		left int
	}{
		"confirmed":   {nil, "Disconnected.", 0},
		"PC off":      {errors.Join(devices.ErrPending, context.DeadlineExceeded), "removes the access left on it once the PC is back", 0},
		"reinstalled": {errors.Join(devices.ErrPending, devices.ErrIdentity), "removes the access left on it once the PC is back", 0},
		"other build": {errors.Join(devices.ErrPending, devices.ErrNoKey), "in WinRei Host on the PC as well", 0},
		"key left":    {devices.ErrLocalRemoval, "Disconnected.", 0},
		"failed":      {errors.New("disk"), "Couldn’t finish.", 1},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				d := snapshot{pcs: []devices.Device{{ID: "pc", Alias: "desk", State: "offline"}}}
				a := newApp("en", d)
				a.load = func() (snapshot, error) { return d, nil }
				a.browse = func(context.Context) ([]devices.Candidate, error) { return nil, nil }
				a.store = testStore{revoke: func(ctx context.Context, id string) error {
					if left, ok := ctx.Deadline(); !ok || time.Until(left) > 5*time.Second || id != "pc" {
						t.Error("keeps the user waiting")
					}
					if tc.left == 0 {
						d.pcs = nil
					}
					return tc.err
				}}
				tt := render(t, a.window)
				click(t, tt, "Disconnect…")
				click(t, tt, "Disconnect")
				settle(tt)
				settle(tt)
				if !tt.HasText(tc.note) || len(a.data.Peek().pcs) != tc.left || tt.HasText("desk") != (tc.left == 1) {
					t.Fatal(a.note.Peek(), tt.Texts())
				}
				// Without a PC, the next step is to connect one.
				if want := map[int]page{0: pick, 1: settings}[tc.left]; a.screen.Peek() != want {
					t.Fatal(a.screen.Peek())
				}
			})
		})
	}
}

// The code page names the stored PC before the code can be used, and only that
// PC may be replaced.
func TestReconnect(t *testing.T) {
	for _, state := range []string{"identity-changed", "denied"} {
		synctest.Test(t, func(t *testing.T) {
			d := snapshot{defaultID: "pc", pcs: []devices.Device{{ID: "pc", Alias: "desk", Address: "192.0.2.7", State: state}, {ID: "second", Alias: "other", State: "ready"}}}
			old := &devices.Former{Device: d.pcs[0], Default: true, Projects: []string{"/src/one", "/src/two"}, NoKey: state == "denied"}
			a := newApp("en", d)
			a.load = func() (snapshot, error) { return d, nil }
			a.browse = func(context.Context) ([]devices.Candidate, error) { return nil, nil }
			var used *devices.Former
			a.store = testStore{
				stored: func(address string) (*devices.Former, error) {
					switch address {
					case "192.0.2.7":
						return old, nil
					case "new.local":
						return nil, nil
					}
					return nil, devices.ErrAddress
				},
				pair: func(_ context.Context, _, _ string, shown *devices.Former) (devices.Paired, error) {
					used = shown
					return devices.Paired{}, devices.ErrCode
				},
			}
			tt := render(t, a.window)
			click(t, tt, "Reconnect…")
			settle(tt)
			if a.address.Peek() != "192.0.2.7" {
				t.Fatal("the stored address has to be typed again")
			}
			for _, address := range []string{"new.local", "https://pc", "192.0.2.7"} {
				a.address.Set(address)
				tt.Frame()
				click(t, tt, "Continue")
				settle(tt)
				if address == "https://pc" {
					if a.screen.Peek() != pick || !tt.HasText("hostname or IP address") {
						t.Fatal("accepted a bad address", tt.Texts())
					}
					continue
				}
				if a.screen.Peek() != code || tt.HasText("connects the stored PC “desk” again") != (address == "192.0.2.7") {
					t.Fatal(address, tt.Texts())
				}
				if address == "new.local" {
					click(t, tt, "Cancel")
					settle(tt)
					click(t, tt, "Connect a PC")
					settle(tt)
				}
			}
			if !tt.HasText("It takes over the default and 2 projects.") || !tt.HasText("Mac K7QX") || tt.HasText("Cancel if it is a different PC") != (state == "identity-changed") || tt.HasText("can’t tell whether it is the same PC") != (state == "denied") {
				t.Fatal(tt.Texts())
			}
			a.pin.Set("012345")
			tt.Frame()
			click(t, tt, "Connect")
			settle(tt)
			if used != old || a.screen.Peek() != code || !tt.HasText("connects the stored PC “desk” again") || !tt.HasText("Wrong code.") || !tt.Focused("Connection code") {
				t.Fatal("connected without what was shown", used, tt.Texts())
			}
		})
	}
}

// Another PC is connected inside the list, and every way out of it works.
func TestConnectAnotherPC(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := snapshot{defaultID: "pc", pcs: []devices.Device{{ID: "pc", Alias: "desk", State: "ready"}}}
		a := newApp("en", d)
		a.load = func() (snapshot, error) { return d, nil }
		found := make(chan struct{})
		a.browse = func(ctx context.Context) ([]devices.Candidate, error) {
			select {
			case <-ctx.Done():
			case <-found:
			}
			return []devices.Candidate{{Name: "laptop", Address: "laptop.local"}}, ctx.Err()
		}
		release := make(chan struct{})
		a.store = testStore{pair: func(context.Context, string, string, *devices.Former) (devices.Paired, error) {
			<-release
			d.pcs = append(d.pcs, devices.Device{ID: "new", Alias: "laptop", State: "ready"})
			return devices.Paired{Device: d.pcs[1]}, nil
		}}
		tt := render(t, a.window)
		for _, out := range []string{"Cancel", "desk", "Activity", "Escape"} {
			click(t, tt, "Connect a PC") // the search still runs when the user leaves
			settle(tt)
			if a.screen.Peek() != pick || !tt.HasText("desk") || tt.HasText("02 / 04") {
				t.Fatal("left the list", tt.Texts())
			}
			if out == "Escape" {
				tt.Key(0, ui.KeyEscape)
			} else {
				click(t, tt, out)
			}
			settle(tt)
			if want := map[bool]page{true: jobs, false: settings}[out == "Activity"]; a.screen.Peek() != want || a.busy.Peek() != "" {
				t.Fatal(out, a.screen.Peek(), a.busy.Peek())
			}
			click(t, tt, "Devices")
		}
		close(found)
		click(t, tt, "Connect a PC")
		settle(tt)
		click(t, tt, "laptop")
		click(t, tt, "Continue")
		settle(tt)
		if a.screen.Peek() != code || !tt.HasText("“laptop”") || !tt.HasText("outside the project folder") || !tt.HasText("whole PC") {
			t.Fatal(tt.Texts())
		}
		a.pin.Set("012345")
		tt.Frame()
		click(t, tt, "Connect")
		settle(tt)
		for _, label := range []string{"desk · Ready", "Activity", "Install tools"} {
			if b, ok := tt.AccessNamed(label); !ok || !b.Disabled {
				t.Fatal("only Cancel may leave while it connects", label, ok)
			}
		}
		if b, ok := tt.AccessByRole(ui.RoleButton, "Cancel"); !ok || b.Disabled {
			t.Fatal("Cancel is off")
		}
		close(release)
		settle(tt)
		if a.screen.Peek() != settings || a.selected.Peek() != "new" || !tt.HasText("Connected.") || a.data.Peek().defaultID != "pc" {
			t.Fatal(a.screen.Peek(), a.selected.Peek(), tt.Texts())
		}
	})
}

// A default is mentioned only when there is a choice.
func TestDefaultPC(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		one := devices.Device{ID: "pc", Alias: "desk", State: "ready"}
		d := snapshot{defaultID: "pc", pcs: []devices.Device{one}}
		a := newApp("en", d)
		a.load = func() (snapshot, error) { return d, nil }
		a.store = testStore{setDefault: func(id string) error {
			if id == "broken" {
				return errors.New("disk")
			}
			d.defaultID = id
			return nil
		}, revoke: func(_ context.Context, id string) error {
			d.pcs, d.defaultID = d.pcs[1:], ""
			return nil
		}}
		tt := render(t, a.window)
		menu := render(t, a.menu)
		if tt.HasText("efault") || menu.HasText("efault") {
			t.Fatal("one PC needs no default", tt.Texts(), menu.Texts())
		}
		d.pcs = append(d.pcs, devices.Device{ID: "two", Alias: "laptop", State: "ready"}, devices.Device{ID: "broken", Alias: "tablet", State: "ready"})
		a.data.Set(d)
		tt.Frame()
		click(t, tt, "laptop")
		if !tt.HasText("They run on “desk” now.") {
			t.Fatal(tt.Texts())
		}
		// Also while it can't run any. One that has to be connected again can't
		// become the default.
		for state, offered := range map[string]bool{"offline": true, "paused": true, "unknown": true, "denied": false, "identity-changed": false, "ready": true} {
			d.pcs = slices.Clone(d.pcs)
			d.pcs[1].State = state
			a.data.Set(d)
			tt.Frame()
			if tt.HasText("They run on “desk” now.") != offered || tt.HasText("Use this PC") != offered {
				t.Fatal(state, tt.Texts())
			}
			alone := newApp("en", snapshot{defaultID: "two", pcs: d.pcs[1:2]})
			if one := render(t, alone.window); one.HasText("efault") {
				t.Fatal("one PC needs no default", state, one.Texts())
			}
		}
		d.pcs = slices.Clone(d.pcs)
		d.pcs[1].State = "ready"
		a.data.Set(d)
		tt.Frame()
		click(t, tt, "Use this PC")
		settle(tt)
		if d.defaultID != "two" || tt.HasText("Use this PC") || !tt.HasText("Default PC") {
			t.Fatal(d.defaultID, tt.Texts())
		}
		// Nothing asks right after the default was disconnected.
		d.defaultID = "pc"
		a.data.Set(d)
		tt.Frame()
		click(t, tt, "desk")
		click(t, tt, "Disconnect…")
		click(t, tt, "Disconnect")
		settle(tt)
		if !tt.HasText("Select a PC in the list") || !tt.HasText("Disconnected.") || tt.HasText("default") {
			t.Fatal(tt.Texts())
		}
		// The menu asks, because it has nothing else to show.
		menu.Frame()
		if !menu.HasText("Choose the default PC") {
			t.Fatal(menu.Texts())
		}
		shown := false
		a.show = func() { shown = true }
		click(t, menu, "tablet")
		settle(menu)
		if !shown || a.screen.Peek() != settings || a.selected.Peek() != "broken" || !strings.Contains(a.note.Peek(), "Couldn’t finish.") {
			t.Fatal("a failure in the menu got lost", a.note.Peek())
		}
		shown = false
		click(t, menu, "laptop")
		settle(menu)
		if d.defaultID != "two" || shown {
			t.Fatal(d.defaultID, shown)
		}
	})
}

func TestRename(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		pc := devices.Device{ID: "pc", Alias: "desk", PCName: "desk", State: "ready", Checked: time.Now()}
		d := snapshot{pcs: []devices.Device{pc}}
		a := newApp("en", d)
		a.load = func() (snapshot, error) { return d, nil }
		var given []string
		a.store = testStore{rename: func(id, name string) error {
			given = append(given, name)
			if name == "refused" {
				return errors.New("disk")
			}
			renamed := pc
			renamed.Alias = cmp.Or(name, pc.PCName)
			d.pcs = []devices.Device{renamed}
			return nil
		}}
		tt := render(t, a.window)
		enter := func(name string) {
			t.Helper()
			click(t, tt, "Rename")
			tt.Key(ui.Cmd, ui.KeyA)
			tt.Key(0, ui.KeyDelete)
			tt.Type(name)
			// What the PC reports meanwhile must not take the text away.
			d.pcs = slices.Clone(d.pcs)
			d.pcs[0].Checked = d.pcs[0].Checked.Add(time.Minute)
			d.jobs = append(d.jobs, activity.Entry{RequestID: name})
			a.data.Set(d)
			tt.Frame()
			tt.Key(0, ui.KeyEnter)
			settle(tt)
		}
		enter("  Studio ")
		if !tt.HasExactText("Studio") || !tt.HasText("Named desk on the PC") || !tt.Focused("Rename") {
			t.Fatal(given, tt.Texts())
		}
		enter("refused")
		if !tt.HasText("Couldn’t finish.") || a.newName.Peek() != "refused" {
			t.Fatal("lost the text", tt.Texts())
		}
		tt.Key(0, ui.KeyEscape)
		if tt.HasText("PC name") || !tt.HasExactText("Studio") {
			t.Fatal("Escape keeps the name", tt.Texts())
		}
		enter("")
		if tt.HasText("on the PC ·") || !tt.HasText("desk") {
			t.Fatal("does not follow the PC", tt.Texts())
		}
		enter("desk")
		enter("a\u202eb")
		if !tt.HasText("can’t be used") || !slices.Equal(given, []string{"Studio", "refused", "", ""}) {
			t.Fatalf("%q %v", given, tt.Texts())
		}
	})
}

// Only save, cancel and another PC end a half-typed name, whatever the PCs
// report meanwhile.
func TestNameSurvivesRefresh(t *testing.T) {
	d := snapshot{defaultID: "pc", pcs: []devices.Device{{ID: "pc", Alias: "desk", PCName: "desk", State: "ready"}, {ID: "two", Alias: "laptop", State: "ready"}}}
	a := newApp("en", d)
	tt := render(t, a.window)
	change := func(work func()) {
		d.pcs = slices.Clone(d.pcs)
		work()
		a.data.Set(d)
		tt.Frame()
	}
	click(t, tt, "Rename")
	tt.Type("S")
	change(func() { d.pcs[1].State = "offline" })
	tt.Type("t")
	change(func() { d.pcs[0].State = "paused" })
	if !tt.HasText("The PC is paused") {
		t.Fatal("the rest of the page waits as well", tt.Texts())
	}
	tt.Compose("u", 1)
	change(func() { d.defaultID = "two" })
	tt.Type("u")
	tt.Key(ui.Cmd, ui.KeyComma) // the page that is open already
	tt.Type("dio")
	if a.newName.Peek() != "Studio" || !tt.Focused("PC name") {
		t.Fatalf("%q %v", a.newName.Peek(), tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	if _, ok := tt.AccessNamed("PC name"); ok || !tt.HasExactText("desk") || !tt.Focused("Rename") {
		t.Fatal("not canceled", tt.Texts())
	}
	click(t, tt, "Rename")
	click(t, tt, "laptop")
	click(t, tt, "desk")
	if _, ok := tt.AccessNamed("PC name"); ok {
		t.Fatal("still there after another PC")
	}
	click(t, tt, "Rename")
	change(func() { d.pcs = d.pcs[1:] })
	if _, ok := tt.AccessNamed("PC name"); ok || !tt.HasText("Select a PC in the list") {
		t.Fatal("names a PC that is gone", tt.Texts())
	}
}

// A PC that goes offline must not undo a choice or take a question away.
func TestChoicesSurviveRefresh(t *testing.T) {
	d := snapshot{defaultID: "pc", pcs: []devices.Device{{ID: "pc", Alias: "desk", State: "ready"}, {ID: "two", Alias: "laptop", State: "ready"}},
		setup: setup.Status{CodexState: setup.Missing, CodexDetected: true}}
	a := newApp("en", d)
	tt := render(t, a.window)
	change := func(state string) {
		d.pcs = slices.Clone(d.pcs)
		for i := range d.pcs {
			d.pcs[i].State = state
		}
		a.data.Set(d)
		tt.Frame()
	}
	click(t, tt, "Disconnect…")
	change("offline")
	if !tt.HasText("Disconnect this Mac from the PC?") || !tt.Focused("Cancel") {
		t.Fatal("the question is gone", tt.Texts())
	}
	click(t, tt, "laptop")
	click(t, tt, "desk")
	if tt.HasText("Disconnect this Mac from the PC?") {
		t.Fatal("still asks after another PC")
	}
	click(t, tt, "Install tools")
	codex := func() bool {
		b, ok := tt.AccessNamed("Codex Install")
		if !ok {
			t.Fatal(tt.Texts())
		}
		return b.Checked
	}
	if !codex() {
		t.Fatal("not offered")
	}
	click(t, tt, "Codex Install")
	change("ready")
	if codex() {
		t.Fatal("ticked again by itself")
	}
}

// The CLI can disconnect the last PC while the app is open.
func TestLastPCGone(t *testing.T) {
	for _, from := range []page{settings, ready, jobs, pick} {
		synctest.Test(t, func(t *testing.T) {
			a := newApp("en", snapshot{pcs: []devices.Device{{ID: "pc", Alias: "desk", State: "ready"}}})
			a.store = testStore{}
			a.load = func() (snapshot, error) { return snapshot{}, nil }
			a.browse = func(context.Context) ([]devices.Candidate, error) { return nil, nil }
			var c *ui.Context
			tt := render(t, func() { c = ui.Current(); a.window() })
			c.Post(func() { a.navigate(from) })
			settle(tt)
			settle(tt)
			c.Post(func() { a.refresh(snapshot{}) })
			settle(tt)
			settle(tt)
			if from == jobs {
				if a.screen.Peek() != jobs {
					t.Fatal("took the activity away")
				}
				click(t, tt, "Devices")
				settle(tt)
			}
			if a.screen.Peek() != pick || !tt.HasText("02 / 04") || tt.HasText("Select a PC in the list") {
				t.Fatal(from, a.screen.Peek(), tt.Texts())
			}
			click(t, tt, "Back")
			if a.screen.Peek() != tools {
				t.Fatal(from, a.screen.Peek())
			}
		})
	}
}

func TestAge(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		state   string
		checked time.Time
		ages    []string
	}{
		{"ready", now.Add(-9 * time.Minute), nil},
		{"ready", now.Add(-10 * time.Minute), []string{"10 minutes ago", "10분 전", "10分前", "10 分钟前", "10 分鐘前"}},
		{"offline", now.Add(-61 * time.Minute), []string{"1 hour ago", "1시간 전", "1時間前", "1 小时前", "1 小時前"}},
		{"paused", now.Add(-49 * time.Hour), []string{"2 days ago", "2일 전", "2日前", "2 天前", "2 天前"}},
		{"ready", time.Time{}, []string{"a while ago", "오래전", "かなり前", "一段时间前", "一段時間前"}},
		{"unknown", now.Add(-time.Hour), nil},
		{"ready", now.Add(time.Hour), nil}, // the clock of this Mac was changed
	} {
		pc := devices.Device{ID: "pc", Alias: "desk", State: tc.state, Checked: tc.checked}
		for _, lang := range languages {
			a := newApp(lang, snapshot{pcs: []devices.Device{pc}})
			tt := render(t, a.window)
			want := ""
			if tc.ages != nil {
				want = phrase(a, tc.ages...)
			}
			if got := a.age(pc); got != want || tt.HasText(phrase(a, "Checked ", "확인한 상태입니다", "確認した状態です", "上次检查", "上次檢查")) != (got != "") {
				t.Error(tc, got, tt.Texts())
			}
		}
	}
	// It appears while the window is open.
	a := newApp("en", snapshot{pcs: []devices.Device{{ID: "pc", Alias: "desk", State: "ready", Checked: now}}})
	tt, menu := render(t, a.window), render(t, a.menu)
	a.tick(now.Add(3 * time.Hour))
	tt.Frame()
	menu.Frame()
	if !tt.HasText("Checked 3 hours ago.") || !menu.HasText("3 hours ago") {
		t.Fatal(tt.Texts(), menu.Texts())
	}
}

func TestWindowsApp(t *testing.T) {
	for state, want := range map[string]string{
		"ready": "leaves the PC locked", "disabled": "Settings > System > Remote Desktop", "unsupported": "Windows Home",
		"unavailable": "firewall", "unknown": "Choose Check again to find out", "": "Choose Check again to find out",
	} {
		synctest.Test(t, func(t *testing.T) {
			d := snapshot{pcs: []devices.Device{{ID: "pc", Alias: "desk", State: "ready", RDP: state}}}
			a := newApp("en", d)
			a.load = func() (snapshot, error) { return d, nil }
			shown, opened := false, 0
			a.show = func() { shown = true }
			a.desktop = func(context.Context, *devices.Device) error { opened++; return devices.ErrDesktop }
			tt, menu := render(t, a.window), render(t, a.menu)
			_, open := tt.AccessNamed("Windows App · Open")
			if !tt.HasText(want) || open != (state == "ready") || menu.HasText("Open in Windows App") != open {
				t.Fatal(state, tt.Texts(), menu.Texts())
			}
			if !open {
				return
			}
			for _, lang := range languages {
				a := newApp(lang, d)
				menu := renderAt(t, a.menu, menuWidth, float32(a.flyoutHeight()))
				row, _ := menu.AccessNamed(a.t("Windows App으로 열기", "Open in Windows App"))
				other, _ := menu.AccessNamed(a.t("설정…", "Settings…"))
				note, ok := menu.Find(a.t("닫으면 PC가 잠깁니다", "Closing locks the PC"))
				if !ok || row.Bounds.H != other.Bounds.H || row.Description == "" || note.X+note.W > row.Bounds.X+row.Bounds.W {
					t.Error("the hint does not fit", note, row, other.Bounds)
				}
			}
			click(t, menu, "Open in Windows App")
			settle(menu)
			tt.Frame()
			if opened != 1 || !shown || !tt.HasText("App Store") {
				t.Fatal("no next step without Windows App", tt.Texts())
			}
		})
	}
}

// The login is a part of the row of Windows App. What to do about the password
// shows in the same place, and only after somebody has tried to sign in.
func TestSignIn(t *testing.T) {
	for _, tc := range []struct {
		name        string
		login       v1.Account
		err         error
		how, before string
		next        string
		url         string
	}{
		{"local", v1.Account{Name: "demo"}, nil, "Windows password, not the PIN", "demo", "Settings is open on the Windows PC.", ""},
		{"locked", v1.Account{Name: "demo"}, devices.ErrScreen, "Windows password, not the PIN", "demo", "Unlock the Windows PC and try again.", ""},
		{"Microsoft", v1.Account{Name: "demo@example.com", Microsoft: true}, nil, "Microsoft password, not the PIN", "demo@example.com", "Use the password once on the Windows PC.", "https://account.live.com/password/Change"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				d := snapshot{pcs: []devices.Device{{ID: "pc", Alias: "desk", State: "ready", RDP: "ready", Account: tc.login}}}
				a := newApp("en", d)
				a.load = func() (snapshot, error) { return d, nil }
				var handed devices.Device
				asked, url := 0, ""
				a.desktop = func(_ context.Context, pc *devices.Device) error { handed = *pc; return nil }
				a.signInOptions = func(context.Context, devices.Device) error { asked++; return tc.err }
				a.openURL = func(u string) { url = u }
				tt := render(t, a.window)
				place := func() ui.Rect { at, _ := tt.AccessNamed("Windows App · Open"); return at.Bounds }
				at := place()
				if !tt.HasText(tc.before) || !tt.HasText(tc.how) || tt.HasText("Set password…") {
					t.Fatal(tt.Texts())
				}
				click(t, tt, "Windows App · Open")
				settle(tt)
				if handed.Account != tc.login || !tt.HasText("Set password…") || !tt.HasText(tc.how) || place() != at {
					t.Fatal(handed, tt.Texts(), at, place())
				}
				click(t, tt, "Set password…")
				settle(tt)
				if !tt.HasText(tc.next) || tt.HasText(tc.how) || url != tc.url || (asked == 1) != (url == "") || place() != at {
					t.Fatal(asked, url, tt.Texts(), at, place())
				}
				a.navigate(settings)
				settle(tt)
				if tt.HasText("Set password…") || !tt.HasText(tc.how) {
					t.Fatal("kept what an earlier visit needed", tt.Texts())
				}
			})
		})
	}
	t.Run("failed", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			d := snapshot{pcs: []devices.Device{{ID: "pc", Alias: "desk", State: "ready", RDP: "ready", Account: v1.Account{Name: "demo"}}}}
			a := newApp("en", d)
			a.load = func() (snapshot, error) { return d, nil }
			var fail error
			a.desktop = func(context.Context, *devices.Device) error { return fail }
			a.signInOptions = func(context.Context, devices.Device) error { return fail }
			tt := render(t, a.window)
			fail = devices.ErrDesktop
			click(t, tt, "Windows App · Open")
			settle(tt)
			if tt.HasText("Set password…") {
				t.Fatal("nobody could sign in", tt.Texts())
			}
			fail = nil
			click(t, tt, "Windows App · Open")
			settle(tt)
			if !tt.HasText("Set password…") {
				t.Fatal("no way on", tt.Texts())
			}
			for _, fail = range []error{devices.ErrOffline, devices.ErrPaused, devices.ErrSettings, devices.ErrScreen} {
				// Nothing stays of a request that worked before.
				a.next.Set("Settings is open on the Windows PC.")
				click(t, tt, "Set password…")
				settle(tt)
				if locked := fail == devices.ErrScreen; tt.HasText("Settings is open on the Windows PC.") || tt.HasText("Unlock the Windows PC and try again.") != locked || (a.note.Peek() == a.message(fail)) == locked {
					t.Fatal(fail, a.note.Peek(), tt.Texts())
				}
			}
			fail = nil
			click(t, tt, "Windows App · Open")
			settle(tt)
			if !tt.HasText("Windows password, not the PIN") {
				t.Fatal("kept the last hint", tt.Texts())
			}
			// Another account appears without leaving the page, the last one
			// while Windows App opens for the one before.
			for i, login := range []v1.Account{{Name: "demo", Microsoft: true}, {Name: "demo2"}} {
				d.pcs = slices.Clone(d.pcs)
				d.pcs[0].Account = login
				if fail = nil; i == 0 {
					a.refresh(d)
				} else {
					click(t, tt, "Windows App · Open")
				}
				settle(tt)
				if a.data.Peek().pcs[0].Account != login || tt.HasText("Microsoft password, not the PIN") != login.Microsoft || tt.HasText("Set password…") || tt.HasText("Unlock the Windows PC and try again.") {
					t.Fatal("advice for another account", tt.Texts())
				}
			}
			// This time Windows App got the account that another check has
			// learned meanwhile, so its password is the one to set.
			d.pcs = slices.Clone(d.pcs)
			d.pcs[0].Account = v1.Account{Name: "demo3"}
			a.desktop = func(_ context.Context, pc *devices.Device) error { pc.Account = d.pcs[0].Account; return nil }
			click(t, tt, "Windows App · Open")
			settle(tt)
			if !tt.HasText("demo3") || !tt.HasText("Set password…") {
				t.Fatal("no way on for the account that was opened", tt.Texts())
			}
		})
	})
	// Which password it is stays readable beside a long name.
	for _, lang := range languages {
		pc := devices.Device{ID: "pc", Alias: "desk", State: "ready", RDP: "ready", Account: v1.Account{Name: "administrator.demo99@example.com", Microsoft: true}}
		a := newApp(lang, snapshot{pcs: []devices.Device{pc}})
		tt := renderAt(t, a.window, minWidth, minHeight)
		a.tried.Set(attempt(pc))
		tt.Frame()
		how, ok := tt.Find(a.t("의 Microsoft 비밀번호로 로그인 (PIN 아님)", ": Microsoft password, not the PIN"))
		set, found := tt.AccessNamed(a.t("비밀번호 설정…", "Set password…"))
		if !ok || !found || how.X+how.W > set.Bounds.X {
			t.Error("cut off", lang, how, set.Bounds)
		}
	}
	// So does every hint, which has the same place.
	for _, lang := range languages {
		for _, microsoft := range []bool{true, false} {
			for _, locked := range []bool{true, false} {
				t.Run(lang, func(t *testing.T) {
					synctest.Test(t, func(t *testing.T) {
						d := snapshot{pcs: []devices.Device{{ID: "pc", Alias: "desk", State: "ready", RDP: "ready", Account: v1.Account{Name: "demo", Microsoft: microsoft}}}}
						a := newApp(lang, d)
						a.load = func() (snapshot, error) { return d, nil }
						a.openURL = func(string) {}
						a.signInOptions = func(context.Context, devices.Device) error {
							if locked {
								return devices.ErrScreen
							}
							return nil
						}
						a.tried.Set(attempt(d.pcs[0]))
						tt := renderAt(t, a.window, minWidth, minHeight)
						click(t, tt, a.t("비밀번호 설정…", "Set password…"))
						settle(tt)
						hint := a.next.Peek()
						got, _ := tt.Find(hint)
						whole, ok := renderAt(t, func() {
							ui.Row().Children(func() { ui.Text(hint).Style(design.Small, s.SingleLine(true), s.NoShrink(true)) })
						}, 1200, minHeight).Find(hint)
						if !ok || got.W < whole.W {
							t.Error("cut off", hint, got.W, whole.W)
						}
					})
				})
			}
		}
	}
}

// Everything that has to be read before the code is used fits the smallest
// window, also below a notice.
func TestSmallestWindow(t *testing.T) {
	visible := func(t *testing.T, tt *ui.Tester, texts ...string) {
		t.Helper()
		var page ui.Rect
		for _, node := range tt.AccessAll() {
			if node.Role == ui.RoleScroll && node.Bounds.W > 300 {
				page = node.Bounds
			}
		}
		for _, text := range texts {
			if at, ok := tt.Find(text); !ok || at.Y < page.Y || at.Y+at.H > page.Y+page.H {
				t.Errorf("%q at %v is not in %v", text, at, page)
			}
		}
	}
	for _, lang := range languages {
		a := newApp(lang, snapshot{defaultID: "pc", pcs: []devices.Device{{ID: "pc", Alias: "DESKTOP-DEMO123", State: "ready", Address: "192.0.2.7"}, {ID: "two", Alias: "other", State: "ready"}}})
		a.macName.Set("Mac K7QX")
		a.selected.Set("two")
		var errs []string
		for _, err := range []error{nil, devices.ErrCode, devices.ErrExpired, devices.ErrPairPaused, devices.ErrOffline, devices.ErrUntracked, errors.Join(devices.ErrUntracked, devices.ErrIdentity), devices.ErrLocalNetwork, devices.ErrProtocol, devices.ErrIdentity, devices.ErrNoKey, devices.ErrSettings, errors.New("other")} {
			errs = append(errs, a.message(err))
		}
		for _, more := range []bool{true, false} {
			for _, old := range []*devices.Former{nil, {Device: a.data.Peek().pcs[0], Default: true, Projects: make([]string, 12)}, {Device: a.data.Peek().pcs[0], Default: true, Projects: make([]string, 12), NoKey: true}} {
				a.more = more
				a.goal.Set(goal{"DESKTOP-DEMO123", "192.0.2.7", old})
				a.screen.Set(code)
				tt := renderAt(t, a.window, minWidth, minHeight)
				for _, note := range errs {
					a.note.Set(note)
					tt.Frame()
					visible(t, tt, a.t("명령 실행", "Commands"), a.t("Windows 계정 권한으로, 프로젝트 폴더 밖에서도", "As the Windows account, also outside the project folder"), a.t("파일 전송", "Files"), a.t("창 캡처와 조작", "Capture and control"), a.t("관리자 계정이면 PC 전체를 제어할 수 있습니다.", "With an administrator account, that is the whole PC."))
				}
				a.screen.Set(settings)
				tt.Frame()
				for _, note := range errs {
					a.note.Set(note)
					tt.Frame()
					visible(t, tt, a.t("이 PC로 변경", "Use this PC"), a.t("연결 해제…", "Disconnect…"))
				}
				a.note.Set("")
			}
		}
	}
}

func TestDisconnectQuestionFits(t *testing.T) {
	for _, lang := range languages {
		a := newApp(lang, snapshot{pcs: []devices.Device{{ID: "pc", Alias: "desk", State: "ready"}}})
		tt := renderAt(t, a.window, minWidth, minHeight)
		click(t, tt, a.t("연결 해제…", "Disconnect…"))
		confirm, _ := tt.AccessByRole(ui.RoleButton, a.t("연결 해제", "Disconnect"))
		var parts []ui.Rect
		for _, text := range tt.Texts() {
			if strings.Contains(text, phrase(a, "Disconnect this Mac", "해제할까요?", "解除しますか？", "吗？", "嗎？")) || strings.Contains(text, phrase(a, "needs a new code", "새 코드가 필요합니다", "新しいコードが必要です", "需要新的连接码", "需要新的連線碼")) {
				at, _ := tt.Find(text)
				parts = append(parts, at)
			}
		}
		// The row is 64 high, with some air above and below the text.
		if len(parts) != 2 || parts[1].Y+parts[1].H-parts[0].Y > 56 || max(parts[0].X+parts[0].W, parts[1].X+parts[1].W) > confirm.Bounds.X {
			t.Error("does not fit into the row", parts, confirm.Bounds)
		}
	}
}

func TestMenuScrollClearance(t *testing.T) {
	for _, lang := range languages {
		for _, state := range []string{"ready", "identity-changed"} {
			t.Run(state, func(t *testing.T) {
				d := snapshot{defaultID: "pc", pcs: []devices.Device{
					{ID: "pc", Alias: "lab-pc", State: state, Arch: "x64", Desktop: "locked"},
					{ID: "arm", Alias: "test-arm", State: "offline", Arch: "ARM64"},
					{ID: "two", Alias: "media-pc", State: "paused", Arch: "x64"},
				}, jobs: []activity.Entry{{DeviceID: "pc", RequestID: "request-3B250E", ProjectRoot: "/src/demo", State: "running", Updated: time.Now()}}}
				a := newApp(lang, d)
				a.store = testStore{}
				tt := ui.NewTester(a.menu, menuWidth, float32(a.flyoutHeight()))
				defer tt.Close()
				find := func(name string) ui.Rect {
					t.Helper()
					info, ok := tt.AccessNamed(name)
					if !ok || info.Bounds.Empty() {
						t.Fatal("not visible", name, tt.Texts())
					}
					return info.Bounds
				}
				scrollArea := func() ui.Rect {
					for _, node := range tt.AccessAll() {
						if node.Role == ui.RoleScroll {
							return node.Bounds
						}
					}
					t.Fatal("missing scroll area")
					return ui.Rect{}
				}
				_, label := a.jobState(a.data.Peek().jobs[0])
				job := "demo · " + label + " · " + a.when(d.jobs[0].Updated)
				status := find(a.state(state))
				viewport := scrollArea()
				row := find(job)
				if status.Y+status.H+8 > viewport.Y || row.H < 28 || row.Y+row.H+4 > viewport.Y+viewport.H {
					t.Fatalf("status, viewport, row: %v %v %v", status, viewport, row)
				}
				for _, id := range []string{"a", "b", "c", "d", "e"} {
					d.pcs = append(d.pcs, devices.Device{ID: id, Alias: strings.Repeat(id, 60), State: "offline", Arch: "x64"})
				}
				a.refresh(d)
				tt.Frame()
				viewport = scrollArea()
				item := find("media-pc · " + a.state("paused"))
				if viewport.X+viewport.W-(item.X+item.W) < 12 {
					t.Fatal("no scrollbar gutter", viewport, item)
				}
				footer := find(a.t("작업 기록", "All activity"))
				tt.Scroll(viewport.Center(), 0, 2000)
				tt.Advance(500 * time.Millisecond)
				if find(job).H < 28 || footer != find(a.t("작업 기록", "All activity")) || status != find(a.state(state)) {
					t.Fatal("clipping or moving fixed elements")
				}
				if len(tt.Untracked())+len(tt.StaticEffects()) != 0 {
					t.Fatal("invalid bindings")
				}
			})
		}
	}
}

type unavailableStore struct{ service }

func (unavailableStore) PairingAvailable() bool { return false }

func TestUnavailableEnrollmentAndEmptyMenu(t *testing.T) {
	for _, lang := range languages {
		a := newApp(lang, snapshot{})
		a.store = unavailableStore{}
		a.pin.Set("000000")
		a.address.Set("pc.local")
		a.pair()
		a.navigate(pick)
		a.navigate(code)
		if a.pin.Peek() != "" || a.screen.Peek() != tools {
			t.Fatal("code entry available before enrollment support")
		}
		tt := render(t, a.window)
		blocked := a.t("새 PC를 연결할 수 없습니다.", "This version can’t connect a new PC.")
		if !tt.HasText(blocked) || tt.HasText(a.t("코드 입력", "Enter code")) || tt.HasText(a.t("계속", "Continue")) {
			t.Fatalf("unexpected setup %v", tt.Texts())
		}
		menu := ui.NewTester(a.menu, menuWidth, float32(a.flyoutHeight()))
		defer menu.Close()
		if !menu.HasText(blocked) || menu.HasText(a.t("PC 연결…", "Connect a PC…")) {
			t.Fatalf("menu offers unavailable action %v", menu.Texts())
		}
		empty, ok := menu.Find(a.t("작업 기록이 없습니다.", "No jobs yet."))
		if !ok {
			t.Fatal("missing empty activity")
		}
		for _, n := range menu.AccessAll() {
			if n.Role == ui.RoleScroll {
				t.Logf("empty menu height %d, row clearance %.1fpt", a.flyoutHeight(), n.Bounds.Y+n.Bounds.H-empty.Y-empty.H)
				if n.Bounds.Y+n.Bounds.H < empty.Y+empty.H+6 {
					t.Fatal("empty activity clipped")
				}
			}
		}
	}
}

func TestBusyTrayCannotRetargetCheck(t *testing.T) {
	d := snapshot{defaultID: "live", pcs: []devices.Device{
		{ID: "live", Alias: "lab", State: "ready", Desktop: "locked"},
		{ID: "other", Alias: "test", State: "offline", Arch: "x64"},
	}, jobs: []activity.Entry{{DeviceID: "live", RequestID: "latest", ProjectRoot: "/src/demo", State: "running", Updated: time.Now()}}}
	a := newApp("en", d)
	a.store = testStore{}
	a.job.Set("prior")
	a.busy.Set("Checking")
	tt := ui.NewTester(a.menu, menuWidth, float32(a.flyoutHeight()))
	defer tt.Close()
	for _, label := range []string{"test · Offline", "demo · Running · " + a.when(d.jobs[0].Updated), "All activity"} {
		info, ok := tt.AccessNamed(label)
		if !ok || !info.Disabled {
			t.Fatalf("busy link %q %+v", label, info)
		}
		tt.ClickAt(info.Bounds.Center())
	}
	if a.selected.Peek() != "live" || a.job.Peek() != "prior" {
		t.Fatal("tray retargeted operation")
	}
	a.busy.Set("")
	tt.Frame()
	info, ok := tt.AccessNamed("test · Offline")
	if !ok || info.Disabled {
		t.Fatal("link still disabled")
	}
	tt.ClickAt(info.Bounds.Center())
	if a.selected.Peek() != "other" {
		t.Fatal("link did not recover after completion")
	}
}

type recheckStore struct {
	service
	result devices.Device
	err    error
}

func (s *recheckStore) Check(context.Context, string) (devices.Device, error) { return s.result, s.err }

func TestCheckFailureDoesNotReuseCachedReady(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		pc := devices.Device{ID: "pc", Enrollment: "first", Alias: "Lab", State: "ready", Desktop: "locked", RDP: "unknown"}
		d := snapshot{pcs: []devices.Device{pc}, defaultID: pc.ID}
		a := newApp("en", d)
		store := &recheckStore{err: devices.ErrProtocol}
		a.store = store
		a.load = func() (snapshot, error) { return d, nil }
		a.screen.Set(ready)
		tt := render(t, a.window)
		click(t, tt, "Check again")
		settle(tt)
		a.refresh(d)
		tt.Frame()
		if _, ok := tt.AccessByRole(ui.RoleButton, "Done"); ok || tt.HasText("Ready to develop") || a.data.Peek().find("pc").Desktop != "unknown" {
			t.Fatal(tt.Texts())
		}
		if d.pcs[0] != pc {
			t.Fatal("mutated cached observation")
		}
		store.result, store.err = pc, nil
		click(t, tt, "Check again")
		settle(tt)
		if b, ok := tt.AccessByRole(ui.RoleButton, "Done"); !ok || b.Disabled || !tt.HasText("Ready to develop") {
			t.Fatal(tt.Texts())
		}
		if _, label := a.glyph(snapshot{}); label != "No PCs yet" {
			t.Fatal(label)
		}
	})
}

func TestPausedPairingNeedsFreshCode(t *testing.T) {
	for _, lang := range languages {
		a := newApp(lang, snapshot{})
		fresh := phrase(a, "new code", "새 코드", "新しいコード", "新的连接码", "新的連線碼")
		if !strings.Contains(a.message(devices.ErrPairPaused), fresh) || strings.Contains(a.message(devices.ErrPaused), fresh) {
			t.Fatal("a stored connection must not ask for a new code after a pause")
		}
	}
}

// The code is the only thing that the user is asked for.
func TestPairingEnds(t *testing.T) {
	for _, end := range []string{"connected", "failed", "other device", "canceled"} {
		t.Run(end, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				a := codeEntered()
				a.browse = func(context.Context) ([]devices.Candidate, error) { return nil, nil }
				d := snapshot{}
				a.load = func() (snapshot, error) { return d, nil }
				release := make(chan struct{})
				a.store = testStore{pair: func(ctx context.Context, _, _ string, _ *devices.Former) (devices.Paired, error) {
					if left, ok := ctx.Deadline(); !ok || time.Until(left) <= 2*time.Minute {
						t.Error("shorter than the life of the code")
					}
					<-release
					switch end {
					case "connected":
						d.pcs = []devices.Device{{ID: "pc", Alias: "lab-pc", State: "ready"}}
						return devices.Paired{Device: d.pcs[0]}, nil
					case "other device":
						return devices.Paired{}, errors.Join(devices.ErrIdentity, devices.ErrUntracked)
					}
					return devices.Paired{}, errors.Join(devices.ErrDenied, devices.ErrUntracked)
				}}
				tt := render(t, a.window)
				click(t, tt, "Connect")
				settle(tt)
				tt.Advance(200 * time.Millisecond)
				if !tt.HasText("Connecting to the PC") {
					t.Fatal(tt.Texts())
				}
				if end == "canceled" {
					click(t, tt, "Cancel")
				}
				close(release)
				settle(tt)
				want := map[string]page{"connected": ready, "failed": code, "other device": code, "canceled": pick}[end]
				if a.screen.Peek() != want || (end == "connected") == tt.HasText("list now shows this Mac, disconnect it there") || (end == "other device") != tt.HasText("A different PC responded") {
					t.Fatalf("wrong recovery on %s: %v", a.screen.Peek(), tt.Texts())
				}
			})
		})
	}
}

// What became of the stored PCs is known only after the code was used.
func TestPairingOutcome(t *testing.T) {
	old := &devices.Former{Device: devices.Device{ID: "old", Alias: "desk"}, Projects: []string{"/src/one", "/src/two"}}
	fresh := devices.Device{ID: "new", Alias: "desk", State: "ready"}
	for _, tc := range []struct {
		name   string
		pc     devices.Paired
		err    error
		cancel bool
		want   []string
	}{
		{name: "same PC", pc: devices.Paired{Device: old.Device}},
		{name: "existing pairing", pc: devices.Paired{Device: old.Device, Kept: true}, want: []string{"This PC was connected already"}},
		{name: "replaced", pc: devices.Paired{Device: fresh, Replaced: true}, want: []string{"It took over 2 projects."}},
		{name: "both kept", pc: devices.Paired{Device: fresh}, want: []string{"The stored “desk” stays as well."}},
		{name: "older key left", pc: devices.Paired{Device: old.Device, Twice: true}, want: []string{"disconnect the older entry there"}},
		{name: "failed check", pc: devices.Paired{Device: fresh, Replaced: true}, err: devices.ErrPaused, want: []string{"It took over 2 projects.", "Resume access"}},
		{name: "canceled too late", pc: devices.Paired{Device: fresh, Replaced: true}, cancel: true, want: []string{"“desk” was connected before you canceled", "It took over 2 projects."}},
		{name: "canceled, nothing changed", pc: devices.Paired{Device: old.Device, Kept: true}, cancel: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				a := codeEntered()
				a.goal.Set(goal{"desk", "pc.local", old})
				a.browse = func(context.Context) ([]devices.Candidate, error) { return nil, nil }
				a.load = func() (snapshot, error) { return snapshot{pcs: []devices.Device{tc.pc.Device}}, nil }
				a.store = testStore{pair: func(ctx context.Context, _, _ string, _ *devices.Former) (devices.Paired, error) {
					if tc.cancel {
						<-ctx.Done()
						return tc.pc, ctx.Err()
					}
					return tc.pc, tc.err
				}}
				tt := render(t, a.window)
				click(t, tt, "Connect")
				synctest.Wait()
				if tc.cancel {
					click(t, tt, "Cancel")
				}
				settle(tt)
				if (a.screen.Peek() == pick) != tc.cancel || (a.note.Peek() == "") != (tc.want == nil) {
					t.Fatal(a.screen.Peek(), a.note.Peek())
				}
				for _, want := range tc.want {
					if !tt.HasText(want) {
						t.Fatal(want, tt.Texts())
					}
				}
			})
		})
	}
}

// The PC can be stored already while the app still reloads its list.
func TestCancelDuringReload(t *testing.T) {
	for _, elsewhere := range []page{pick, jobs, tools} {
		synctest.Test(t, func(t *testing.T) {
			a := codeEntered()
			a.browse = func(context.Context) ([]devices.Candidate, error) { return nil, nil }
			release, first := make(chan struct{}), true
			a.load = func() (snapshot, error) {
				if first {
					first = false
					<-release
				}
				return snapshot{}, nil
			}
			a.store = testStore{pair: func(context.Context, string, string, *devices.Former) (devices.Paired, error) {
				return devices.Paired{Device: devices.Device{ID: "new", Alias: "desk"}}, nil
			}}
			tt := render(t, a.window)
			click(t, tt, "Connect")
			synctest.Wait()
			click(t, tt, "Cancel")
			settle(tt)
			if elsewhere != pick {
				a.navigate(elsewhere)
			}
			settle(tt)
			close(release)
			settle(tt)
			if a.screen.Peek() != elsewhere || !tt.HasText("“desk” was connected before you canceled") {
				t.Fatal(a.screen.Peek(), tt.Texts())
			}
		})
	}
}

// A pick made while the first address is checked must not mix two PCs.
func TestCodePageKeepsItsAddress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newApp("en", snapshot{})
		a.screen.Set(pick)
		a.address.Set("192.0.2.1")
		a.load = func() (snapshot, error) { return snapshot{}, nil }
		release := make(chan struct{})
		a.store = testStore{stored: func(string) (*devices.Former, error) { <-release; return nil, nil }}
		tt := render(t, a.window)
		click(t, tt, "Continue")
		synctest.Wait()
		a.address.Set("192.0.2.2")
		close(release)
		settle(tt)
		if a.screen.Peek() != code || a.goal.Peek().address != "192.0.2.1" || !tt.HasText("192.0.2.1") {
			t.Fatal(a.goal.Peek(), tt.Texts())
		}
	})
}

func TestStalePairingResult(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		screen page
		warn   bool
	}{
		{"connected before cancel", errors.Join(context.Canceled, devices.ErrUntracked), pick, true},
		{"canceled before that", context.Canceled, pick, false},
		{"paired since", errors.Join(context.Canceled, devices.ErrUntracked), ready, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				a := codeEntered()
				a.browse = func(context.Context) ([]devices.Candidate, error) { return nil, nil }
				a.load = func() (snapshot, error) { return snapshot{}, nil }
				release := make(chan struct{})
				a.store = testStore{pair: func(context.Context, string, string, *devices.Former) (devices.Paired, error) {
					<-release
					return devices.Paired{}, tc.err
				}}
				tt := render(t, a.window)
				click(t, tt, "Connect")
				synctest.Wait()
				click(t, tt, "Cancel")
				settle(tt)
				a.screen.Set(tc.screen)
				close(release)
				settle(tt)
				if (a.note.Peek() != "") != tc.warn {
					t.Fatalf("note=%q", a.note.Peek())
				}
			})
		})
	}
}

func TestFirstConnectionActions(t *testing.T) {
	for _, lang := range languages {
		t.Run(lang, func(t *testing.T) {
			a := newApp(lang, snapshot{setup: setup.Status{
				CLIState: setup.Installed, ClaudeState: setup.Installed,
				CodexState: setup.Missing, CodexDetected: true,
			}})
			a.store = testStore{}
			menu := renderAt(t, a.menu, menuWidth, float32(a.flyoutHeight()))
			if !menu.HasText(a.t("PC 연결", "Connect a PC")) || menu.HasText(a.t("PC 연결…", "Connect a PC…")) {
				t.Fatal(menu.Texts())
			}
			tt := render(t, a.window)
			install := a.t("선택 항목 설치", "Install selected")
			next, ok := tt.AccessNamed(a.t("건너뛰기", "Skip"))
			before, found := tt.AccessNamed(install)
			if !ok || !found || before.Disabled {
				t.Fatal(tt.Texts())
			}
			click(t, tt, "Codex "+a.t("설치", "Install"))
			tt.Frame()
			after, found := tt.AccessNamed(install)
			cont, ok := tt.AccessNamed(a.t("계속", "Continue"))
			if !ok || !found || !after.Disabled || cont.Disabled || cont.Bounds != next.Bounds || before.Bounds != after.Bounds {
				t.Fatalf("before %v %v, after %v %v", next, before, cont, after)
			}
			a.data.Set(snapshot{pcs: []devices.Device{{ID: "demo", Alias: "lab", State: "ready"}}, defaultID: "demo"})
			menu.Frame()
			if !menu.HasText(a.t("PC 연결…", "Connect a PC…")) {
				t.Fatal(menu.Texts())
			}
		})
	}
}
