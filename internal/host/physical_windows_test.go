//go:build winrei_uia

package host

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/desktop"
	"golang.org/x/sys/windows"
)

func TestPhysicalFrame(t *testing.T) {
	f := &visualFrame{id: "F", expires: time.Now().Add(time.Minute), bounds: v1.Rect{X: -500, Y: 235, Width: 200, Height: 400}}
	q := v1.Interaction{Kind: "drag", Input: v1.Input{CaptureID: "F", X: 1, Y: 2, ToX: 199, ToY: 399}}
	if a, b, err := f.points(q); err != nil || a != image.Pt(-499, 237) || b != image.Pt(-301, 634) {
		t.Fatal(a, b, err)
	}
	for _, mutate := range []func(*v1.Interaction){
		func(q *v1.Interaction) { q.Input.X = 200 }, func(q *v1.Interaction) { q.Input.ToY = 400 },
		func(q *v1.Interaction) { q.Input.CaptureID = "G" }, func(q *v1.Interaction) { q.Selection.Target.RunID = "R2" },
		func(q *v1.Interaction) { q.Selection.WindowID = "W2" }, func(q *v1.Interaction) { f.expires = time.Now() },
	} {
		other := q
		mutate(&other)
		if _, _, err := f.points(other); err == nil {
			t.Fatal("unsafe point")
		}
	}
}

func TestPhysicalDesktop(t *testing.T) {
	if os.Getenv("WINREI_TEST_INPUT") != "1" {
		t.Skip("requires an isolated unlocked Windows test desktop")
	}
	exe := filepath.Join(t.TempDir(), "Canvas.exe")
	fx := filepath.Join(os.Getenv("SystemRoot"), "Microsoft.NET", "Framework64", "v4.0.30319")
	cmd := exec.Command(filepath.Join(fx, "csc.exe"), "/nologo", "/target:winexe", "/codepage:65001", "/define:INPUT_TEST", "/out:"+exe, "/lib:"+filepath.Join(fx, "WPF"), "/r:WindowsBase.dll,PresentationCore.dll,PresentationFramework.dll,System.Xaml.dll,UIAutomationClient.dll,UIAutomationTypes.dll", filepath.Join("..", "..", "testdata", "uia", "Canvas.cs"))
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s %v", b, err)
	}
	b, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("fixture SHA256=%x", sha256.Sum256(b))
	testLauncher(t, exe)
	for _, name := range strings.Fields("see0 see1 see2 uifake uiwrong denied observe scope stale invoke drag0 element visual typing pointer fake wrong obscure0 pause0 lost0 drag1 drag2 obscure1 obscure2 pause1 pause2 lost1 lost2 cut0 cut1 cut2 doubleedit shift limit shiftpoint blank") {
		if !t.Run(name, func(t *testing.T) { checkCanvas(t, exe, name) }) {
			break
		}
	}
}

type canvasTest struct {
	*peer
	sel       v1.Selection
	dir, name string
}

func (a *canvasTest) text(file string) string {
	b, _ := os.ReadFile(filepath.Join(a.dir, file+".txt"))
	return string(b)
}
func (a *canvasTest) wait(file, event string) string {
	a.t.Helper()
	for until := time.Now().Add(6 * time.Second); time.Now().Before(until); time.Sleep(10 * time.Millisecond) {
		for _, line := range strings.Split(a.text(file), "\n") {
			if strings.HasPrefix(line, event+" ") {
				return line
			}
		}
	}
	a.t.Fatalf("%s missing %s", file, event)
	return ""
}
func (a *canvasTest) shot(label string, area v1.Rect) (*v1.Shot, image.Image) {
	a.t.Helper()
	time.Sleep(200 * time.Millisecond)
	req := v1.Snapshot{Selection: a.sel, Region: area}
	r := a.call("snapshot", &req).(*v1.Shot)
	data := a.objects().Download(r.PNG.Token)
	if !req.Accepts(r) || r.PNG.Verify(bytes.NewReader(data)) != nil {
		a.t.Fatal("invalid frame")
	}
	img := checkPNG(a.t, data, a.name+"-"+label)
	if img.Bounds().Dx() != int(r.Bounds.Width) || img.Bounds().Dy() != int(r.Bounds.Height) {
		a.t.Fatal("size mismatch")
	}
	a.t.Log("frame", label, r.Bounds)
	a.t.Log("scale", r.ScalePercent)
	return r, img
}

