package service

import (
	"context"
	"errors"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

// ErrStart means Windows could not bring the service to the wanted state.
var ErrStart = errors.New("service did not start")

// Present reports whether any service uses the name, whoever owns it.
func Present() (bool, error) {
	h, err := open(windows.SERVICE_QUERY_STATUS)
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, h.Close()
}

func open(rights uint32) (*scmService, error) {
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return nil, err
	}
	defer windows.CloseServiceHandle(m)
	h, err := windows.OpenService(m, windows.StringToUTF16Ptr(Name), rights)
	if err != nil {
		return nil, err
	}
	return &scmService{Service: &mgr.Service{Name: Name, Handle: h}}, nil
}

// Controls are the steps after StageDisabled. Every step first requires the
// exact registration that staging made for this image, so a service that
// someone else created or edited is never started or removed.
type Controls struct{ Image Installation }

const changeRights = windows.SERVICE_QUERY_STATUS | windows.SERVICE_QUERY_CONFIG | windows.SERVICE_CHANGE_CONFIG |
	windows.SERVICE_START | windows.SERVICE_STOP | windows.READ_CONTROL | windows.DELETE

// Provision allows manual start and lets the service create its own ledger.
// The service exits when that is done.
func (c Controls) Provision(ctx context.Context) error {
	h, err := open(changeRights)
	if err != nil {
		return err
	}
	defer h.Close()
	if err = h.check(registered(c.Image, windows.SERVICE_DISABLED, windows.SERVICE_SID_TYPE_RESTRICTED)); err != nil {
		return errors.Join(ErrPreserved, err)
	}
	const same = windows.SERVICE_NO_CHANGE
	if err = windows.ChangeServiceConfig(h.Handle, same, windows.SERVICE_DEMAND_START, same, nil, nil, nil, nil, nil, nil, nil); err != nil {
		return err
	}
	if err = h.check(c.manual()); err != nil {
		return errors.Join(ErrPreserved, err)
	}
	if err = h.Start(ProvisionCommand); err != nil {
		return errors.Join(ErrStart, err)
	}
	return await(ctx, h.Query, svc.Stopped)
}

func (c Controls) manual() mgr.Config {
	return registered(c.Image, windows.SERVICE_DEMAND_START, windows.SERVICE_SID_TYPE_RESTRICTED)
}

// Older installations are manual. Only the approved setup can switch a
// fully provisioned service to automatic start. Keep the same SCM handle
// and verify the complete registration on both sides of the change.
func (c Controls) Automatic() error {
	h, err := open(changeRights)
	if err != nil {
		return err
	}
	defer h.Close()
	want, err := c.expected(h)
	if err != nil {
		return err
	}
	if err = h.match(want, false); err != nil {
		return errors.Join(ErrPreserved, err)
	}
	if want.StartType == windows.SERVICE_AUTO_START {
		return nil
	}
	want.StartType = windows.SERVICE_AUTO_START
	const same = windows.SERVICE_NO_CHANGE
	if err := windows.ChangeServiceConfig(h.Handle, same, want.StartType, same, nil, nil, nil, nil, nil, nil, nil); err != nil {
		return err
	}
	if err := h.match(want, false); err != nil {
		return errors.Join(ErrPreserved, err)
	}
	return nil
}

func (c Controls) expected(h *scmService) (mgr.Config, error) {
	cfg, err := c.owned(h)
	if err != nil {
		return mgr.Config{}, err
	}
	want := c.manual()
	if cfg.StartType == windows.SERVICE_AUTO_START {
		want.StartType = cfg.StartType
	}
	return want, nil
}

// owned returns the current configuration if the service still runs this image
// as its own account. The start type and the SID type may differ.
func (c Controls) owned(h *scmService) (mgr.Config, error) {
	cfg, err := h.Config()
	want := c.manual()
	if err != nil || cfg.BinaryPathName != want.BinaryPathName || cfg.ServiceStartName != want.ServiceStartName {
		return mgr.Config{}, errors.Join(ErrPreserved, err)
	}
	return cfg, nil
}

func (c Controls) Start(ctx context.Context) error {
	h, err := open(changeRights)
	if err != nil {
		return err
	}
	defer h.Close()
	want, err := c.expected(h)
	if err != nil {
		return err
	}
	if err = h.check(want); err != nil {
		return errors.Join(ErrPreserved, err)
	}
	if err = h.Service.Start(); err != nil {
		return errors.Join(ErrStart, err)
	}
	return await(ctx, h.Query, svc.Running)
}

// Running reports whether the exact registration has a running service.
func (c Controls) Running() (bool, error) {
	h, err := open(windows.SERVICE_QUERY_STATUS | windows.SERVICE_QUERY_CONFIG)
	if err != nil {
		return false, err
	}
	defer h.Close()
	if _, err = c.owned(h); err != nil {
		return false, err
	}
	s, err := h.Query()
	return err == nil && s.State == svc.Running, err
}

