package host

import (
	"bytes"
	"context"
	"errors"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestLocalNoticeStrict(t *testing.T) {
	var b bytes.Buffer
	if sendLocal(&b, strings.Repeat("x", maxNotice)) == nil || b.Len() != 0 {
		t.Fatal("oversize")
	}
	for _, bad := range [][]byte{nil, {0, 0, 0, 0}, {0, 1, 0, 1}, {0, 0, 0, 2, '{'}} {
		if receiveLocal(bytes.NewReader(bad), &panelRequest{}) == nil {
			t.Fatal("accepted invalid frame")
		}
	}
	if sendLocal(&b, map[string]string{"Action": "accept", "Key": "untrusted"}) != nil || receiveLocal(&b, &panelRequest{}) == nil {
		t.Fatal("accepted untrusted identity")
	}
}

func TestWorkerAttachDeadline(t *testing.T) {
	stalled := boundAttach(5*time.Millisecond, func(ctx context.Context) (WorkerPipes, error) {
		<-ctx.Done()
		return WorkerPipes{}, ctx.Err()
	})
	if _, err := stalled(t.Context()); err == nil {
		t.Fatal("unbounded attach")
	}
	var lifetime context.Context
	a, b := net.Pipe()
	defer b.Close()
	attached, err := boundAttach(100*time.Millisecond, func(ctx context.Context) (WorkerPipes, error) {
		lifetime = ctx
		return WorkerPipes{a, a, a}, nil
	})(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer attached.close()
	select {
	case <-lifetime.Done():
		t.Fatal("attach timer leaked into session")
	case <-time.After(125 * time.Millisecond):
	}
	attached.close()
	select {
	case <-lifetime.Done():
	case <-time.After(time.Second):
		t.Fatal("lost session lifetime")
	}
	if _, _, err := AcceptWorker(t.Context(), nil, nil, nil, 0); err == nil {
		t.Fatal("no launch channel")
	}
	if RunResident(t.Context(), "", nil) == nil {
		t.Fatal("untrusted resident")
	}
}

func TestWorkerNoticesSerialized(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	notify := notifier(a)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if notify(ctx, PipeNames{}) == nil {
		t.Fatal("queued stale request")
	}
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Go(func() {
			id := strconv.Itoa(i)
			if err := notify(t.Context(), PipeNames{id, id, id}); err != nil {
				t.Error(err)
			}
		})
	}
	seen := map[string]bool{}
	b.SetReadDeadline(time.Now().Add(3 * time.Second))
	for range 16 {
		var n PipeNames
		if receiveLocal(b, &n) != nil || n.Control == "" || n.Control != n.Objects || n.Objects != n.Grants || seen[n.Grants] {
			t.Fatal("interleaved notices")
		}
		seen[n.Grants] = true
	}
	wg.Wait()
}

func TestPanelAuthorityOverLocalPipe(t *testing.T) {
	h, who, _, _ := fixture(t, "stdout")
	flow := &access.Consent{} // no provider
	p := &PanelServer{policy: h.Policy, flow: flow}
	a, b := net.Pipe()
	done := make(chan error, 1)
	go func() {
		done <- p.serve(t.Context(), a, func(ctx context.Context, r panelRequest) (panelReply, error) { return p.apply(ctx, r), nil })
	}()
	c := newPanel(b, nil)
	defer c.Close()
	state, prompt, _, err := c.Snapshot()
	if err != nil || prompt != nil || state.Macs[who.Mac].Generation != who.Generation {
		t.Fatal("wrong ledger", err)
	}
	if c.StartPairing() == nil || c.DecidePairing("unknown", true) == nil {
		t.Fatal("unsupported approval")
	}
	wrong := who
	wrong.Generation = "old"
	if c.Revoke(wrong) == nil {
		t.Fatal("revoked replacement")
	}
	if c.SetPaused(true) != nil {
		t.Fatal("pause")
	}
	s, _, _, err := c.Snapshot()
	if err != nil || !s.Paused {
		t.Fatal("pause not visible")
	}
	if c.SetPaused(false) != nil || c.Revoke(who) != nil {
		t.Fatal("revoke")
	}
	s, _, _, err = c.Snapshot()
	if err != nil || s.Paused || len(s.Macs) != 0 {
		t.Fatal("unconfirmed change")
	}
	c.ready = func() error { return errors.New("locked") }
	if !errors.Is(c.SetPaused(false), service.ErrHelper) {
		t.Fatal("used locked helper")
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("UI pipe left open")
	}
}

func TestPanelDisconnectionDuringDecision(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	p := &PanelServer{flow: &access.Consent{}}
	entered := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- p.serve(t.Context(), a, func(ctx context.Context, r panelRequest) (panelReply, error) {
			close(entered)
			<-ctx.Done()
			return panelReply{}, ctx.Err()
		})
	}()
	if sendLocal(b, panelRequest{Action: "resume"}) != nil {
		t.Fatal("send")
	}
	<-entered
	b.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("lost UI disconnect")
	}
}

func TestLostPanelReplyIsNotRetried(t *testing.T) {
	a, b := net.Pipe()
	c := newPanel(b, nil)
	defer c.Close()
	seen := make(chan error, 1)
	go func() {
		defer a.Close()
		var req panelRequest
		err := receiveLocal(a, &req)
		if req.Action != "accept" {
			err = io.ErrUnexpectedEOF
		}
		seen <- err
	}()
	if c.DecidePairing("ticket", true) == nil || <-seen != nil {
		t.Fatal("accepted unknown result")
	}
	if c.StartPairing() == nil {
		t.Fatal("reused failed channel")
	}
}

// The window must learn at once, without asking, that its channel is gone.
func TestPanelLost(t *testing.T) {
	for name, end := range map[string]func(*Panel, net.Conn){
		"service": func(_ *Panel, service net.Conn) { service.Close() },
		"locked": func(p *Panel, _ net.Conn) {
			p.ready = func() error { return errors.New("locked") }
			p.SetPaused(true)
		},
		"unasked": func(_ *Panel, service net.Conn) {
			sendLocal(service, panelReply{OK: true})
			sendLocal(service, panelReply{OK: true})
		},
	} {
		t.Run(name, func(t *testing.T) {
			a, b := net.Pipe()
			defer a.Close()
			p := newPanel(b, nil)
			defer p.Close()
			select {
			case <-p.Lost():
				t.Fatal("lost too early")
			case <-time.After(20 * time.Millisecond):
			}
			end(p, a)
			select {
			case <-p.Lost():
			case <-time.After(3 * time.Second):
				t.Fatal("dead panel not reported")
			}
			if !errors.Is(p.SetPaused(true), service.ErrHelper) {
				t.Fatal("dead panel used")
			}
		})
	}
}
