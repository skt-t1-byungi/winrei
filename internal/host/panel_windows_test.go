package host

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"github.com/skt-t1-byungi/winrei/internal/transport/enroll"
	"golang.org/x/sys/windows"
)

// panelLedger is a real service ledger that this test's own account owns.
func panelLedger(t *testing.T) (*access.ServiceLedger, *access.Consent, *PanelServer) {
	t.Helper()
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
	l, err := openLedger(dir, sid, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	if _, err := l.Policy.BindAccount(sid); err != nil {
		t.Fatal(err)
	}
	c, err := access.NewConsent(l)
	if err != nil {
		t.Fatal(err)
	}
	p, err := NewPanelServer(l)
	if err != nil {
		t.Fatal(err)
	}
	return l, c, p
}

// Only this panel's cancel ends the code. Old actions that approved a Mac are
// refused, and so is a cancel for another code.
func TestPanelCode(t *testing.T) {
	_, flow, server := panelLedger(t)
	a, b := net.Pipe()
	go server.serve(t.Context(), a, func(ctx context.Context, q panelRequest) (panelReply, error) { return server.apply(ctx, q), nil })
	p := newPanel(b, nil)
	defer p.Close()
	if _, v, _, err := p.Snapshot(); err != nil || v == nil || *v != (access.PairView{}) {
		t.Fatal("code without an action", err)
	}
	if err := p.StartPairing(); err != nil {
		t.Fatal(err)
	}
	_, v, _, err := p.Snapshot()
	if err != nil || len(v.Code) != 6 || v.Ticket == "" {
		t.Fatal("no code", err)
	}
	if p.StartPairing() == nil || p.DecidePairing(v.Ticket, true) == nil || p.DecidePairing(v.Ticket, false) == nil || p.CancelPairing("") == nil {
		t.Fatal("accepted a wrong action")
	}
	if err := p.CancelPairing("other"); err != nil || flow.View().Ticket != v.Ticket {
		t.Fatal("stale cancel", err)
	}
	for _, q := range []panelRequest{
		{Action: "cancel", Ticket: v.Ticket, Mac: access.Principal{Mac: "x"}}, {Action: "dismiss"}, {Action: "status", Ticket: v.Ticket},
		{Action: "dismiss", Mac: access.Principal{Mac: "x"}, Name: "x"}, {Action: "start", Ticket: v.Ticket}, {Action: "dismiss", Mac: access.Principal{Mac: "x"}},
	} {
		if server.apply(t.Context(), q).OK || flow.View().Ticket != v.Ticket {
			t.Fatal("accepted", q.Action)
		}
	}
	if err := p.CancelPairing(v.Ticket); err != nil || flow.View() != (access.PairView{}) {
		t.Fatal("cancel", err)
	}
	if err := p.StartPairing(); err != nil {
		t.Fatal(err)
	}
	p.Close()
	for until := time.Now().Add(3 * time.Second); flow.View() != (access.PairView{}); time.Sleep(time.Millisecond) {
		if time.Now().After(until) {
			t.Fatal("code outlived its panel")
		}
	}
}

// A state that can't be read shows no code, so none may stay open.
func TestPanelReadFailureEndsCode(t *testing.T) {
	l, flow, server := panelLedger(t)
	defer flow.GrantWhile(t.Context())()
	if !server.apply(t.Context(), panelRequest{Action: "start"}).OK || flow.View().Code == "" {
		t.Fatal("no code")
	}
	ledger := filepath.Join(l.Policy.Dir, "access.dat")
	if err := os.Rename(ledger, ledger+".gone"); err != nil {
		t.Fatal(err)
	}
	failed := !server.apply(t.Context(), panelRequest{Action: "status"}).OK
	if err := os.Rename(ledger+".gone", ledger); err != nil {
		t.Fatal(err)
	}
	if !failed || flow.View().Code != "" {
		t.Fatal("unseen code stays open")
	}
}

// Condition 5. Locking the PC or changing the session ends the binding. That
// must end the code and a grant on its way, while the pipe still looks fine.
func TestPanelBindingCarriesGrants(t *testing.T) {
	for _, event := range []string{"none", "session", "service"} {
		t.Run(event, func(t *testing.T) {
			l, flow, server := panelLedger(t)
			user, err := windows.GetCurrentProcessToken().GetTokenUser()
			if err != nil {
				t.Fatal(err)
			}
			var session uint32
			if err := windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &session); err != nil || session == 0 || windows.GetCurrentProcessToken().IsElevated() {
				t.Skip("run under a standard interactive token")
			}
			handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, windows.GetCurrentProcessId())
			if err != nil {
				t.Fatal(err)
			}
			self, err := service.PinPeer(handle)
			windows.CloseHandle(handle)
			if err != nil {
				t.Fatal(err)
			}
			defer self.Close()
			bridge := new(service.Bridge)
			binding, err := bridge.Bind(self, session, user.User.Sid)
			if err != nil {
				t.Fatal(err)
			}
			ctx, stop := context.WithCancel(t.Context())
			defer stop()
			a, b := net.Pipe()
			done := make(chan error, 1)
			go func() { done <- server.bound(ctx, binding, a) }()
			p := newPanel(b, nil)
			defer p.Close()
			if err := p.StartPairing(); err != nil {
				t.Fatal(err)
			}
			_, v, _, err := p.Snapshot()
			if err != nil {
				t.Fatal(err)
			}
			exchange, err := l.Exchange("Test PC")
			if err != nil {
				t.Fatal(err)
			}
			listener, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			accepted := make(chan struct{})
			go func() {
				defer close(accepted)
				flow.Accept(ctx, listener, func(ctx context.Context, conn net.Conn, code string, begin func() error) (string, []byte, string, error) {
					name, key, check, err := exchange(ctx, conn, code, begin)
					if err != nil {
						t.Error("exchange", err)
					}
					switch event {
					case "session":
						// What a lock does: every binding ends at once.
						if _, err := bridge.Bind(self, session, user.User.Sid); err != nil {
							t.Error(err)
						}
					case "service":
						stop()
					}
					return name, key, check, err
				}, enroll.Complete)
			}()
			defer func() { stop(); <-accepted }()
			conn, err := net.Dial("tcp4", listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			if _, _, err := enroll.Client(t.Context(), conn, v.Code, enroll.Mac{MacID: "synthetic", Name: "Mac AB23", ClientKey: signer(t).PublicKey().Marshal()}); err != nil {
				t.Fatal(err)
			}
			err = enroll.Wait(t.Context(), conn)
			s, e := l.Policy.Snapshot()
			if e != nil {
				t.Fatal(e)
			}
			if event == "none" {
				if err != nil || len(s.Macs) != 1 || len(s.Notices) != 1 {
					t.Fatal("no grant", err)
				}
				return
			}
			if err == nil || len(s.Macs)+len(s.Notices) != 0 {
				t.Fatal("grant without a panel", err)
			}
			select {
			case <-done:
			case <-time.After(3 * time.Second):
				t.Fatal("panel outlived its binding")
			}
			if flow.View().Code != "" {
				t.Fatal("code outlived its panel")
			}
		})
	}
}

