// Package phase0 supplies synthetic inputs and observations to both platforms.
// Import it only from tests. Each call returns independent values.
package phase0

import (
	"fmt"
	"slices"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
)

// Example describes a stimulus, not a command to execute from the checkout.
// Program stands for a local probe supplied by the test harness.
type Example struct {
	Request     contract.Request
	Files       []File // in transfer order, nil if transfer never started
	Want        contract.Result
	VisualBlock string // independent of the command result
}

// File holds exact bytes for a synthetic transfer, including partial writes.
type File struct {
	Name, Source, Received string
}

// Cases uses the same argument boundaries as the Windows process probe.
func Cases() map[string]Example {
	args := []string{"한글 경로\\끝\\", "", "a\"b", "a\\\"b", "&|<>%PATH%", "a\tb"}
	cases := make(map[string]Example)
	add := func(name string, state contract.State, reason string, exit *contract.Exit) {
		req := contract.Request{
			Key:     contract.Key{DeviceID: "lab-pc", WorkspaceID: "sample", RequestID: name},
			InputID: "edit-2",
			Dir:     "한글 작업 공간",
			Program: "probe.exe",
			Args:    slices.Clone(args),
		}
		result := contract.Result{Key: req.Key, State: state, Reason: reason, Exit: exit}
		example := Example{Request: req, Want: result}
		switch state {
		case contract.TransferFailed, contract.LaunchFailed, contract.Unknown, contract.Exited:
			example.Files = []File{{"first.bin", "a\x00\xfe", "a\x00\xfe"}, {"둘.txt", "two", "two"}}
			if state == contract.TransferFailed {
				example.Files[1].Received = "tw"
			} else {
				example.Want.VerifiedInputID = req.InputID
			}
		}
		if exit != nil {
			example.Want.RunID = "run-" + name
		}
		if name == "locked" {
			example.VisualBlock = "Desktop locked. Unlock to check the window."
		}
		cases[name] = example
	}

	add("stdout", contract.Exited, "", &contract.Exit{
		Code: 0, Elapsed: time.Millisecond, Stdout: contract.Stream{Bytes: []byte{0, 0xfe}},
	})
	add("exit-7", contract.Exited, "", &contract.Exit{
		Code: 7, Elapsed: 2 * time.Millisecond, LogRef: "log-7",
		Stdout: contract.Stream{Bytes: []byte(fmt.Sprintf("%q", args))},
		Stderr: contract.Stream{Bytes: []byte("실패")},
	})
	add("capture-error", contract.Exited, "", &contract.Exit{
		Code: 7, Elapsed: time.Millisecond,
		Stdout: contract.Stream{Bytes: []byte("."), Truncated: true, Incomplete: true},
	})
	add("lost-ack", contract.Unknown, "Look up the original request.", nil)
	add("launch", contract.LaunchFailed, "Executable missing.", nil)
	add("interrupted", contract.TransferFailed, "Second file incomplete.", nil)
	add("locked", contract.Exited, "", &contract.Exit{Code: 0, Elapsed: time.Millisecond})
	add("offline", contract.TransportFailed, "Disconnected before transfer.", nil)
	add("denied", contract.Denied, "Access denied.", nil)
	add("unsupported", contract.Unsupported, "Peer cannot run this request.", nil)
	return cases
}
