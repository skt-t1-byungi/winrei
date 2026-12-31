//go:build winrei_uia

package host

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
)

func TestControlStops(t *testing.T) {
	r := &controlRun{tick: 100, actions: map[string]string{}}
	if r.reserve("a") != nil || r.actions["a"] != "unknown" || !errors.Is(r.reserve("a"), ErrLookup) || !errors.Is(r.reserve("b"), ErrBusy) {
		t.Fatal("concurrent dispatch")
	}
	r.finish("a", "dispatched")
	if !errors.Is(r.reserve("a"), ErrLookup) || r.actions["a"] != "dispatched" {
		t.Fatal("duplicate delivery")
	}
	if r.checkInput(101, nil) == nil || r.checkInput(100, nil) == nil || r.reserve("b") == nil {
		t.Fatal("input conflict must latch")
	}
	r = &controlRun{actions: map[string]string{}}
	if r.reserve("c") != nil {
		t.Fatal("first dispatch")
	}
	r.finish("c", "unknown")
	if r.reserve("d") == nil {
		t.Fatal("uncertain dispatch must stop writes")
	}
}

func buildForm(t *testing.T, mode string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "Form.exe")
	if mode == "mygo" {
		if b, e := exec.Command("go", "build", "-mod=readonly", "-ldflags=-H=windowsgui", "-o", path, "../../testdata/uia").CombinedOutput(); e != nil {
			t.Fatalf("%s %v", b, e)
		}
	} else {
		fx := filepath.Join(os.Getenv("SystemRoot"), "Microsoft.NET", "Framework64", "v4.0.30319")
		cmd := exec.Command(filepath.Join(fx, "csc.exe"), "/nologo", "/target:winexe", "/codepage:65001", "/out:"+path, "/lib:"+filepath.Join(fx, "WPF"), "/r:WindowsBase.dll,PresentationCore.dll,PresentationFramework.dll,System.Xaml.dll", "/define:"+strings.ToUpper(mode), filepath.Join("..", "..", "testdata", "uia", "Profile.cs"))
		if b, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("%s %v", b, e)
		}
	}
	return path
}

// Exercises a real local SSH/Host pair with throwaway grants and synthetic
// windows. A saved file and the number of calls are independent oracles.
func TestUIAProfile(t *testing.T) {
	if os.Getenv("WINREI_TEST_UIA") != "1" {
		t.Skip("requires an unlocked Windows test desktop")
	}
	for _, mode := range []string{"fail", "false_success", "fixed", "duplicate", "replace", "mygo", "ordinary", "pause", "disconnect"} {
		t.Run(mode, func(t *testing.T) { checkForm(t, mode) })
	}
}

func TestUIABoundaries(t *testing.T) {
	if os.Getenv("WINREI_TEST_UIA") != "1" {
		t.Skip("requires an unlocked Windows test desktop")
	}
	for _, mode := range []string{"long", "mixed", "slow", "twin", "exit"} {
		t.Run(mode, func(t *testing.T) { checkForm(t, mode) })
	}
}