// The panel ends while one of its requests still runs, so nothing has cleaned
// up after it. The grant must depend on the panel itself.
func TestPanelEndStopsGrantDuringRequest(t *testing.T) {
	l, flow, server := panelLedger(t)
	exchange, err := l.Exchange("Test PC")
	if err != nil {
		t.Fatal(err)
	}
	ctx, lose := context.WithCancel(t.Context())
	defer lose()
	a, b := net.Pipe()
	defer b.Close()
	entered, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		server.serve(ctx, a, func(context.Context, panelRequest) (panelReply, error) {
			close(entered)
			<-release
			return panelReply{}, nil
		})
	}()
	if err := sendLocal(b, panelRequest{Action: "status"}); err != nil {
		t.Fatal(err)
	}
	<-entered
	if _, err := flow.Start(); err != nil {
		t.Fatal(err)
	}
	code := flow.View().Code
	lose()
	service, mac := net.Pipe()
	defer mac.Close()
	listener := &oneConn{conn: service, end: make(chan struct{})}
	accepted := make(chan struct{})
	go func() { defer close(accepted); flow.Accept(t.Context(), listener, exchange, enroll.Complete) }()
	if _, _, err := enroll.Client(t.Context(), mac, code, enroll.Mac{MacID: "synthetic", Name: "Mac AB23", ClientKey: signer(t).PublicKey().Marshal()}); err != nil {
		t.Fatal(err)
	}
	if enroll.Wait(t.Context(), mac) == nil {
		t.Error("granted without a panel")
	}
	if s, err := l.Policy.Snapshot(); err != nil || len(s.Macs)+len(s.Notices) != 0 {
		t.Error("stored without a panel", err)
	}
	close(release)
	<-done
	listener.Close()
	<-accepted
}

