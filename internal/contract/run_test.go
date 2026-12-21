package contract_test

import (
	"bytes"
	"fmt"
	"slices"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	"github.com/skt-t1-byungi/winrei/testdata/phase0"
)

func TestExamples(t *testing.T) {
	for name, ex := range phase0.Cases() {
		t.Run(name, func(t *testing.T) {
			if err := ex.Want.Validate(ex.Request); err != nil {
				t.Fatal(err)
			}
			complete := len(ex.Files) > 0
			for _, file := range ex.Files {
				if file.Source != file.Received {
					complete = false
				}
			}
			if complete != (ex.Want.VerifiedInputID != "") {
				t.Fatal("input receipt disagrees with transferred bytes")
			}
		})
	}
}

func TestInterruptedTransfer(t *testing.T) {
	ex := phase0.Cases()["interrupted"]
	if len(ex.Files) != 2 || ex.Files[0].Source != ex.Files[0].Received ||
		ex.Files[1].Source == ex.Files[1].Received || ex.Want.State != contract.TransferFailed {
		t.Fatal("interruption during the second file must fail the transfer")
	}
	if ex.Want.RunID != "" || ex.Want.Exit != nil || ex.Want.VerifiedInputID != "" {
		t.Fatal("partial input cannot be accepted or launched")
	}
}

func TestIncompleteRequest(t *testing.T) {
	ex := phase0.Cases()["stdout"]
	ex.Request.InputID = ""
	if ex.Want.Validate(ex.Request) == nil {
		t.Fatal("accepted request without an input identity")
	}
}

func TestProcessEvidence(t *testing.T) {
	cases := phase0.Cases()
	failed := cases["exit-7"]
	args := []string{`한글 경로\끝\`, "", `a"b`, `a\"b`, "&|<>%PATH%", "a\tb"}
	if failed.Request.Dir != "한글 작업 공간" || !slices.Equal(failed.Request.Args, args) {
		t.Fatal("argument boundaries or working directory changed")
	}
	exit := failed.Want.Exit
	if exit == nil || exit.Code != 7 || string(exit.Stdout.Bytes) != fmt.Sprintf("%q", args) ||
		string(exit.Stderr.Bytes) != "실패" || exit.LogRef == "" {
		t.Fatal("nonzero exit must retain both streams and the log reference")
	}
	exit = cases["capture-error"].Want.Exit
	if exit == nil || exit.Code != 7 || !exit.Stdout.Incomplete || !exit.Stdout.Truncated || exit.Stderr.Incomplete {
		t.Fatal("capture failure must preserve exit and independent stream status")
	}
	exit = cases["stdout"].Want.Exit
	if exit == nil || exit.Code != 0 || !bytes.Equal(exit.Stdout.Bytes, []byte{0, 0xfe}) || exit.LogRef != "" {
		t.Fatal("binary stdout must survive without a retained log")
	}
	locked := cases["locked"]
	if locked.Want.Exit == nil || locked.Want.Exit.Code != 0 || locked.VisualBlock == "" {
		t.Fatal("a locked desktop blocks only the visual check")
	}
}

func TestLostAcknowledgement(t *testing.T) {
	ex := phase0.Cases()["lost-ack"]
	if ex.Want.State != contract.Unknown || ex.Want.RunID != "" || ex.Want.Exit != nil {
		t.Fatal("lost acknowledgement cannot imply a known run or exit")
	}
	// A later lookup can establish an exit for the original submission.
	recovered := ex.Want
	recovered.State, recovered.Reason = contract.Exited, ""
	recovered.RunID, recovered.Exit = "original-run", &contract.Exit{Code: 7}
	if err := recovered.Validate(ex.Request); err != nil {
		t.Fatal(err)
	}
}

func TestRejectContradictions(t *testing.T) {
	for _, tc := range []struct {
		name, example string
		change        func(*contract.Result)
	}{
		{"wrong device", "stdout", func(r *contract.Result) { r.DeviceID = "other" }},
		{"wrong workspace", "stdout", func(r *contract.Result) { r.WorkspaceID = "other" }},
		{"wrong request", "lost-ack", func(r *contract.Result) { r.RequestID = "other" }},
		{"stale input", "stdout", func(r *contract.Result) { r.VerifiedInputID = "edit-1" }},
		{"missing verification", "exit-7", func(r *contract.Result) { r.VerifiedInputID = "" }},
		{"partial receipt", "interrupted", func(r *contract.Result) { r.VerifiedInputID = "edit-2" }},
		{"partial launch", "interrupted", func(r *contract.Result) { r.RunID = "unexpected" }},
		{"false success", "lost-ack", func(r *contract.Result) { r.Exit = &contract.Exit{} }},
		{"missing reason", "launch", func(r *contract.Result) { r.Reason = "" }},
		{"missing run", "stdout", func(r *contract.Result) { r.RunID = "" }},
		{"missing exit", "stdout", func(r *contract.Result) { r.Exit = nil }},
		{"invalid duration", "stdout", func(r *contract.Result) { r.Exit.Elapsed = -1 }},
		{"unknown state", "offline", func(r *contract.Result) { r.State = "ok" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ex := phase0.Cases()[tc.example]
			tc.change(&ex.Want)
			if ex.Want.Validate(ex.Request) == nil {
				t.Fatal("accepted contradictory evidence")
			}
		})
	}
}
