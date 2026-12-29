package host

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	_ "unsafe" // test-only linkname

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/sshhost"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"github.com/skt-t1-byungi/winrei/internal/transport/enroll"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"golang.org/x/sys/windows"
)

// The product opens a ledger only as the service account. This test binary
// opens a temporary one as its own account. The product has no such entry.
//
//go:linkname openLedger github.com/skt-t1-byungi/winrei/internal/host/access.serviceLedger
func openLedger(dir string, owner *windows.SID, create bool) (*access.ServiceLedger, error)

const pairSessions = 12

// TestPairWorker is the separate worker process. Every connection of the
// test reaches this one process, like the resident worker of an install.
func TestPairWorker(t *testing.T) {
	if len(os.Args) != 5+6*pairSessions || os.Args[3] != "--pair-worker" {
		return
	}
	g, err := NewGateway(&Host{Policy: access.Policy{Dir: os.Args[4]}}, workerBudget())
	if err != nil {
		t.Fatal(err)
	}
	var next [1]byte
	for {
		if _, err := io.ReadFull(os.Stdin, next[:]); err != nil {
			return
		}
		var files [6]*os.File
		for i := range files {
			n, err := strconv.ParseUint(os.Args[5+6*int(next[0])+i], 10, 64)
			if err != nil {
				t.Fatal("bad local handle")
			}
			windows.SetHandleInformation(windows.Handle(n), windows.HANDLE_FLAG_INHERIT, 0)
			files[i] = os.NewFile(uintptr(n), "test worker")
		}
		go g.runPipes(t.Context(), WorkerPipes{pairEnd{files[0], files[1]}, pairEnd{files[2], files[3]}, pairEnd{files[4], files[5]}})
	}
}

func pairWorker(t *testing.T, dir string) Attach {
	cmd := exec.Command(os.Args[0], "-test.run=^TestPairWorker$", "--", "--pair-worker", dir)
	// The installed worker has no console either, so each command gets its own.
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS}
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	var local [pairSessions][3]pairEnd
	var remote []*os.File
	for i := range local {
		for j := range local[i] {
			a, b, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			c, d, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			local[i][j] = pairEnd{a, d}
			remote = append(remote, c, b)
		}
	}
	for _, f := range remote {
		h := windows.Handle(f.Fd())
		if err := windows.SetHandleInformation(h, windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT); err != nil {
			t.Fatal(err)
		}
		cmd.SysProcAttr.AdditionalInheritedHandles = append(cmd.SysProcAttr.AdditionalInheritedHandles, syscall.Handle(h))
		cmd.Args = append(cmd.Args, fmt.Sprint(uintptr(h)))
	}
	start, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	for _, f := range remote {
		f.Close()
	}
	t.Cleanup(func() {
		start.Close()
		if err := cmd.Wait(); err != nil {
			t.Error(err, output.String())
		}
		for i := range local {
			for _, p := range local[i] {
				p.Close()
			}
		}
	})
	next := make(chan int, pairSessions)
	for i := range local {
		next <- i
	}
	return func(context.Context) (WorkerPipes, error) {
		select {
		case i := <-next:
			_, err := start.Write([]byte{byte(i)})
			return WorkerPipes{local[i][0], local[i][1], local[i][2]}, err
		default:
			return WorkerPipes{}, ErrCapacity
		}
	}
}

// pairMac holds what the Mac keeps after an approval.
type pairMac struct {
	t    *testing.T
	cfg  sshwire.Config
	conn *sshwire.Conn
	runs int
}

func (m *pairMac) dial() {
	m.t.Helper()
	var err error
	if m.conn, err = sshwire.Dial(m.t.Context(), m.cfg, []string{"workspace", "foreground", "pull", "logs"}); err != nil {
		m.t.Fatal(err)
	}
	m.t.Cleanup(func() { m.conn.Close() })
}

func (m *pairMac) call(op string, q, r any) {
	m.t.Helper()
	if err := m.conn.Call(m.t.Context(), op, q, r); err != nil {
		m.t.Fatal(op, err)
	}
}

func (m *pairMac) refused(op string, q, r any, want string) {
	m.t.Helper()
	if err := m.conn.Call(m.t.Context(), op, q, r); err != sshwire.Fault(want) {
		m.t.Fatal(op, "wanted", want, "got", err)
	}
}

func (m *pairMac) acquire() (l v1.Lease) {
	m.t.Helper()
	m.call("acquire", &v1.Acquire{DeviceID: m.cfg.DeviceID, WorkspaceID: "pair"}, &l)
	return l
}

func manifest(files map[string][]byte) (out []workspace.File) {
	for name, b := range files {
		out = append(out, fileOf(name, b))
	}
	slices.SortFunc(out, func(a, b workspace.File) int { return strings.Compare(a.Path, b.Path) })
	return out
}

