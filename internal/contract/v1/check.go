package v1

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"slices"
	"strings"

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

func (s Slot) valid() bool {
	if len(s.Token) != 22 || strings.ContainsAny(s.Token, "\r\n") {
		return false
	}
	_, err := base64.RawURLEncoding.Strict().DecodeString(s.Token)
	return err == nil && s.Size >= 0 && s.Size <= MaxFileSize && digest(s.SHA256)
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
		case "workspace", "foreground", "logs":
		case "pull":
			if !h.has("workspace") {
				return ErrFrame
			}
		case "live":
			if !h.has("foreground") {
				return ErrFrame
			}
		case "desktop":
			if !h.has("live") {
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

func (h Hello) has(cap string) bool { return slices.Contains(h.Capabilities, cap) }

func (h Hello) validKey(k contract.Key) bool {
	return k.DeviceID != "" && k.DeviceID == h.DeviceID && k.WorkspaceID != "" && k.RequestID != ""
}

func (h Hello) validTarget(t Target) bool {
	return h.validKey(t.Key) && t.RunID != ""
}

func validLaunch(q contract.Request, arch string) bool {
	if !digest(q.InputID) || !withinPathLimit(q.Dir) || q.Dir == "" || q.Program == "" || strings.ContainsRune(q.Program, 0) || arch != "" && arch != "x64" && arch != "arm64" {
		return false
	}
	if q.Dir != "." && workspace.CheckFilePaths([]workspace.File{{Path: q.Dir}}) != nil {
		return false
	}
	return !slices.ContainsFunc(q.Args, func(arg string) bool { return strings.ContainsRune(arg, 0) })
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
	case *Acquire:
		ok = b.DeviceID == h.DeviceID && b.WorkspaceID != ""
		if r := b.Replace; r != nil {
			ok = ok && h.has("replace") && h.validTarget(r.Incumbent) && r.Incumbent.Key.WorkspaceID == b.WorkspaceID &&
				h.validKey(r.Next.Key) && r.Next.WorkspaceID == b.WorkspaceID && r.Next.RequestID != r.Incumbent.Key.RequestID && validLaunch(r.Next, r.Architecture)
		}
	case *Lease:
		ok = b.LeaseID != ""
	case *Inspect:
		ok = b.LeaseID != "" && checkFiles(b.Files) == nil
	case *Transfer:
		ok = b.LeaseID != "" && b.SnapshotID != "" && checkFiles([]workspace.File{b.File}) == nil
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
		ok = b.LeaseID != "" && b.SnapshotID != "" && digest(b.InputID) && workspace.CheckFilePaths(paths) == nil
	case *Pull:
		ok = b.LeaseID != "" && withinPathLimit(b.Path) && workspace.CheckFilePaths([]workspace.File{{Path: b.Path}}) == nil
	case *Start:
		mode := b.Mode == "foreground" || b.Mode == "background" && h.has("live") || b.Mode == "gui" && h.has("desktop")
		ok = mode && h.has("workspace") && b.LeaseID != "" && h.validKey(b.Request.Key) && validLaunch(b.Request, b.Architecture)
	case *Lookup:
		ok = h.validKey(b.Key) && digest(b.InputID)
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
	case *Lease:
		return r.LeaseID != ""
	case *Inventory:
		return r.SnapshotID != "" && checkFiles(r.Owned) == nil && checkFiles(r.Current) == nil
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
			if w.ID == "" || seen[w.ID] {
				return false
			}
			seen[w.ID] = true
		}
	case *Image:
		return r.Selection == *f.Body.(*Selection) && r.PNG.valid() && r.PNG.Size > 0
	case *contract.Result:
		switch q := f.Body.(type) {
		case *Start:
			return r.Key == q.Request.Key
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
	if !h.validKey(req.Key) || !h.has("foreground") || !validLaunch(req, "") {
		return ErrFrame
	}
	switch r.State {
	case "running", "cancelled", "interrupted":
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
	case contract.Unknown, "running":
		switch r.State {
		case contract.Unknown, contract.Exited, "running", "cancelled", "interrupted":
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