func checkCanvas(t *testing.T, exe, name string) {
	mode, launch, layout := "normal", "input", "0"
	if strings.ContainsAny(name, "012") {
		layout = name[len(name)-1:]
	}
	if name == "fake" || name == "uifake" {
		mode = "false-success"
	}
	if name == "wrong" || name == "uiwrong" {
		mode = "wrong"
	}
	if name == "shiftpoint" {
		mode = "shift"
	}
	if name == "shift" || name == "blank" {
		mode = name
	}
	if name == "denied" {
		launch = "gui"
	}
	if name == "observe" || strings.HasPrefix(name, "see") {
		launch = "control"
	}
	l := newLoopback(t, "board-"+name)
	l.req.Program, l.req.Args = exe, []string{"qa-" + name, mode, layout}
	caps := []string{"workspace", "foreground", "live", "desktop", v1.ControlCapability, v1.InputCapability}
	p := l.connect(caps...)
	lease := p.syncInput()
	r := p.call("start", &v1.Start{Request: l.req, Mode: launch, LeaseID: lease.LeaseID}).(*contract.Result)
	if r.State != contract.Running {
		t.Fatal(r.State)
	}
	j := l.admitted()
	t.Cleanup(func() { killLive(j) })
	p.call("close", lease)
	a := &canvasTest{p, v1.Selection{Target: v1.Target{Key: r.Key, RunID: r.RunID}}, filepath.Join(l.h.base(l.who, l.req.Key), "work", l.req.Dir), name}
	defer func() {
		for _, file := range []string{"events", "saved", "decoy", "reopen"} {
			if s := a.text(file); s != "" {
				if out := os.Getenv("WINREI_TEST_EVIDENCE"); out != "" {
					if err := os.WriteFile(filepath.Join(out, name+"-"+file+".txt"), []byte(s), 0600); err != nil {
						t.Error(err)
					}
				}
				t.Logf("%s %d lines", file, strings.Count(s, "\n"))
			}
		}
	}()
	ready := a.wait("events", "ready")
	t.Log(ready)
	list := p.call("windows", &a.sel.Target).(*v1.List)
	if len(list.Windows) != 1 || !strings.HasPrefix(list.Windows[0].Title, "벡터 편집기") {
		t.Fatal("unexpected target")
	}
	a.sel.WindowID = list.Windows[0].ID
	t.Log(fmt.Sprint("geometry ", list.Windows[0].Bounds))
	if name == "denied" {
		a.act(v1.Interaction{ActionID: "denied", Kind: "press", Value: "Ctrl+S"}, "denied")
		a.noEffect()
		return
	}
	if !strings.Contains(ready, " active=1") || !strings.Contains(ready, "boardFocus=1") {
		t.Fatal("test editor did not receive foreground")
	}
	index, _ := strconv.Atoi(layout)
	family := strings.TrimRight(name, "012")
	if family == "drag" || family == "obscure" || family == "pause" || family == "lost" || family == "cut" {
		d := a.startOther(exe, "decoy", "other-"+name, layout)
		defer func() {
			a.flag("close")
			a.wait("decoy", "closed")
			if err := d.Wait(); err != nil {
				t.Error(err)
			}
			for _, event := range []string{"down", "up", "wheel", "save", "ctrl-down", "s-down"} {
				if countEvent(a.text("decoy"), event) != 0 {
					t.Error("input escaped to decoy", event)
				}
			}
		}()
	}
	before, img := a.shot("before", v1.Rect{})
	if family == "see" {
		return
	}
	if name == "observe" {
		a.shot("crop", v1.Rect{X: 20, Y: 100, Width: 440, Height: 280})
		a.act(v1.Interaction{ActionID: "observe", Kind: "press", Value: "Ctrl+S"}, "denied")
		a.noEffect()
		return
	}
	// Measured visually on three native, unscaled fixture PNGs. Never send
	// these regression points to a different geometry or a non-fixture app.
	if img.Bounds().Size() != image.Pt(684, 466) {
		t.Fatal("requires the calibrated 100% desktop")
	}
	pos := [][4]int32{{144, 198, 339, 260}, {341, 175, 182, 285}, {282, 274, 117, 204}}[index]
	// Do not attribute somebody else's pre-existing key state to
	// a test that can only observe, reject or invoke a UIA pattern.
	switch family {
	case "scope", "stale", "obscure", "invoke", "uifake", "uiwrong":
	default:
		if !a.clear() {
			t.Fatal("pre-existing held input; no gesture attempted")
		}
		defer func() {
			if !a.clear() {
				t.Error("held input")
			} else {
				t.Log("held clear")
			}
		}()
	}
	save := v1.Interaction{Selection: a.sel, Kind: "press", Value: "Ctrl+S", ActionID: "save"}
	point := func(id string, r *v1.Shot, x, y int32) v1.Interaction {
		return v1.Interaction{ActionID: id, Kind: "click", Value: "left", Input: v1.Input{CaptureID: r.CaptureID, X: x, Y: y}}
	}
	click := func(id, ref string) v1.Interaction {
		return v1.Interaction{ActionID: id, Kind: "click", Value: "left", Element: ref}
	}
	switch family {
	case "scope":
		a.act(point("password", before, 573, 296), "unavailable")
		a.act(click("disabled", a.elements()["disabled"].ID), "unavailable")
		a.noEffect()
		return
	case "stale":
		a.flag("mutate")
		a.wait("events", "mutated")
		a.act(point("outdated", before, pos[0], pos[1]), "stale")
		fresh, _ := a.shot("after", v1.Rect{})
		a.act(point("edge", fresh, fresh.Bounds.Width, 0), "stale")
		a.act(point("spent", fresh, 610, 73), "stale")
		a.noEffect()
		return
	case "obscure":
		a.flag("cover")
		if !strings.Contains(a.wait("decoy", "covered"), "active=0") {
			t.Fatal("decoy stole focus")
		}
		time.Sleep(150 * time.Millisecond)
		a.act(point("covered", before, 610, 73), "unavailable")
		a.noEffect()
		return
	case "drag", "pause", "cut":
		r := before
		if name == "drag1" {
			area := v1.Rect{X: 20, Y: 100, Width: 440, Height: 280}
			r, _ = a.shot("crop", area)
			if r.Bounds.X != before.Bounds.X+area.X || r.Bounds.Y != before.Bounds.Y+area.Y {
				t.Fatal("crop incorrectly located")
			}
			pos[0] -= area.X
			pos[1] -= area.Y
			pos[2] -= area.X
			pos[3] -= area.Y
		}
		draw := v1.Interaction{Selection: a.sel, ActionID: "draw", Kind: "drag", Input: v1.Input{CaptureID: r.CaptureID, X: pos[0], Y: pos[1], ToX: pos[2], ToY: pos[3]}}
		if family == "cut" {
			other := l.connect(caps...)
			p.send("interact", &draw)
			a.wait("events", "grab")
			other.receive(other.send("interact", &save), "busy")
			t.Log("competing action busy")
			if err := p.conn.Close(); err != nil {
				t.Fatal(err)
			}
			a.wait("events", "up")
			a.peer = other
			a.waitForDispatch()
			a.receipt("draw", "unknown")
			a.act(save, "conflict")
			if a.text("saved") != "" {
				t.Fatal("concurrent save escaped")
			}
			return
		}
		if family == "pause" {
			p.send("interact", &draw)
			a.wait("events", "grab")
			if err := l.ledger.Pause(true); err != nil {
				t.Fatal(err)
			}
			a.wait("events", "up")
			p.conn.Close()
			if err := l.ledger.Pause(false); err != nil {
				t.Fatal(err)
			}
			a.peer = l.connect(caps...)
			t.Log("action draw drag unknown")
			a.waitForDispatch()
			a.receipt("draw", "unknown")
			if a.text("saved") != "" {
				t.Fatal("saved after pause")
			}
			// An uncertain delivery latches the run. A fresh admission with
			// this old grant must stop before the shortcut.
			a.act(save, "conflict")
			t.Log("resume denied")
			return
		}
		a.act(draw, "dispatched")
		a.wait("events", "drop")
		a.shot("drop", v1.Rect{})
	case "invoke", "uifake", "uiwrong":
		save = v1.Interaction{ActionID: "save", Kind: "invoke", Element: a.elements()["save"].ID}
	case "element":
		save = click("save", a.elements()["save"].ID)
	case "visual":
		save = point("save", before, 610, 73)
	case "blank":
		if !strings.Contains(a.text("events"), "paint ") {
			t.Fatal("blank frame escaped")
		}
		return
	case "doubleedit", "limit":
		ref := a.elements()["label"].ID
		q := click("focus", ref)
		if family == "doubleedit" {
			q.Value = "double"
		}
		a.act(q, "dispatched")
		a.waitForEdit()
		if family == "doubleedit" {
			time.Sleep(150 * time.Millisecond)
			events := a.text("events")
			if countEvent(events, "down") != 2 || countEvent(events, "up") != 2 || !strings.Contains(events, "clicks=2") {
				t.Fatal("edit did not receive two clicks")
			}
			return
		}
		text := strings.Repeat("abcdefgh", 32)
		a.act(v1.Interaction{ActionID: "long", Kind: "type", Element: ref, Value: text}, "dispatched")
		time.Sleep(200 * time.Millisecond)
		if a.elements()["label"].Value != text {
			t.Fatal("truncated text")
		}
		t.Log("verified 256 bytes in edit")
		return
	case "shift", "shiftpoint":
		q := point("shift", before, 610, 73)
		if family == "shift" {
			q = click("shift", a.elements()["save"].ID)
		}
		a.act(q, "unknown")
		a.wait("events", "shifted")
		a.noEffect()
		a.receipt("shift", "unknown")
		return
	case "typing":
		elements := a.elements()
		label := elements["label"].ID
		a.act(click("focus", label), "dispatched")
		a.waitForEdit()
		text := v1.Interaction{Kind: "type", Element: label, Value: "봄날 A7", ActionID: "type"}
		a.act(text, "dispatched")
		a.wait("events", "typed")
		a.shot("after", v1.Rect{})
		if a.elements()["label"].Value != text.Value {
			t.Fatal("typed value mismatch")
		}
		elements = a.elements()
		a.act(click("reset", elements["reset"].ID), "dispatched")
		a.wait("events", "reset")
		text.ActionID, text.Element = "blur", elements["label"].ID
		a.act(text, "unavailable")
		if a.elements()["label"].Value != text.Value {
			t.Fatal("typed after blur")
		}
		return
	case "pointer":
		a.pointer(before, pos)
		return
	}
	if family == "lost" {
		p.send("interact", &save)
		a.wait("events", "save")
		p.conn.Close()
		a.peer = l.connect(caps...)
		t.Log("action save press unread")
		a.receipt("save", "dispatched")
		a.receive(a.send("interact", &save), "unknown")
		t.Log("duplicate unknown")
	} else {
		a.act(save, "dispatched")
	}
	a.wait("events", "save")
	a.shot("after", v1.Rect{})
	if countEvent(a.text("events"), "save") != 1 {
		t.Fatal("save count")
	}
	if save.Kind == "invoke" && countEvent(a.text("events"), "down") != 0 {
		t.Fatal("UIA sent physical click")
	}
	if (family == "element" || family == "visual") && countEvent(a.text("events"), "down") != 1 {
		t.Fatal("physical click missing")
	}
	if mode == "false-success" || mode == "wrong" {
		if a.elements()["result"].Name != "저장 완료" {
			t.Fatal("missing false positive display")
		}
		if mode == "false-success" && a.text("saved") != "" || mode == "wrong" && !strings.HasPrefix(a.text("saved"), "doc=wrong-") {
			t.Fatal("negative control ineffective")
		}
		return
	}
	saved := strings.TrimSpace(a.text("saved"))
	if !strings.Contains(saved, "doc=qa-"+name+" ") || !strings.HasSuffix(saved, " saves=1") {
		t.Fatal("wrong document")
	}
	if family == "drag" {
		goal := fmt.Sprintf("x=%s y=%s", fieldValue(ready, "gx"), fieldValue(ready, "gy"))
		if saved != "doc=qa-"+name+" "+goal+" saves=1" {
			t.Fatal("wrong drop")
		}
		killLive(j)
		cmd := a.startOther(exe, "reopen", "qa-"+name, layout)
		if !strings.Contains(a.wait("reopen", "reload"), saved) {
			t.Fatal("wrong reload")
		}
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, uint32(cmd.Process.Pid))
		if err != nil {
			t.Fatal(err)
		}
		defer windows.CloseHandle(h)
		time.Sleep(250 * time.Millisecond)
		windowsList, err := desktop.List(h)
		if err != nil || len(windowsList) != 1 {
			t.Fatal("reload window", err)
		}
		data, err := desktop.Capture(h, windowsList[0])
		if err != nil {
			t.Fatal(err)
		}
		checkPNG(t, data, name+"-reopen")
	}
}

