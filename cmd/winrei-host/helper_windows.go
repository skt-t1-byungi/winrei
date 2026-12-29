package main

import (
	"context"
	"errors"
	"os"
	"slices"

	"github.com/skt-t1-byungi/winrei/internal/host"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/hostui"
	"github.com/skt-t1-byungi/winrei/internal/host/prereq"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
)

// Internal launch modes require an inherited, live broker handle. They never
// load the interactive preview configuration or fall back to preview grants.
func runHelper(args []string) error {
	// Only the launcher passes this one. The service neither sends nor sees it.
	hidden := len(args) == 4 && args[0] == "--service-panel" && args[1] == hostui.TrayOnly
	if hidden {
		args = slices.Delete(slices.Clone(args), 1, 2)
	}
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
	computer, _ := os.Hostname()
	err = hostui.Run(&serviceControls{panel, hostui.State{
		Installed: true, StartHidden: hidden, Name: computer, Administrator: administrator(prereq.Inspect()),
	}}, "WinRei Host service", "WinRei Host")
	if errors.Is(err, hostui.ErrLost) {
		return service.At(service.StepChannel, err)
	}
	return service.At(service.StepWindow, err)
}

type serviceControls struct {
	*host.Panel
	pc hostui.State // what stays the same while the window runs
}

var _ hostui.Backend = (*serviceControls)(nil)

func (c *serviceControls) Install() error { return access.ErrDenied }
func (c *serviceControls) Revoke(m hostui.Mac) error {
	if m.ID == "" || m.ID != m.Enrollment.Mac {
		return access.ErrDenied
	}
	return c.Panel.Revoke(m.Enrollment)
}
func (c *serviceControls) Dismiss(m hostui.Mac) error {
	if m.ID == "" || m.ID != m.Enrollment.Mac {
		return access.ErrDenied
	}
	return c.Panel.Dismiss(m.Enrollment)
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
	d := c.pc
	d.Pair, d.Route, d.Address, d.Announced, d.Public = pair, route.State, route.Address, route.Name, route.Public
	return withGrants(d, state), nil
}
