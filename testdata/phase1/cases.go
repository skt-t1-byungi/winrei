// Package phase1 supplies both adapters with the same disposable control
// exchange. Never execute a program named by a fixture. Use the local probe.
package phase1

import (
	"crypto/sha256"
	"fmt"

	"github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"github.com/skt-t1-byungi/winrei/testdata/phase0"
)

const InputID = "8f86eb2161c9b83f388937b7f29596fc0bf46d3a31a4e51a39a99a5e53921c3c"

// Transcript returns independent values. Source bytes are separate SFTP
// objects in the interrupted Phase 0 example, never inline control data.
func Transcript() []v1.Frame {
	var frames []v1.Frame
	add := func(op string, q, r any) {
		n := uint32(len(frames)/2 + 1)
		frames = append(frames, v1.Frame{Version: 1, Seq: n, Op: op, Body: q}, v1.Frame{Version: 1, Seq: n, Op: op, Reply: true, Body: r})
	}
	ex := phase0.Cases()["exit-7"]
	ex.Request.InputID, ex.Want.VerifiedInputID = InputID, InputID
	ex.Request.Dir = "."
	var files []workspace.File
	for _, f := range ex.Files {
		files = append(files, workspace.File{Path: f.Name, Size: int64(len(f.Source)), SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(f.Source)))})
	}
	hello := func() *v1.Hello {
		return &v1.Hello{DeviceID: ex.Request.DeviceID, Capabilities: []string{"workspace", "foreground"}}
	}
	add("hello", hello(), hello())
	add("acquire", &v1.Acquire{DeviceID: ex.Request.DeviceID, WorkspaceID: ex.Request.WorkspaceID}, &v1.Lease{LeaseID: "lease"})
	add("inspect", &v1.Inspect{LeaseID: "lease", Files: files}, &v1.Inventory{SnapshotID: "AAAAAAAAAAAAAAAAAAAABA"})
	for i, f := range files {
		add("stage", &v1.Transfer{LeaseID: "lease", SnapshotID: "AAAAAAAAAAAAAAAAAAAABA", File: f}, &v1.Slot{Token: []string{"AAAAAAAAAAAAAAAAAAAAAA", "AAAAAAAAAAAAAAAAAAAAAQ"}[i], Size: f.Size, SHA256: f.SHA256})
	}
	add("commit", &v1.Commit{LeaseID: "lease", SnapshotID: "AAAAAAAAAAAAAAAAAAAABA", InputID: InputID}, &v1.Verified{InputID: InputID})
	add("inspect", &v1.Inspect{LeaseID: "lease", Files: files}, &v1.Inventory{SnapshotID: "AAAAAAAAAAAAAAAAAAAABQ", Owned: files, Current: files})
	for i, f := range files {
		add("read", &v1.Transfer{LeaseID: "lease", SnapshotID: "AAAAAAAAAAAAAAAAAAAABQ", File: f}, &v1.Slot{Token: []string{"AAAAAAAAAAAAAAAAAAAAAg", "AAAAAAAAAAAAAAAAAAAAAw"}[i], Size: f.Size, SHA256: f.SHA256})
	}
	add("start", &v1.Start{LeaseID: "lease", Request: ex.Request, Mode: "foreground"}, &ex.Want)
	add("close", &v1.Lease{LeaseID: "lease"}, &v1.Empty{})
	return frames
}