// WaitForStartup observes SCM only. The normal launcher still has to pin
// the service and get admission for each helper. Never request elevation.
func WaitForStartup(ctx context.Context) error {
	h, err := open(windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return err
	}
	defer h.Close()
	return waitRunning(ctx, h.Query)
}

func waitRunning(ctx context.Context, query func() (svc.Status, error)) error {
	for {
		s, err := query()
		if err != nil {
			return err
		}
		switch s.State {
		case svc.Running:
			return nil
		case svc.StartPending, svc.Stopped:
			// At sign-in SCM may not have attempted the first start
			// since boot. Keep the original deadline in that case.
			beforeBootStart := s.State == svc.Stopped && s.Win32ExitCode == uint32(windows.ERROR_SERVICE_NEVER_STARTED)
			if s.Win32ExitCode != 0 && !beforeBootStart {
				return errors.Join(ErrStart, exitError(s))
			}
		default:
			return ErrStart
		}
		select {
		case <-ctx.Done():
			return errors.Join(ErrStart, ctx.Err())
		case <-time.After(250 * time.Millisecond):
		}
	}
}

// Stop ends the service and keeps its registration, which must be the exact
// one that Start accepts. Otherwise the service stays as it is, because
// nothing here could start it again. A stopped service is success.
func (c Controls) Stop(ctx context.Context) error {
	h, err := open(changeRights)
	if err != nil {
		return err
	}
	defer h.Close()
	want, err := c.expected(h)
	if err != nil {
		return err
	}
	return stopExact(ctx, h, want)
}

type exactService interface {
	match(want mgr.Config, stopped bool) error
	Query() (svc.Status, error)
	Control(svc.Cmd) (svc.Status, error)
}

func stopExact(ctx context.Context, h exactService, want mgr.Config) error {
	if err := h.match(want, false); err != nil {
		return errors.Join(ErrPreserved, err)
	}
	if err := halt(ctx, h); err != nil {
		return err
	}
	if err := h.match(want, true); err != nil {
		return errors.Join(ErrPreserved, err)
	}
	return nil
}

// halt accepts a service that ends with an error, as long as it ends.
func halt(ctx context.Context, h exactService) error {
	s, err := h.Query()
	if err != nil {
		return err
	}
	if s.State == svc.Stopped {
		return released(ctx, h.Query, s)
	}
	if _, err = h.Control(svc.Stop); err != nil && !errors.Is(err, windows.ERROR_SERVICE_NOT_ACTIVE) {
		return err
	}
	// An unsuccessful exit is still a stop. A live PID or a timeout is not.
	return await(ctx, func() (svc.Status, error) {
		s, err := h.Query()
		s.Win32ExitCode = 0
		return s, err
	}, svc.Stopped)
}

// Windows can briefly report Stopped with the outgoing process ID.
// Never act on that number or accept a service that restarted meanwhile.
func released(ctx context.Context, query func() (svc.Status, error), s svc.Status) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	for s.ProcessId != 0 {
		select {
		case <-ctx.Done():
			return errors.Join(ErrStart, ctx.Err())
		case <-time.After(50 * time.Millisecond):
		}
		var err error
		s, err = query()
		if err != nil || s.State != svc.Stopped {
			return errors.Join(ErrStart, err)
		}
	}
	return nil
}

// Remove stops and deletes the service. An absent service is success.
func (c Controls) Remove(ctx context.Context) error {
	h, err := open(changeRights)
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return nil
	}
	if err != nil {
		return err
	}
	defer h.Close()
	cfg, err := c.owned(h)
	if err != nil {
		return err
	}
	if err = halt(ctx, h); err != nil {
		return err
	}
	start, sid := cfg.StartType, cfg.SidType
	if start != windows.SERVICE_DISABLED && start != windows.SERVICE_DEMAND_START && start != windows.SERVICE_AUTO_START || sid != windows.SERVICE_SID_TYPE_NONE && sid != windows.SERVICE_SID_TYPE_RESTRICTED {
		return ErrPreserved
	}
	if err = h.check(registered(c.Image, start, sid)); err != nil {
		return errors.Join(ErrPreserved, err)
	}
	return h.Delete()
}

// await polls because the service manager has no context-aware wait. A
// service that stops when it should run, or reports an error, has failed.
func await(ctx context.Context, query func() (svc.Status, error), want svc.State) error {
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		s, err := query()
		if err != nil {
			return err
		}
		if s.State == svc.Stopped && (want != svc.Stopped || s.Win32ExitCode != 0) {
			return errors.Join(ErrStart, exitError(s))
		}
		if s.State == want {
			if want == svc.Stopped {
				return released(ctx, query, s)
			}
			return nil
		}
		select {
		case <-ctx.Done():
			return errors.Join(ErrStart, ctx.Err())
		case <-tick.C:
		}
	}
}