// send uploads what differs, commits, and reads the result back.
func (m *pairMac) send(files map[string][]byte) (uploads int) {
	m.t.Helper()
	l, want := m.acquire(), manifest(files)
	var before, after v1.Inventory
	m.call("inspect", &v1.Inspect{LeaseID: l.LeaseID, Files: want}, &before)
	for _, f := range want {
		if slices.Contains(before.Current, f) {
			continue
		}
		var slot v1.Slot
		m.call("stage", &v1.Transfer{LeaseID: l.LeaseID, SnapshotID: before.SnapshotID, File: f}, &slot)
		if err := m.conn.Upload(m.t.Context(), slot, bytes.NewReader(files[f.Path])); err != nil {
			m.t.Fatal(f.Path, err)
		}
		uploads++
	}
	m.call("commit", &v1.Commit{LeaseID: l.LeaseID, SnapshotID: before.SnapshotID, InputID: workspace.InputID(want)}, &v1.Verified{})
	m.call("inspect", &v1.Inspect{LeaseID: l.LeaseID, Files: want}, &after)
	if !slices.Equal(after.Owned, want) || len(after.Current) != len(want) {
		m.t.Fatal("inventory mismatch")
	}
	m.call("close", &l, &v1.Empty{})
	return uploads
}

func (m *pairMac) pull(name string) []byte {
	m.t.Helper()
	l := m.acquire()
	var slot v1.Slot
	m.call("pull", &v1.Pull{LeaseID: l.LeaseID, Path: name}, &slot)
	var b bytes.Buffer
	if err := m.conn.Download(m.t.Context(), slot, &b); err != nil {
		m.t.Fatal(name, err)
	}
	m.call("close", &l, &v1.Empty{})
	return b.Bytes()
}

func (m *pairMac) run(files map[string][]byte, program string, args ...string) (contract.Request, contract.Result) {
	m.t.Helper()
	m.runs++
	l := m.acquire()
	q := contract.Request{DeviceID: m.cfg.DeviceID, WorkspaceID: "pair", RequestID: "run-" + strconv.Itoa(m.runs),
		InputID: workspace.InputID(manifest(files)), Dir: ".", Program: program, Args: args}
	var current v1.Verified
	if m.call("current", &l, &current); current.InputID != q.InputID {
		m.t.Fatal("other input on the PC")
	}
	var r contract.Result
	m.call("start", &v1.Start{LeaseID: l.LeaseID, Request: q, Mode: "foreground"}, &r)
	if err := (v1.Hello{DeviceID: m.cfg.DeviceID, Capabilities: []string{"workspace", "foreground", "pull", "logs"}}).CheckResult(q, nil, r); err != nil {
		m.t.Fatal(program, r.State, err)
	}
	m.call("close", &l, &v1.Empty{})
	return q, r
}