// A Mac keeps the ledger busy while the window asks for the state. The user
// cancels the code, so the channel must not wait as long as other requests.
func TestCancelDoesNotWaitForBusyLedger(t *testing.T) {
	t.Parallel()
	service, window := net.Pipe()
	defer service.Close()
	p := newPanel(window, nil)
	go p.Snapshot() // the service reads it and never answers
	var req panelRequest
	if receiveLocal(service, &req) != nil || req.Action != "status" {
		t.Fatal("no request in the way")
	}
	start := time.Now()
	if p.CancelPairing("ticket") == nil {
		t.Fatal("cancelled without an answer")
	}
	if d := time.Since(start); d > 6*time.Second {
		t.Fatal("code stays open", d)
	}
	<-p.Lost()
	if receiveLocal(service, &req) == nil {
		t.Fatal("service still has a panel")
	}
}

type oneConn struct {
	conn net.Conn
	end  chan struct{}
	once sync.Once
}

func (l *oneConn) Accept() (net.Conn, error) {
	if c := l.conn; c != nil {
		l.conn = nil
		return c, nil
	}
	<-l.end
	return nil, net.ErrClosed
}
func (l *oneConn) Close() error   { l.once.Do(func() { close(l.end) }); return nil }
func (l *oneConn) Addr() net.Addr { return &net.TCPAddr{} }

// The longest names must not keep the window with its Disconnect button from
// opening.
func TestPanelReplyHoldsEveryNotice(t *testing.T) {
	r := panelReply{OK: true, Prompt: &localView{}, Policy: access.State{Macs: map[string]access.Grant{}}}
	for i := range access.MaxNotices {
		id := strings.Repeat("x", 24) + strconv.Itoa(10+i)
		who := access.Principal{Device: id, Mac: id, Fingerprint: strings.Repeat("f", 50), Generation: id}
		name := strings.Repeat("\\", 256)
		r.Policy.Notices = append(r.Policy.Notices, access.Notice{Mac: who, Name: name, Made: time.Now(), Used: true})
		r.Policy.Macs[id] = access.Grant{Name: name, Label: name, Alias: name, Fingerprint: who.Fingerprint, Generation: id, Made: time.Now(), Waiting: time.Now()}
	}
	var b bytes.Buffer
	if err := sendLocal(&b, r); err != nil || b.Len() > maxNotice*3/4 {
		t.Fatal("reply too large", b.Len(), err)
	}
}

// The check value never leaves the service, not even to its own window.
func TestPanelReplyWithoutCheck(t *testing.T) {
	b, err := json.Marshal(panelReply{Prompt: &localView{}})
	if err != nil || strings.Contains(string(b), "Check") {
		t.Fatal("check value in the reply", err)
	}
}
