package host

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/objects/objtest"
	"github.com/skt-t1-byungi/winrei/internal/host/sshhost"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"github.com/skt-t1-byungi/winrei/testdata/phase1"
	"golang.org/x/crypto/ssh"
	"golang.org/x/sys/windows"
)

type loopback struct {
	t      *testing.T
	h      *Host
	gate   *Gateway
	ledger access.Policy
	who    access.Principal
	req    contract.Request
	in     Input
	addr   string
	cfg    ssh.ClientConfig
}

func loopKey(t *testing.T) ssh.Signer {
	_, k, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s, err := ssh.NewSignerFromKey(k)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func newLoopback(t *testing.T, mode string) *loopback { return loopbackWith(t, mode, testPipes) }
func loopbackWith(t *testing.T, mode string, connect func(*Gateway) Attach) *loopback {
	h, _, req, in := fixture(t, mode)
	server, mac := loopKey(t), loopKey(t)
	e, err := h.Policy.Begin()
	if err != nil {
		t.Fatal(err)
	}
	pub := mac.PublicKey()
	if err = e.Attempt(func() (string, string, error) { return "peer", ssh.FingerprintSHA256(pub), nil }); err != nil {
		t.Fatal(err)
	}
	who, err := e.Decide("Synthetic Mac", true)
	if err != nil {
		t.Fatal(err)
	}
	if err = h.Policy.StoreCredential(who, pub.Marshal()); err != nil {
		t.Fatal(err)
	}
	ledger := h.Policy
	h = &Host{Policy: access.Policy{Dir: t.TempDir()}, authority: ledger}
	g, err := NewGateway(h, Budget{Connections: 6, Jobs: 2, Files: 256, InputBytes: 1 << 20, Handshake: 3 * time.Second, Lifetime: 90 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	srv := sshhost.Server{HostKey: server, Account: "test-user", Authorize: ledger.SSHPrincipal}
	broker, err := NewGateway(&Host{Policy: ledger}, g.budget)
	if err != nil {
		t.Fatal(err)
	}
	attach := connect(g)
	go func() { done <- broker.serveTransport(ctx, l, srv, relay(ledger, attach)) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if !errors.Is(err, context.Canceled) {
				t.Error(err)
			}
		case <-time.After(4 * time.Second):
			t.Error("leaked SSH connection")
		}
		if u, _ := filepath.Glob(filepath.Join(h.Policy.Dir, ".upload-*")); len(u) != 0 {
			t.Error("private upload was not discarded")
		}
	})
	return &loopback{t, h, g, ledger, who, req, in, l.Addr().String(), ssh.ClientConfig{User: "test-user", Auth: []ssh.AuthMethod{ssh.PublicKeys(mac)}, HostKeyCallback: ssh.FixedHostKey(server.PublicKey()), Timeout: 3 * time.Second}}
}

type peer struct {
	*loopback
	conn  *ssh.Client
	ch    ssh.Channel
	data  *objtest.Client
	seq   uint32
	hello v1.Hello
}

func (p *peer) open(name string) ssh.Channel {
	ch, reqs, err := p.conn.OpenChannel("session", nil)
	if err != nil {
		p.t.Fatal(err)
	}
	go ssh.DiscardRequests(reqs)
	if ok, err := ch.SendRequest("subsystem", true, ssh.Marshal(struct{ Name string }{name})); err != nil || !ok {
		p.t.Fatal("subsystem", name, err)
	}
	return ch
}
func (l *loopback) connect(caps ...string) *peer {
	l.t.Helper()
	conn, err := ssh.Dial("tcp4", l.addr, &l.cfg)
	if err != nil {
		l.t.Fatal(err)
	}
	l.t.Cleanup(func() { conn.Close() })
	p := &peer{loopback: l, conn: conn, hello: v1.Hello{DeviceID: l.who.Device, Capabilities: caps}}
	p.ch = p.open("winrei-v1")
	p.call("hello", &p.hello)
	return p
}
func (p *peer) objects() *objtest.Client {
	if p.data == nil {
		p.data = objtest.New(p.t, p.open("sftp"))
	}
	return p.data
}
func (p *peer) send(op string, q any) v1.Frame {
	p.t.Helper()
	p.seq++
	f := v1.Frame{Version: 1, Op: op, Seq: p.seq, Body: q}
	b, err := v1.Encode(f)
	if err != nil {
		p.t.Fatal(op, err)
	}
	if _, err = p.ch.Write(b); err != nil {
		p.t.Fatal(op, err)
	}
	return f
}
func (p *peer) receive(f v1.Frame, want string) any {
	p.t.Helper()
	r, err := v1.Read(p.ch)
	if err != nil || !f.Match(r) || r.Fault != want {
		p.t.Fatalf("%s wanted fault %q, got %q (%v)", f.Op, want, r.Fault, err)
	}
	return r.Body
}
func (p *peer) call(op string, q any) any { p.t.Helper(); return p.receive(p.send(op, q), "") }
func (p *peer) acquire() *v1.Lease {
	p.t.Helper()
	return p.call("acquire", &v1.Acquire{DeviceID: p.who.Device, WorkspaceID: p.req.WorkspaceID}).(*v1.Lease)
}
func (p *peer) syncInput() *v1.Lease {
	p.t.Helper()
	return p.syncLease(p.acquire())
}

func (p *peer) syncLease(l *v1.Lease) *v1.Lease {
	p.t.Helper()
	inspect := &v1.Inspect{LeaseID: l.LeaseID, Files: p.in.Files}
	v := p.call("inspect", inspect).(*v1.Inventory)
	for _, file := range p.in.Files {
		if slices.Contains(v.Current, file) {
			continue
		}
		slot := p.call("stage", &v1.Transfer{LeaseID: l.LeaseID, SnapshotID: v.SnapshotID, File: file}).(*v1.Slot)
		p.objects().Upload(slot.Token, p.in.Payload[file.Path])
	}
	p.call("commit", &v1.Commit{LeaseID: l.LeaseID, SnapshotID: v.SnapshotID, InputID: p.req.InputID})
	verified := p.call("inspect", inspect).(*v1.Inventory)
	if verified.SnapshotID == v.SnapshotID || !slices.Equal(verified.Owned, p.in.Files) || len(verified.Current) != len(p.in.Files) {
		p.t.Fatal("inventory mismatch")
	}
	for _, file := range p.in.Files {
		slot := p.call("read", &v1.Transfer{LeaseID: l.LeaseID, SnapshotID: verified.SnapshotID, File: file}).(*v1.Slot)
		b := p.objects().Download(slot.Token)
		if !bytes.Equal(b, p.in.Payload[file.Path]) || slot.Verify(bytes.NewReader(b)) != nil {
			p.t.Fatal("readback mismatch")
		}
	}
	return l
}

func TestV1Loopback(t *testing.T) {
	l := newLoopback(t, "exit-7")
	p := l.connect("workspace", "foreground")
	lease := p.syncInput()
	started := p.call("start", &v1.Start{LeaseID: lease.LeaseID, Request: p.req, Mode: "foreground"}).(*contract.Result)
	if p.hello.CheckResult(p.req, nil, *started) != nil || started.Exit == nil || started.Exit.Code != 7 || string(started.Exit.Stderr.Bytes) != "실패" {
		t.Fatal("lost exit or stderr", started.State)
	}
	p.call("close", lease)
	if int(p.seq)*2 != len(phase1.Transcript()) {
		t.Fatal("unexpected control sequence")
	}
	p.conn.Close()
	q := l.connect("workspace", "foreground", "pull", "logs")
	lookup := &v1.Lookup{Key: q.req.Key, InputID: q.req.InputID, RunID: started.RunID}
	result := q.call("lookup", lookup).(*contract.Result)
	if q.hello.CheckResult(q.req, started, *result) != nil || len(result.Exit.Stderr.Bytes) != 0 {
		t.Fatal("receipt mismatch")
	}
	log := q.call("logs", &v1.Log{Target: v1.Target{Key: q.req.Key, RunID: started.RunID}, LogRef: started.Exit.LogRef}).(*v1.Logs)
	if !bytes.Equal(log.Stderr.Bytes, started.Exit.Stderr.Bytes) {
		t.Fatal("logs mismatch")
	}
	lease = q.acquire()
	if q.call("current", lease).(*v1.Verified).InputID != q.req.InputID {
		t.Fatal("wrong accepted input")
	}
	slot := q.call("pull", &v1.Pull{LeaseID: lease.LeaseID, Path: q.req.Dir + "/launches"}).(*v1.Slot)
	if string(q.objects().Download(slot.Token)) != "once\n" {
		t.Fatal("duplicate execution")
	}
	q.receive(q.send("start", &v1.Start{LeaseID: lease.LeaseID, Request: q.req, Mode: "foreground"}), "unknown")
	// The finished run and the refused one both give their slot back. The
	// first does so just after its reply.
	for until := time.Now().Add(3 * time.Second); len(l.gate.jobs) != 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(until) {
			t.Fatal("leaked job capacity")
		}
	}
	q.call("close", lease)
	// Retire the two owned files. The unowned probe artifact must survive.
	lease = q.acquire()
	v := q.call("inspect", &v1.Inspect{LeaseID: lease.LeaseID}).(*v1.Inventory)
	q.call("commit", &v1.Commit{LeaseID: lease.LeaseID, SnapshotID: v.SnapshotID, InputID: workspace.InputID(nil)})
	after := q.call("inspect", &v1.Inspect{LeaseID: lease.LeaseID, Files: q.in.Files}).(*v1.Inventory)
	if len(after.Owned)+len(after.Current) != 0 {
		t.Fatal("retirement failed")
	}
	q.call("close", lease)
}

