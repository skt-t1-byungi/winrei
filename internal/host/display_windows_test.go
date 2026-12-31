package host

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"github.com/skt-t1-byungi/winrei/internal/platform/windows/desktop"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"golang.org/x/sys/windows"
)

// The WPF of Windows PowerShell needs no SDK. The window turns from red to
// green on request and says when it has done so.
const wpfWindow = `Add-Type -AssemblyName PresentationFramework
$w = New-Object System.Windows.Window
$w.Title = 'WPF sample'; $w.Width = 420; $w.Height = 200
$w.Background = 'Red'; $w.Content = 'Sample'
$t = New-Object System.Windows.Threading.DispatcherTimer
$t.Interval = [TimeSpan]::FromMilliseconds(50)
$t.add_Tick({ if (Test-Path go) { $w.Background = 'Lime'; $t.Stop(); Set-Content done 1 } })
$t.Start()
[void]$w.ShowDialog()
`

// WPF draws nothing while the display is off. A window that opened then has no
// content, and one that was drawn before still offers its old image.
func TestCaptureWithDisplayOff(t *testing.T) {
	if os.Getenv("WINREI_TEST_DESKTOP") != "1" {
		t.Skip("set WINREI_TEST_DESKTOP=1 to turn the display off and on")
	}
	h, who, r, _ := fixture(t, "display")
	path := r.Dir + "/window.ps1"
	in := Input{Files: []workspace.File{fileOf(path, []byte(wpfWindow))}, Payload: map[string][]byte{path: []byte(wpfWindow)}}
	r.InputID = workspace.InputID(in.Files)
	r.Program, r.Args = "powershell.exe", []string{"-NoProfile", "-STA", "-ExecutionPolicy", "Bypass", "-File", "window.ps1"}

	displayOff(t)
	j, res, err := h.Start(who, r, in, Options{GUI: true})
	if err != nil {
		t.Fatal(res.State, err)
	}
	t.Cleanup(func() { killLive(j) })
	s, err := h.Bind(who)
	if err != nil {
		t.Fatal(err)
	}
	w := appWindow(t, s, j, "WPF sample")
	capture := func(label string, want color.RGBA) {
		t.Helper()
		if !desktop.DisplayOff() {
			t.Skip("somebody uses this PC")
		}
		start := time.Now()
		img := captureWindow(t, s, w.Ref, label)
		t.Logf("%s after %v", label, time.Since(start).Round(time.Millisecond))
		size := img.Bounds().Size()
		if got := color.RGBAModel.Convert(at(img, size.X-30, size.Y-30)); got != want {
			t.Fatal(label, "is not current", got)
		}
		if desktop.DisplayOff() {
			t.Fatal("display still off")
		}
		// The border for resizing is invisible, so it is not in the image.
		if !fits(size, w) || size.X == w.Width || dark(at(img, 0, size.Y/2)) || dark(at(img, size.X-1, size.Y/2)) || dark(at(img, size.X/2, size.Y-1)) {
			t.Fatal("invisible border in the image", size, w.Width, w.Height)
		}
	}
	capture("opened-while-off", color.RGBA{255, 0, 0, 255})
	displayOff(t)
	dir := filepath.Join(h.base(who, r.Key), "work", r.Dir)
	if err := os.WriteFile(filepath.Join(dir, "go"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(dir, "done")); err == nil {
			break
		}
		if time.Now().After(end) {
			t.Fatal("app did not change its window")
		}
	}
	capture("changed-while-off", color.RGBA{0, 255, 0, 255})
}

func displayOff(t *testing.T) {
	t.Helper()
	user := windows.NewLazySystemDLL("user32.dll")
	class, _ := windows.UTF16PtrFromString("STATIC")
	const systemCommand, monitorPower, off = 0x0112, 0xF170, 2
	hwnd, _, err := user.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	if hwnd == 0 {
		t.Fatal(err)
	}
	user.NewProc("DefWindowProcW").Call(hwnd, systemCommand, monitorPower, off)
	user.NewProc("DestroyWindow").Call(hwnd)
	for end := time.Now().Add(5 * time.Second); !desktop.DisplayOff(); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("display did not turn off")
		}
	}
	time.Sleep(time.Second) // apps hear about it a little later
}

func at(img image.Image, x, y int) color.Color {
	return img.At(img.Bounds().Min.X+x, img.Bounds().Min.Y+y)
}

func dark(c color.Color) bool {
	r, g, b, _ := c.RGBA()
	return r|g|b == 0
}

// fits allows for the invisible border, up to 200% display scale.
func fits(size image.Point, w Target) bool {
	return size.X <= w.Width && size.X >= w.Width-32 && size.Y <= w.Height && size.Y >= w.Height-16
}
