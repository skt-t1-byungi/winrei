package service

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Mode selects one of the two interactive helpers. The launcher cannot
// name a program, an argument, an account or a path.
type Mode byte

const (
	WorkerMode Mode = 'w'
	PanelMode  Mode = 'p'
)

func (m Mode) flag() string {
	switch m {
	case WorkerMode:
		return "--worker"
	case PanelMode:
		return "--service-panel"
	}
	return ""
}

const (
	launchName    = pipePrefix + "Launch"
	bootstrapSize = len(pipePrefix) + 26 // rand.Text
	launchLimit   = 10 * time.Second
	launchReady   = 1
	launchID      = 4 + 8 // process ID, creation time
)

// Endpoint is the service's only fixed local name. Knowing it grants
// nothing: the client must be a live, non-elevated, interactive process of
// the approved account running the installed image, and a launcher checks
// the server against PinService. A local process holding the name first can
// only prevent a launch. Another process of the same account can still
// inject code into the installed image. Windows offers no boundary there.
type Endpoint struct {
	name             string
	service, account *windows.SID
	digest           [sha256.Size]byte
	session          uint32 // zero in production
	image            func() (path string, release func(), err error)
}

// NewEndpoint runs in the service after ExposeService. digest is the
// installed image recorded by the privileged installer.
func NewEndpoint(account *windows.SID, digest [sha256.Size]byte) (*Endpoint, error) {
	sid, err := serviceIdentity()
	if err != nil {
		return nil, ErrHelper
	}
	return newEndpoint(launchName, sid, account, digest, 0, func() (string, func(), error) { return pinImage(digest) })
}

func newEndpoint(name string, service, account *windows.SID, digest [sha256.Size]byte, session uint32, image func() (string, func(), error)) (*Endpoint, error) {
	if image == nil || !specificAccount(account) || digest == [sha256.Size]byte{} {
		return nil, ErrHelper
	}
	owner, err := account.Copy()
	if err != nil {
		return nil, ErrHelper
	}
	return &Endpoint{name, service, owner, digest, session, image}, nil
}

// Check proves at startup that the service can create the launch pipe.
// Next would otherwise retry a permanent failure without a trace.
func (e *Endpoint) Check() error {
	h, err := createPipe(e.name, e.service, e.account, e.session)
	if err != nil {
		return err
	}
	return windows.CloseHandle(h)
}

// Launched is one suspended helper that the service has verified. Its
// private channel is not authenticated until the helper connects to Pipe.
type Launched struct {
	Mode    Mode
	Session uint32
	Peer    PinnedPeer
	Pipe    *HelperPipe
}

func (l *Launched) Close() error {
	l.Pipe.Close()
	return l.Peer.Close()
}

// Next serves one launch. The caller decides whether to continue after an
// error, which never affects an earlier helper.
func (e *Endpoint) Next(ctx context.Context) (*Launched, error) {
	h, err := createPipe(e.name, e.service, e.account, e.session)
	if err != nil {
		return nil, err
	}
	if connect(ctx, h) != nil {
		windows.CloseHandle(h)
		return nil, ErrHelper
	}
	ctx, cancel := context.WithTimeout(ctx, launchLimit)
	defer cancel()
	client := func() (uint32, error) {
		var pid uint32
		err := windows.GetNamedPipeClientProcessId(h, &pid)
		return pid, err
	}
	// Hold the verified file, so the path cannot name another image while
	// both processes are compared with it.
	path, release, err := e.image()
	if err != nil {
		windows.CloseHandle(h)
		return nil, ErrHelper
	}
	defer release()
	var session uint32
	launcher, err := pinID(client, func(p Peer, id uint32) bool {
		session = peerSession(p)
		return session != 0 && matchesProcess(p, id, session, e.account) && runs(p, path)
	})
	if err != nil {
		windows.CloseHandle(h)
		return nil, ErrHelper
	}
	defer launcher.Close()
	conn, err := observePipe(ctx, h, launcher, func(context.Context) bool { return true })
	if err != nil {
		return nil, ErrHelper
	}
	defer conn.Close()
	return e.serve(conn, launcher, session, path)
}

