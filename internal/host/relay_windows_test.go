package host

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/rpc/jsonrpc"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/local"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"golang.org/x/sys/windows"
)

// Exercise loss of the local authority pipe while admission is held.
// No client-supplied identity may replace the one bound by the broker.
func TestDelegatedAdmission(t *testing.T) {
	h, who, _, _ := fixture(t, "stdout")
	a, b := net.Pipe()
	done := make(chan error, 1)
	go func() { done <- serveGrants(t.Context(), a, h.Policy, who) }()
	c := &delegated{ctx: t.Context(), who: who, client: jsonrpc.NewClient(b)}
	defer c.client.Close()
	forged := who
	forged.Generation = "another"
	if c.Admit(forged, func() error { t.Fatal("wrong generation"); return nil }) == nil {
		t.Fatal("accepted another identity")
	}
	paused, epoch, err := c.Access(who)
	if paused || err != nil {
		t.Fatal("unavailable", err)
	}
	if err = c.AdmitGeneration(who, epoch, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	if h.Policy.Pause(true) != nil || h.Policy.Pause(false) != nil {
		t.Fatal("cannot resume")
	}
	if c.AdmitGeneration(who, epoch, func() error { t.Fatal("revived interrupted transfer"); return nil }) == nil {
		t.Fatal("old epoch admitted")
	}
	if err = c.call("Enter", Admission{}, &struct{}{}); err != nil {
		t.Fatal(err)
	}
	c.client.Close()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("leaked admission")
	}
	if h.Policy.Pause(true) != nil {
		t.Fatal("grant lock not released")
	}
	if _, _, err = c.Access(who); !errors.Is(err, access.ErrDenied) {
		t.Fatal("broken local channel fell back to worker policy")
	}
}

// Test-only process isolation. Pass anonymous pipe handles to exactly one
// test worker. No installed account, SSH credential or ledger path is sent.
type pairEnd struct{ r, w *os.File }

func (p pairEnd) Read(b []byte) (int, error)  { return p.r.Read(b) }
func (p pairEnd) Write(b []byte) (int, error) { return p.w.Write(b) }
func (p pairEnd) Close() error                { return errors.Join(p.w.Close(), p.r.Close()) }

func TestWorkerPipesChild(t *testing.T) {
	if len(os.Args) != 11 || os.Args[3] != "--pipes" {
		return
	}
	handle := func(i int) *os.File {
		n, err := strconv.ParseUint(os.Args[i+1], 10, 64)
		if err != nil {
			t.Fatal("bad local handle")
		}
		windows.SetHandleInformation(windows.Handle(n), windows.HANDLE_FLAG_INHERIT, 0)
		return os.NewFile(uintptr(n), "test worker")
	}
	channels := WorkerPipes{pairEnd{handle(4), handle(5)}, pairEnd{handle(6), handle(7)}, pairEnd{handle(8), handle(9)}}
	dir := os.Args[4]
	g := testGate(t, &Host{Policy: access.Policy{Dir: dir}})
	if err := g.runPipes(t.Context(), channels); err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, windows.ERROR_BROKEN_PIPE) {
		t.Fatal("local session", err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "access.dat")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("worker materialized its own grant")
	}
}

func childPipes(t *testing.T, g *Gateway) Attach {
	var once sync.Once
	var local, worker [3]pairEnd
	for i := range local {
		a, b, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		c, d, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		local[i] = pairEnd{a, d}
		worker[i] = pairEnd{c, b}
	}
	closeWorker := sync.OnceFunc(func() {
		for _, p := range worker {
			p.Close()
		}
	})
	t.Cleanup(closeWorker)
	done := make(chan error, 1)
	var output bytes.Buffer
	t.Cleanup(func() {
		for _, p := range local {
			p.Close()
		}
		select {
		case e := <-done:
			if e != nil {
				t.Error(e, output.String())
			}
		case <-time.After(5 * time.Second):
			t.Error("worker did not drain")
		}
	})
	return func(ctx context.Context) (WorkerPipes, error) {
		var opened bool
		var err error
		once.Do(func() {
			defer closeWorker()
			cmd := exec.Command(os.Args[0], "-test.run=^TestWorkerPipesChild$", "--", "--pipes", g.host.Policy.Dir)
			cmd.Stdout, cmd.Stderr = &output, &output
			cmd.SysProcAttr = &syscall.SysProcAttr{}
			for _, p := range worker {
				for _, f := range []*os.File{p.r, p.w} {
					h := windows.Handle(f.Fd())
					if err = windows.SetHandleInformation(h, windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT); err != nil {
						return
					}
					cmd.SysProcAttr.AdditionalInheritedHandles = append(cmd.SysProcAttr.AdditionalInheritedHandles, syscall.Handle(h))
					cmd.Args = append(cmd.Args, fmt.Sprint(uintptr(h)))
				}
			}
			if err = cmd.Start(); err != nil {
				return
			}
			opened = true
			go func() { done <- cmd.Wait() }()
		})
		if err != nil {
			return WorkerPipes{}, err
		}
		if !opened {
			return WorkerPipes{}, access.ErrDenied
		}
		return WorkerPipes{local[0], local[1], local[2]}, nil
	}
}

