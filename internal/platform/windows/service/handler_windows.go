// Package service contains the Windows service lifecycle and session guard.
// Staging requires explicit installer invocation. A handler never installs
// the service or grants access to the Host.
package service

import (
	"context"
	"errors"
	"sync"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
)

// Handler runs a worker until the service stops. The worker calls ready only
// after successful initialization, stops accepting requests on cancellation,
// and returns after cleanup. The service owns no interactive windows.
type Handler struct {
	Run func(ctx context.Context, bridge *Bridge, ready func()) error
	// Provision replaces Run for one start with ProvisionCommand, which only
	// an administrator can request from the service manager.
	Provision func() error
	timeout   time.Duration
}

// ProvisionCommand is the service's only start argument.
const ProvisionCommand = "provision"

var _ svc.Handler = Handler{}

func (h Handler) Execute(args []string, commands <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	if h.Run == nil {
		return false, uint32(windows.ERROR_INVALID_PARAMETER)
	}
	if len(args) > 1 { // the first is the service name
		if len(args) != 2 || args[1] != ProvisionCommand || h.Provision == nil {
			return false, uint32(windows.ERROR_INVALID_PARAMETER)
		}
		status <- svc.Status{State: svc.StartPending, WaitHint: 15000, CheckPoint: 1}
		if err := h.Provision(); err != nil {
			return exitCode(err)
		}
		return false, 0
	}
	timeout := h.timeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	pending := svc.Status{State: svc.StartPending, WaitHint: uint32(timeout.Milliseconds()), CheckPoint: 1}
	status <- pending
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	bridge := new(Bridge)
	ready := make(chan struct{})
	done := make(chan error, 1)
	notify := sync.OnceFunc(func() { close(ready) })
	go func() { done <- h.Run(ctx, bridge, notify) }()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	current := pending
	var failure uint32
	for {
		select {
		case <-ready:
			ready = nil
			timer.Stop()
			current = svc.Status{State: svc.Running, Accepts: svc.AcceptSessionChange | svc.AcceptStop | svc.AcceptShutdown}
			status <- current
			continue
		case err := <-done:
			bridge.reset(true)
			return exitCode(err)
		case <-timer.C:
			failure = uint32(windows.ERROR_TIMEOUT)
		case event, ok := <-commands:
			if ok && event.Cmd != svc.Stop && event.Cmd != svc.Shutdown {
				switch event.Cmd {
				case svc.Interrogate:
					status <- current
				case svc.SessionChange:
					// EventData is borrowed by the native SCM callback. Never follow
					// it asynchronously. Invalidate even on unfamiliar WTS events and
					// require fresh proof before accepting another visual operation.
					bridge.reset(false)
				}
				continue
			}
		}
		bridge.reset(true)
		cancel()
		pending.State = svc.StopPending
		status <- pending
		timer.Reset(timeout)
		select {
		case err := <-done:
			if err != nil && !errors.Is(err, context.Canceled) {
				return exitCode(err)
			}
			return false, failure
		case <-timer.C:
			return false, uint32(windows.ERROR_TIMEOUT)
		}
	}
}