func TestV1ObjectsLeaseAndRevocation(t *testing.T) {
	l := newLoopback(t, "exit-7")
	p := l.connect("workspace")
	lease := p.acquire()
	other := l.connect("workspace")
	other.receive(other.send("acquire", &v1.Acquire{DeviceID: l.who.Device, WorkspaceID: l.req.WorkspaceID}), "busy")
	inspect := &v1.Inspect{LeaseID: lease.LeaseID, Files: p.in.Files}
	other.receive(other.send("inspect", inspect), "stale")
	v := p.call("inspect", inspect).(*v1.Inventory)
	file := p.in.Files[0]
	transfer := &v1.Transfer{File: file, LeaseID: lease.LeaseID, SnapshotID: v.SnapshotID}
	slot := p.call("stage", transfer).(*v1.Slot)
	p.receive(p.send("stage", transfer), "transfer-failed")
	p.objects().Upload(slot.Token, p.in.Payload[file.Path])
	p.receive(p.send("commit", &v1.Commit{LeaseID: lease.LeaseID, SnapshotID: v.SnapshotID, InputID: p.req.InputID}), "transfer-failed")
	p.receive(p.send("stage", transfer), "stale")
	v = p.call("inspect", inspect).(*v1.Inventory)
	transfer.SnapshotID = v.SnapshotID
	p.call("stage", transfer)
	if l.ledger.Pause(true) != nil || l.ledger.Pause(false) != nil {
		t.Fatal("pause failed")
	}
	p.receive(p.send("inspect", inspect), "stale")
	if l.ledger.Pause(true) != nil {
		t.Fatal("pause failed")
	}
	p = l.connect("workspace")
	if p.call("status", &v1.Empty{}).(*v1.Status).Access != "paused" {
		t.Fatal("wrong paused status")
	}
	p.receive(p.send("acquire", &v1.Acquire{DeviceID: l.who.Device, WorkspaceID: l.req.WorkspaceID}), "paused")
	p.call("revoke", &v1.Empty{})
	if _, _, err := l.ledger.Access(l.who); err == nil {
		t.Fatal("revocation missed")
	}
	if conn, err := ssh.Dial("tcp4", l.addr, &l.cfg); err == nil {
		conn.Close()
		t.Fatal("revoked key accepted")
	}
}

