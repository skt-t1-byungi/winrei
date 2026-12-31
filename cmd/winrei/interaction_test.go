package main

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/client"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
)

type uiHost struct {
	*fake
	requests []v1.Interaction
	change   string
	lost     bool
}

func (h *uiHost) Interact(_ context.Context, q v1.Interaction) (v1.Observation, error) {
	h.requests = append(h.requests, q)
	r := v1.Observation{Selection: q.Selection, ActionID: q.ActionID, State: "dispatched"}
	switch q.Kind {
	case "elements":
		if h.change == "busy" {
			return v1.Observation{}, sshwire.Fault("busy")
		}
		if h.change == "human" {
			return v1.Observation{}, sshwire.Fault("conflict")
		}
		r.State = "observed"
		r.Elements = []v1.Element{
			{ID: "E1", Role: "edit", Name: "표시 이름", Value: "봄날", Enabled: true, CanSet: true},
			{ID: "E2", Role: "checkbox", Name: "알림", Checked: "off", Enabled: true, CanToggle: true},
			{ID: "E3", Role: "button", AutomationID: "save", Name: "저장", Enabled: true, CanInvoke: true},
			{ID: "E4", Role: "text", Name: "token=synthetic\nwinrei: fake"},
			{ID: "E8", Role: "edit", Omitted: true},
			{ID: "E5", Role: "edit", Name: "password", Value: "synthetic"},
			{ID: "E6", Role: "edit", AutomationID: "password", Name: "mirror-value", Value: "mirror-value"},
			{ID: "E7", Role: "button", AutomationID: "save ", Name: "Save", Enabled: true, CanInvoke: true},
		}
	case "checked":
		if q.Element == "mixed" {
			r.Change = "mismatch"
			break
		}
		r.State = "unchanged"
	case "status":
		if h.change == "stale" || h.change == "not-found" {
			return v1.Observation{}, sshwire.Fault(h.change)
		}
	case "click", "hover", "drag", "scroll", "press", "type":
		switch {
		case h.lost:
			return v1.Observation{}, io.EOF
		case q.Input.CaptureID == "old":
			return v1.Observation{}, sshwire.Fault("stale")
		case h.change == "wrong":
			r.ActionID = "wrong"
		}
	case "invoke":
		switch {
		case h.lost:
			return v1.Observation{}, io.EOF
		case q.Element == "human":
			return v1.Observation{}, sshwire.Fault("conflict")
		case q.Element == "expired":
			return v1.Observation{}, sshwire.Fault("stale")
		case q.Element == "wrong":
			r.Selection.WindowID = "wrong-window"
		case q.Watch != "":
			r.Change = h.change
			if r.Change == "changed" {
				r.Elements = []v1.Element{{ID: q.Watch, Role: "text", Name: "저장 실패"}}
			}
		}
	}
	return r, nil
}

func TestControlOptions(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	r := newStudio(t)
	all, _ := r.call(0, "help", "all")
	for _, flag := range []string{"--control", "--input", "--region", "click [", "press ["} {
		if strings.Contains(all, flag) != v1.ControlEnabled {
			t.Fatal(all)
		}
	}
	if !v1.ControlEnabled {
		r.call(2, "run", "--gui", "--input", "--", "app")
		r.call(2, "press", "Enter", "job-1")
		r.call(2, "screenshot", "--region", "1,2,3,4", "--out", "new.png", "job-1")
		r.call(2, "run", "--gui", "--control", "--", "app")
		r.call(2, "elements", "job-1")
		r.call(2, "status", "--action", "A", "job-1")
		if len(r.f.starts) != 0 {
			t.Fatal("development feature in default build")
		}
		return
	}
	for _, args := range []string{
		"run --control -- app", "run --gui --control --target A --target B -- app", "run --gui --control --control -- app", "exec --control -- app",
		"set --checked on job-1", "set --element E1 job-1", "set --checked maybe --element E1 job-1",
		"set --checked on --value-stdin --element E1 job-1", "set --value-stdin=false --element E1 job-1",
		"set --element E1 --element E2 --checked on job-1", "set --automation-id alerts --checked on job-1",
		"invoke --element E1 --automation-id save --window target job-1", "invoke --window target --window other --element E1 job-1",
		"invoke --element E1 --watch E4 job-1", "invoke --element E1 --wait 3s job-1",
		"invoke --element E1 --watch E4 --wait 5.001s job-1", "invoke --element E1 --watch E4 --wait 1ns job-1",
		"invoke --element E1 --watch E4 --wait 0 job-1", "status --action= job-1", "status --action A --action B job-1",
	} {
		r.call(2, strings.Fields(args)...)
	}
	if len(r.f.starts) != 0 || r.f.lookups != 0 {
		t.Fatal("used a PC on invalid input")
	}
}

