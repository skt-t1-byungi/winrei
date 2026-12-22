package main

import (
	"context"
	"errors"
	"github.com/skt-t1-byungi/winrei/internal/host"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/hostui"
	"github.com/skt-t1-byungi/winrei/internal/host/locale"
	"github.com/skt-t1-byungi/winrei/internal/host/prereq"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/desktop"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"sync"
)

// Internal launch modes require an inherited, live broker handle. They never
// load the interactive preview configuration or fall back to preview grants.
func runHelper(args []string) error {
	if len(args) != 3 || (args[0] != "--worker" && args[0] != "--service-panel") {
		return service.ErrHelper
	}
	broker, err := service.InheritedBroker(args[2])
	if err != nil {
		return service.At(service.StepBroker, err)
	}
	defer broker.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if args[0] == "--worker" {
		return host.RunResident(ctx, args[1], broker)
	}
	panel, err := host.OpenPanel(ctx, args[1], broker)
	if err != nil {
		return err
	}
	defer panel.Close()
	err = hostui.Run(&serviceControls{Panel: panel, report: prereq.Inspect()}, "WinRei Host service", "WinRei Host")
	if errors.Is(err, hostui.ErrLost) {
		return service.At(service.StepChannel, err)
	}
	return service.At(service.StepWindow, err)
}

type serviceControls struct {
	*host.Panel
	report   prereq.Report
	mu       sync.Mutex
	language string
}

var _ hostui.Backend = (*serviceControls)(nil)

func (c *serviceControls) Install() error { return access.ErrDenied }
func (c *serviceControls) SetLanguage(tag string) error {
	if !locale.Valid(tag) {
		return access.ErrDenied
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.language = tag
	return nil
}
func (c *serviceControls) Revoke(m hostui.Mac) error {
	if m.ID == "" || m.ID != m.Enrollment.Mac {
		return access.ErrDenied
	}
	return c.Panel.Revoke(m.Enrollment)
}
func (c *serviceControls) Rename(m hostui.Mac, name string) error {
	if m.ID == "" || m.ID != m.Enrollment.Mac {
		return access.ErrDenied
	}
	return c.Panel.Rename(m.Enrollment, name)
}
func (c *serviceControls) Snapshot() (hostui.State, error) {
	state, pair, route, err := c.Panel.Snapshot()
	if err != nil {
		return hostui.State{}, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	r := c.report
	status := desktop.Status()
	return withGrants(hostui.State{Installed: true, Administrator: r.Identity == "administrator", Language: c.language, Pair: pair, Route: route.State, Address: route.Address, Arch: r.Arch, SSH: r.SSH, SFTP: r.SFTP, PowerShell: r.PowerShell, Git: r.Git, SSHService: r.SSHService, RDPKnown: r.RDPKnown, RDPEnabled: r.RDPEnabled, DesktopState: status, Desktop: status == "available"}, state), nil
}