func TestV1ObservationAfterPause(t *testing.T) {
	l := newLoopback(t, "crash-worker")
	p := l.connect("workspace", "foreground", "live")
	lease := p.syncInput()
	f := p.send("start", &v1.Start{LeaseID: lease.LeaseID, Request: p.req, Mode: "foreground"})
	release := filepath.Join(l.h.base(l.who, l.req.Key), "work", l.req.Dir, "release")
	var job *Job
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		_, job, _ = l.h.Lookup(l.who, l.req.Key)
		if job != nil {
			break
		}
	}
	if job == nil {
		t.Fatal("no job")
	}
	defer job.Wait()
	if l.ledger.Pause(true) != nil || os.WriteFile(release, nil, 0600) != nil {
		t.Fatal("cannot finish test worker")
	}
	r := p.receive(f, "").(*contract.Result)
	if r.State != contract.Unknown || r.RunID != job.ID() || r.VerifiedInputID != l.req.InputID || r.Reason != "paused" || r.Exit != nil {
		t.Fatal("incorrect post-admission result", r.State)
	}
}

func TestV1ReplayClosesConnection(t *testing.T) {
	l := newLoopback(t, "exit-7")
	p := l.connect()
	p.seq = 0
	p.send("hello", &p.hello)
	if _, err := v1.Read(p.ch); err == nil {
		t.Fatal("replay accepted")
	}
}