func TestV1SeparateWorker(t *testing.T) {
	l := loopbackWith(t, "stdout", func(g *Gateway) Attach { return childPipes(t, g) })
	p := l.connect("workspace", "foreground")
	lease := p.syncInput()
	r := p.call("start", &v1.Start{Request: l.req, LeaseID: lease.LeaseID, Mode: "foreground", NoRetain: true}).(*contract.Result)
	if r.Exit == nil || r.Exit.Code != 0 || !bytes.Equal(r.Exit.Stdout.Bytes, l.in.Payload[l.req.Dir+"/first.bin"]) || p.hello.CheckResult(l.req, nil, *r) != nil {
		t.Fatal("worker did not return probe bytes")
	}
	p.call("close", lease)
	lease = p.acquire()
	inspect := p.call("inspect", &v1.Inspect{LeaseID: lease.LeaseID}).(*v1.Inventory)
	p.call("commit", &v1.Commit{LeaseID: lease.LeaseID, SnapshotID: inspect.SnapshotID, InputID: workspace.InputID(nil)})
	result := p.call("inspect", &v1.Inspect{LeaseID: lease.LeaseID, Files: p.in.Files}).(*v1.Inventory)
	if len(result.Current)+len(result.Owned) != 0 {
		t.Fatal("probe not retired")
	}
	p.call("close", lease)
	p.call("revoke", &v1.Empty{})
}

func TestRefusePartialPipeSet(t *testing.T) {
	for failed := range 3 {
		var peers []net.Conn
		p, err := connectTriplet(t.Context(), func(i int) (io.ReadWriteCloser, error) {
			a, b := net.Pipe()
			peers = append(peers, a)
			if i == failed {
				return b, io.ErrUnexpectedEOF
			}
			return b, nil
		})
		if p.valid() || !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatal("accepted partial IPC")
		}
		for _, peer := range peers {
			peer.SetReadDeadline(time.Now().Add(time.Second))
			_, err := peer.Read(make([]byte, 1))
			peer.Close()
			if err != io.EOF {
				t.Fatal("local handle leaked", err)
			}
		}
	}
	if _, err := AttachWorker(nil, nil, 0, nil); err == nil {
		t.Fatal("missing trusted selection")
	}
	if _, err := ConnectService(t.Context(), PipeNames{"a", "b", "a"}, nil); err == nil {
		t.Fatal("reused pipe")
	}
}

// A lost observer frees its connection at once. The job keeps its own slot.
func TestV1DisconnectReleasesWorkerSlot(t *testing.T) {
	done := make(chan struct{}, 2)
	l := loopbackWith(t, "crash-worker", func(g *Gateway) Attach {
		g.connections, g.jobs = make(chan struct{}, 1), make(chan struct{}, 1)
		return func(context.Context) (WorkerPipes, error) {
			broker, worker := memoryPipes()
			// Independent contexts mirror the service and the user process.
			go func() { defer func() { done <- struct{}{} }(); g.runPipes(t.Context(), worker) }()
			return broker, nil
		}
	})
	p := l.connect("workspace", "foreground")
	lease := p.syncInput()
	p.send("start", &v1.Start{LeaseID: lease.LeaseID, Request: l.req, Mode: "foreground"})
	job := l.admitted()
	release := filepath.Join(l.h.base(l.who, l.req.Key), "work", l.req.Dir, "release")
	defer func() { os.WriteFile(release, nil, 0600); job.Wait() }()
	p.conn.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("foreground observer kept the only worker slot after disconnect")
	}
	q := l.connect("workspace", "foreground", "live")
	r := q.call("lookup", &v1.Lookup{Key: l.req.Key, InputID: l.req.InputID, RunID: job.ID()}).(*contract.Result)
	if r.State != "running" || r.RunID != job.ID() {
		t.Fatal("reconnect lost original process")
	}
	l.req.WorkspaceID = "other"
	lease = q.syncInput()
	q.receive(q.send("start", &v1.Start{LeaseID: lease.LeaseID, Request: l.req, Mode: "foreground"}), "busy")
	q.conn.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("lookup observer leaked")
	}
}

