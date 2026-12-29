package main

import (
	"context"
	"net/netip"

	"github.com/skt-t1-byungi/winrei/internal/host"
	"github.com/skt-t1-byungi/winrei/internal/host/setup"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/discovery"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"golang.org/x/sys/windows/svc"
)

// serve is the only entry point of the installed service. Everything it
// needs was approved and stored by setup.
func serve() error {
	return svc.Run(service.Name, service.Handler{
		Provision: func() error {
			m, err := setup.LoadMachine()
			if err != nil {
				return err
			}
			if err = setup.InitializeMachineLedger(m.Digest); err != nil {
				return err
			}
			// Setup approved this network moments ago. The service must be
			// able to see it too.
			return service.At(service.StepNetwork, m.Network.Settle())
		},
		Run: func(ctx context.Context, bridge *service.Bridge, ready func()) error {
			m, err := setup.LoadMachine()
			if err != nil {
				return err
			}
			dir, err := setup.MachineLedgerDir()
			if err != nil {
				return err
			}
			return host.Run(ctx, bridge, ready, dir, host.Selection{Account: m.SID, Digest: m.Digest, Name: m.Name, Open: opener(m.Selection)})
		},
	})
}

// opener looks up the approved network on every attempt, because its
// address can change. Both listeners close when that exact link goes away.
func opener(s setup.Selection) func(context.Context) (host.Route, error) {
	return func(ctx context.Context) (host.Route, error) {
		route, err := s.Network.Find()
		if err != nil {
			return host.Route{}, err
		}
		ends, err := discovery.ListenV1(ctx, route.Link, route.Allowed, func(_ discovery.Link, ip netip.Addr) bool { return route.Near(ip) })
		if err != nil {
			return host.Route{}, err
		}
		return host.Route{
			Enrollment: ends.Enrollment, SSH: ends.SSH, Address: route.Link.Address.String(),
			Announce: func(ctx context.Context, allowed func() bool) error {
				return discovery.AnnounceV1(ctx, route.Link, func(l discovery.Link) bool { return allowed() && route.Allowed(l) }, s.Name, "winrei-host")
			},
			Public: route.Network().Public(),
		}, nil
	}
}