func fieldValue(line, key string) string {
	for _, word := range strings.Fields(line) {
		if s, ok := strings.CutPrefix(word, key+"="); ok {
			return s
		}
	}
	return ""
}

func countEvent(log, event string) int { return strings.Count("\n"+log, "\n"+event+" ") }
func (a *canvasTest) flag(name string) {
	if err := os.WriteFile(filepath.Join(a.dir, name+".flag"), nil, 0600); err != nil {
		a.t.Fatal(err)
	}
}
func (a *canvasTest) startOther(exe, mode, id, layout string) *exec.Cmd {
	cmd := exec.Command(exe, id, mode, layout)
	cmd.Dir = a.dir
	if err := cmd.Start(); err != nil {
		a.t.Fatal(err)
	}
	a.t.Cleanup(func() {
		if cmd.ProcessState == nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
	})
	a.wait(mode, "ready")
	return cmd
}
func (a *canvasTest) act(q v1.Interaction, want string) {
	a.t.Helper()
	q.Selection = a.sel
	a.t.Log("request", q.ActionID, q.Kind, q.Input.X, q.Input.Y, q.Input.ToX, q.Input.ToY)
	f := a.send("interact", &q)
	if want == "dispatched" {
		if r := a.receive(f, "").(*v1.Observation); r.State != want || !q.Accepts(r) {
			a.t.Fatal("wrong receipt", r.State)
		}
	} else {
		a.receive(f, want)
	}
	a.t.Log("action", q.ActionID, q.Kind, want)
}