// Make the grant reader win the disconnect race while the control reader
// is blocked. A locally closed Windows file reports os.ErrClosed, not EOF.
type blockedControl struct {
	net.Conn
	blocked chan struct{}
}

func (c blockedControl) Read(b []byte) (int, error) {
	select {
	case c.blocked <- struct{}{}:
	default:
	}
	n, err := c.Conn.Read(b)
	if errors.Is(err, io.ErrClosedPipe) {
		err = &os.PathError{Op: "read", Path: "control", Err: os.ErrClosed}
	}
	return n, err
}

func TestWorkerGrantDisconnectBoundary(t *testing.T) {
	for _, tc := range []struct {
		name   string
		prefix []byte
	}{
		{"between", nil},
		{"partial-length", []byte{0, 0}},
		{"before-body", []byte{0, 0, 0, 5}},
		{"partial-body", []byte{0, 0, 0, 5, '{'}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, who, _, _ := fixture(t, "stdout")
			g := testGate(t, h)
			control, worker := net.Pipe()
			defer control.Close()
			data, objects := net.Pipe()
			defer data.Close()
			grants, auth := net.Pipe()
			defer grants.Close()
			go serveGrants(t.Context(), grants, h.Policy, who)
			ready := make(chan struct{}, 4)
			done := make(chan error, 1)
			go func() { done <- g.runPipes(t.Context(), WorkerPipes{blockedControl{worker, ready}, objects, auth}) }()
			wait := func() {
				select {
				case <-ready:
				case <-time.After(2 * time.Second):
					t.Fatal("control read did not start")
				}
			}
			wait()
			if len(tc.prefix) > 0 {
				control.SetWriteDeadline(time.Now().Add(time.Second))
				if _, err := control.Write(tc.prefix); err != nil {
					t.Fatal(err)
				}
				wait()
			}
			grants.Close()
			select {
			case err := <-done:
				if len(tc.prefix) == 0 && err != nil {
					t.Fatal("disconnect between frames", err)
				}
				if len(tc.prefix) > 0 && !errors.Is(err, io.ErrUnexpectedEOF) {
					t.Fatal("lost truncated frame", err)
				}
				if len(g.connections) != 0 {
					t.Fatal("worker slot retained")
				}
			case <-time.After(2 * time.Second):
				t.Fatal("worker did not return")
			}
		})
	}
}

// The service observes the remote loss while the worker has an independent
// lifetime, as it does on an installed Host.
func TestLaunchAdmissionAtDisconnect(t *testing.T) {
	for _, confirmed := range []bool{false, true} {
		t.Run(fmt.Sprintf("confirmed=%t", confirmed), func(t *testing.T) {
			h, who, _, _ := fixture(t, "stdout")
			ctx, drop := context.WithCancel(t.Context())
			defer drop()
			broker, worker := memoryPipes()
			defer worker.close()
			control, client := net.Pipe()
			defer client.Close()
			objects, data := net.Pipe()
			defer data.Close()
			run := relay(h.Policy, func(local context.Context) (WorkerPipes, error) {
				// Model the native pipe handles' attachment to the supplied context.
				context.AfterFunc(local, broker.close)
				return broker, nil
			})
			done := make(chan struct{})
			go func() { defer close(done); run(ctx, who, control, objects) }()
			d := &delegated{ctx: t.Context(), who: who, client: jsonrpc.NewClient(worker.Grants)}
			defer d.client.Close()
			if d.confirmStart() == nil {
				t.Fatal("confirmed without admission")
			}
			if err := d.call("Enter", Admission{}, &struct{}{}); err != nil {
				t.Fatal(err)
			}
			if confirmed {
				if err := d.confirmStart(); err != nil {
					t.Fatal(err)
				}
				if d.confirmStart() == nil {
					t.Fatal("confirmed twice")
				}
			}
			drop()
			// Observe the broker shutdown before testing grant lifetime.
			worker.Control.(net.Conn).SetReadDeadline(time.Now().Add(2 * time.Second))
			if _, err := worker.Control.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
				t.Fatal("control still open", err)
			}
			paused := make(chan error, 1)
			go func() { paused <- h.Policy.Pause(true) }()
			if confirmed {
				select {
				case <-done:
					t.Fatal("released admission before worker settled start")
				case <-paused:
					t.Fatal("pause completed before the launch decision")
				case <-time.After(100 * time.Millisecond):
				}
				d.start.end()
				// Losing the reply is allowed once Leave reaches the peer.
				d.call("Leave", struct{}{}, &struct{}{})
			} else if d.confirmStart() == nil {
				t.Fatal("late confirmation after remote disconnect")
			}
			select {
			case err := <-paused:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("pause stuck")
			}
			select {
			case <-done:
			case <-time.After(2 * time.Second):
				t.Fatal("relay stuck")
			}
		})
	}
}

