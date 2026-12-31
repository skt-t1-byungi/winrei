//go:build winrei_uia

package host

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPhysicalFrame(t *testing.T) {
	f := &visualFrame{id: "F", expires: time.Now().Add(time.Minute), bounds: v1.Rect{X: -500, Y: 235, Width: 200, Height: 400}}
	q := v1.Interaction{Kind: "drag", Input: v1.Input{CaptureID: "F", X: 1, Y: 2, ToX: 199, ToY: 399}}
	if a, b, err := f.points(q); err != nil || a != image.Pt(-499, 237) || b != image.Pt(-301, 634) {
		t.Fatal(a, b, err)
	}
	for _, mutate := range []func(*v1.Interaction){
		func(q *v1.Interaction) { q.Input.X = 200 }, func(q *v1.Interaction) { q.Input.ToY = 400 },
		func(q *v1.Interaction) { q.Input.CaptureID = "G" }, func(q *v1.Interaction) { q.Selection.Target.RunID = "R2" },
		func(q *v1.Interaction) { q.Selection.WindowID = "W2" }, func(q *v1.Interaction) { f.expires = time.Now() },
	} {
		other := q
		mutate(&other)
		if _, _, err := f.points(other); err == nil {
			t.Fatal("unsafe point")
		}
	}
}

func TestPhysicalDesktop(t *testing.T) {
	if os.Getenv("WINREI_TEST_INPUT") != "1" {
		t.Skip("requires an isolated unlocked Windows test desktop")
	}
	exe := filepath.Join(t.TempDir(), "Canvas.exe")
	fx := filepath.Join(os.Getenv("SystemRoot"), "Microsoft.NET", "Framework64", "v4.0.30319")
	cmd := exec.Command(filepath.Join(fx, "csc.exe"), "/nologo", "/target:winexe", "/codepage:65001", "/out:"+exe, "/lib:"+filepath.Join(fx, "WPF"), "/r:WindowsBase.dll,PresentationCore.dll,PresentationFramework.dll,System.Xaml.dll", filepath.Join("..", "..", "testdata", "uia", "Canvas.cs"))
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s %v", b, err)
	}
	b, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("fixture SHA256=%x", sha256.Sum256(b))
	for _, name := range strings.Fields("see0 see1 see2") {
		if !t.Run(name, func(t *testing.T) { checkCanvas(t, exe, name) }) {
			break
		}
	}
}

type canvasTest struct {
	*peer
	sel       v1.Selection
	dir, name string
}

func (a *canvasTest) text(file string) string {
	b, _ := os.ReadFile(filepath.Join(a.dir, file+".txt"))
	return string(b)
}
func (a *canvasTest) wait(file, event string) string {
	a.t.Helper()
	for until := time.Now().Add(6 * time.Second); time.Now().Before(until); time.Sleep(10 * time.Millisecond) {
		for _, line := range strings.Split(a.text(file), "\n") {
			if strings.HasPrefix(line, event+" ") {
				return line
			}
		}
	}
	a.t.Fatalf("%s missing %s", file, event)
	return ""
}
func (a *canvasTest) shot(label string, area v1.Rect) (*v1.Shot, image.Image) {
	a.t.Helper()
	time.Sleep(200 * time.Millisecond)
	req := v1.Snapshot{Selection: a.sel, Region: area}
	r := a.call("snapshot", &req).(*v1.Shot)
	data := a.objects().Download(r.PNG.Token)
	if !req.Accepts(r) || r.PNG.Verify(bytes.NewReader(data)) != nil {
		a.t.Fatal("invalid frame")
	}
	img := checkPNG(a.t, data, a.name+"-"+label)
	if img.Bounds().Dx() != int(r.Bounds.Width) || img.Bounds().Dy() != int(r.Bounds.Height) {
		a.t.Fatal("size mismatch")
	}
	a.t.Log("frame", label, r.Bounds)
	return r, img
}

func checkCanvas(t *testing.T, exe, name string) {
	mode, launch, layout := "normal", "input", "0"
	if strings.ContainsAny(name, "012") {
		layout = name[len(name)-1:]
	}
	if name == "fake" {
		mode = "false-success"
	}
	if name == "wrong" {
		mode = "wrong"
	}
	if name == "denied" {
		launch = "gui"
	}
	if name == "observe" || strings.HasPrefix(name, "see") {
		launch = "control"
	}
	l := newLoopback(t, "board-"+name)
	l.req.Program, l.req.Args = exe, []string{"qa-" + name, mode, layout}
	caps := []string{"workspace", "foreground", "live", "desktop", v1.ControlCapability, v1.InputCapability}
	p := l.connect(caps...)
	lease := p.syncInput()
	r := p.call("start", &v1.Start{Request: l.req, Mode: launch, LeaseID: lease.LeaseID}).(*contract.Result)
	if r.State != contract.Running {
		t.Fatal(r.State)
	}
	j := l.admitted()
	t.Cleanup(func() { killLive(j) })
	p.call("close", lease)
	a := &canvasTest{p, v1.Selection{Target: v1.Target{Key: r.Key, RunID: r.RunID}}, filepath.Join(l.h.base(l.who, l.req.Key), "work", l.req.Dir), name}
	defer func() {
		for _, file := range []string{"events", "saved", "decoy", "reopen"} {
			if s := a.text(file); s != "" {
				if out := os.Getenv("WINREI_TEST_EVIDENCE"); out != "" {
					if err := os.WriteFile(filepath.Join(out, name+"-"+file+".txt"), []byte(s), 0600); err != nil {
						t.Error(err)
					}
				}
				t.Logf("%s %d lines", file, strings.Count(s, "\n"))
			}
		}
	}()
	ready := a.wait("events", "ready")
	t.Log(ready)
	list := p.call("windows", &a.sel.Target).(*v1.List)
	if len(list.Windows) != 1 || !strings.HasPrefix(list.Windows[0].Title, "벡터 편집기") {
		t.Fatal("unexpected target")
	}
	a.sel.WindowID = list.Windows[0].ID
	t.Log(fmt.Sprint("geometry ", list.Windows[0].Bounds))
	a.shot("before", v1.Rect{})
}