// An up event can precede finish, and status is unknown even while
// dispatch is live. Observe the slot release before testing that the run
// latched. Never retry a shortcut to find out whether it was rejected.
func (a *canvasTest) waitForDispatch() {
	a.t.Helper()
	select {
	case interactionSlot <- struct{}{}:
		<-interactionSlot
		a.t.Log("dispatch finished")
	case <-time.After(2 * time.Second):
		a.t.Fatal("unfinished drag")
	}
}

func (a *canvasTest) receipt(id, want string) {
	q := v1.Interaction{Selection: v1.Selection{Target: a.sel.Target}, ActionID: id, Kind: "status"}
	for end := time.Now().Add(3 * time.Second); ; time.Sleep(30 * time.Millisecond) {
		state := a.call("interact", &q).(*v1.Observation).State
		if state == want {
			a.t.Log("receipt", id, state)
			return
		}
		if state != "unknown" || time.Now().After(end) {
			a.t.Fatal("wrong status", state)
		}
	}
}
func (a *canvasTest) noEffect() {
	time.Sleep(120 * time.Millisecond)
	if a.text("saved") != "" || countEvent(a.text("events"), "down") != 0 || countEvent(a.text("events"), "ctrl-down") != 0 {
		a.t.Fatal("unexpected input")
	}
}
func (a *canvasTest) clear() bool {
	time.Sleep(60 * time.Millisecond)
	get := windows.NewLazySystemDLL("user32.dll").NewProc("GetAsyncKeyState")
	for vk := uintptr(1); vk < 255; vk++ {
		if state, _, _ := get.Call(vk); state&0x8000 != 0 {
			return false
		}
	}
	return true
}

