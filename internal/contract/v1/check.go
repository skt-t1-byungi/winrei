package v1

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

func digest(s string) bool {
	return len(s) == 64 && strings.Trim(s, "0123456789abcdef") == ""
}

// CheckManifest preserves input order. Payloads may arrive in another order.
func CheckManifest(files []workspace.File, inputID string) error {
	if checkFiles(files) != nil || workspace.InputID(files) != inputID {
		return ErrFrame
	}
	return nil
}

func withinPathLimit(name string) bool {
	return len(name) <= 4096 && strings.Count(name, "/") < 128
}

func checkFiles(files []workspace.File) error {
	if len(files) > MaxFiles {
		return ErrFrame
	}
	var total int64
	for _, f := range files {
		if !withinPathLimit(f.Path) || !digest(f.SHA256) || f.Size < 0 || f.Size > MaxFileSize || f.Size > MaxInputSize-total {
			return ErrFrame
		}
		total += f.Size
	}
	if workspace.CheckFilePaths(files) != nil {
		return ErrFrame
	}
	return nil
}

func validToken(token string) bool {
	if len(token) != 22 || strings.ContainsAny(token, "\r\n") {
		return false
	}
	_, err := base64.RawURLEncoding.Strict().DecodeString(token)
	return err == nil
}

func (s Slot) valid() bool {
	return validToken(s.Token) && s.Size >= 0 && s.Size <= MaxFileSize && digest(s.SHA256)
}

// Verify checks one complete, private, EOF-delimited SFTP object. Omission is
// never an empty upload. Apply the same check to downloads before publishing.
func (s Slot) Verify(r io.Reader) error {
	if !s.valid() || r == nil {
		return ErrFrame
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(r, s.Size+1))
	if err != nil || n != s.Size || fmt.Sprintf("%x", h.Sum(nil)) != s.SHA256 {
		return ErrFrame
	}
	return nil
}

// Accept requires an exact echo of the ordered requested capabilities on an
// authenticated channel. A missing feature requires a new explicit negotiation.
func (h Hello) Accept(peer Hello) error {
	if h.DeviceID == "" || h.DeviceID != peer.DeviceID || !slices.Equal(h.Capabilities, peer.Capabilities) {
		return ErrFrame
	}
	for i, c := range h.Capabilities {
		if slices.Contains(h.Capabilities[:i], c) {
			return ErrFrame
		}
		switch c {
		case "workspace", "foreground", "logs", "label", "name", "console", "account":
		case "tail":
			if !h.has("foreground") && !h.has("logs") {
				return ErrFrame
			}
		case "pull", "adopt":
			if !h.has("workspace") {
				return ErrFrame
			}
		case "live":
			if !h.has("foreground") {
				return ErrFrame
			}
		case "desktop", "force":
			if !h.has("live") {
				return ErrFrame
			}
		case AuditCapability, InlineCapability:
			if !h.has(ChangesCapability) {
				return ErrFrame
			}
		case DeltaCapability, ChangesCapability:
			if !h.has(SyncCapability) {
				return ErrFrame
			}
		case SyncCapability:
			if !SyncEnabled || !h.has("workspace") {
				return ErrFrame
			}
		case InputCapability:
			if !ControlEnabled || !h.has(ControlCapability) {
				return ErrFrame
			}
		case ControlCapability:
			if !ControlEnabled || !h.has("desktop") {
				return ErrFrame
			}
		case "replace":
			if !h.has("desktop") || !h.has("workspace") {
				return ErrFrame
			}
		default:
			return ErrFrame
		}
	}
	return nil
}

// invisible lists what unicode.IsPrint still accepts although it draws nothing.
var invisible = &unicode.RangeTable{
	R16: []unicode.Range16{{0x034f, 0x034f, 1}, {0x115f, 0x1160, 1}, {0x17b4, 0x17b5, 1}, {0x180b, 0x180f, 1}, {0x2800, 0x2800, 1}, {0x3164, 0x3164, 1}, {0xfe00, 0xfe0f, 1}, {0xffa0, 0xffa0, 1}},
	R32: []unicode.Range32{{0x13441, 0x13442, 1}, {0x16fe4, 0x16fe4, 1}, {0x1d159, 0x1d159, 1}, {0xe0100, 0xe01ef, 1}},
}