func TestV1SlotExpiryAndQuotas(t *testing.T) {
	l := newLoopback(t, "exit-7")
	p := l.connect("workspace")
	lease := p.syncInput()
	view := p.call("inspect", &v1.Inspect{LeaseID: lease.LeaseID, Files: p.in.Files}).(*v1.Inventory)
	slot := p.call("read", &v1.Transfer{LeaseID: lease.LeaseID, SnapshotID: view.SnapshotID, File: p.in.Files[0]}).(*v1.Slot)
	p.receive(p.send("current", &v1.Lease{}), "invalid")
	open := binary.BigEndian.AppendUint32(objtest.String([]byte("/objects/"+slot.Token)), 1)
	kind, msg := p.objects().Do(3, binary.BigEndian.AppendUint32(open, 0))
	if kind != 101 || len(msg) < 4 || binary.BigEndian.Uint32(msg) == 0 {
		t.Fatal("stale download survived malformed control request")
	}
	p.receive(p.send("start", &v1.Start{LeaseID: lease.LeaseID, Request: l.req, Mode: "foreground"}), "unsupported")
	for _, size := range []int64{v1.MaxFileSize + 1, 1<<20 + 1} {
		file := p.in.Files[0]
		file.Size = size
		p.receive(p.send("inspect", &v1.Inspect{LeaseID: lease.LeaseID, Files: []workspace.File{file}}), "limit")
	}
	p.call("close", lease)
}