// Lose the remote connection after durable intent but before process
// creation. The worker has not yet observed cancellation of its own context.
func TestLostGrantBeforeResume(t *testing.T) {
	h, who, r, in := fixture(t, "stdout")
	lease := acquireLease(t, h, who, r)
	commitLease(t, lease, in)
	server, worker := net.Pipe()
	ctx, drop := context.WithCancel(t.Context())
	defer drop()
	done := make(chan struct{})
	go func() { defer close(done); serveGrants(ctx, server, h.Policy, who) }()
	d := &delegated{ctx: t.Context(), who: who, client: jsonrpc.NewClient(worker)}
	defer d.client.Close()
	h.authority = d
	h.record = func(path string, value any) error {
		if err := local.Write(path, value); err != nil {
			return err
		}
		if filepath.Base(path) == "active" {
			drop()
			select {
			case <-done:
			case <-time.After(2 * time.Second):
				t.Fatal("lost grant retained ledger before confirmation")
			}
			if err := h.Policy.Pause(true); err != nil {
				t.Fatal(err)
			}
		}
		return nil
	}
	j, result, err := lease.Start(t.Context(), v1.Start{LeaseID: lease.ID, Request: r, Mode: "background"})
	if j != nil {
		j.Wait()
		t.Fatal("started after confirmed pause")
	}
	if err == nil || result.State != contract.LaunchFailed {
		t.Fatal("late launch", result, err)
	}
	if _, err := os.Stat(filepath.Join(lease.base, "work", r.Dir, "launches")); !os.IsNotExist(err) {
		t.Fatal("unexpected side effect", err)
	}
	h.authority = nil
	if err := h.Policy.Pause(false); err != nil {
		t.Fatal(err)
	}
	got, live, err := h.Lookup(who, r.Key)
	if err != nil || live != nil || got.State != contract.LaunchFailed || got.RunID != "" {
		t.Fatal("wrong outcome after reconnect", got, err)
	}
}

func TestResidentLossDuringConfirmedStart(t *testing.T) {
	h, who, _, _ := fixture(t, "stdout")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	broker, worker := memoryPipes()
	defer broker.close()
	pipes, err := attachLocal(ctx, func(local context.Context) (WorkerPipes, error) {
		context.AfterFunc(local, worker.close)
		return worker, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer pipes.close()
	go serveGrants(t.Context(), broker.Grants, h.Policy, who)
	d := &delegated{ctx: ctx, who: who, client: jsonrpc.NewClient(pipes.Grants)}
	defer d.client.Close()
	stop := context.AfterFunc(ctx, func() { d.start.disconnect(pipes.Grants) })
	defer stop()
	paused := make(chan error, 1)
	err = d.Admit(who, func() error {
		if err := d.confirmStart(); err != nil {
			t.Fatal(err)
		}
		cancel()
		go func() { paused <- h.Policy.Pause(true) }()
		select {
		case <-paused:
			t.Fatal("resident shutdown released an unfinished launch")
		case <-time.After(100 * time.Millisecond):
		}
		return nil
	})
	if !errors.Is(err, access.ErrDenied) {
		t.Fatal("lost acknowledgement", err)
	}
	select {
	case err := <-paused:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("unfinished pause")
	}
}
