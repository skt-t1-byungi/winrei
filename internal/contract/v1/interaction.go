package v1

import (
	"strings"
	"unicode/utf8"
)

// Never negotiate a pre-verification provider for a checked action.
const ControlCapability = "control-v2"

// Interaction addresses one run. A status lookup deliberately needs no
// live window. ActionID identifies a single submission, not a retry token.
type Interaction struct {
	Selection                                           Selection
	ActionID, Kind, Element, AutomationID, Value, Watch string
	WaitMS                                              int
	Input                                               Input `json:",omitzero"`
}
type Element struct {
	ID, Role, Name, AutomationID, Value, Checked   string
	Enabled, CanSet, CanToggle, CanInvoke, Omitted bool
}
type Observation struct {
	Selection               Selection
	ActionID, State, Change string
	Elements                []Element
}

func field(s string, max int) bool {
	return len(s) <= max && utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}

func (q Interaction) Valid() bool {
	t := q.Selection.Target
	if t.Key.DeviceID == "" || t.Key.WorkspaceID == "" || t.Key.RequestID == "" || !ValidRun(t.RunID) {
		return false
	}
	if q.Kind == "status" {
		return ValidRun(q.ActionID) && q == (Interaction{Kind: "status", ActionID: q.ActionID, Selection: Selection{Target: t}})
	}
	if !ValidRun(q.Selection.WindowID) {
		return false
	}
	if q.Kind == "elements" {
		return q == (Interaction{Kind: "elements", Selection: q.Selection})
	}
	if q.Physical() {
		return ValidRun(q.ActionID) && q.ValidInput()
	}
	if q.Input != (Input{}) || !ValidRun(q.ActionID) || (q.AutomationID == "") == (q.Element == "") || q.Element != "" && !ValidRun(q.Element) || !field(q.AutomationID, 256) {
		return false
	}
	if q.Watch == "" && q.WaitMS != 0 || q.Watch != "" && (!ValidRun(q.Watch) || q.WaitMS < 1 || q.WaitMS > 5000) {
		return false
	}
	switch q.Kind {
	case "invoke":
		return q.Value == ""
	case "checked":
		return q.Value == "on" || q.Value == "off"
	case "value":
		return field(q.Value, 4096)
	}
	return false
}

func (q Interaction) Accepts(r *Observation) bool {
	if r.Selection != q.Selection || r.ActionID != q.ActionID || len(r.Elements) > 128 {
		return false
	}
	seen := make(map[string]bool)
	for _, e := range r.Elements {
		if !ValidRun(e.ID) || seen[e.ID] || !field(e.Name, 4096) || !field(e.Value, 4096) || !field(e.AutomationID, 256) || !field(e.Role, 64) {
			return false
		}
		switch e.Checked {
		case "", "on", "off", "mixed":
		default:
			return false
		}
		seen[e.ID] = true
	}
	if q.Kind == "elements" {
		return r.State == "observed" && r.Change == ""
	}
	if q.Kind == "status" {
		return len(r.Elements) == 0 && r.Change == "" && (r.State == "dispatched" || r.State == "unchanged" || r.State == "unknown" || r.State == "rejected")
	}
	if r.State == "unknown" {
		return len(r.Elements) == 0 && r.Change == ""
	}
	if r.State != "dispatched" && !(q.Kind == "checked" && r.State == "unchanged") {
		return false
	}
	if q.Kind == "checked" && r.State == "dispatched" && (r.Change == "mismatch" || r.Change == "unavailable") {
		return len(r.Elements) == 0
	}
	if q.Watch == "" {
		return len(r.Elements) == 0 && r.Change == ""
	}
	if r.Change == "changed" {
		return len(r.Elements) == 1 && r.Elements[0].ID == q.Watch
	}
	return len(r.Elements) == 0 && (r.Change == "timeout" || r.Change == "unavailable")
}
