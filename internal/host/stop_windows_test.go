package host

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/local"
	"golang.org/x/sys/windows"
)

func background(p *peer, id, workspace string) *v1.Target {
	p.t.Helper()
	p.req.RequestID, p.req.WorkspaceID = id, workspace
	lease := p.syncInput()
	r := p.call("start", &v1.Start{LeaseID: lease.LeaseID, Request: p.req, Mode: "background"}).(*contract.Result)
	if r.RunID == "" || p.hello.CheckResult(p.req, nil, *r) != nil {
		p.t.Fatal("not started", r.State)
	}
	p.call("close", lease)
	return &v1.Target{Key: r.Key, RunID: r.RunID}
}

// A program without a window ignores cancel. Stop ends that run alone, and
// the workspace is free as soon as the reply arrives.
func TestV1StopConsoleProgram(t *testing.T) {
	l := newLoopback(t, "wait")
	p := l.connect("workspace", "foreground", "live", "force")
	other := background(p, "other", "elsewhere")
	mine := background(p, "mine", "here")
	_, kept, err := l.h.Lookup(l.who, other.Key)
	if err != nil || kept == nil {
		t.Fatal("no second run", err)
	}
	defer func() { kept.child.StopFamily(); <-kept.Done() }()

	if r := p.call("cancel", mine).(*contract.Result); r.State != "running" || r.Exit != nil {
		t.Fatal("cancel must not force", r.State)
	}
	p.receive(p.send("stop", &v1.Target{Key: mine.Key, RunID: other.RunID}), "stale")
	if l.ledger.Pause(true) != nil {
		t.Fatal("pause")
	}
	p.receive(p.send("stop", mine), "paused")
	if l.ledger.Pause(false) != nil {
		t.Fatal("resume")
	}
	start := time.Now()
	r := p.call("stop", mine).(*contract.Result)
	if r.State != contract.Exited || r.Exit == nil || r.RunID != mine.RunID || p.hello.CheckResult(p.req, nil, *r) != nil {
		t.Fatal("unconfirmed stop", r.State)
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Fatal("slow stop", took)
	}
	p.call("close", p.acquire())
	// Again, on a run that is already gone.
	if again := p.call("stop", mine).(*contract.Result); again.State != contract.Exited || again.Exit == nil || again.Exit.Code != r.Exit.Code || again.Exit.Elapsed != r.Exit.Elapsed {
		t.Fatal("changed a recorded exit", again.State)
	}
	if now, live, err := l.h.Lookup(l.who, other.Key); err != nil || live != kept || now.Exit != nil {
		t.Fatal("ended an unrelated run", err)
	}
	// Workspace names belong to one Mac. Another one finds nothing here.
	stranger := l.who
	stranger.Mac = "stranger"
	if l.h.vacant(stranger, mine.Key) {
		t.Fatal("answered another grant")
	}
}

// A foreground run outlives its connection. The next one sees it running
// without knowing a run ID, and can end it.
func TestV1StopLostForeground(t *testing.T) {
	l := newLoopback(t, "wait")
	p := l.connect("workspace", "foreground", "live")
	lease := p.syncInput()
	p.send("start", &v1.Start{LeaseID: lease.LeaseID, Request: p.req, Mode: "foreground"})
	job := l.admitted()
	defer func() { job.child.StopFamily(); <-job.Done() }()
	p.conn.Close()
	q := l.connect("foreground", "live")
	r := q.call("lookup", &v1.Lookup{Key: p.req.Key, InputID: p.req.InputID}).(*contract.Result)
	if r.State != "running" || r.RunID != job.ID() || r.Exit != nil {
		t.Fatal("lost the run", r.State)
	}
	q.conn.Close()
	// Without live the Host may not claim that anything runs.
	q = l.connect("foreground")
	if r := q.call("lookup", &v1.Lookup{Key: p.req.Key, InputID: p.req.InputID}).(*contract.Result); r.State != contract.Unknown {
		t.Fatal(r.State)
	}
	q.conn.Close()
	q = l.connect("workspace", "foreground", "live", "force")
	stopped := q.call("stop", &v1.Target{Key: p.req.Key, RunID: r.RunID}).(*contract.Result)
	if stopped.State != contract.Exited || stopped.Exit == nil || q.hello.CheckResult(p.req, r, *stopped) != nil {
		t.Fatal("unconfirmed stop", stopped.State)
	}
	q.call("close", q.acquire())
}

// The command has returned but a child still holds the workspace.
func TestV1StopRemainingChildren(t *testing.T) {
	l := newLoopback(t, "spawn")
	p := l.connect("workspace", "foreground", "live", "force")
	lease := p.syncInput()
	first := p.call("start", &v1.Start{LeaseID: lease.LeaseID, Request: p.req, Mode: "foreground"}).(*contract.Result)
	p.call("close", lease)
	if first.Exit == nil || first.Exit.Code != 0 {
		t.Fatal("no direct exit", first.State)
	}
	p.receive(p.send("acquire", &v1.Acquire{DeviceID: p.who.Device, WorkspaceID: p.req.WorkspaceID}), "busy")
	target := &v1.Target{Key: first.Key, RunID: first.RunID}
	r := p.call("stop", target).(*contract.Result)
	if r.State != contract.Exited || r.Exit == nil || r.Exit.Code != 0 || r.Exit.Elapsed != first.Exit.Elapsed || p.hello.CheckResult(p.req, first, *r) != nil {
		t.Fatal("recorded exit changed", r.State)
	}
	p.call("close", p.acquire())
}

