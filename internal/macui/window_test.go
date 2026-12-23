package macui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/setup"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

type testStore struct {
	service
	pair   func(context.Context, string, string, devices.Confirm) (devices.Device, error)
	revoke func(context.Context, string) error
}

func (s testStore) Revoke(c context.Context, id string) error { return s.revoke(c, id) }

func (testStore) PairingAvailable() bool { return true }

func (s testStore) Pair(c context.Context, addr, pin string, confirm devices.Confirm) (devices.Device, error) {
	return s.pair(c, addr, pin, confirm)
}

func render(t *testing.T, view func()) *ui.Tester {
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

// codeEntered is an app whose user only has to request approval.
func codeEntered() *app {
	a := newApp(false, snapshot{})
	a.screen.Set(code)
	a.address.Set("pc.local")
	a.pin.Set("012345")
	return a
}

func TestSetupAndManualAddress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := snapshot{setup: setup.Status{ClaudeDetected: true, CLIState: setup.Missing, CodexState: setup.Missing, ClaudeState: setup.Missing}}
		a := newApp(false, d)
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
		a.store = testStore{pair: func(_ context.Context, addr, pin string, _ devices.Confirm) (devices.Device, error) {
			if addr != "pc.local" || pin != "012345" {
				t.Error("wrong pairing submission")
			}
			return devices.Device{}, devices.ErrProtocol
		}}
		tt := render(t, a.window)
		click(t, tt, "Install selected")
		settle(tt)
		if !tt.HasText("If your terminal") {
			t.Fatalf("missing PATH recovery: %v", tt.Texts())
		}
		click(t, tt, "Continue")
		settle(tt)
		if !tt.HasText("Allow Local Network") {
			t.Error("permission recovery missing")
		}
		click(t, tt, "PC address")
		tt.Type("pc.local")
		click(t, tt, "Continue")
		click(t, tt, "Pairing code")
		tt.Type("012345")
		click(t, tt, "Request approval")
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
		a.store = testStore{pair: func(context.Context, string, string, devices.Confirm) (devices.Device, error) {
			<-release
			return devices.Device{ID: "late"}, nil
		}}
		a.load = func() (snapshot, error) { return snapshot{}, nil }
		a.browse = func(context.Context) ([]devices.Candidate, error) {
			return []devices.Candidate{{Name: "found", Address: "new.local"}}, nil
		}
		tt := render(t, a.window)
		click(t, tt, "Request approval")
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
	for _, ko := range []bool{true, false} {
		d := snapshot{defaultID: "pc", pcs: []devices.Device{{ID: "pc", Alias: "desk", State: "ready", Desktop: "locked", RDP: "disabled"}, {ID: "other", Alias: "other", State: "offline"}}, jobs: []activity.Entry{{DeviceID: "pc", RequestID: "R1", State: "conflict", Path: "src/a", Conflict: &workspace.Conflict{Mac: &workspace.File{Size: 1}}}, {DeviceID: "other", RequestID: "R2", State: "unknown"}}}
		for _, p := range []page{tools, pick, code, ready, settings, conflict, jobs, "menu"} {
			t.Run(string(p), func(t *testing.T) {
				a := newApp(ko, d)
				a.screen.Set(p)
				view := a.window
				if p == "menu" {
					view = a.menu
				}
				tt := render(t, view)
				tt.Advance(30 * time.Millisecond)
				switch p {
				case settings:
					click(t, tt, a.t("페어링 해제…", "Unpair…"))
					click(t, tt, a.t("취소", "Cancel"))
					if !tt.HasText(a.t("PC 잠김", "PC locked")) {
						t.Fatal("lost separate desktop state")
					}
				case ready:
					if !tt.HasText(a.t("개발 준비 완료", "Ready to develop")) || !tt.HasText(a.t("PC 잠김", "PC locked")) {
						t.Fatal("missing readiness evidence")
					}
				case conflict:
					if !tt.HasText(a.t("비교할 수 없는 기록", "Comparison unavailable")) || tt.HasText(a.t("Mac 버전 사용", "Use Mac version")) {
						t.Fatal("legacy receipt must not allow replacement")
					}
					click(t, tt, a.t("작업 기록으로", "Back to activity"))
					a.job.Set("R2")
					tt.Frame()
					click(t, tt, a.t("현재 상태 확인 · 명령 복사", "Check current status · Copy command"))
					if !tt.HasText(a.t("명령을 복사했습니다.", "Command copied.")) {
						t.Fatal("command copy missing")
					}
				}
			})
		}
	}
}

