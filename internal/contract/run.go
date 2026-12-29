// Package contract describes one run and the evidence of its outcome. The v1
// control channel embeds these values, so their JSON is part of its format.
package contract

import (
	"errors"
	"time"
)

// Key scopes a submission and any subsequent lookup to the same device and
// workspace. A lost acknowledgement calls for lookup, never another submission.
type Key struct {
	DeviceID, WorkspaceID, RequestID string
}

// Request names the intended input before transfer. Dir is workspace-relative.
// Args excludes Program and preserves empty strings and literal quotes.
type Request struct {
	Key
	InputID string
	Dir     string
	Program string
	Args    []string
}

type State string

const (
	Unsupported     State = "unsupported"
	Denied          State = "denied"
	TransportFailed State = "transport-failed" // known not submitted
	TransferFailed  State = "transfer-failed"
	LaunchFailed    State = "launch-failed"
	Unknown         State = "unknown" // submission possible, outcome uncertain
	Exited          State = "exited"

	// Only a Host with live jobs reports these, always with a run and no exit.
	Running     State = "running"
	Cancelled   State = "cancelled"
	Interrupted State = "interrupted"
)

// The only reasons that a Host gives for LaunchFailed. They name no path,
// account or system message. An older Host sends a sentence instead.
const (
	BatchFile       = "batch-file" // .bat or .cmd, which need cmd /c
	ProgramNotFound = "program-not-found"
	NotStarted      = "not-started"
)

// Result records the client's observation. VerifiedInputID identifies the
// whole input verified before submission. Reason is safe for display.
type Result struct {
	Key
	State           State
	VerifiedInputID string
	RunID           string
	Exit            *Exit
	Reason          string
}

// Exit requires an observed process exit, including when Code is zero.
// Elapsed covers the process lifetime. Empty LogRef means no retrievable log.
type Exit struct {
	Code           uint32
	Elapsed        time.Duration
	Stdout, Stderr Stream
	LogRef         string
}

// Stream is a potentially sensitive raw excerpt. Truncated means that the
// start is missing and Bytes end with the output. Without the v1 capability
// tail it means the opposite. A bounded excerpt and a capture error can
// coexist. Neither changes the observed process exit.
type Stream struct {
	Bytes      []byte
	Truncated  bool
	Incomplete bool
}

// Validate checks consistency of an observation, not authorization, path
// safety or the underlying file verification.
func (r Result) Validate(req Request) error {
	if req.DeviceID == "" || req.WorkspaceID == "" || req.RequestID == "" ||
		req.InputID == "" || req.Dir == "" || req.Program == "" {
		return errors.New("missing request identity, input or command")
	}
	if r.Key != req.Key {
		return errors.New("result belongs to a different request")
	}
	if r.VerifiedInputID != "" && r.VerifiedInputID != req.InputID {
		return errors.New("verified input differs from requested input")
	}
	if r.State != Exited && (r.Exit != nil || r.Reason == "") {
		return errors.New("unconfirmed exit requires a reason and no exit data")
	}
	switch r.State {
	case Exited:
		if r.RunID == "" || r.Exit == nil || r.Exit.Elapsed < 0 {
			return errors.New("missing run or invalid exit evidence")
		}
	case Unknown:
		// The run reference itself may have been lost.
	case LaunchFailed, TransferFailed, TransportFailed, Denied, Unsupported:
		if r.RunID != "" {
			return errors.New("unstarted command cannot identify a run")
		}
	default:
		return errors.New("unrecognized run state")
	}
	switch r.State {
	case LaunchFailed, Unknown, Exited:
		if r.VerifiedInputID == "" {
			return errors.New("submission requires verified input")
		}
	case TransferFailed:
		if r.VerifiedInputID != "" {
			return errors.New("failed transfer cannot verify input")
		}
	}
	return nil
}
