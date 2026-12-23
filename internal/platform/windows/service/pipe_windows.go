package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	pipePrefix = "\\\\.\\pipe\\WinReiHost-"
	// FILE_GENERIC_WRITE would also grant FILE_CREATE_PIPE_INSTANCE.
	// READ_CONTROL lets the helper check who owns the pipe.
	helperRights = windows.FILE_READ_DATA | windows.FILE_WRITE_DATA | windows.FILE_READ_ATTRIBUTES | windows.READ_CONTROL | windows.SYNCHRONIZE
)

// HelperPipe accepts a single local helper on a fresh private endpoint.
// Pass Name through the trusted launch, never discover a peer by name.
type HelperPipe struct {
	name    string
	account *windows.SID
	mu      sync.Mutex
	handle  windows.Handle
}

func (p *HelperPipe) Name() string { return p.name }

// ListenHelper only runs as the dedicated virtual service account.
// The helper SID must be selected locally before the trusted launch.
func ListenHelper(account *windows.SID) (*HelperPipe, error) {
	service, err := serviceIdentity()
	if err != nil {
		return nil, ErrHelper
	}
	return listen(service, account, 0)
}

func listen(service, account *windows.SID, session uint32) (*HelperPipe, error) {
	if account == nil || !account.IsValid() {
		return nil, ErrHelper
	}
	peer, err := account.Copy()
	if err != nil {
		return nil, ErrHelper
	}
	p := &HelperPipe{name: pipePrefix + rand.Text(), account: peer}
	if p.handle, err = createPipe(p.name, service, peer, session); err != nil {
		return nil, err
	}
	return p, nil
}

func createPipe(name string, service, peer *windows.SID, session uint32) (windows.Handle, error) {
	self, err := pinProcess(windows.CurrentProcess())
	if err != nil {
		return 0, ErrHelper
	}
	defer self.Close()
	if !matchesProcess(self, 0, session, service) {
		return 0, ErrHelper
	}
	sd, err := windows.SecurityDescriptorFromString(fmt.Sprintf("O:%sD:P(A;;FA;;;%s)(A;;0x%x;;;%s)", service.String(), service.String(), helperRights, peer.String()))
	if err != nil {
		return 0, ErrHelper
	}
	sa := windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(sa))
	path, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, ErrHelper
	}
	h, err := windows.CreateNamedPipe(path, windows.PIPE_ACCESS_DUPLEX|windows.FILE_FLAG_OVERLAPPED|windows.FILE_FLAG_FIRST_PIPE_INSTANCE, windows.PIPE_REJECT_REMOTE_CLIENTS, 1, 64<<10, 64<<10, 0, &sa)
	if err != nil {
		return 0, errors.Join(ErrHelper, err)
	}
	return h, nil
}

func (p *HelperPipe) take() windows.Handle {
	p.mu.Lock()
	defer p.mu.Unlock()
	h := p.handle
	p.handle = 0
	return h
}

// Close abandons an unused listener. Cancel the context to interrupt Accept.
func (p *HelperPipe) Close() error {
	if h := p.take(); h != 0 {
		return windows.CloseHandle(h)
	}
	return nil
}

// AcceptAccount also verifies that launch metadata still selects the SID
// for which the service originally allocated the private endpoint.
func (p *HelperPipe) AcceptAccount(ctx context.Context, peer Peer, session uint32, sid *windows.SID) (io.ReadWriteCloser, error) {
	if p == nil || p.account == nil || sid == nil || !sid.IsValid() || !p.account.Equals(sid) {
		return nil, ErrHelper
	}
	return p.Accept(ctx, peer, session)
}

// Accept consumes the listener. Require the exact selected non-elevated
// helper process and user session before passing any bytes to the service.
// The caller must bind that process in Bridge for visual operations.
func (p *HelperPipe) Accept(ctx context.Context, helper Peer, session uint32) (io.ReadWriteCloser, error) {
	h := p.take()
	if h == 0 {
		return nil, ErrHelper
	}
	if session == 0 || session == ^uint32(0) || !matchesProcess(helper, 0, session, p.account) {
		windows.CloseHandle(h)
		return nil, ErrHelper
	}
	return observePipe(ctx, h, helper, func(ctx context.Context) bool {
		var pid uint32
		return connect(ctx, h) == nil && windows.GetNamedPipeClientProcessId(h, &pid) == nil &&
			pid != 0 && matchesProcess(helper, pid, session, p.account)
	})
}