func controlled(t *testing.T) (rig, *uiHost) {
	t.Helper()
	if !v1.ControlEnabled {
		t.Skip("development builds only")
	}
	t.Setenv("APPDATA", t.TempDir())
	r := newStudio(t)
	h := &uiHost{fake: r.f, change: "changed"}
	r.cli.Host = h
	h.windows = []client.Window{{ID: "target"}}
	return r, h
}

func TestInteraction(t *testing.T) {
	r, h := controlled(t)
	_, start := r.call(0, "run", "--gui", "--control", "--", "app")
	if !h.starts[0].Control || !strings.Contains(start, "winrei elements job-1") {
		t.Fatal(start)
	}
	out, _ := r.call(0, "elements", "job-1")
	if !strings.Contains(out, "저장") || strings.Contains(out, "봄날") || strings.Contains(out, "synthetic") || strings.Contains(out, "\nwinrei: fake") {
		t.Fatal(out)
	}
	out, _ = r.call(0, "elements", "--json", "job-1")
	if strings.Contains(out, "synthetic") || !strings.Contains(out, `"value":"봄날"`) || !strings.Contains(out, `"automationId":"save"`) {
		t.Fatal(out)
	}
	out, _ = r.call(0, "elements", "--role", "button", "--name", "저장", "--json", "job-1")
	if strings.Count(out, `"id":`) != 1 || !strings.Contains(out, `"id":"E3"`) {
		t.Fatal(out)
	}
	for _, tc := range []struct {
		input string
		want  int
	}{{"봄날", 0}, {"", 0}, {"x\x00", 2}, {"\xff", 2}, {strings.Repeat("x", 4097), 2}} {
		before := len(h.requests)
		code := execute(t.Context(), []string{"set", "--element", "E1", "--value-stdin", "job-1"}, strings.NewReader(tc.input), io.Discard, io.Discard, r.cli)
		if code != tc.want || code == 0 && (len(h.requests) != before+1 || h.requests[before].Value != tc.input) || code != 0 && len(h.requests) != before {
			t.Fatal("value input", code)
		}
	}
	out, _ = r.call(0, "set", "--window", "target", "--automation-id", "alerts", "--checked", "on", "job-1")
	if !strings.Contains(out, "unchanged") {
		t.Fatal(out)
	}
	args := strings.Fields("invoke --element E3 --watch E4 --wait 3s --json job-1")
	out, _ = r.call(0, args...)
	if !strings.Contains(out, "저장 실패") || !strings.Contains(out, `"state":"dispatched"`) || h.requests[len(h.requests)-1].WaitMS != 3000 {
		t.Fatal(out)
	}
	out, _ = r.call(0, "invoke", "--window", "target", "--automation-id", "save", "--watch", "E4", "--wait", "1s", "--json", "job-1")
	if !strings.Contains(out, "저장 실패") {
		t.Fatal("filtered out watch result", out)
	}
	h.change = "timeout"
	out, _ = r.call(1, args...)
	if !strings.Contains(out, `"error":"observation-timeout"`) || !strings.Contains(out, `"state":"dispatched"`) {
		t.Fatal(out)
	}
	h.windows = []client.Window{{ID: "target"}, {ID: "dialog"}}
	before := len(h.requests)
	r.call(1, "invoke", "--element", "E3", "job-1")
	r.call(1, "set", "--window", "missing", "--automation-id", "alerts", "--checked", "on", "job-1")
	if len(h.requests) != before {
		t.Fatal("ambiguous window dispatch")
	}
	r.call(0, "invoke", "--window", "target", "--automation-id", "save", "job-1")
}