func TestNoFallbackOrInjectedShellArguments(t *testing.T) {
	a := newApp(false, snapshot{})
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

func TestRepeatedClickCannotConfirmUnpair(t *testing.T) {
	for _, ko := range []bool{false, true} {
		a := newApp(ko, snapshot{pcs: []devices.Device{{ID: "pc", Alias: "desk", State: "ready"}}})
		tt := render(t, a.window)
		label := a.t("페어링 해제…", "Unpair…")
		trigger, ok := tt.Find(label)
		if !ok {
			t.Fatal("missing unpair action")
		}
		tt.ClickAt(trigger.Center())
		confirm, ok := tt.Find(a.t("해제", "Unpair"))
		if !ok || !confirm.Intersect(trigger).Empty() {
			t.Fatal("confirmation overlaps original action")
		}
		tt.ClickAt(trigger.Center())
		if !tt.HasText(label) {
			t.Fatal("a second click must cancel unpair")
		}
		if err := tt.Focus(label); err != nil {
			t.Fatal(err)
		}
		tt.Key(0, ui.KeySpace)
		if !tt.Focused(a.t("취소", "Cancel")) {
			t.Fatal("unpair trigger lost keyboard focus")
		}
		tt.Key(0, ui.KeySpace)
		if !tt.HasText(label) {
			t.Fatal("Space twice must cancel")
		}

	}
}

// One step for the user, whether or not the PC can answer.
func TestUnpairInOneStep(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		note string
		left int
	}{
		"confirmed":   {nil, "Unpaired", 0},
		"PC off":      {errors.Join(devices.ErrPending, context.DeadlineExceeded), "When the PC is back, WinRei removes the access left on it.", 0},
		"reinstalled": {errors.Join(devices.ErrPending, devices.ErrIdentity), "When the PC is back, WinRei removes the access left on it.", 0},
		"other build": {errors.Join(devices.ErrPending, devices.ErrNoKey), "Remove this Mac from the list there.", 0},
		"key left":    {devices.ErrLocalRemoval, "WinRei will delete the key left on this Mac.", 0},
		"failed":      {errors.New("disk"), "Couldn’t finish.", 1},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				d := snapshot{pcs: []devices.Device{{ID: "pc", Alias: "desk", State: "offline"}}}
				a := newApp(false, d)
				a.load = func() (snapshot, error) { return d, nil }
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
				click(t, tt, "Unpair…")
				click(t, tt, "Unpair")
				settle(tt)
				if !strings.Contains(a.note.Peek(), tc.note) || len(a.data.Peek().pcs) != tc.left || tt.HasText("desk") != (tc.left == 1) {
					t.Fatal(a.note.Peek(), tt.Texts())
				}
			})
		})
	}
}

func TestReconnect(t *testing.T) {
	for _, state := range []string{"identity-changed", "denied"} {
		synctest.Test(t, func(t *testing.T) {
			d := snapshot{pcs: []devices.Device{{ID: "pc", Alias: "desk", Address: "192.0.2.7", State: state}}}
			a := newApp(false, d)
			a.load = func() (snapshot, error) { return d, nil }
			a.browse = func(context.Context) ([]devices.Candidate, error) { return nil, nil }
			a.store = testStore{pair: func(ctx context.Context, address, _ string, confirm devices.Confirm) (devices.Device, error) {
				if address != "192.0.2.7" {
					t.Error("another address", address)
				}
				q := devices.Request{Name: "Mac ABCD", Check: "KMR-TWX", Leftover: state == "denied"}
				if !q.Leftover {
					q.Replaces = &devices.Former{Device: d.pcs[0], Default: true, Projects: []string{"/src/one", "/src/two", "/src/three", "/src/four", "/src/five"}}
				}
				return devices.Device{}, confirm(ctx, q)
			}}
			tt := render(t, a.window)
			click(t, tt, "Reconnect…")
			settle(tt)
			click(t, tt, "Continue")
			a.pin.Set("012345")
			tt.Frame()
			click(t, tt, "Request approval")
			settle(tt)
			if !tt.HasText("KMR-TWX") || tt.HasText("“desk” (pc). Moves along: default PC, one, two, three, 2 more. If they are different PCs, cancel, turn") != (state == "identity-changed") || tt.HasText("can’t use its earlier key") != (state == "denied") {
				t.Fatal(tt.Texts())
			}
			click(t, tt, "Cancel")
			settle(tt)
		})
	}
}