func (e *Endpoint) serve(conn io.ReadWriter, launcher Peer, session uint32, path string) (*Launched, error) {
	var mode [1]byte
	if _, err := io.ReadFull(conn, mode[:]); err != nil || Mode(mode[0]).flag() == "" {
		return nil, ErrHelper
	}
	// Commands started by a Mac run inside a job object, so none of them can
	// open the window with the code directly. This is not a boundary against
	// code of the same account: it can ask Explorer to open the program, for
	// example. A code still takes an action in the window.
	if Mode(mode[0]) == PanelMode && !outsideJob(launcher) {
		return nil, ErrHelper
	}
	pipe, err := listen(e.service, e.account, e.session)
	if err != nil {
		return nil, ErrHelper
	}
	out := &Launched{Mode: Mode(mode[0]), Session: session, Pipe: pipe}
	offer := append(append(mode[:0:0], e.digest[:]...), pipe.Name()...)
	if len(pipe.Name()) != bootstrapSize || writeAll(conn, offer) != nil {
		pipe.Close()
		return nil, ErrHelper
	}
	var raw [launchID]byte
	if _, err := io.ReadFull(conn, raw[:]); err != nil {
		pipe.Close()
		return nil, ErrHelper
	}
	// This is the only place where a received process ID is resolved. It is
	// valid for one pending launch on this pinned pipe. The live launcher
	// holds the original CreateProcess handle until the reply below, so the
	// ID cannot be reused, and the creation time must match as well. The
	// launcher is the approved account and gains nothing by naming another
	// of its own processes. That process must still present this private
	// channel as the pinned client.
	id := func() (uint32, error) {
		if !LivePeer(launcher) {
			return 0, ErrHelper
		}
		return binary.BigEndian.Uint32(raw[:4]), nil
	}
	out.Peer, err = pinID(id, func(p Peer, id uint32) bool {
		return id != windows.GetCurrentProcessId() && created(p) == binary.BigEndian.Uint64(raw[4:]) && matchesProcess(p, id, session, e.account) && runs(p, path)
	})
	if err != nil {
		pipe.Close()
		return nil, ErrHelper
	}
	if writeAll(conn, []byte{launchReady}) != nil {
		out.Close()
		return nil, ErrHelper
	}
	return out, nil
}

// runs compares the image the process was created from. The caller must
// hold that file open without write or delete sharing.
func runs(p Peer, path string) (same bool) {
	p.WithHandle(func(h uintptr) { same = sameImage(windows.Handle(h), path) })
	return same
}

var isProcessInJob = windows.NewLazySystemDLL("kernel32.dll").NewProc("IsProcessInJob")

// outsideJob fails closed. Windows may put a double-clicked program in a job
// of its own, which the program can leave. See StartOutsideJob.
func outsideJob(p Peer) (free bool) {
	p.WithHandle(func(h uintptr) { free = !inJob(windows.Handle(h)) })
	return free
}

func inJob(process windows.Handle) bool {
	in := int32(1)
	ok, _, _ := isProcessInJob.Call(uintptr(process), 0, uintptr(unsafe.Pointer(&in)))
	return ok == 0 || in != 0
}

// InJob tells a launcher in advance that the service would refuse it.
func InJob() bool { return inJob(windows.CurrentProcess()) }

func writeAll(w io.Writer, b []byte) error {
	if n, err := w.Write(b); err != nil || n != len(b) {
		return ErrHelper
	}
	return nil
}

// creation is unique together with a process ID. Zero means unknown.
func creation(process windows.Handle) uint64 {
	var born, exit, kernel, user windows.Filetime
	if windows.GetProcessTimes(process, &born, &exit, &kernel, &user) != nil {
		return 0
	}
	return uint64(born.HighDateTime)<<32 | uint64(born.LowDateTime)
}

func created(p Peer) (born uint64) {
	p.WithHandle(func(h uintptr) { born = creation(windows.Handle(h)) })
	return born
}

func peerSession(p Peer) uint32 {
	var session, n uint32
	p.WithHandle(func(h uintptr) {
		var token windows.Token
		if windows.OpenProcessToken(windows.Handle(h), windows.TOKEN_QUERY, &token) != nil {
			return
		}
		defer token.Close()
		if windows.GetTokenInformation(token, windows.TokenSessionId, (*byte)(unsafe.Pointer(&session)), 4, &n) != nil || n != 4 {
			session = 0
		}
	})
	if session == ^uint32(0) {
		return 0
	}
	return session
}

// EarlyWindow is how long the launcher reports early helper failures.
const EarlyWindow = 5 * time.Second

