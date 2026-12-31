//go:build winrei_sync

package host

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/desktop"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"golang.org/x/sys/windows"
)

// A disposable WPF consumer. It tolerates a transient absence during a move
// and shares the file for deletion while it reads. Only the input is synced.
const liveCalculator = `
using System;
using System.IO;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Media;
using System.Windows.Media.Imaging;
using System.Windows.Threading;

class Calculator {
    [STAThread] static void Main(string[] args) {
        bool render = args.Length == 1 && args[0] == "render";
        int pid = System.Diagnostics.Process.GetCurrentProcess().Id;
        int last = 0;
        RenderOptions.ProcessRenderMode = System.Windows.Interop.RenderMode.SoftwareOnly;
        var result = new TextBlock { FontSize = 48, FontWeight = FontWeights.SemiBold,
            HorizontalAlignment = HorizontalAlignment.Center, VerticalAlignment = VerticalAlignment.Center };
        var panel = new Border { Child = result };
        var window = new Window { Width = 480, Height = 220, Foreground = Brushes.White,
            WindowStartupLocation = WindowStartupLocation.CenterScreen,
            ResizeMode = ResizeMode.NoResize, Content = panel };
        var timer = new DispatcherTimer { Interval = TimeSpan.FromMilliseconds(100) };
        timer.Tick += delegate {
            if (render && File.Exists("../release")) { window.Close(); return; }
            try {
                using (var stream = new FileStream("factor.txt", FileMode.Open, FileAccess.Read,
                        FileShare.ReadWrite | FileShare.Delete))
                using (var reader = new StreamReader(stream)) {
                    int factor = int.Parse(reader.ReadToEnd());
                    int total = 6 * factor;
                    if (last == total) return;
                    if (window.Title != "Live calculation - " + total) {
                        result.Text = "6 \u00d7 " + factor + " = " + total;
                        panel.Background = total < 50 ? Brushes.MidnightBlue : Brushes.Teal;
                        window.Title = "Live calculation - " + total;
                        return; // let the dispatcher paint before recording the panel
                    }
                    if (render) {
                        panel.UpdateLayout();
                        if (panel.ActualWidth < 1 || panel.ActualHeight < 1) return;
                        var image = new RenderTargetBitmap((int)panel.ActualWidth, (int)panel.ActualHeight,
                            96, 96, PixelFormats.Pbgra32);
                        image.Render(panel);
                        var png = new PngBitmapEncoder();
                        png.Frames.Add(BitmapFrame.Create(image));
                        string path = "../" + pid + "-" + total + ".png";
                        using (var file = File.Create(path + ".tmp")) png.Save(file);
                        File.Move(path + ".tmp", path);
                    }
                    last = total;
                }
            } catch (IOException) {}
        };
        timer.Start();
        new Application().Run(window);
    }
}`

