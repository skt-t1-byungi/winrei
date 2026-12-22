package host

import (
	"bytes"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
)

// Exercise the real MyGo preview via the same pinned connection as the
// transfer. Reconnect and relist between selecting and using the window.
func TestV1DesktopLoopback(t *testing.T) {
	if os.Getenv("WINREI_TEST_SELF") != "1" {
		t.Skip("requires the unlocked test desktop and Go module cache")
	}
	t.Setenv("GOPROXY", "off")
	t.Setenv("MYGO_AUTOMATION", "")
	app := filepath.Join(t.TempDir(), "preview.exe")
	if b, err := exec.Command("go", "build", "-mod=readonly", "-tags", "e2e", "-ldflags", "-H windowsgui", "-o", app, "./hostui/preview").CombinedOutput(); err != nil {
		t.Fatal(err, string(b))
	}
	l := newLoopback(t, "gui-en")
	l.req.Program = app
	caps := []string{"workspace", "foreground", "live", "desktop", "replace"}
	p := l.connect(caps...)
	var last *v1.Selection
	for _, lang := range []string{"en", "ko"} {
		l.req.RequestID = "gui-" + lang
		l.req.Args = []string{"setup", lang}
		var lease *v1.Lease
		if last == nil {
			lease = p.syncInput()
		} else {
			replace := v1.Replacement{Incumbent: last.Target, Dir: l.req.Dir, Program: l.req.Program}
			lease = p.syncLease(p.call("acquire", &v1.Acquire{DeviceID: l.req.DeviceID, WorkspaceID: l.req.WorkspaceID, Replace: &replace}).(*v1.Lease))
		}
		r := p.call("start", &v1.Start{Request: l.req, Mode: "gui", LeaseID: lease.LeaseID}).(*contract.Result)
		if r.State != "running" || p.hello.CheckResult(l.req, nil, *r) != nil {
			t.Fatal("missing live evidence", r.State)
		}
		_, j, err := l.h.Lookup(l.who, r.Key)
		if err != nil || j == nil {
			t.Fatal("lost job")
		}
		t.Cleanup(func() {
			select {
			case <-j.Done():
				return
			default:
				j.child.Process().Kill()
				<-j.Done()
			}
		})
		p.call("close", lease)
		if last != nil {
			p.receive(p.send("capture", last), "stale")
		}
		target := v1.Target{Key: r.Key, RunID: r.RunID}
		var id string
		for until := time.Now().Add(5 * time.Second); time.Now().Before(until); time.Sleep(50 * time.Millisecond) {
			list := p.call("windows", &target).(*v1.List)
			if len(list.Windows) == 1 && list.Windows[0].Title == "WinRei Host QA" {
				id = list.Windows[0].ID
				break
			}
		}
		if id == "" {
			t.Fatal("no preview window")
		}
		p.conn.Close()
		p = l.connect(caps...)
		again := p.call("windows", &target).(*v1.List)
		if len(again.Windows) != 1 || again.Windows[0].ID != id {
			t.Fatal("selection changed on relist")
		}
		last = &v1.Selection{Target: target, WindowID: id}
		p.call("place", &v1.Placement{Selection: *last, Bounds: v1.Rect{X: 70, Y: 80, Width: 624, Height: 504}})
		time.Sleep(300 * time.Millisecond)
		shot := p.call("capture", last).(*v1.Image)
		data := p.objects().Download(shot.PNG.Token)
		if shot.PNG.Verify(bytes.NewReader(data)) != nil {
			t.Fatal("PNG digest mismatch")
		}
		im, err := png.Decode(bytes.NewReader(data))
		if err != nil || im.Bounds().Dx() != 624 || im.Bounds().Dy() != 504 {
			t.Fatal("unexpected image size", err)
		}
		t.Logf("%s %dx%d %d bytes via SFTP", lang, im.Bounds().Dx(), im.Bounds().Dy(), len(data))
		if dir := os.Getenv("WINREI_TEST_EVIDENCE"); dir != "" {
			f, err := os.OpenFile(filepath.Join(dir, "v1-"+lang+".png"), os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
			if err != nil {
				t.Fatal(err)
			}
			_, err = f.Write(data)
			if f.Close() != nil || err != nil {
				t.Fatal("cannot save evidence")
			}
		}
	}
	result := p.call("cancel", &last.Target).(*contract.Result)
	if result.Exit == nil || result.Exit.Code != 0 {
		t.Fatal("unconfirmed graceful close", result.State)
	}
	p.receive(p.send("capture", last), "stale")

	// A forced stop also lets a window close first and keep its own exit code.
	p.conn.Close()
	p = l.connect("workspace", "foreground", "live", "desktop", "force")
	l.req.RequestID, l.req.Args = "gui-stop", []string{"setup", "en"}
	p.req = l.req
	lease := p.syncInput()
	r := p.call("start", &v1.Start{Request: l.req, Mode: "gui", LeaseID: lease.LeaseID}).(*contract.Result)
	p.call("close", lease)
	target := v1.Target{Key: r.Key, RunID: r.RunID}
	for until := time.Now().Add(5 * time.Second); len(p.call("windows", &target).(*v1.List).Windows) == 0; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(until) {
			t.Fatal("no window to close")
		}
	}
	stopped := p.call("stop", &target).(*contract.Result)
	if stopped.State != contract.Exited || stopped.Exit == nil || stopped.Exit.Code != 0 {
		t.Fatal("window was not asked to close first", stopped.State)
	}
	p.call("close", p.acquire())
}