func TestV1LostObserverAndLiveLookup(t *testing.T) {
	l := newLoopback(t, "crash-worker")
	p := l.connect("workspace", "foreground", "live")
	lease := p.syncInput()
	r := p.call("start", &v1.Start{LeaseID: lease.LeaseID, Request: p.req, Mode: "background", NoRetain: true}).(*contract.Result)
	if r.State != "running" || p.hello.CheckResult(p.req, nil, *r) != nil {
		t.Fatal("missing direct process evidence")
	}
	p.conn.Close()
	_, job, err := l.h.Lookup(l.who, l.req.Key)
	if err != nil || job == nil {
		t.Fatal("job lost on disconnect", err)
	}
	release := filepath.Join(l.h.base(l.who, l.req.Key), "work", l.req.Dir, "release")
	defer func() { os.WriteFile(release, nil, 0600); job.Wait() }()
	q := l.connect("workspace", "foreground", "live", "logs")
	request := &v1.Lookup{Key: l.req.Key, InputID: l.req.InputID, RunID: r.RunID}
	if q.call("lookup", request).(*contract.Result).State != "running" {
		t.Fatal("lost live state")
	}
	q.receive(q.send("acquire", &v1.Acquire{DeviceID: q.who.Device, WorkspaceID: l.req.WorkspaceID}), "busy")
	if err = os.WriteFile(release, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = job.Wait(); err != nil {
		t.Fatal(err)
	}
	got := q.call("lookup", request).(*contract.Result)
	if got.Exit == nil || got.Exit.Code != 0 || got.Exit.LogRef != "" || q.hello.CheckResult(l.req, r, *got) != nil {
		t.Fatal("lookup mismatch")
	}
	q.receive(q.send("logs", &v1.Log{Target: v1.Target{Key: r.Key, RunID: r.RunID}, LogRef: r.RunID}), "not-found")
}

func TestServiceBoundary(t *testing.T) {
	l := newLoopback(t, "exit-7")
	if _, err := openWorker(l.h.Policy.Dir, nil); err == nil {
		t.Fatal("accepted missing account")
	}
	if _, err := l.h.Policy.Snapshot(); err == nil {
		t.Fatal("worker received private credentials")
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	pick := Selection{Account: user.User.Sid, Digest: [32]byte{1}, Open: func(context.Context) (Route, error) {
		t.Error("opened a route outside the service")
		return Route{}, access.ErrDenied
	}}
	if Run(t.Context(), new(service.Bridge), func() { t.Error("ready") }, l.ledger.Dir, pick) == nil {
		t.Fatal("preview account started a service")
	}
}

func testPipes(g *Gateway) Attach {
	return func(ctx context.Context) (WorkerPipes, error) {
		ca, cb := net.Pipe()
		oa, ob := net.Pipe()
		ga, gb := net.Pipe()
		go g.runPipes(ctx, WorkerPipes{cb, ob, gb})
		return WorkerPipes{ca, oa, ga}, nil
	}
}

func TestV1PartialResolutionBlocked(t *testing.T) {
	l := newLoopback(t, "stdout")
	p := l.connect("workspace")
	lease := p.syncInput()
	p.call("close", lease)
	root := filepath.Join(l.h.base(l.who, l.req.Key), "work")
	for _, file := range l.in.Files {
		if err := os.WriteFile(filepath.Join(root, file.Path), []byte("local edit"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	lease = p.acquire()
	inspect := &v1.Inspect{LeaseID: lease.LeaseID, Files: l.in.Files}
	snap := p.call("inspect", inspect).(*v1.Inventory)
	for _, file := range l.in.Files {
		slot := p.call("stage", &v1.Transfer{LeaseID: lease.LeaseID, SnapshotID: snap.SnapshotID, File: file}).(*v1.Slot)
		p.objects().Upload(slot.Token, l.in.Payload[file.Path])
	}
	partial := &v1.Commit{LeaseID: lease.LeaseID, SnapshotID: snap.SnapshotID, InputID: l.req.InputID, UseMac: []string{l.in.Files[0].Path}}
	p.receive(p.send("commit", partial), "conflict")
	for _, file := range l.in.Files {
		b, err := os.ReadFile(filepath.Join(root, file.Path))
		if err != nil || string(b) != "local edit" {
			t.Fatal("partial conflict mutated file", err)
		}
	}
	after := p.call("inspect", inspect).(*v1.Inventory)
	if !slices.Equal(snap.Owned, after.Owned) || !slices.Equal(snap.Current, after.Current) {
		t.Fatal("partial conflict changed inventory")
	}
	p.call("close", lease)
}

func TestV1BuildHost(t *testing.T) {
	if os.Getenv("WINREI_TEST_SELF") != "1" {
		t.Skip("requires Go, Git and the module cache")
	}
	t.Setenv("GOWORK", "off")
	t.Setenv("GOPROXY", "off")
	t.Setenv("MYGO_AUTOMATION", "")
	l := newLoopback(t, "build")
	l.in = trackedHostInput(t)
	l.req.Dir = "."
	l.req.InputID = workspace.InputID(l.in.Files)
	start := time.Now()
	p := l.connect("workspace", "foreground")
	lease := p.syncInput()
	t.Logf("uploaded and read back %d tracked files in %s", len(l.in.Files), time.Since(start))
	run := func(id, program string, args ...string) []byte {
		t.Helper()
		l.req.RequestID, l.req.Program, l.req.Args = id, program, args
		r := p.call("start", &v1.Start{LeaseID: lease.LeaseID, Request: l.req, Mode: "foreground", NoRetain: true}).(*contract.Result)
		if p.hello.CheckResult(l.req, nil, *r) != nil || r.Exit == nil || r.Exit.Code != 0 || r.Exit.LogRef != "" {
			t.Fatal("probe failed", id, r.State)
		}
		p.call("close", lease)
		t.Logf("%s exit 0 in %s", id, r.Exit.Elapsed)
		return r.Exit.Stdout.Bytes
	}
	run("build", "go", "build", "-mod=readonly", "-tags", "mygo_noinspector", "-ldflags", "-H windowsgui", "-o", "candidate.exe", "./cmd/winrei-host")
	p.conn.Close()
	p = l.connect("workspace", "foreground")
	lease = p.acquire()
	if p.call("current", lease).(*v1.Verified).InputID != l.req.InputID {
		t.Fatal("input lost on reconnect")
	}
	out := run("check", ".\\candidate.exe", "--self-check")
	if !bytes.Contains(out, []byte("8f86eb2161c9b83f388937b7f29596fc0bf46d3a31a4e51a39a99a5e53921c3c")) || !bytes.Contains(out, []byte("\"Retired\":true")) {
		t.Fatal("self-check missing retirement evidence")
	}
}