func TestLiveSyncWindow(t *testing.T) {
	if os.Getenv("WINREI_TEST_EVIDENCE") == "" {
		t.Skip("set WINREI_TEST_EVIDENCE to an empty directory to capture the synthetic window")
	}
	if err := desktop.Ready(); err != nil {
		t.Skip("no interactive desktop for live window capture:", err)
	}
	dir := t.TempDir()
	src, app := filepath.Join(dir, "Calculator.cs"), filepath.Join(dir, "Calculator.exe")
	if err := os.WriteFile(src, []byte(liveCalculator), 0600); err != nil {
		t.Fatal(err)
	}
	fx := filepath.Join(os.Getenv("SystemRoot"), "Microsoft.NET", "Framework64", "v4.0.30319")
	cmd := exec.Command(filepath.Join(fx, "csc.exe"), "/nologo", "/target:winexe", "/out:"+app,
		"/lib:"+filepath.Join(fx, "WPF"), "/r:WindowsBase.dll,PresentationCore.dll,PresentationFramework.dll,System.Xaml.dll", src)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile calculator: %s %v", b, err)
	}

	l := newLoopback(t, "calculator")
	l.req.Program, l.req.Args = app, nil
	elevated := windows.GetCurrentProcessToken().IsElevated()
	if elevated {
		l.req.Args = []string{"render"}
	}
	path := l.req.Dir + "/factor.txt"
	l.in = Input{Files: []workspace.File{fileOf(path, []byte("7"))}, Payload: map[string][]byte{path: []byte("7")}}
	l.req.InputID = workspace.InputID(l.in.Files)
	p := l.connect("workspace", "foreground", "live", "desktop", v1.SyncCapability)
	lease := p.syncInput()
	r := p.call("start", &v1.Start{Request: l.req, Mode: "gui", LeaseID: lease.LeaseID}).(*contract.Result)
	job := l.admitted()
	defer killLive(job)
	if r.State != contract.Running || r.RunID != job.ID() {
		t.Fatal("no running calculator")
	}
	p.call("close", lease)
	target := v1.Target{Key: r.Key, RunID: r.RunID}
	selection := v1.Selection{Target: target}
	root := filepath.Join(l.h.base(l.who, l.req.Key), "work")
	capture := func(total string) []byte {
		t.Helper()
		if elevated {
			// Elevated windows must remain inaccessible to WinRei. Verify
			// refusal separately from this synthetic app's own output.
			p.receive(p.send("windows", &target), "unavailable")
			path := filepath.Join(root, fmt.Sprintf("%d-%s.png", job.child.Process().Pid, total))
			for end := time.Now().Add(10 * time.Second); job.running() && time.Now().Before(end); time.Sleep(75 * time.Millisecond) {
				if data, err := os.ReadFile(path); err == nil {
					t.Log("WPF self-render", total, "same PID, elevated, Host capture unavailable")
					return data
				}
			}
			t.Fatal("missing WPF self-render", total)
		}
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(75 * time.Millisecond) {
			// The WPF startup window can disappear during enumeration.
			// Only retry this read until the first stable window is known.
			request := p.send("windows", &target)
			reply, err := v1.Read(p.ch)
			if err != nil || !request.Match(reply) {
				t.Fatal("window reply", err)
			}
			if selection.WindowID == "" && reply.Fault == "unavailable" {
				continue
			}
			if reply.Fault != "" {
				t.Fatal("window list", reply.Fault)
			}
			list := reply.Body.(*v1.List)
			if len(list.Windows) != 1 || list.Windows[0].Title != "Live calculation - "+total {
				continue
			}
			if selection.WindowID != "" && selection.WindowID != list.Windows[0].ID {
				t.Fatal("the original window was replaced")
			}
			selection.WindowID = list.Windows[0].ID
			time.Sleep(350 * time.Millisecond)
			slot := p.call("capture", &selection).(*v1.Image).PNG
			data := p.objects().Download(slot.Token)
			if slot.Verify(bytes.NewReader(data)) != nil {
				t.Fatal("capture digest mismatch")
			}
			t.Log("Host capture", total, "in the managed calculator window")
			return data
		}
		session, err := l.h.Bind(l.who)
		if err != nil {
			t.Fatal(err)
		}
		wins, err := session.List(target.Key, target.RunID)
		t.Fatal("missing calculator result", total, "running", job.running(), "window count", len(wins), err)
		return nil
	}
	check := func(label, total string) {
		t.Helper()
		img := checkPNG(t, capture(total), label)
		b := img.Bounds()
		red, green, blue, _ := img.At(b.Dx()/8, b.Dy()/2).RGBA()
		if red > 60<<8 || blue < 70<<8 || (green > 80<<8) != (total == "54") {
			t.Fatal("stale or blank result panel", total)
		}
	}
	check("live-before", "42")
	q := l.connect("workspace", v1.SyncCapability)
	lease = q.call("sync", &v1.Sync{Target: target}).(*v1.Lease)
	next := fileOf(path, []byte("9"))
	files := []workspace.File{next}
	inspect := &v1.Inspect{LeaseID: lease.LeaseID, Files: files}
	view := q.call("inspect", inspect).(*v1.Inventory)
	slot := q.call("stage", &v1.Transfer{LeaseID: lease.LeaseID, SnapshotID: view.SnapshotID, File: next}).(*v1.Slot)
	q.objects().Upload(slot.Token, []byte("9"))
	q.call("commit", &v1.Commit{LeaseID: lease.LeaseID, SnapshotID: view.SnapshotID, InputID: workspace.InputID(files)})
	got := q.call("inspect", inspect).(*v1.Inventory)
	if len(got.Current) != 1 || got.Current[0] != next || len(got.Owned) != 1 || got.Owned[0] != next {
		t.Fatal("factor differs after transfer")
	}
	q.call("close", lease)
	check("live-after", "54")
	if elevated {
		if err := os.WriteFile(filepath.Join(root, "release"), nil, 0600); err != nil {
			t.Fatal(err)
		}
		select {
		case <-job.Done():
		case <-time.After(5 * time.Second):
			t.Fatal("calculator did not exit")
		}
	} else if result := p.call("cancel", &target).(*contract.Result); result.Exit == nil {
		t.Fatal("unconfirmed calculator exit")
	}
	if end, err := job.Wait(); err != nil || end.Exit == nil || end.Exit.Code != 0 {
		t.Fatal("calculator did not close cleanly")
	}
}
