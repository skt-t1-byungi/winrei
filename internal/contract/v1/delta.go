package v1

import (
	"slices"

	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

// DeltaCapability only changes the representation of a live inspection.
// It grants no access and cannot be used to add, rename or remove a path.
const DeltaCapability = "sync-delta-v1"
const MaxUpdates = 256

type Delta struct {
	LeaseID, BaseID, InputID string
	Updates                  []workspace.File
}

// A zero reply asks for an ordinary inspection. A match means BOTH current
// and owned were independently observed to equal the complete base.
type DeltaInventory struct {
	SnapshotID, BaseID, InputID string
}

func (d Delta) valid() bool {
	return d.LeaseID != "" && digest(d.BaseID) && digest(d.InputID) &&
		len(d.Updates) <= MaxUpdates && checkFiles(d.Updates) == nil
}

// NewDelta preserves manifest order, including directory walk order. Never
// assume the order of a Windows inventory is the Mac's input order.
func NewDelta(lease string, base, next []workspace.File) (Delta, bool) {
	if len(base) != len(next) || len(base) == 0 || len(base) > MaxFiles {
		return Delta{}, false
	}
	d := Delta{LeaseID: lease}
	for i, file := range next {
		if base[i].Path != file.Path {
			return Delta{}, false
		}
		if base[i] != file {
			if len(d.Updates) == MaxUpdates {
				return Delta{}, false
			}
			d.Updates = append(d.Updates, file)
		}
	}
	d.BaseID = workspace.InputID(base)
	d.InputID = d.BaseID
	if len(d.Updates) != 0 {
		d.InputID = workspace.InputID(next)
	}
	return d, true
}

// Expand uses only a validated, previously accepted manifest as a dictionary.
// The Host still applies its normal budgets and inspects the complete tree.
func (d Delta) Expand(base []workspace.File) (Inspect, bool) {
	if !d.valid() || len(base) == 0 || CheckManifest(base, d.BaseID) != nil {
		return Inspect{}, false
	}
	edits := workspace.Index(d.Updates)
	next := slices.Clone(base)
	for i, f := range base {
		if updated, ok := edits[f.Path]; ok {
			next[i] = updated
			delete(edits, f.Path)
		}
	}
	if len(edits) != 0 || CheckManifest(next, d.InputID) != nil {
		return Inspect{}, false
	}
	return Inspect{LeaseID: d.LeaseID, Files: next}, true
}

// ChangesCapability allows a watch to check replacements against a previously
// accepted input. Unlike inspect-delta, this never certifies the entire tree.
const ChangesCapability = "sync-changes-v1"

type Changes Delta
type ChangesInventory DeltaInventory

func (c Changes) valid() bool {
	return len(c.Updates) > 0 && c.BaseID != c.InputID && Delta(c).valid()
}

// Expand also rejects redundant updates. Every authorized path must have
// exactly one staged replacement, even when its new size is zero.
func (c Changes) Expand(base []workspace.File) (Inspect, bool) {
	if !c.valid() {
		return Inspect{}, false
	}
	q, ok := Delta(c).Expand(base)
	if !ok {
		return Inspect{}, false
	}
	n := 0
	for i, f := range q.Files {
		if f != base[i] {
			n++
		}
	}
	return q, n == len(c.Updates)
}
