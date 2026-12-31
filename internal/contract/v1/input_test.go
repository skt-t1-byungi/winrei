package v1

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestInputContract(t *testing.T) {
	caps := []string{"foreground", "live", "desktop", ControlCapability, InputCapability}
	h := Hello{"device", caps}
	old := Hello{"device", caps[:4]}
	incomplete := Hello{"device", []string{"foreground", "live", "desktop", InputCapability}}
	if incomplete.Accept(incomplete) == nil || (h.Accept(h) == nil) != ControlEnabled || old.Accept(h) == nil {
		t.Fatal("capability chain")
	}
	var s Selection
	s.Target.Key.DeviceID, s.Target.Key.RequestID, s.Target.Key.WorkspaceID, s.Target.RunID, s.WindowID = "device", "request", "workspace", "run", "window"
	q := Interaction{Selection: s, Kind: "elements"}
	if b, err := json.Marshal(q); err != nil || bytes.Contains(b, []byte("Input")) {
		t.Fatal("control-v2 wire changed")
	}
	if !ControlEnabled {
		return
	}
	q = Interaction{Selection: s, Kind: "drag", Input: Input{"shot", 1, 2, 30, 45}, ActionID: "drag"}
	f := Frame{Version: Version, Seq: 2, Op: "interact", Body: &q}
	shot := Snapshot{s, Rect{5, 7, 80, 60}}
	snap := Frame{Version: Version, Seq: 2, Op: "snapshot", Body: &shot}
	for _, frame := range []Frame{f, snap} {
		if h.CheckRequest(frame, 2) != nil || old.CheckRequest(frame, 2) == nil {
			t.Fatal("granted without input-v1")
		}
		b, err := Encode(frame)
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := Read(bytes.NewReader(b))
		if err != nil || h.CheckRequest(decoded, 2) != nil {
			t.Fatal(err)
		}
	}
	for _, x := range []Interaction{
		{Kind: "click", Element: "E", Input: Input{CaptureID: "S"}, Value: "left"},
		{Kind: "drag", Input: Input{CaptureID: "S"}},
		{Kind: "drag", Input: Input{CaptureID: "S", ToY: 32768}},
		{Kind: "hover", Input: Input{CaptureID: "S", Y: -1}},
		{Kind: "scroll", Element: "E", Value: "-11"},
		{Kind: "press", Value: "Ctrl+Alt+Delete"},
		{Kind: "press", Value: "Tab", Element: "E"},
		{Kind: "type", Element: "E", Value: "a\tb"},
		{Kind: "type", Element: "E", Value: strings.Repeat("a", 257)},
		{Kind: "invoke", Element: "E", Input: Input{X: 1}},
	} {
		x.Selection = s
		x.ActionID = "A"
		if x.Valid() {
			t.Error(x.Kind)
		}
	}
	for _, b := range []Rect{{0, 0, 5, 0}, {-1, 0, 12, 7}, {1<<31 - 1, 0, 1, 1}} {
		if (Snapshot{s, b}).Valid() {
			t.Error(b)
		}
	}
}