func connect(ctx context.Context, h windows.Handle) error {
	event, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(event)
	op := &windows.Overlapped{HEvent: event}
	var pin runtime.Pinner
	pin.Pin(op)
	defer pin.Unpin()
	switch err = windows.ConnectNamedPipe(h, op); err {
	case nil, windows.ERROR_PIPE_CONNECTED:
		return ctx.Err()
	case windows.ERROR_IO_PENDING:
		done := make(chan struct{})
		stop := context.AfterFunc(ctx, func() { windows.CancelIoEx(h, op); close(done) })
		var n uint32
		err = windows.GetOverlappedResult(h, op, &n, true)
		if !stop() {
			<-done
		}
	}
	return err
}

// DialService requires an independently trusted service process handle.
// Merely knowing the launch address or a process ID cannot establish trust.
func DialService(ctx context.Context, name string, service Peer) (io.ReadWriteCloser, error) {
	sid, err := serviceIdentity()
	if err != nil {
		return nil, ErrHelper
	}
	return dial(ctx, name, service, sid, 0)
}

func validPipeName(name string) bool {
	id, ok := strings.CutPrefix(name, pipePrefix)
	return ok && len(id) >= 26 && len(id) <= 64 && strings.Trim(id, "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567") == ""
}

func dial(ctx context.Context, name string, service Peer, sid *windows.SID, session uint32) (io.ReadWriteCloser, error) {
	if !validPipeName(name) {
		return nil, ErrHelper
	}
	return dialNamed(ctx, name, service, sid, session)
}

func dialNamed(ctx context.Context, name string, service Peer, sid *windows.SID, session uint32) (io.ReadWriteCloser, error) {
	if ctx.Err() != nil || !matchesProcess(service, 0, session, sid) {
		return nil, ErrHelper
	}
	path, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, ErrHelper
	}
	h, err := windows.CreateFile(path, helperRights, 0, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OVERLAPPED|windows.SECURITY_SQOS_PRESENT|windows.SECURITY_IDENTIFICATION, 0)
	if err != nil {
		return nil, errors.Join(ErrHelper, err)
	}
	return observePipe(ctx, h, service, func(context.Context) bool {
		var pid uint32
		return windows.GetNamedPipeServerProcessId(h, &pid) == nil &&
			pid != 0 && matchesProcess(service, pid, session, sid) && ownedBy(h, sid)
	})
}

// The server process ID names whoever created the first instance, which is
// not proof of who serves this one. Only the service itself can create an
// object that its own SID owns.
func ownedBy(h windows.Handle, sid *windows.SID) bool {
	owner, err := ownerOf(h)
	return err == nil && owner != nil && owner.Equals(sid)
}

// ownerOf is a variable only for the test that dialNamed asks for the owner.
// An ordinary account can't create a pipe that somebody else owns.
var ownerOf = func(h windows.Handle) (*windows.SID, error) {
	sd, err := windows.GetSecurityInfo(h, windows.SE_KERNEL_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return nil, err
	}
	owner, _, err := sd.Owner()
	return owner, err
}

// Reuse the native process wait so cancellation and peer death also interrupt
// pending reads and writes. The pipe never owns or terminates the process.
func observePipe(ctx context.Context, h windows.Handle, peer Peer, verify func(context.Context) bool) (io.ReadWriteCloser, error) {
	event, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		windows.CloseHandle(h)
		return nil, ErrHelper
	}
	lifetime, cancel := context.WithCancel(ctx)
	go watchProcess(lifetime, cancel, peer, event)
	if !verify(lifetime) || lifetime.Err() != nil {
		cancel()
		windows.CloseHandle(h)
		return nil, ErrHelper
	}
	// One os.File can't read and write at the same time without a data race
	// on its offset. Give each direction its own handle.
	var out windows.Handle
	self := windows.CurrentProcess()
	if windows.DuplicateHandle(self, h, self, &out, 0, false, windows.DUPLICATE_SAME_ACCESS) != nil {
		cancel()
		windows.CloseHandle(h)
		return nil, ErrHelper
	}
	r, w := os.NewFile(uintptr(h), "WinRei helper"), os.NewFile(uintptr(out), "WinRei helper")
	closePipe := sync.OnceValue(func() error { return errors.Join(r.Close(), w.Close()) })
	context.AfterFunc(lifetime, func() { closePipe() })
	return &pipe{r, w, func() error { cancel(); return closePipe() }}, nil
}

type pipe struct {
	io.Reader
	io.Writer
	close func() error
}

func (p *pipe) Close() error { return p.close() }