// A fence without a live run means that nobody can confirm anything.
func TestV1StopUnconfirmed(t *testing.T) {
	l := newLoopback(t, "exit-7")
	p := l.connect("workspace", "foreground", "live", "force")
	lease := p.syncInput()
	r := p.call("start", &v1.Start{LeaseID: lease.LeaseID, Request: p.req, Mode: "foreground"}).(*contract.Result)
	p.call("close", lease)
	if err := os.WriteFile(filepath.Join(l.h.base(l.who, r.Key), "active"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	got := p.call("stop", &v1.Target{Key: r.Key, RunID: r.RunID}).(*contract.Result)
	if got.State != contract.Unknown || got.Exit != nil || got.Reason != "unknown" {
		t.Fatal("claimed success", got.State)
	}
}

// The command had returned when the Host was lost with children still running.
// Only a restart of Windows shows that they are gone too.
func TestV1StopAfterRestart(t *testing.T) {
	l := newLoopback(t, "exit-7")
	p := l.connect("workspace", "foreground", "live", "force")
	lease := p.syncInput()
	r := p.call("start", &v1.Start{LeaseID: lease.LeaseID, Request: p.req, Mode: "foreground"}).(*contract.Result)
	p.call("close", lease)
	path := filepath.Join(l.h.base(l.who, r.Key), "active")
	if err := local.Write(path, executionFence{Key: r.Key, RunID: r.RunID, InputID: r.VerifiedInputID, Reserved: true, Boot: bootSequence(), Uptime: windows.DurationSinceBoot()}); err != nil {
		t.Fatal(err)
	}
	target := &v1.Target{Key: r.Key, RunID: r.RunID}
	if got := p.call("stop", target).(*contract.Result); got.State != contract.Unknown || got.Exit != nil {
		t.Fatal("claimed that the children ended", got.State)
	}
	afterRestart(t, path)
	if got := p.call("stop", target).(*contract.Result); got.State != contract.Exited || got.Exit == nil || got.Exit.Code != 7 {
		t.Fatal("still unconfirmed after a restart", got.State)
	}
	p.call("close", p.acquire())
}

func TestV1AddedOperationsNeedConsent(t *testing.T) {
	l := newLoopback(t, "exit-7")
	p := l.connect("workspace", "foreground", "live") // an older Mac
	p.receive(p.send("stop", &v1.Target{Key: l.req.Key, RunID: "RUN"}), "unsupported")
	p.receive(p.send("label", &v1.Label{Name: "Mac"}), "unsupported")
}

func TestV1Label(t *testing.T) {
	l := newLoopback(t, "exit-7")
	p := l.connect("label")
	grant := func() access.Grant {
		t.Helper()
		s, err := l.ledger.Snapshot()
		if err != nil {
			t.Fatal(err)
		}
		return s.Macs[l.who.Mac]
	}
	for _, name := range []string{"", " Mac", "a\nb", "Mac\u202e"} {
		p.receive(p.send("label", &v1.Label{Name: name}), "invalid")
	}
	for _, name := range []string{"Synthetic One", "합성 Mac"} {
		p.call("label", &v1.Label{Name: name})
		if g := grant(); g.Label != name || g.Name != "Synthetic Mac" || g.Alias != "" {
			t.Fatal("not stored", g.Label)
		}
	}
	panel := &PanelServer{policy: l.ledger}
	rename := func(name string) bool {
		return panel.apply(t.Context(), panelRequest{Action: "rename", Mac: l.who, Name: name}).OK
	}
	if !rename("Owner name") || rename("bad\nname") || panel.apply(t.Context(), panelRequest{Action: "remove", Mac: l.who, Name: "x"}).OK {
		t.Fatal("panel rename")
	}
	p.call("label", &v1.Label{Name: "Synthetic Two"})
	if g := grant(); g.Alias != "Owner name" || g.Label != "Synthetic Two" {
		t.Fatal("owner's name replaced", g.Alias)
	}
	if !rename("") || grant().Alias != "" {
		t.Fatal("not cleared")
	}
	if l.ledger.Pause(true) != nil {
		t.Fatal("pause")
	}
	p.receive(p.send("label", &v1.Label{Name: "While paused"}), "paused")
	if !rename("Local while paused") {
		t.Fatal("a local name is not remote work")
	}
	if l.ledger.Pause(false) != nil {
		t.Fatal("resume")
	}
	for _, dir := range []string{l.ledger.Dir, l.h.Policy.Dir} {
		filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err == nil && d.Type().IsRegular() {
				if b, _ := os.ReadFile(path); bytes.Contains(b, []byte("Synthetic")) {
					t.Error("name in plain text", d.Name())
				}
			}
			return nil
		})
	}
	stranger := l.who
	stranger.Generation = "another"
	if l.ledger.SetLabel(stranger, "Mac") == nil || l.ledger.SetAlias(stranger, "Mac") == nil {
		t.Fatal("renamed another approval")
	}
	if l.ledger.RevokeEnrollment(l.who) != nil || grant() != (access.Grant{}) {
		t.Fatal("name outlived the grant")
	}
}
