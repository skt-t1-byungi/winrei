package access

import (
	"context"
	"net"
	"runtime"

	"github.com/skt-t1-byungi/winrei/internal/transport/enroll"
)

// Exchange binds the shared enrollment adapter to this ledger's identity.
// The peer sees the opaque account selector, never the Windows account.
// Call after BindAccount, and again if the account changes.
func (l *ServiceLedger) Exchange(name string) (HostExchange, error) {
	state, err := l.Policy.Snapshot()
	if err != nil {
		return nil, err
	}
	if state.Account == "" || !validLabel(name) || l.HostKey == nil {
		return nil, ErrDenied
	}
	arch := map[string]string{"amd64": "x64", "arm64": "arm64"}[runtime.GOARCH]
	pc := enroll.PC{DeviceID: state.Device, Name: name, Arch: arch, User: state.Account, HostKey: l.HostKey.PublicKey().Marshal()}
	return func(ctx context.Context, c net.Conn, code string, begin func() error) (string, []byte, string, error) {
		mac, check, err := enroll.Host(ctx, c, code, pc, begin)
		return mac.Name, mac.ClientKey, check, err
	}, nil
}
