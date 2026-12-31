package v1

import (
	"bytes"
	"testing"
)

func TestControlContract(t *testing.T) {
	h := Hello{"device", []string{"foreground", "live", "desktop", ControlCapability}}
	if (h.Accept(h) == nil) != ControlEnabled {
		t.Fatal("wrong build capability")
	}
	old := Hello{"device", []string{"foreground", "live", "desktop", "control"}}
	if old.Accept(old) == nil || h.Accept(old) == nil || old.Accept(h) == nil {
		t.Fatal("incompatible experimental control revision")
	}
	if !ControlEnabled {
		return
	}
	var s Selection
	s.Target.Key.DeviceID, s.Target.Key.RequestID, s.Target.Key.WorkspaceID, s.Target.RunID, s.WindowID = "device", "request", "workspace", "run", "window"
	q := Interaction{Selection: s, ActionID: "A", Kind: "value", Element: "E", Value: "봄날", Watch: "W", WaitMS: 3000}
	f := Frame{Version: Version, Seq: 2, Op: "interact", Body: &q}
	if h.CheckRequest(f, 2) != nil || (Hello{"device", h.Capabilities[:3]}).CheckRequest(f, 2) == nil {
		t.Fatal("capability")
	}
	for _, bad := range []func(*Interaction){
		func(x *Interaction) { x.AutomationID = "also" }, func(x *Interaction) { x.ActionID = "" }, func(x *Interaction) { x.WaitMS = 0 }, func(x *Interaction) { x.WaitMS = 5001 }, func(x *Interaction) { x.Kind = "invoke" }, func(x *Interaction) { x.Kind = "status" }, func(x *Interaction) { x.Kind = "elements" }, func(x *Interaction) { x.Kind = "checked" }, func(x *Interaction) { x.Value = "\x00" }, func(x *Interaction) { x.Selection.WindowID = "" }} {
		x := q
		bad(&x)
		if x.Valid() {
			t.Fatal("ambiguous request")
		}
	}
	r := Observation{Selection: s, ActionID: "A", State: "dispatched", Change: "changed", Elements: []Element{{ID: "W", Name: "저장 실패"}}}
	reply := Frame{Version: Version, Seq: 2, Op: "interact", Reply: true, Body: &r}
	for _, frame := range []Frame{f, reply} {
		b, e := Encode(frame)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = Read(bytes.NewReader(b)); e != nil {
			t.Fatal(e)
		}
	}
	if !f.Match(reply) {
		t.Fatal("valid response")
	}
	r.Elements[0].ID = "another"
	if f.Match(reply) {
		t.Fatal("unrelated watch")
	}
	r.Elements = nil
	r.Change = "timeout"
	r.ActionID = "B"
	if f.Match(reply) {
		t.Fatal("unrelated action")
	}
	r.ActionID = "A"
	r.State = "unknown"
	r.Change = ""
	if !f.Match(reply) {
		t.Fatal("uncertain dispatch")
	}
	r.State, r.Change = "dispatched", "mismatch"
	if f.Match(reply) {
		t.Fatal("non-toggle mismatch")
	}
	q.Kind, q.Value, q.Watch, q.WaitMS = "checked", "off", "", 0
	if !f.Match(reply) {
		t.Fatal("unchecked mismatch lost")
	}
	r.Elements = []Element{{ID: "E"}}
	if f.Match(reply) {
		t.Fatal("unexpected element on mismatch")
	}
}