// Visible reports whether r may appear in a name shown for approval or review.
func Visible(r rune) bool { return unicode.IsPrint(r) && !unicode.Is(invisible, r) }

// ValidName accepts one short visible line. Direction overrides, joiners and
// other invisible characters could make one Mac look like another.
func ValidName(s string) bool {
	return s != "" && utf8.ValidString(s) && utf8.RuneCountInString(s) <= 64 && strings.TrimSpace(s) == s &&
		!strings.ContainsFunc(s, func(r rune) bool { return !Visible(r) })
}

func (h Hello) has(cap string) bool { return slices.Contains(h.Capabilities, cap) }

func (h Hello) validKey(k contract.Key) bool {
	return k.DeviceID != "" && k.DeviceID == h.DeviceID && k.WorkspaceID != "" && k.RequestID != ""
}

// ValidRun accepts the run IDs that a Host may issue.
func ValidRun(id string) bool {
	return id != "" && len(id) <= 128 && !strings.HasPrefix(id, "-") && strings.Trim(id, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789._-") == ""
}
func (h Hello) validTarget(t Target) bool {
	return h.validKey(t.Key) && ValidRun(t.RunID)
}

// ValidDir accepts a clean directory inside the workspace.
func ValidDir(dir string) bool {
	return withinPathLimit(dir) && (dir == "." || workspace.CheckFilePaths([]workspace.File{{Path: dir}}) == nil)
}

func validProgram(dir, program string) bool {
	return program != "" && !strings.ContainsRune(program, 0) && ValidDir(dir)
}

func validLaunch(q contract.Request, arch string) bool {
	return digest(q.InputID) && validProgram(q.Dir, q.Program) && (arch == "" || arch == "x64" || arch == "arm64") &&
		!slices.ContainsFunc(q.Args, func(arg string) bool { return strings.ContainsRune(arg, 0) })
}

// CheckRequest gates a decoded post-hello frame before dispatch. The caller
// must still check the current grant, lease, snapshot and native resources.
func (h Hello) CheckRequest(f Frame, next uint32) error {
	if f.Reply || next < 2 || next != f.Seq || !f.typed() || h.Accept(h) != nil {
		return ErrFrame
	}
	if cap := operations[f.Op].capability; cap != "" && !h.has(cap) {
		return ErrFrame
	}
	ok := false
	switch b := f.Body.(type) {
	case *Empty:
		ok = true
	case *Label:
		ok = ValidName(b.Name)
	case *Audit:
		ok = h.validTarget(b.Target)
	case *Sync:
		ok = h.validTarget(b.Target)
	case *Acquire:
		ok = b.DeviceID == h.DeviceID && b.WorkspaceID != ""
		if r := b.Replace; r != nil {
			ok = ok && h.has("replace") && h.validTarget(r.Incumbent) && r.Incumbent.Key.WorkspaceID == b.WorkspaceID &&
				validProgram(r.Dir, r.Program)
		}
	case *Lease:
		ok = b.LeaseID != ""
	case *Changes:
		ok = b.valid()
	case *Delta:
		ok = b.valid()
	case *Inspect:
		ok = b.LeaseID != "" && checkFiles(b.Files) == nil
	case *Inline:
		t := b.Transfer
		ok = t.LeaseID != "" && validToken(t.SnapshotID) && checkFiles([]workspace.File{t.File}) == nil &&
			len(b.Data) <= MaxInline && int64(len(b.Data)) == t.File.Size && fmt.Sprintf("%x", sha256.Sum256(b.Data)) == t.File.SHA256
	case *Transfer:
		ok = b.LeaseID != "" && validToken(b.SnapshotID) && checkFiles([]workspace.File{b.File}) == nil
	case *Commit:
		if len(b.UseMac) > MaxFiles {
			return ErrFrame
		}
		paths := make([]workspace.File, len(b.UseMac))
		for i, name := range b.UseMac {
			if !withinPathLimit(name) {
				return ErrFrame
			}
			paths[i].Path = name
		}
		ok = b.LeaseID != "" && validToken(b.SnapshotID) && digest(b.InputID) && workspace.CheckFilePaths(paths) == nil
	case *Pull:
		ok = b.LeaseID != "" && withinPathLimit(b.Path) && workspace.CheckFilePaths([]workspace.File{{Path: b.Path}}) == nil
	case *Snapshot:
		ok = h.validTarget(b.Selection.Target) && b.Valid()
	case *Interaction:
		ok = h.validTarget(b.Selection.Target) && b.Valid() && (!b.Physical() || h.has(InputCapability))
	case *Start:
		mode := b.Mode == "foreground" || b.Mode == "background" && h.has("live") || b.Mode == "gui" && h.has("desktop") || b.Mode == "control" && h.has(ControlCapability) || b.Mode == "input" && h.has(InputCapability)
		ok = mode && (!h.has(SyncCapability) || b.Mode != "foreground") && h.has("workspace") && b.LeaseID != "" && h.validKey(b.Request.Key) && validLaunch(b.Request, b.Architecture)
	case *Lookup:
		ok = h.validKey(b.Key) && digest(b.InputID) && (b.RunID == "" || ValidRun(b.RunID))
	case *Target:
		ok = h.validTarget(*b)
	case *Log:
		ok = h.validTarget(b.Target) && b.LogRef != ""
	case *Selection:
		ok = h.validTarget(b.Target) && b.WindowID != ""
	case *Placement:
		ok = h.validTarget(b.Selection.Target) && b.Selection.WindowID != "" && b.Bounds.Width > 0 && b.Bounds.Height > 0
	}
	if !ok {
		return ErrFrame
	}
	return nil
}

// verificationSet includes retired destinations so the client can prove
// deletion. Retain the original manifest order for input hashing.
func (q Inspect) verificationSet(owned []workspace.File) ([]workspace.File, error) {
	if checkFiles(q.Files) != nil || checkFiles(owned) != nil {
		return nil, ErrFrame
	}
	names := make(map[string]bool, len(q.Files))
	for _, f := range q.Files {
		names[f.Path] = true
	}
	all := slices.Clone(q.Files)
	for _, f := range owned {
		if !names[f.Path] {
			all = append(all, f)
		}
	}
	return all, checkFiles(all)
}

// Preflight must succeed before committing this inspected manifest. Reserve
// room for both sides of the follow-up verification, including deleted files.
func (q Inspect) Preflight(owned []workspace.File) error {
	all, err := q.verificationSet(owned)
	if err != nil {
		return err
	}
	verify := Frame{Version: Version, Seq: ^uint32(0), Op: "inspect", Body: &Inspect{LeaseID: q.LeaseID, Files: all}}
	if _, err := Encode(verify); err != nil {
		return err
	}
	verify.Reply = true
	verify.Body = &Inventory{SnapshotID: strings.Repeat("A", 22), Owned: q.Files, Current: q.Files}
	_, err = Encode(verify)
	return err
}

func (q Inspect) accepts(r *Inventory) bool {
	if !validToken(r.SnapshotID) || checkFiles(r.Current) != nil {
		return false
	}
	all, err := q.verificationSet(r.Owned)
	if err != nil {
		return false
	}
	allowed := make(map[string]bool, len(all))
	for _, f := range all {
		allowed[f.Path] = true
	}
	for _, f := range r.Current {
		if !allowed[f.Path] {
			return false
		}
	}
	return true
}

func validStatus(s string) bool {
	switch s {
	case "ready", "locked", "disconnected", "unavailable", "unsupported", "disabled", "unknown":
		return true
	}
	return false
}

// Match correlates a decoded response with a validated request, including
// object bindings. CheckResult separately checks process evidence against
// the original receipt. A matched fault never establishes a process outcome.
func (f Frame) Match(response Frame) bool {
	if !f.typed() || f.Reply || !response.typed() || !response.Reply || f.Seq != response.Seq || f.Op != response.Op {
		return false
	}
	if response.Fault != "" {
		return true
	}
	switch r := response.Body.(type) {
	case *Hello:
		return f.Body.(*Hello).Accept(*r) == nil
	case *Status:
		return (r.Access == "allowed" || r.Access == "paused" || r.Access == "denied" || r.Access == "unknown") && validStatus(r.Desktop) && validStatus(r.RDP)
	case *Lease:
		return r.LeaseID != ""
	case *Label:
		return ValidName(r.Name)
	case *Console:
		return r.CodePage > 0 && r.CodePage <= math.MaxUint16
	case *Account:
		return ValidName(r.Name)
	case *Audited:
		return *r == (Audited{}) || digest(r.StartID) && digest(r.EndID)
	case *ChangesInventory:
		q := f.Body.(*Changes)
		return *r == (ChangesInventory{}) || validToken(r.SnapshotID) && r.BaseID == q.BaseID && r.InputID == q.InputID
	case *DeltaInventory:
		q := f.Body.(*Delta)
		return *r == (DeltaInventory{}) || validToken(r.SnapshotID) && r.BaseID == q.BaseID && r.InputID == q.InputID
	case *Inventory:
		return f.Body.(*Inspect).accepts(r)
	case *Slot:
		q, transfer := f.Body.(*Transfer)
		return r.valid() && (!transfer || r.Size == q.File.Size && r.SHA256 == q.File.SHA256)
	case *Verified:
		q, commit := f.Body.(*Commit)
		return digest(r.InputID) && (!commit || q.InputID == r.InputID)
	case *Logs:
		return len(r.Stdout.Bytes) <= 4<<20 && len(r.Stderr.Bytes) <= 4<<20
	case *List:
		if r.Target != *f.Body.(*Target) {
			return false
		}
		seen := map[string]bool{}
		for _, w := range r.Windows {
			if w.ID == "" || seen[w.ID] || w.Bounds.Width <= 0 || w.Bounds.Height <= 0 {
				return false
			}
			seen[w.ID] = true
		}
	case *Observation:
		return f.Body.(*Interaction).Accepts(r)
	case *Shot:
		return f.Body.(*Snapshot).Accepts(r)
	case *Image:
		return r.Selection == *f.Body.(*Selection) && r.PNG.valid() && r.PNG.Size > 0
	case *contract.Result:
		switch q := f.Body.(type) {
		case *Start:
			return r.Key == q.Request.Key && (!q.NoRetain || r.Exit == nil || r.Exit.LogRef == "")
		case *Lookup:
			return r.Key == q.Key && (q.RunID == "" || q.RunID == r.RunID) && r.VerifiedInputID == q.InputID
		case *Target:
			return r.Key == q.Key && r.RunID == q.RunID
		}
	}
	return true
}

// CheckResult validates an observation against the original request and
// optional prior evidence. It never authorizes a new launch or a retry.
func (h Hello) CheckResult(req contract.Request, prior *contract.Result, r contract.Result) error {
	if r.RunID != "" && !ValidRun(r.RunID) || !h.validKey(req.Key) || !h.has("foreground") || !validLaunch(req, "") {
		return ErrFrame
	}
	switch r.State {
	case contract.Running, contract.Cancelled, contract.Interrupted:
		if !h.has("live") || r.Key != req.Key || r.VerifiedInputID != req.InputID || r.RunID == "" || r.Exit != nil {
			return ErrFrame
		}
	default:
		if r.Validate(req) != nil {
			return ErrFrame
		}
	}
	if r.Exit != nil && (len(r.Exit.Stdout.Bytes) > MaxExcerpt || len(r.Exit.Stderr.Bytes) > MaxExcerpt) {
		return ErrFrame
	}
	if prior == nil {
		return nil
	}
	if prior.Key != r.Key || prior.RunID != "" && prior.RunID != r.RunID || prior.VerifiedInputID != r.VerifiedInputID {
		return ErrFrame
	}
	switch prior.State {
	case contract.Unknown, contract.Running:
		switch r.State {
		case contract.Unknown, contract.Exited, contract.Running, contract.Cancelled, contract.Interrupted:
		case contract.LaunchFailed:
			if prior.RunID != "" {
				return ErrFrame
			}
		default:
			return ErrFrame
		}
	default:
		if r.State != prior.State || prior.Exit != nil && (r.Exit == nil || prior.Exit.Code != r.Exit.Code || prior.Exit.Elapsed != r.Exit.Elapsed) {
			return ErrFrame
		}
	}
	return nil
}
