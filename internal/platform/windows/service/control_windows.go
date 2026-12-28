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
	if err = h.check(c.manual()); err != nil {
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

// Stop ends the service and keeps its registration, which must be the exact
// one that Start accepts. Otherwise the service stays as it is, because
// nothing here could start it again. A stopped service is success.
func (c Controls) Stop(ctx context.Context) error {
	h, err := open(changeRights)
	if err != nil {
		return err
	}
	defer h.Close()
	return stopExact(ctx, h, c.manual())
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
	if s, err := h.Query(); err != nil || s.State != svc.Stopped {
		return errors.Join(ErrStart, err)
	}
	if err := h.match(want, true); err != nil {
		return errors.Join(ErrPreserved, err)
	}
	return nil
}

// halt accepts a service that ends with an error, as long as it ends.
func halt(ctx context.Context, h exactService) error {
	s, err := h.Query()
	if err != nil || s.State == svc.Stopped {
		return err
	}
	if _, err = h.Control(svc.Stop); err != nil && !errors.Is(err, windows.ERROR_SERVICE_NOT_ACTIVE) {
		return err
	}
	if err = await(ctx, h.Query, svc.Stopped); err != nil && !errors.Is(err, ErrStart) {
		return err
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
	if start != windows.SERVICE_DISABLED && start != windows.SERVICE_DEMAND_START || sid != windows.SERVICE_SID_TYPE_NONE && sid != windows.SERVICE_SID_TYPE_RESTRICTED {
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
			return nil
		}
		select {
		case <-ctx.Done():
			return errors.Join(ErrStart, ctx.Err())
		case <-tick.C:
		}
	}
}
