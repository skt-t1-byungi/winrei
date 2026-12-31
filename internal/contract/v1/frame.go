// Package v1 defines the shared control records. A decoded record is never
// proof of authentication, current authorization, or filesystem ownership.
package v1

import (
	"bytes"
	"encoding/binary"
	jsonv1 "encoding/json"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"reflect"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

const (
	Version      = 1
	MaxFrame     = 16 << 20
	MaxFiles     = 50000
	MaxFileSize  = 8 << 30
	MaxInputSize = 64 << 30
	MaxExcerpt   = 64 << 10
)

var ErrFrame = errors.New("invalid WinRei v1 frame")

// Order and spelling form part of the wire contract. All fields are present.
// Body is a pointer to the operation's request or response type.
type Frame struct {
	Version int
	Seq     uint32
	Op      string
	Reply   bool
	Fault   string
	Body    any
}

type Empty struct{}
type Hello struct {
	DeviceID     string
	Capabilities []string
}

// RDP reports only the Windows edition and setting. The Mac tests the route.
type Status struct{ Access, Desktop, RDP string }

// Label is a display hint, from an approved Mac about itself or from the PC
// about itself. It never identifies a device.
type Label struct{ Name string }

// Console names the code page in which built-in Windows commands write. Other
// programs may write in any encoding.
type Console struct{ CodePage uint32 }

// Account is the Windows account of the PC as Remote Desktop asks for it: the
// address of a Microsoft account, else the user name. It is no proof of a login.
type Account struct {
	Name      string
	Microsoft bool
}

// SyncCapability on a launch channel opts the new live job into updates.
// A separate sync request reserves only the named running job for writing.
const SyncCapability = "sync-v1"

type Sync struct{ Target Target }

// An audit checks the active job in place. It cannot reserve the writer,
// issue a snapshot or authorize a transfer. Empty IDs require reconciliation.
const AuditCapability = "sync-audit-v1"

type Audit struct{ Target Target }
type Audited struct{ StartID, EndID string }

// Inline replaces only the SFTP staging exchange for a small scoped
// replacement. The snapshot, access checks and commit are unchanged.
const InlineCapability = "sync-inline-v1"
const MaxInline = 8 << 10

type Inline struct {
	Transfer Transfer
	Data     []byte
}

type Acquire struct {
	DeviceID, WorkspaceID string
	// Empty for a normal acquisition. A replacement reserves the specific
	// incumbent without closing it or changing the live tree.
	Replace *Replacement
}
type Replacement struct {
	Incumbent    Target
	Dir, Program string
}
type Lease struct{ LeaseID string }
type Inspect struct {
	LeaseID string
	Files   []workspace.File
}
type Inventory struct {
	SnapshotID     string
	Owned, Current []workspace.File
}
type Transfer struct {
	LeaseID, SnapshotID string
	File                workspace.File
}
type Slot struct {
	Token  string
	Size   int64
	SHA256 string
}
type Commit struct {
	LeaseID, SnapshotID, InputID string
	UseMac                       []string
}
type Verified struct{ InputID string }
type Start struct {
	LeaseID            string
	Request            contract.Request
	Mode, Architecture string
	NoRetain           bool
}
type Lookup struct {
	Key            contract.Key
	InputID, RunID string
}
type Target struct {
	Key   contract.Key
	RunID string
}
type Log struct {
	Target Target
	LogRef string
}
type Logs struct{ Stdout, Stderr contract.Stream }
type Pull struct{ LeaseID, Path string }
type Rect struct{ X, Y, Width, Height int32 }
type Window struct {
	ID, Title string
	Bounds    Rect
	Minimized bool
}
type List struct {
	Target  Target
	Windows []Window
}
type Selection struct {
	Target   Target
	WindowID string
}
type Placement struct {
	Selection Selection
	Bounds    Rect
}
type Image struct {
	Selection Selection
	PNG       Slot
}

type operation struct {
	request, response reflect.Type
	capability        string
}

func op[Q, R any](capability string) operation {
	return operation{reflect.TypeFor[Q](), reflect.TypeFor[R](), capability}
}

var operations = map[string]operation{
	"stage-inline":    op[Inline, Empty](InlineCapability),
	"audit":           op[Audit, Audited](AuditCapability),
	"inspect-delta":   op[Delta, DeltaInventory](DeltaCapability),
	"inspect-changes": op[Changes, ChangesInventory](ChangesCapability),

	"hello":    op[Hello, Hello](""),
	"status":   op[Empty, Status](""),
	"revoke":   op[Empty, Empty](""),
	"label":    op[Label, Empty]("label"),
	"name":     op[Empty, Label]("name"),
	"console":  op[Empty, Console]("console"),
	"account":  op[Empty, Account]("account"),
	"signin":   op[Empty, Empty]("account"),
	"sync":     op[Sync, Lease](SyncCapability),
	"acquire":  op[Acquire, Lease]("workspace"),
	"inspect":  op[Inspect, Inventory]("workspace"),
	"stage":    op[Transfer, Slot]("workspace"),
	"commit":   op[Commit, Verified]("workspace"),
	"read":     op[Transfer, Slot]("workspace"),
	"current":  op[Lease, Verified]("workspace"),
	"close":    op[Lease, Empty]("workspace"),
	"start":    op[Start, contract.Result]("foreground"),
	"lookup":   op[Lookup, contract.Result]("foreground"),
	"cancel":   op[Target, contract.Result]("live"),
	"stop":     op[Target, contract.Result]("force"),
	"logs":     op[Log, Logs]("logs"),
	"pull":     op[Pull, Slot]("pull"),
	"windows":  op[Target, List]("desktop"),
	"place":    op[Placement, Empty]("desktop"),
	"capture":  op[Selection, Image]("desktop"),
	"interact": op[Interaction, Observation](ControlCapability),
	"snapshot": op[Snapshot, Shot](InputCapability),
}

// Keep Go durations as signed integer nanoseconds on both platforms.
var nanoseconds = jsonv1.FormatDurationAsNano(true)

func (f Frame) bodyType() reflect.Type {
	o, ok := operations[f.Op]
	if !ok || f.Version != Version || f.Seq == 0 || (f.Seq == 1) != (f.Op == "hello") {
		return nil
	}
	if f.Fault != "" {
		if !f.Reply {
			return nil
		}
		switch f.Fault {
		case "unsupported", "denied", "paused", "busy", "conflict", "invalid", "limit", "transfer-failed", "unavailable", "stale", "not-found", "unknown":
			return reflect.TypeFor[Empty]()
		}
		return nil
	}
	if f.Reply {
		return o.response
	}
	return o.request
}

func (f Frame) typed() bool {
	typ := f.bodyType()
	return typ != nil && reflect.TypeOf(f.Body) == reflect.PointerTo(typ) && !reflect.ValueOf(f.Body).IsNil()
}

// Encode returns a complete length-prefixed frame. The adapter must bound
// locally collected data before encoding and close on any partial write.
func Encode(f Frame) ([]byte, error) {
	if !f.typed() {
		return nil, ErrFrame
	}
	b, err := json.Marshal(f, nanoseconds)
	if err != nil || len(b) > MaxFrame {
		return nil, ErrFrame
	}
	return append(binary.BigEndian.AppendUint32(nil, uint32(len(b))), b...), nil
}

// Read consumes exactly one control frame. Require the encoder's unique
// representation, including explicit false, zero and empty values. In
// particular a missing Exit.Code must never decode as an observed success.
func Read(r io.Reader) (Frame, error) {
	var size [4]byte
	if _, err := io.ReadFull(r, size[:]); err != nil {
		return Frame{}, err
	}
	n := binary.BigEndian.Uint32(size[:])
	if n == 0 || n > MaxFrame {
		return Frame{}, ErrFrame
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		return Frame{}, err
	}
	var f Frame
	var raw jsontext.Value
	f.Body = &raw
	if json.Unmarshal(b, &f, json.RejectUnknownMembers(true)) != nil {
		return Frame{}, ErrFrame
	}
	typ := f.bodyType()
	if typ == nil {
		return Frame{}, ErrFrame
	}
	f.Body = reflect.New(typ).Interface()
	if json.Unmarshal(raw, f.Body, json.RejectUnknownMembers(true), nanoseconds) != nil {
		return Frame{}, ErrFrame
	}
	canonical, err := json.Marshal(f, nanoseconds)
	if err != nil || !bytes.Equal(b, canonical) {
		return Frame{}, ErrFrame
	}
	return f, nil
}