// SendInput can return while WPF still has the click in its queue. Keep
// the original element reference, and never submit text until the fixture
// has observed both edit focus and the matching mouse release.
func (a *canvasTest) waitForEdit() {
	a.t.Helper()
	a.wait("events", "up")
	if !strings.Contains(a.text("events"), " id=label\n") {
		a.t.Fatal("edit focus missing at click release")
	}
	a.t.Log("edit focused and click released")
}

func (a *canvasTest) elements() map[string]v1.Element {
	out := map[string]v1.Element{}
	for _, e := range a.call("interact", &v1.Interaction{Selection: a.sel, Kind: "elements"}).(*v1.Observation).Elements {
		if e.AutomationID == "password" {
			a.t.Fatal("password exposed")
		}
		if e.AutomationID != "" {
			out[e.AutomationID] = e
		}
	}
	return out
}

func (a *canvasTest) pointer(r *v1.Shot, pos [4]int32) {
	for _, step := range []struct{ id, kind, value, event string }{
		{"hover", "hover", "", "hover"}, {"down", "scroll", "-1", "wheel"}, {"up", "scroll", "1", "wheel"},
		{"menu", "click", "right", "menu"}, {"dismiss", "click", "left", ""}, {"double", "click", "double", "double"},
	} {
		x, y := pos[0], pos[1]
		if step.id == "dismiss" {
			x, y = 380, 324
		}
		if step.id == "double" {
			x, y = 236, 289
		}
		a.act(v1.Interaction{ActionID: step.id, Kind: step.kind, Value: step.value, Input: v1.Input{CaptureID: r.CaptureID, X: x, Y: y}}, "dispatched")
		if step.event != "" {
			a.wait("events", step.event)
		}
		r, _ = a.shot(step.id, v1.Rect{})
	}
	log := a.text("events")
	if countEvent(log, "wheel") != 2 || !strings.Contains(log, "delta=-120 side=left") || !strings.Contains(log, "delta=120 side=left") || countEvent(log, "double") != 1 || countEvent(log, "menu") != 1 {
		a.t.Fatal("pointer evidence mismatch")
	}
}