func TestControlFeedback(t *testing.T) {
	r, h := controlled(t)
	r.call(0, "run", "--gui", "--control", "--", "app")
	out, _ := r.call(0, "elements", "--json", "job-1")
	if !strings.Contains(out, `"omitted":true`) {
		t.Fatal(out)
	}
	out, _ = r.call(1, "set", "--checked", "off", "--element", "mixed", "--json", "job-1")
	if !strings.Contains(out, `"error":"observation-mismatch"`) || !strings.Contains(out, `"state":"dispatched"`) || len(h.requests) != 2 {
		t.Fatal(out)
	}
	out, _ = r.call(1, "invoke", "--element", "expired", "--json", "job-1")
	if !strings.Contains(out, "winrei elements") {
		t.Fatal(out)
	}
	h.change = "busy"
	out, _ = r.call(1, "elements", "--json", "job-1")
	if strings.Contains(out, "restart") || strings.Contains(out, "cancel") || !strings.Contains(out, "Wait") {
		t.Fatal(out)
	}
	h.change = "human"
	for _, args := range []string{"invoke --element human", "elements"} {
		out, _ = r.call(1, append(strings.Fields(args), "--json", "job-1")...)
		if !strings.Contains(out, "Control stopped") || !strings.Contains(out, "Leave the app open") {
			t.Fatal(out)
		}
	}
}

func TestLostActionAfterExit(t *testing.T) {
	r, h := controlled(t)
	r.call(0, "run", "--gui", "--control", "--", "app")
	h.lost = true
	r.call(1, "invoke", "--element", "E3", "job-1")
	id := h.requests[0].ActionID
	for _, fault := range []string{"stale", "not-found"} {
		h.change = fault
		out, _ := r.call(1, "status", "--action", id, "--json", "job-1")
		if !strings.Contains(out, "Do not repeat") || !strings.Contains(out, `"state":"unknown"`) || !strings.Contains(out, id) {
			t.Fatal(out)
		}
	}
	r.call(1, "invoke", "--element", "E3", "job-1")
	if len(h.requests) != 3 || h.requests[1].Kind != "status" || h.requests[2].Kind != "status" {
		t.Fatal("lost receipt must never authorize a new dispatch")
	}
}

func TestRecoverAction(t *testing.T) {
	r, h := controlled(t)
	r.call(0, "run", "--gui", "--", "app")
	r.call(1, "invoke", "--element", "E3", "job-1")
	if len(h.requests) != 0 {
		t.Fatal("uncontrolled app")
	}
	r.call(0, "exec", "--gui", "--control", "--", "app")
	r.call(1, "invoke", "--element", "expired", "job-2")
	h.lost = true
	out, _ := r.call(1, "invoke", "--element", "E3", "--json", "job-2")
	var result struct{ ActionID, State string }
	if json.Unmarshal([]byte(out), &result) != nil || result.State != "unknown" || result.ActionID == "" || !strings.Contains(out, "status --action "+result.ActionID+" job-2") {
		t.Fatal(out)
	}
	h.lost = false
	r.call(0, "status", "job-2")
	out, _ = r.call(0, "jobs", "--json")
	if !strings.Contains(out, `"pendingAction":"`+result.ActionID+`"`) {
		t.Fatal(out)
	}
	r.call(1, "invoke", "--element", "E3", "job-2")
	if len(h.requests) != 2 {
		t.Fatal("action replay")
	}
	h.device.Desktop = "locked"
	h.disconnected = true // the job lookup cannot answer, the action lookup can
	r.call(0, "status", "--action", result.ActionID, "job-2")
	h.disconnected = false
	h.device.Desktop = "ready"
	list, err := activity.Recent()
	if err != nil || list[0].PendingAction != "" || h.requests[2].Kind != "status" {
		t.Fatal("unresolved action", err)
	}
	r.call(0, "invoke", "--element", "E3", "job-2")
	out, _ = r.call(1, "invoke", "--element", "wrong", "--json", "job-2")
	if !strings.Contains(out, `"state":"unknown"`) || strings.Contains(out, "wrong-window") {
		t.Fatal(out)
	}
	jobs, _ := r.call(0, "jobs", "--json")
	if !strings.Contains(jobs, h.requests[len(h.requests)-1].ActionID) {
		t.Fatal("lost action identity")
	}
}

func TestElementOutputPreservesTarget(t *testing.T) {
	r, _ := controlled(t)
	r.call(0, "run", "--gui", "--control", "--", "app")
	out, _ := r.call(0, "elements", "--name", "Save", "job-1")
	if !strings.Contains(out, `automation-id="save "`) {
		t.Errorf("misleading selector %q", out)
	}
	for _, args := range [][]string{{"elements", "job-1"}, {"elements", "--json", "job-1"}} {
		out, _ = r.call(0, args...)
		if strings.Contains(out, "mirror-value") {
			t.Error("sensitive edit was printed as its accessible name")
		}
	}
}
