package host

import (
	"context"
	"io"
	"os"
	"path/filepath"

	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/prereq"
	"golang.org/x/sys/windows"
)

// Authority is the worker's narrow view of the service ledger. Implementations
// must serialize admission with pause and revocation, run op locally at most
// once, and fail closed on IPC loss. Never copy a ledger into the workspace.
type Authority interface {
	Access(access.Principal) (bool, string, error)
	Admit(access.Principal, func() error) error
	AdmitGeneration(access.Principal, string, func() error) error
	RevokeEnrollment(access.Principal) error
	SetLabel(access.Principal, string) error
}

func (h *Host) grants() Authority {
	if h.authority != nil {
		return h.authority
	}
	return h.Policy // local harness only
}

// Dispatch takes one authenticated connection. The two streams carry only
// the agreed subsystems. Closing either must interrupt both pending reads.
type Dispatch func(context.Context, access.Principal, io.ReadWriteCloser, io.ReadWriteCloser) error

// OpenWorker is called inside the previously selected account's worker, not
// the service. The trusted launcher supplies the SID, private workspace and
// fresh authenticated pipe triplets. Keep one worker per workspace store.
func OpenWorker(dir string, account *windows.SID, b Budget) (func(context.Context, WorkerPipes) error, error) {
	gate, err := openWorker(dir, account, b)
	if err != nil {
		return nil, err
	}
	return gate.runPipes, nil
}

func openWorker(dir string, account *windows.SID, b Budget) (*Gateway, error) {
	if account == nil || !account.IsValid() || !filepath.IsAbs(dir) || filepath.Clean(dir) != dir || !prereq.SignedIn(account) {
		return nil, access.ErrDenied
	}
	fi, err := os.Lstat(dir)
	if err != nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		return nil, access.ErrDenied
	}
	worker, err := NewGateway(&Host{Policy: access.Policy{Dir: dir}}, b)
	if err != nil {
		return nil, err
	}
	return worker, nil
}