// The launcher belongs to this test process, not the product. Windows may
// account for UI Automation's SetFocus as input, so request foreground on
// our own launcher once before granting any control. No refocusing in a run.
func testLauncher(t *testing.T, exe string) {
	t.Helper()
	u := windows.NewLazySystemDLL("user32.dll")
	ready := make(chan windows.HWND, 1)
	stop, closed := make(chan struct{}), make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer close(closed)
		const dialogClass = 32770
		name, _ := windows.UTF16PtrFromString("WinRei   |   Drawing QA   |   Input test")
		h, _, _ := u.NewProc("CreateWindowExW").Call(0, dialogClass, uintptr(unsafe.Pointer(name)), 0x90c00000, 16, 18, 360, 64, 0, 0, 0, 0)
		if h == 0 {
			ready <- 0
			return
		}
		defer u.NewProc("DestroyWindow").Call(h)
		ready <- windows.HWND(h)
		peek, dispatch := u.NewProc("PeekMessageW"), u.NewProc("DispatchMessageW")
		for {
			select {
			case <-stop:
				return
			default:
			}
			var m [8]uintptr
			if ok, _, _ := peek.Call(uintptr(unsafe.Pointer(&m[0])), 0, 0, 0, 1); ok != 0 {
				dispatch.Call(uintptr(unsafe.Pointer(&m[0])))
			} else {
				time.Sleep(time.Millisecond)
			}
		}
	}()
	t.Cleanup(func() { close(stop); <-closed })
	h := <-ready
	if h == 0 {
		t.Fatal("cannot create test launcher")
	}
	if windows.GetForegroundWindow() != h {
		cmd := exec.CommandContext(t.Context(), exe, "--prepare", fmt.Sprint(uintptr(h)))
		if err := cmd.Run(); err != nil {
			t.Fatal("test setup", err)
		}
	}
	time.Sleep(250 * time.Millisecond)
	if windows.GetForegroundWindow() != h {
		t.Fatal("test launcher not in foreground")
	}
	t.Log("foreground test launcher verified before grant")
}
