package service

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
)

// Step names the part of a start that failed, in the service, in a helper
// or in the launcher. It is the only detail that leaves the service or a
// helper, as an exit code. No names or paths.
type Step uint8

const (
	StepSelection Step = iota + 1
	StepReceipt
	StepLedger
	StepHostKey
	StepAccount
	StepIdentity
	StepPipe
	StepNetwork
	StepDiscovery
	StepConnect // from here on: the signed-in user's side
	StepStart
	StepBroker
	StepSignIn
	StepChannel
	StepFolder
	StepWindow
	stepEnd
)

// Steps of machine setup share the numbering, so that one number is enough
// for support. The service and its helpers never report them.
const (
	StepElevate Step = iota + 20
	StepResult
	StepPlan
	StepRoute
	StepInstalled
	StepPorts
	StepBlocked
	StepPolicy
	StepRules
	StepStartup
	StepUpdating
	StepAbsent
	StepRecords
	StepFiles
	StepDelete
	StepService
	StepChanged
	StepPreview
	StepOrdinary
	StepBusy
	setupEnd
)

var stepNames = [...]string{"", "stored selection", "receipt", "ledger", "key protection (DPAPI)", "account binding", "process access", "local pipe", "network lookup", "discovery withdrawal",
	"service connection", "helper start", "service handle", "sign-in", "private pipe", "worker folder", "window",
	StepElevate: "administrator approval", StepResult: "no result from setup", StepPlan: "account and setup file", StepRoute: "network in use", StepInstalled: "already installed",
	StepPorts: "ports 49731 and 49732", StepBlocked: "firewall blocks all incoming connections", StepPolicy: "policy ignores local firewall rules", StepRules: "firewall rules",
	StepStartup: "startup entry", StepUpdating: "another update in progress", StepAbsent: "not installed", StepRecords: "setup records", StepFiles: "program files", StepDelete: "deleting files",
	StepService: "service registration", StepChanged: "changed during setup", StepPreview: "per-user preview installed", StepOrdinary: "setup file opened as administrator", StepBusy: "command in progress"}

// StepError keeps the step and the Windows code of a failure, if known.
type StepError struct {
	Step Step
	Code uint16
	err  error
}

func (e *StepError) Unwrap() error { return e.err }
func (e *StepError) Error() string {
	name := "unknown"
	if int(e.Step) < len(stepNames) && e.Step != 0 {
		name = stepNames[e.Step]
	}
	return fmt.Sprintf("step %d (%s), Windows code %d", e.Step, name, e.Code)
}

// At marks where err happened. The innermost mark wins.
func At(step Step, err error) error {
	if _, known := errors.AsType[*StepError](err); known || err == nil {
		return err
	}
	e := &StepError{Step: step, err: err}
	if status, ok := errors.AsType[windows.NTStatus](err); ok {
		e.Code = uint16(status.Errno())
	} else if code, ok := errors.AsType[windows.Errno](err); ok {
		e.Code = uint16(code)
	}
	return e
}

// exitCode is service-specific only for a marked error.
func exitCode(err error) (specific bool, code uint32) {
	if e, ok := errors.AsType[*StepError](err); ok {
		return true, uint32(e.Step)<<16 | uint32(e.Code)
	}
	return false, uint32(windows.ERROR_EXCEPTION_IN_SERVICE)
}

// HelperBusy is the exit code of a worker that found another one running.
// A Go program that crashes exits with 2, and a marked step is far larger.
const HelperBusy = 75

// HelperExit is the exit code of a failed helper.
func HelperExit(err error) int {
	if marked, code := exitCode(err); marked {
		return int(code)
	}
	return 1
}

func exitError(s svc.Status) error {
	if s.Win32ExitCode == uint32(windows.ERROR_SERVICE_SPECIFIC_ERROR) {
		return &StepError{Step: Step(s.ServiceSpecificExitCode >> 16), Code: uint16(s.ServiceSpecificExitCode)}
	}
	return windows.Errno(s.Win32ExitCode)
}