// The first physical trial on one PC: code exchange, grant without another
// click, pinned SSH, relay, a separate worker process and the shared Mac
// transport. Only the ledger owner, the route and the two service pipes are
// synthetic.
func TestPairedRoundTrip(t *testing.T) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	sid := user.User.Sid
	sd, err := windows.SecurityDescriptorFromString("O:" + sid.String() + "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;" + sid.String() + ")")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "ledger")
	attributes := windows.SecurityAttributes{Length: 24, SecurityDescriptor: sd}
	if err := windows.CreateDirectory(windows.StringToUTF16Ptr(dir), &attributes); err != nil {
		t.Fatal(err)
	}
	if err := (access.Policy{Dir: dir}).Initialize(); err != nil {
		t.Fatal(err)
	}
	if _, err := openLedger(dir, sid, true); err != nil {
		t.Fatal(err)
	}
	ledger, err := openLedger(dir, sid, false)
	if err != nil {
		t.Fatal(err)
	}
	defer ledger.Close()
	account, err := ledger.Policy.BindAccount(sid)
	if err != nil {
		t.Fatal(err)
	}
	consent, err := access.NewConsent(ledger)
	if err != nil {
		t.Fatal(err)
	}
	panels, err := NewPanelServer(ledger)
	if err != nil {
		t.Fatal(err)
	}
	opened := make(chan Route, 1)
	r := &Runtime{policy: ledger.Policy, pairing: ledger.Exchange, consent: consent, panel: panels, retry: 20 * time.Millisecond}
	panels.route = r.route
	r.server = sshhost.Server{HostKey: ledger.HostKey, Account: account, Authorize: ledger.Policy.SSHPrincipal}
	r.next = func(ctx context.Context) (*service.Launched, error) { <-ctx.Done(); return nil, ctx.Err() }
	r.pick.Open = func(_ context.Context, device string) (route Route, err error) {
		if route.Enrollment, err = net.Listen("tcp4", "127.0.0.1:0"); err != nil {
			return Route{}, err
		}
		if route.SSH, err = net.Listen("tcp4", "127.0.0.1:0"); err != nil {
			return Route{}, err
		}
		route.Address, route.Name = "synthetic", "Test PC "+device[:4]
		opened <- route
		return route, nil
	}
	work := t.TempDir()
	defer r.worker.set(pairWorker(t, work))()
	ctx, cancel := context.WithCancel(t.Context())
	stopped := make(chan error, 1)
	go func() { stopped <- r.run(ctx, new(service.Bridge), func() {}) }()
	defer func() {
		cancel()
		select {
		case <-stopped:
		case <-time.After(5 * time.Second):
			t.Error("service did not stop")
		}
	}()
	route := <-opened

	panel := func() *Panel {
		a, b := net.Pipe()
		go panels.serve(ctx, a, func(ctx context.Context, q panelRequest) (panelReply, error) { return panels.apply(ctx, q), nil })
		return newPanel(b, nil)
	}
	p := panel()
	defer func() { p.Close() }()

	// Pairing. The code comes from this test's own prompt, and entering it is
	// the only confirmation. The Mac waits for nothing else on this PC.
	pair := func() (*pairMac, enroll.PC, access.Notice) {
		t.Helper()
		if err := p.StartPairing(); err != nil {
			t.Fatal(err)
		}
		_, prompt, _, err := p.Snapshot()
		if err != nil || prompt == nil || len(prompt.Code) != 6 {
			t.Fatal("no code", err)
		}
		key := signer(t)
		early := sshwire.Config{Address: route.SSH.Addr().String(), User: account, HostKey: ledger.HostKey.PublicKey().Marshal(), Signer: key, DeviceID: "pc"}
		if _, err := sshwire.Dial(t.Context(), early, []string{"workspace"}); !errors.Is(err, sshwire.ErrRefused) {
			t.Fatal("connected before entering the code", err)
		}
		conn, err := net.Dial("tcp4", route.Enrollment.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		pc, _, err := enroll.Client(t.Context(), conn, prompt.Code, enroll.Mac{MacID: "synthetic", Name: "Mac AB23", ClientKey: key.PublicKey().Marshal()})
		if err != nil {
			t.Fatal(err)
		}
		if err := enroll.Wait(t.Context(), conn); err != nil {
			t.Fatal(err)
		}
		// The first look after that names the Mac and shows no code.
		state, prompt, _, err := p.Snapshot()
		if err != nil || prompt == nil || prompt.Code != "" || prompt.Ticket != "" || len(state.Notices) == 0 {
			t.Fatal("grant not announced", err)
		}
		n := state.Notices[len(state.Notices)-1]
		if n.Name != "Mac AB23" || n.Used || state.Macs[n.Mac.Mac].Generation != n.Mac.Generation || state.Macs[n.Mac.Mac].Waiting.IsZero() {
			t.Fatal("shown as connected before the first login")
		}
		return &pairMac{t: t, cfg: sshwire.Config{Address: route.SSH.Addr().String(), User: pc.User, HostKey: pc.HostKey, Signer: key, DeviceID: pc.DeviceID}}, pc, n
	}
	m, pc, notice := pair()
	if pc.Name != route.Name || pc.Name != "Test PC "+pc.DeviceID[:4] {
		t.Fatal("paired under another name than the announced one", pc.Name)
	}

	// Files and commands.
	m.dial()
	if state, _, _, err := p.Snapshot(); err != nil || !state.Notices[0].Used || !state.Macs[notice.Mac.Mac].Waiting.IsZero() {
		t.Fatal("first login not shown", err)
	}
	var status v1.Status
	if m.call("status", &v1.Empty{}, &status); status.Access != "allowed" {
		t.Fatal(status.Access)
	}
	binary := make([]byte, 300_000)
	for i := range binary {
		binary[i] = byte(i * i >> 7)
	}
	const korean = "자료 폴더/한글 이름.txt"
	files := map[string][]byte{"data.bin": binary, "empty.txt": {}, korean: []byte("첫 번째\n")}
	if n := m.send(files); n != len(files) {
		t.Fatal("uploads", n)
	}
	for name, want := range files {
		if !bytes.Equal(m.pull(name), want) {
			t.Fatal("changed on the way", name)
		}
	}
	if _, r := m.run(files, "cmd", "/c", "echo", "hello"); r.Exit == nil || r.Exit.Code != 0 || strings.TrimSpace(string(r.Exit.Stdout.Bytes)) != "hello" {
		t.Fatal("echo", r.State)
	}
	seven, r7 := m.run(files, "cmd", "/c", "exit 7")
	if r7.Exit == nil || r7.Exit.Code != 7 {
		t.Fatal("exit code", r7.State)
	}
	if _, r := m.run(files, "winrei-no-such-program"); r.Exit != nil || r.State == contract.Unknown || r.State == "running" {
		t.Fatal("missing program", r.State)
	} else {
		t.Log("missing program:", r.State, r.Reason)
	}
	if _, r := m.run(files, "certutil", "-hashfile", "data.bin", "SHA256"); r.Exit == nil || r.Exit.Code != 0 || !bytes.Contains(bytes.ReplaceAll(r.Exit.Stdout.Bytes, []byte(" "), nil), []byte(digestOf(binary))) {
		t.Fatal("hash", r.State)
	}
	files[korean] = []byte("두 번째, 수정됨\n")
	if n := m.send(files); n != 1 {
		t.Fatal("sent more than the edited file", n)
	}
	if !bytes.Equal(m.pull(korean), files[korean]) {
		t.Fatal("edit lost")
	}
	if _, r := m.run(files, "cmd", "/c", "copy", "/b", "data.bin", "만든 파일.bin"); r.Exit == nil || r.Exit.Code != 0 {
		t.Fatal("copy", r.State)
	}
	if !bytes.Equal(m.pull("만든 파일.bin"), binary) {
		t.Fatal("file made on Windows")
	}

	// A new connection after a drop finds the same input and the old result.
	m.conn.Close()
	m.dial()
	var again contract.Result
	if m.call("lookup", &v1.Lookup{Key: seven.Key, InputID: seven.InputID, RunID: r7.RunID}, &again); again.Exit == nil || again.Exit.Code != 7 {
		t.Fatal("result lost on reconnect", again.State)
	}

	// Closing the panel changes nothing for the worker. A new panel works.
	p.Close()
	if _, r := m.run(files, "cmd", "/c", "exit 0"); r.Exit == nil || r.Exit.Code != 0 {
		t.Fatal("worker lost with the panel", r.State)
	}
	p = panel()
	if err := p.SetPaused(true); err != nil {
		t.Fatal(err)
	}
	// The open connection takes no new work, and neither does a new one.
	if err := m.conn.Call(t.Context(), "acquire", &v1.Acquire{DeviceID: pc.DeviceID, WorkspaceID: "pair"}, &v1.Lease{}); err == nil {
		t.Fatal("work accepted while paused")
	} else {
		t.Log("open connection while paused:", err)
	}
	m.conn.Close()
	m.dial()
	if m.call("status", &v1.Empty{}, &status); status.Access != "paused" {
		t.Fatal(status.Access)
	}
	m.refused("acquire", &v1.Acquire{DeviceID: pc.DeviceID, WorkspaceID: "pair"}, &v1.Lease{}, "paused")
	if err := p.SetPaused(false); err != nil {
		t.Fatal(err)
	}
	m.conn.Close()
	m.dial()
	if _, r := m.run(files, "cmd", "/c", "exit 0"); r.Exit == nil || r.Exit.Code != 0 {
		t.Fatal("not resumed", r.State)
	}

	// Remove the sent files, then the grant.
	m.send(nil)
	m.call("revoke", &v1.Empty{}, &v1.Empty{})
	if _, err := sshwire.Dial(t.Context(), m.cfg, []string{"workspace"}); !errors.Is(err, sshwire.ErrRefused) {
		t.Fatal("revoked key accepted", err)
	}
	if state, _, _, err := p.Snapshot(); err != nil || len(state.Macs) != 0 || len(state.Notices) != 1 || state.Notices[0].Mac != notice.Mac {
		t.Fatal("grant still listed, or a Mac left unseen", err)
	}

	// Another code keeps that notice. The owner disconnects the new Mac while
	// its connection is open, which refuses further work on it.
	again2, _, second := pair()
	again2.dial()
	again2.acquire()
	if err := p.Revoke(second.Mac); err != nil {
		t.Fatal(err)
	}
	if err := again2.conn.Call(t.Context(), "acquire", &v1.Acquire{DeviceID: pc.DeviceID, WorkspaceID: "pair"}, &v1.Lease{}); err == nil {
		t.Fatal("work accepted after disconnecting")
	}
	if _, err := sshwire.Dial(t.Context(), again2.cfg, []string{"workspace"}); !errors.Is(err, sshwire.ErrRefused) {
		t.Fatal("disconnected key accepted", err)
	}
	if state, _, _, err := p.Snapshot(); err != nil || len(state.Macs) != 0 || len(state.Notices) != 1 || state.Notices[0].Mac != notice.Mac {
		t.Fatal("wrong notice", err)
	}
	if err := p.Dismiss(notice.Mac); err != nil {
		t.Fatal(err)
	}
	if state, _, _, err := p.Snapshot(); err != nil || len(state.Notices) != 0 {
		t.Fatal("notice not dismissed", err)
	}
}