func TestMenuScrollClearance(t *testing.T) {
	for _, ko := range []bool{true, false} {
		for _, state := range []string{"ready", "identity-changed"} {
			t.Run(state, func(t *testing.T) {
				d := snapshot{defaultID: "pc", pcs: []devices.Device{
					{ID: "pc", Alias: "lab-pc", State: state, Arch: "x64", Desktop: "locked"},
					{ID: "arm", Alias: "test-arm", State: "offline", Arch: "ARM64"},
					{ID: "two", Alias: "media-pc", State: "paused", Arch: "x64"},
				}, jobs: []activity.Entry{{DeviceID: "pc", RequestID: "request-3B250E", State: "running"}}}
				a := newApp(ko, d)
				tt := ui.NewTester(a.menu, menuWidth, menuHeight)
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
				job := "request-3B250E lab-pc " + a.state("running")
				status := find(a.state(state))
				viewport := scrollArea()
				row := find(job)
				if status.Y+status.H+8 > viewport.Y || row.H < 44 || row.Y+row.H+4 > viewport.Y+viewport.H {
					t.Fatalf("status, viewport, row: %v %v %v", status, viewport, row)
				}
				for _, id := range []string{"a", "b", "c", "d", "e"} {
					d.pcs = append(d.pcs, devices.Device{ID: id, Alias: strings.Repeat(id, 60), State: "offline", Arch: "x64"})
				}
				a.data.Set(d)
				tt.Frame()
				viewport = scrollArea()
				item := find("media-pc x64 " + a.state("paused"))
				if viewport.X+viewport.W-(item.X+item.W) < 12 {
					t.Fatal("no scrollbar gutter", viewport, item)
				}
				footer := find(a.t("작업 기록", "All activity"))
				tt.Scroll(viewport.Center(), 0, 2000)
				tt.Advance(500 * time.Millisecond)
				if find(job).H < 44 || footer != find(a.t("작업 기록", "All activity")) || status != find(a.state(state)) {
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
	for _, ko := range []bool{true, false} {
		a := newApp(ko, snapshot{})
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
		blocked := a.t("새 PC를 연결할 수 없습니다.", "Pairing new PCs is unavailable")
		if !tt.HasText(blocked) || tt.HasText(a.t("코드 입력", "Enter code")) || tt.HasText(a.t("계속", "Continue")) {
			t.Fatalf("unexpected setup %v", tt.Texts())
		}
		menu := ui.NewTester(a.menu, menuWidth, float32(a.flyoutHeight()))
		defer menu.Close()
		if !menu.HasText(blocked) || menu.HasText(a.t("PC 추가…", "Add PC…")) {
			t.Fatalf("menu offers unavailable action %v", menu.Texts())
		}
		empty, ok := menu.Find(a.t("작업 기록이 없습니다.", "No recent jobs."))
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
	}, jobs: []activity.Entry{{DeviceID: "live", RequestID: "latest", State: "running"}}}
	a := newApp(false, d)
	a.job.Set("prior")
	a.busy.Set("Checking")
	tt := ui.NewTester(a.menu, menuWidth, menuHeight)
	defer tt.Close()
	for _, label := range []string{"test x64 Offline", "latest lab Running", "All activity"} {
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
	info, ok := tt.AccessNamed("test x64 Offline")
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
		pc := devices.Device{ID: "pc", Enrollment: "first", Alias: "Lab", State: "ready", Desktop: "locked", RDP: "ready"}
		d := snapshot{pcs: []devices.Device{pc}, defaultID: pc.ID}
		a := newApp(false, d)
		store := &recheckStore{err: devices.ErrProtocol}
		a.store = store
		a.load = func() (snapshot, error) { return d, nil }
		a.screen.Set(ready)
		tt := render(t, a.window)
		click(t, tt, "Check again")
		settle(tt)
		a.refresh(d)
		tt.Frame()
		if b, ok := tt.AccessByRole(ui.RoleButton, "Done"); !ok || !b.Disabled || tt.HasText("Ready to develop") || a.data.Peek().find("pc").Desktop != "unknown" {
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
		if _, label := a.glyph(snapshot{}); label != "No paired PCs" {
			t.Fatal(label)
		}
	})
}

func TestRequestKeyWhileWaiting(t *testing.T) {
	const check = "KMR-TWX"
	for _, end := range []string{"approved", "failed", "other device", "canceled"} {
		t.Run(end, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				a := codeEntered()
				a.browse = func(context.Context) ([]devices.Candidate, error) { return nil, nil }
				d := snapshot{}
				a.load = func() (snapshot, error) { return d, nil }
				release, compared := make(chan struct{}), false
				a.store = testStore{pair: func(ctx context.Context, _, _ string, confirm devices.Confirm) (devices.Device, error) {
					if left, ok := ctx.Deadline(); !ok || time.Until(left) <= 2*time.Minute {
						t.Error("shorter than the approval window")
					}
					if err := confirm(ctx, devices.Request{Name: "Mac ABCD", Check: check}); err != nil {
						return devices.Device{}, errors.Join(err, devices.ErrUntracked)
					}
					compared = true
					<-release
					if end == "other device" {
						return devices.Device{}, errors.Join(devices.ErrIdentity, devices.ErrUntracked)
					}
					if end != "approved" {
						return devices.Device{}, errors.Join(devices.ErrDenied, devices.ErrUntracked)
					}
					d.pcs = []devices.Device{{ID: "pc", Alias: "lab-pc", State: "ready"}}
					return d.pcs[0], nil
				}}
				tt := render(t, a.window)
				click(t, tt, "Request approval")
				settle(tt)
				if !tt.HasText("Mac ABCD") || !tt.HasText(check) {
					t.Fatalf("nothing to compare: %v", tt.Texts())
				}
				if compared || !tt.HasText("Compare with the PC") {
					t.Fatal("continued without the comparison")
				}
				if end != "canceled" {
					click(t, tt, "Same on PC")
					a.same() // a double click
					settle(tt)
					if !compared || !tt.HasText(check) || !tt.HasText("Waiting for PC approval") {
						t.Fatal("comparison ignored", tt.Texts())
					}
				}
				if end == "canceled" {
					click(t, tt, "Cancel")
				}
				close(release)
				settle(tt)
				if tt.HasText(check) || a.request.Peek() != (request{}) {
					t.Fatal("stale key")
				}
				want := map[string]page{"approved": ready, "failed": code, "other device": code, "canceled": pick}[end]
				if a.screen.Peek() != want || (end == "approved") == tt.HasText("remove it there") || (end == "other device") != tt.HasText("different device") {
					t.Fatalf("wrong recovery on %s: %v", a.screen.Peek(), tt.Texts())
				}
			})
		})
	}
}

func TestStalePairingResult(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		screen page
		warn   bool
	}{
		{"approved before cancel", errors.Join(context.Canceled, devices.ErrUntracked), pick, true},
		{"canceled before approval", context.Canceled, pick, false},
		{"paired since", errors.Join(context.Canceled, devices.ErrUntracked), ready, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				a := codeEntered()
				a.browse = func(context.Context) ([]devices.Candidate, error) { return nil, nil }
				a.load = func() (snapshot, error) { return snapshot{}, nil }
				release := make(chan struct{})
				a.store = testStore{pair: func(ctx context.Context, _, _ string, confirm devices.Confirm) (devices.Device, error) {
					<-release
					if confirm(ctx, devices.Request{Name: "Mac ABCD", Check: "BCD-FGH"}) == nil {
						t.Error("accepted a canceled request")
					}
					return devices.Device{}, tc.err
				}}
				tt := render(t, a.window)
				click(t, tt, "Request approval")
				synctest.Wait()
				click(t, tt, "Cancel")
				settle(tt)
				a.screen.Set(tc.screen)
				close(release)
				settle(tt)
				if a.request.Peek() != (request{}) || (a.note.Peek() != "") != tc.warn {
					t.Fatalf("request=%v note=%q", a.request.Peek(), a.note.Peek())
				}
			})
		})
	}
}

func TestComparisonEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := codeEntered()
		a.load = func() (snapshot, error) { return snapshot{}, nil }
		start := time.Now()
		a.store = testStore{pair: func(ctx context.Context, _, _ string, confirm devices.Confirm) (devices.Device, error) {
			attempt, cancel := context.WithTimeout(ctx, 2*time.Minute)
			defer cancel()
			return devices.Device{}, confirm(attempt, devices.Request{Name: "Mac ABCD", Check: "KMR-TWX"})
		}}
		tt := render(t, a.window)
		click(t, tt, "Request approval")
		time.Sleep(2*time.Minute + time.Second)
		settle(tt)
		if a.working() || tt.HasText("KMR-TWX") || a.note.Peek() == "" {
			t.Fatal("comparison outlived the attempt", time.Since(start))
		}
		a.same() // a late click has nothing to confirm
	})
}
