package host

import (
	"context"
	"encoding/binary"
	"encoding/json/v2"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/local"
	"github.com/skt-t1-byungi/winrei/internal/host/prereq"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"golang.org/x/sys/windows"
)

// Internal named-pipe messages only. A local prompt may contain a one-time
// secret. Do not forward, persist or include codec details in errors.
const maxNotice = 64 << 10

func sendLocal(w io.Writer, value any) error {
	b, err := json.Marshal(value)
	defer clear(b)
	if err != nil || len(b) == 0 || len(b) > maxNotice {
		return service.ErrHelper
	}
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], uint32(len(b)))
	for _, p := range [][]byte{header[:], b} {
		if n, err := w.Write(p); err != nil || n != len(p) {
			return service.ErrHelper
		}
	}
	return nil
}

func receiveLocal(r io.Reader, out any) error {
	var header [4]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return service.ErrHelper
	}
	n := binary.BigEndian.Uint32(header[:])
	if n == 0 || n > maxNotice {
		return service.ErrHelper
	}
	b := make([]byte, n)
	defer clear(b)
	if _, err := io.ReadFull(r, b); err != nil || json.Unmarshal(b, out, json.RejectUnknownMembers(true)) != nil {
		return service.ErrHelper
	}
	return nil
}

// AcceptWorker consumes the launch channel only after the trusted launcher
// has pinned the selected process. The caller owns both handles and must
// close the returned channel when the service stops.
func AcceptWorker(ctx context.Context, launch *service.HelperPipe, account *windows.SID, peer service.Peer, session uint32) (Attach, io.Closer, error) {
	if launch == nil {
		return nil, nil, service.ErrHelper
	}
	defer launch.Close()
	if account == nil || !account.IsValid() {
		return nil, nil, service.ErrHelper
	}
	bounded, cancel := context.WithCancel(ctx)
	timer := time.AfterFunc(10*time.Second, cancel)
	pipe, err := launch.AcceptAccount(bounded, peer, session, account)
	if err == nil {
		var ready residentReady
		if receiveLocal(pipe, &ready) != nil || !ready.Locked {
			err = service.ErrHelper
		}
	}
	if !timer.Stop() || bounded.Err() != nil || err != nil {
		cancel()
		if pipe != nil {
			pipe.Close()
		}
		return nil, nil, service.ErrHelper
	}
	pipe = &attachedGrant{pipe, cancel}
	attach, err := AttachWorker(account, peer, session, notifier(pipe))
	if err != nil {
		pipe.Close()
		return nil, nil, err
	}
	return attach, pipe, nil
}

// Serialize whole messages. Cancellation during a partial write poisons the
// stream. Never deliver the remainder to another worker or retry an attach.
func notifier(pipe io.ReadWriteCloser) func(context.Context, PipeNames) error {
	gate := make(chan struct{}, 1)
	return func(ctx context.Context, names PipeNames) error {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		select {
		case gate <- struct{}{}:
		case <-ctx.Done():
			return ctx.Err()
		}
		defer func() { <-gate }()
		if err := ctx.Err(); err != nil {
			return err
		}
		stop := context.AfterFunc(ctx, func() { pipe.Close() })
		err := sendLocal(pipe, names)
		if !stop() || err != nil {
			pipe.Close()
			return service.ErrHelper
		}
		return nil
	}
}

type residentReady struct{ Locked bool }

func workerBudget() Budget {
	return Budget{Connections: 8, Jobs: 4, Files: v1.MaxFiles, InputBytes: v1.MaxInputSize, Handshake: 10 * time.Second, Lifetime: 24 * time.Hour}
}

// openWorker is called inside the previously selected account's worker, not
// the service. The trusted launcher supplies the SID and private workspace.
// Keep one worker per workspace store.
func openWorker(dir string, account *windows.SID) (*Gateway, error) {
	if account == nil || !account.IsValid() || !filepath.IsAbs(dir) || filepath.Clean(dir) != dir || !prereq.SignedIn(account) {
		return nil, access.ErrDenied
	}
	fi, err := os.Lstat(dir)
	if err != nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		return nil, access.ErrDenied
	}
	return NewGateway(&Host{Policy: access.Policy{Dir: dir}}, workerBudget())
}

// RunResident accepts no path, account, command or address from argv. The
// launch pipe must match the trusted service handle and the service SID.
func RunResident(ctx context.Context, name string, broker service.Peer) error {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil || !prereq.SignedIn(user.User.Sid) {
		return service.At(service.StepSignIn, errors.Join(access.ErrDenied, err))
	}
	pipe, err := service.DialService(ctx, name, broker)
	if err != nil {
		return service.At(service.StepChannel, errors.Join(service.ErrHelper, err))
	}
	defer pipe.Close()
	root, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	if err != nil || !filepath.IsAbs(root) || len(filepath.VolumeName(root)) != 2 {
		return service.At(service.StepFolder, errors.Join(access.ErrDenied, err))
	}
	dir := filepath.Join(root, "WinReiWorker")
	if err = os.Mkdir(dir, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return service.At(service.StepFolder, errors.Join(access.ErrDenied, err))
	}
	gate, err := openWorker(dir, user.User.Sid)
	if err != nil {
		return service.At(service.StepFolder, err)
	}
	lock, err := local.Lock(filepath.Join(dir, "resident.lock"), false)
	if err != nil {
		return ErrBusy
	}
	defer lock.Close()
	if err = sendLocal(pipe, residentReady{Locked: true}); err != nil {
		return service.At(service.StepChannel, err)
	}
	err = resident(ctx, pipe, broker, gate)
	// The broker may disappear during a foreground command. Let already
	// admitted processes record their exits under the original lock.
	gate.host.registry().Range(func(_, value any) bool { <-value.(*Job).Done(); return true })
	return err
}

func resident(ctx context.Context, pipe io.ReadWriteCloser, broker service.Peer, gate *Gateway) error {
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	stop := context.AfterFunc(ctx, func() { pipe.Close() })
	defer func() { stop(); cancel(); pipe.Close(); wg.Wait() }()
	slots := make(chan struct{}, gate.budget.Connections)
	for {
		var names PipeNames
		if receiveLocal(pipe, &names) != nil {
			return service.ErrHelper
		}
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			return ctx.Err()
		}
		wg.Go(func() {
			defer func() { <-slots }()
			p, err := attachLocal(ctx, func(local context.Context) (WorkerPipes, error) {
				return ConnectService(local, names, broker)
			})
			if err == nil {
				gate.runPipes(ctx, p)
			}
		})
	}
}