func checkForm(t *testing.T, mode string) {
	l := newLoopback(t, "ui-"+mode)
	l.req.Program, l.req.Args = buildForm(t, mode), nil
	caps := []string{"workspace", "foreground", "live", "desktop", v1.ControlCapability}
	p := l.connect(caps...)
	lease := p.syncInput()
	launch := "control"
	if mode == "ordinary" {
		launch = "gui"
	}
	r := p.call("start", &v1.Start{Request: l.req, Mode: launch, LeaseID: lease.LeaseID}).(*contract.Result)
	if r.State != contract.Running {
		t.Fatal(r.State)
	}
	j := l.admitted()
	t.Cleanup(func() { killLive(j) })
	p.call("close", lease)
	target := v1.Target{Key: r.Key, RunID: r.RunID}
	s := v1.Selection{Target: target}
	for until := time.Now().Add(8 * time.Second); time.Now().Before(until); time.Sleep(75 * time.Millisecond) {
		list := p.call("windows", &target).(*v1.List)
		if len(list.Windows) == 1 && strings.HasPrefix(list.Windows[0].Title, "프로필 설정") {
			s.WindowID = list.Windows[0].ID
			break
		}
	}
	if s.WindowID == "" {
		t.Fatal("no test window")
	}
	read := v1.Interaction{Selection: s, Kind: "elements"}
	if mode == "ordinary" {
		p.receive(p.send("interact", &read), "denied")
		t.Log("oracle ordinary gui control=denied")
		return
	}
	capture := func(name string) {
		time.Sleep(180 * time.Millisecond)
		slot := p.call("capture", &s).(*v1.Image).PNG
		data := p.objects().Download(slot.Token)
		if slot.Verify(bytes.NewReader(data)) != nil {
			t.Fatal("image integrity")
		}
		checkPNG(t, data, "uia-"+name)
	}
	if mode == "fixed" {
		capture("before")
	}
	call := func(q v1.Interaction) *v1.Observation {
		t.Helper()
		q.Selection = s
		t.Log("interact", q.Kind, q.ActionID)
		return p.call("interact", &q).(*v1.Observation)
	}
	var name, notify, save, result string
	var omittedValue, omittedID bool
	for _, e := range call(read).Elements {
		t.Log(e.Role, e.AutomationID, e.Name, e.CanSet, e.CanToggle, e.CanInvoke)
		if e.AutomationID == "password" || e.Value == "sample" || e.Name == "sample" {
			t.Fatal("password exposed")
		}
		if mode == "long" {
			if e.Role == "edit" && e.Omitted && e.Value == "" {
				omittedValue = true
			}
			if e.Name == "초기화" && e.Omitted && e.AutomationID == "" {
				omittedID = true
			}
		}
		switch {
		case e.Role == "edit" && e.CanSet:
			name = e.ID
		case e.Role == "checkbox" && e.CanToggle:
			notify = e.ID
		case e.Role == "button" && e.CanInvoke && (e.Name == "저장" || e.Name == "적용"):
			save = e.ID
		case e.Name == "변경 전":
			result = e.ID
		}
	}
	if mode == "long" {
		if !omittedID || !omittedValue {
			t.Fatal("expected omission of oversized value and ID", omittedValue, omittedID)
		}
		t.Log("oracle long omitted value and ID")
	}
	if name == "" || notify == "" || save == "" || result == "" {
		t.Fatal("incomplete accessibility tree")
	}
	dir := filepath.Join(l.h.base(l.who, l.req.Key), "work", l.req.Dir)
	reject := func(want string, q v1.Interaction) {
		t.Helper()
		q.Selection = s
		f := p.send("interact", &q)
		reply, err := v1.Read(p.ch)
		if err != nil || !f.Match(reply) || reply.Fault != want {
			t.Fatal("should refuse before dispatch", q.ActionID, reply.Fault, err)
		}
		t.Log("oracle rejected", q.ActionID, reply.Fault)
	}
	if mode == "duplicate" {
		reject("unavailable", v1.Interaction{Kind: "invoke", ActionID: "ambiguous", AutomationID: "save"})
		if _, err := os.Stat(filepath.Join(dir, "calls.txt")); !os.IsNotExist(err) {
			t.Fatal("ambiguous button invoked")
		}
		t.Log("oracle duplicate save-count=0")
		return
	}
	if mode == "fixed" {
		reject("unavailable", v1.Interaction{Kind: "value", ActionID: "secret", AutomationID: "password", Value: "blocked"})
		reject("unavailable", v1.Interaction{Kind: "invoke", ActionID: "disabled", AutomationID: "disabled"})
	}
	p.conn.Close()
	p = l.connect(caps...)
	edit := v1.Interaction{Kind: "value", Element: name, Value: "봄날", ActionID: "edit"}
	if call(edit).State != "dispatched" {
		t.Fatal("edit")
	}
	toggle := v1.Interaction{Kind: "checked", Element: notify, Value: "on", ActionID: "toggle"}
	if mode == "mixed" {
		toggle.Value = "off"
		got := call(toggle)
		if got.State != "dispatched" || got.Change != "mismatch" {
			t.Fatal("unchecked result unverified", got.State, got.Change)
		}
		for _, e := range call(read).Elements {
			if e.AutomationID == "notify" && e.Checked == "mixed" {
				t.Log("oracle mixed toggle-count=1 mismatch")
				return
			}
		}
		t.Fatal("unexpected second toggle")
	}
	if call(toggle).State != "dispatched" {
		t.Fatal("toggle")
	}
	if mode == "replace" {
		edit.ActionID = "stale"
		reject("unavailable", edit)
		return
	}
	toggle.ActionID = "already"
	if call(toggle).State != "unchanged" {
		t.Fatal("double toggle")
	}
	saveOnce := v1.Interaction{Selection: s, Kind: "invoke", Element: save, Watch: result, WaitMS: 3000, ActionID: "save"}
	if mode == "exit" {
		// The watched name cannot change, and the window closes on save.
		// Delivery must survive the loss of the observation.
		saveOnce.Watch = name
		got := call(saveOnce)
		if got.State != "dispatched" || got.Change != "unavailable" {
			t.Fatal("lost delivery or false observation", got.State, got.Change)
		}
		select {
		case <-j.Done():
		case <-time.After(5 * time.Second):
			t.Fatal("expected exit")
		}
		status := v1.Interaction{Kind: "status", Selection: v1.Selection{Target: target}, ActionID: "save"}
		p.receive(p.send("interact", &status), "stale")
		checkSaveFiles(t, dir, true)
		t.Log("oracle exit dispatched observation=unavailable receipt=stale")
		return
	}
	if mode == "twin" {
		var sibling string
		for until := time.Now().Add(4 * time.Second); time.Now().Before(until); time.Sleep(50 * time.Millisecond) {
			list := p.call("windows", &target).(*v1.List)
			if len(list.Windows) == 2 && list.Windows[0].Title == list.Windows[1].Title {
				a, b := list.Windows[0].ID, list.Windows[1].ID
				switch s.WindowID {
				case a:
					sibling = b
				case b:
					sibling = a
				}
				break
			}
		}
		if sibling == "" || sibling == s.WindowID {
			t.Fatal("missing same-title dialog")
		}
		// Both windows have Save. The parent's opaque ID must not work
		// in the dialog, even though name, role and AutomationId match.
		parent := s.WindowID
		s.WindowID = sibling
		reject("unavailable", v1.Interaction{Kind: "invoke", ActionID: "wrong-window", Element: save})
		s.WindowID = parent
		// Returning to the parent requires fresh references.
		reject("unavailable", v1.Interaction{Kind: "invoke", ActionID: "old-parent", Element: save})
		if _, err := os.Stat(filepath.Join(dir, "calls.txt")); !os.IsNotExist(err) {
			t.Fatal("save escaped its window")
		}
		for _, e := range call(read).Elements {
			if e.AutomationID == "save" && e.CanInvoke && e.ID != save {
				t.Log("oracle twin identical titles, distinct windows, save-count=0 fresh-parent=ok")
				return
			}
		}
		t.Fatal("could not reacquire Save in original window")
	}
	if mode == "pause" || mode == "disconnect" {
		// Watch an unchanged element so that the app receives Save before the
		// response. Reconcile over a fresh connection without resubmitting.
		saveOnce.Watch = name
		p.send("interact", &saveOnce)
		deadline := time.Now().Add(4 * time.Second)
		for {
			data, err := os.ReadFile(filepath.Join(dir, "calls.txt"))
			if err == nil && string(data) == "save\n" {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("app never received save")
			}
			time.Sleep(10 * time.Millisecond)
		}
		if mode == "pause" && l.ledger.Pause(true) != nil {
			t.Fatal("pause")
		}
		p.conn.Close()
		if mode == "pause" && l.ledger.Pause(false) != nil {
			t.Fatal("resume")
		}
		p = l.connect(caps...)
		status := v1.Interaction{Kind: "status", Selection: v1.Selection{Target: target}, ActionID: "save"}
		for until := time.Now().Add(5 * time.Second); ; time.Sleep(40 * time.Millisecond) {
			state := p.call("interact", &status).(*v1.Observation).State
			if state == "dispatched" {
				break
			}
			if time.Now().After(until) || state != "unknown" {
				t.Fatal("lost action", state)
			}
		}
		if mode == "pause" {
			edit.ActionID = "after-race"
			reject("denied", edit)
		}
		if data, err := os.ReadFile(filepath.Join(dir, "calls.txt")); err != nil || string(data) != "save\n" {
			t.Fatal("unexpected extra save")
		}
		t.Log("oracle", mode, "receipt=dispatched save-count=1")
		return
	}
	if mode == "slow" {
		saveOnce.WaitMS = 5000
	}
	obs := call(saveOnce)
	t.Log("save", obs.State, obs.Change, obs.Elements)
	if obs.State != "dispatched" || obs.Change != "changed" || len(obs.Elements) != 1 {
		t.Fatal("missing change")
	}
	want := "저장 완료"
	if mode == "fail" {
		want = "저장 실패"
	}
	if mode == "mygo" {
		want = "봄날 · 알림 켬"
	}
	if obs.Elements[0].Name != want {
		t.Fatal("wrong UI result")
	}
	if mode != "long" && mode != "slow" {
		capture(strings.ReplaceAll(mode, "_", "-"))
	}
	p.conn.Close()
	p = l.connect(caps...)
	status := v1.Interaction{Kind: "status", Selection: v1.Selection{Target: target}, ActionID: "save"}
	if p.call("interact", &status).(*v1.Observation).State != "dispatched" {
		t.Fatal("lost receipt")
	}
	p.receive(p.send("interact", &saveOnce), "unknown")
	if mode != "mygo" {
		checkSaveFiles(t, dir, mode == "fixed" || mode == "long" || mode == "slow")
	}
	if mode == "fixed" {
		if l.ledger.Pause(true) != nil || l.ledger.Pause(false) != nil {
			t.Fatal("pause")
		}
		edit.ActionID = "after-pause"
		reject("denied", edit)
	}
}

func checkSaveFiles(t *testing.T, dir string, saved bool) {
	t.Helper()
	calls, e := os.ReadFile(filepath.Join(dir, "calls.txt"))
	if e != nil || string(calls) != "save\n" {
		t.Fatal("wrong call count")
	}
	data, e := os.ReadFile(filepath.Join(dir, "saved.txt"))
	if saved {
		if e != nil || string(data) != "봄날\non\n" {
			t.Fatal("wrong saved file")
		}
	} else if !os.IsNotExist(e) {
		t.Fatal("expected missing file")
	}
	t.Logf("oracle calls=%q saved=%q missing=%t", calls, data, os.IsNotExist(e))
}
