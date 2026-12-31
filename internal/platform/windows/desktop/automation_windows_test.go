//go:build winrei_uia

package desktop

import (
	"errors"
	"os"
	"testing"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
)

// No window or user input required. Check COM initialization and the SDK
// interface slots even on noninteractive Windows test hosts.
func TestAutomationWorker(t *testing.T) {
	a := Automation{work: make(chan func(*automationSession))}
	go automationWorker(a.work)
	defer a.Close()
	result := make(chan bool, 1)
	a.work <- func(s *automationSession) {
		result <- s.client != nil && s.walker != nil && s.client.integer(58) == 0
	}
	if !<-result {
		t.Fatal("UIA worker must disable automatic focus")
	}
}

func TestAutomationFields(t *testing.T) {
	for _, units := range [][]uint16{{0xd800}, {0xdc00}, {'a', 0, 'b'}, {'봄', '날'}} {
		var omitted bool
		if v := automationField(units, 4, &omitted); v != "" || !omitted {
			t.Fatal("invalid or oversized field conveyed", units)
		}
		if v := automationField([]uint16{'a'}, 1, &omitted); v != "a" || !omitted {
			t.Fatal("later field hid earlier omission")
		}
	}
	var omitted bool
	if v := automationField([]uint16{0xd83d, 0xde00}, 4, &omitted); v != "😀" || omitted {
		t.Fatal("valid pair at boundary")
	}
}

func TestAutomationSelectors(t *testing.T) {
	var s automationSession
	e := candidate{data: v1.Element{Role: "button", AutomationID: "save"}}
	for _, set := range []candidates{nil, {e}, {e, e}} {
		_, err := s.find(set, Window{}, "", "save")
		if (err == nil) != (len(set) == 1) {
			t.Fatal("must match exactly one element", len(set), err)
		}
	}
	s.window = &stamp{}
	s.refs = map[string]elementRef{"old": {}}
	if _, err := s.find(candidates{e}, Window{stamp: &stamp{}}, "old", ""); !errors.Is(err, errStale) {
		t.Fatal("reference crossed window lifetime")
	}
}

func TestAutomationPatterns(t *testing.T) {
	for _, tc := range []struct {
		kind string
		data v1.Element
		ok   bool
	}{
		{"invoke", v1.Element{Enabled: true, CanInvoke: true}, true},
		{"invoke", v1.Element{Enabled: true, CanToggle: true}, false},
		{"invoke", v1.Element{CanInvoke: true}, false},
		{"value", v1.Element{Enabled: true, CanSet: true}, true},
		{"value", v1.Element{Enabled: true}, false},
		{"checked", v1.Element{Enabled: true, CanToggle: true, Checked: toggleState(0)}, true},
		{"checked", v1.Element{Enabled: true, CanToggle: true, Checked: toggleState(1)}, true},
		{"checked", v1.Element{Enabled: true, CanToggle: true, Checked: toggleState(2)}, false},
		{"checked", v1.Element{Enabled: true, CanToggle: true, Checked: toggleState(-1)}, false},
	} {
		if allowed(tc.data, v1.Interaction{Kind: tc.kind}) != tc.ok {
			t.Fatal(tc)
		}
	}
}

// Reuse the synthetic child. No desktop-wide search and no input.
func TestInteractiveAutomationScope(t *testing.T) {
	if os.Getenv("WINREI_TEST_DESKTOP") != "1" {
		t.Skip("requires an interactive Windows desktop")
	}
	child := launchSample(t)
	lifetime, err := Watch(child.h)
	if err != nil {
		t.Fatal(err)
	}
	defer lifetime.Close()
	w, err := lifetime.Bind(child.w)
	if err != nil {
		t.Fatal(err)
	}
	var a Automation
	defer a.Close()
	q := v1.Interaction{Kind: "elements"}
	q.Selection.WindowID, q.Selection.Target.RunID = "window", "run"
	key := &q.Selection.Target.Key
	key.DeviceID, key.RequestID, key.WorkspaceID = "device", "request", "workspace"
	read := func() (v1.Observation, error) {
		return a.Inspect(child.h, w, q, func() error { return nil })
	}
	result, err := read()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range result.Elements {
		if e.Name == "한글 작업 공간" && e.Role == "text" {
			found = true
		}
	}
	if !found {
		t.Fatal("missing native text")
	}
	stop := errors.New("input changed during traversal")
	if r, err := a.Inspect(child.h, w, q, func() error { return stop }); !errors.Is(err, stop) || len(r.Elements) != 0 {
		t.Fatal("showed an observation after user input", err)
	}
	child.send("protect")
	if r, err := read(); !errors.Is(err, errProtected) || len(r.Elements) != 0 {
		t.Fatal("protected window", err)
	}
	child.send("unprotect")
	child.send("reuse")
	if r, err := read(); !errors.Is(err, errStale) || len(r.Elements) != 0 {
		t.Fatal("reused handle", err)
	}
}