// LaunchHelpers pins one service for both launches. Windows may run the
// sign-in entry on a locked desktop long before the first unlock. Start
// the worker immediately. Only automatic sign-in supplies a desktop check.
// args go to the panel. Without an error, a missing panel can start later.
func LaunchHelpers(ready func() error, args ...string) (worker, panel *Worker, err error) {
	broker, err := PinService()
	if err != nil {
		return nil, nil, At(StepConnect, err)
	}
	defer broker.Close()
	return launchHelpers(broker, ready, func(mode Mode) (*Worker, error) {
		if mode == WorkerMode {
			return launch(context.Background(), broker, mode)
		}
		return launch(context.Background(), broker, mode, args...)
	})
}

func launchHelpers(broker Peer, ready func() error, start func(Mode) (*Worker, error)) (worker, panel *Worker, err error) {
	if worker, err = start(WorkerMode); err != nil {
		return nil, nil, err
	}
	for ready != nil {
		// Wait outside the panel pipe and launch deadlines. A worker
		// draining a command may outlive the service that started it.
		available := ready() == nil
		if !LivePeer(broker) {
			return nil, nil, nil
		}
		if !LivePeer(worker.Peer) {
			return worker, nil, nil
		}
		if available {
			break
		}
		time.Sleep(time.Second)
	}
	if panel, err = start(PanelMode); err != nil {
		return nil, nil, err
	}
	return worker, panel, nil
}

// launch starts the installed helper suspended in the approved account's
// interactive session. It resumes the helper only after the
// service has verified that exact process. Any earlier failure removes
// just the new, still suspended process. Success does not mean ready. The
// service never sees args. They come from this program only.
func launch(ctx context.Context, broker Peer, mode Mode, args ...string) (*Worker, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, ErrHelper
	}
	var session uint32
	if windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &session) != nil || session == 0 {
		return nil, ErrHelper
	}
	sid, err := serviceIdentity()
	if err != nil {
		return nil, ErrHelper
	}
	if err = exposeToService(windows.CurrentProcess(), user.User.Sid, session); err != nil {
		return nil, At(StepConnect, err)
	}
	ctx, cancel := context.WithTimeout(ctx, launchLimit)
	defer cancel()
	conn, err := dialLaunch(ctx, launchName, broker, sid, 0)
	if err != nil {
		return nil, At(StepConnect, err)
	}
	defer conn.Close()
	w, err := request(conn, mode, func(digest [sha256.Size]byte, bootstrap string, admit func(windows.Handle) error) (*Worker, error) {
		return launchHelper(ctx, user.User.Sid, session, digest, bootstrap, broker, append([]string{mode.flag()}, args...), func(process windows.Handle) error {
			if err := exposeToService(process, user.User.Sid, session); err != nil {
				return err
			}
			return admit(process)
		})
	})
	return w, At(StepStart, err)
}

// Next recreates the single launch listener after each request. The panel
// may arrive while the worker still owns the slot, or before the next pipe
// exists. Wait only for those two open errors within the launch deadline.
// Every attempt checks the same pinned service. Never replay a request.
func dialLaunch(ctx context.Context, name string, broker Peer, sid *windows.SID, session uint32) (io.ReadWriteCloser, error) {
	for {
		conn, err := dialNamed(ctx, name, broker, sid, session)
		if !errors.Is(err, windows.ERROR_PIPE_BUSY) && !errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
			return conn, err
		}
		select {
		case <-ctx.Done():
		case <-time.After(50 * time.Millisecond):
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, errors.Join(ctxErr, err)
		}
	}
}

type starter func(digest [sha256.Size]byte, bootstrap string, admit func(windows.Handle) error) (*Worker, error)

func request(conn io.ReadWriter, mode Mode, start starter) (*Worker, error) {
	if mode.flag() == "" || writeAll(conn, []byte{byte(mode)}) != nil {
		return nil, ErrHelper
	}
	var offer [sha256.Size + bootstrapSize]byte
	if _, err := io.ReadFull(conn, offer[:]); err != nil {
		return nil, ErrHelper
	}
	bootstrap := string(offer[sha256.Size:])
	if !validPipeName(bootstrap) {
		return nil, ErrHelper
	}
	// Runs while the child is suspended and its original handle is held.
	return start([sha256.Size]byte(offer[:sha256.Size]), bootstrap, func(process windows.Handle) error {
		id, err := windows.GetProcessId(process)
		born := creation(process)
		if err != nil || born == 0 || writeAll(conn, binary.BigEndian.AppendUint64(binary.BigEndian.AppendUint32(nil, id), born)) != nil {
			return ErrHelper
		}
		var reply [1]byte
		if _, err := io.ReadFull(conn, reply[:]); err != nil || reply[0] != launchReady {
			return ErrHelper
		}
		return nil
	})
}
