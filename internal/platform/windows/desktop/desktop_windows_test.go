package desktop

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestSessionConditions(t *testing.T) {
	for _, tc := range []struct {
		data sessionInfo
		want error
	}{
		{sessionInfo{Level: 1, Session: 2, Flags: 1}, nil},
		{sessionInfo{Level: 1, Session: 2, Flags: 0}, errLocked},
		{sessionInfo{Level: 1, Session: 2, Flags: ^uint32(0)}, errLocked},
		{sessionInfo{Level: 1, Session: 3, Flags: 1}, errSession},
		{sessionInfo{Level: 1, Session: 2, Flags: 1, State: windows.WTSDisconnected}, errSession},
		{sessionInfo{Level: 2, Session: 2, Flags: 1}, errSession},
	} {
		if got := tc.data.check(2); got != tc.want {
			t.Fatalf("state %+v: %v", tc.data, got)
		}
	}
}

func TestRejectWindow(t *testing.T) {
	if data, err := Capture(0, Window{}); err == nil || data != nil {
		t.Fatal("invalid handle captured")
	}
	if _, err := List(windows.CurrentProcess()); err == nil {
		t.Fatal("helper must not target itself")
	}
	if validSize(8192, 8192) || validSize(-1, 123) || validSize(1, 0) {
		t.Fatal("bad render size accepted")
	}
	if (Window{Width: 8, Height: 8}).hasContent(make([]byte, 8*8*4)) {
		t.Fatal("invalid window had content")
	}
}

// A disposable native Win32 application, separate from the Host. Never
// activate it or send input. Commands on stdin affect only this child.
func TestNativeSample(t *testing.T) {
	if len(os.Args) < 3 || os.Args[2] != "--" {
		return
	}
	runtime.LockOSThread()
	setDPI.Call(^uintptr(3))
	var heading uintptr
	makeWindow := func(owner uintptr, title string, x int) uintptr {
		const exNoActivateTool = 0x08000080
		const popupCaption = 0x80c00000 // WS_POPUP | WS_CAPTION
		class, _ := windows.UTF16PtrFromString("STATIC")
		name, _ := windows.UTF16PtrFromString(title)
		hwnd, _, _ := user.NewProc("CreateWindowExW").Call(exNoActivateTool, 32770, uintptr(unsafe.Pointer(name)), popupCaption, uintptr(x), 100, 440, 160, owner, 0, 0, 0)
		if hwnd == 0 {
			os.Exit(2)
		}
		label := func(text string, top, size, weight int) uintptr {
			content, _ := windows.UTF16PtrFromString(text)
			face, _ := windows.UTF16PtrFromString("Segoe UI")
			font, _, _ := gdi.NewProc("CreateFontW").Call(uintptr(-size), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(face)))
			child, _, _ := user.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(content)), 0x50000000, 22, uintptr(top), 390, uintptr(size+8), hwnd, 0, 0, 0)
			user.NewProc("SendMessageW").Call(child, 0x30, font, 1) // WM_SETFONT
			return child
		}
		if owner == 0 {
			heading = label("Build output", 24, 24, 600)
			label("sample.exe     ·     Windows x64", 65, 17, 400)
			label("한글 작업 공간", 94, 17, 400)
		} else {
			label("Build details", 18, 23, 600)
			label("Selected output     /     sample.exe", 56, 17, 400)
		}
		user.NewProc("ShowWindow").Call(hwnd, 4) // SW_SHOWNOACTIVATE
		user.NewProc("UpdateWindow").Call(hwnd)
		windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmFlush").Call()
		return hwnd
	}
	main := makeWindow(0, "WinRei   |   Window sample   |   한글", 100)
	var dialog uintptr
	input := make(chan string)
	go func() {
		scanner := bufio.NewScanner(os.Stdin)
		for scanner.Scan() {
			input <- scanner.Text()
		}
		close(input)
	}()
	var msg struct {
		hwnd    uintptr
		message uint32
		rest    [64]byte
	}
	peek := user.NewProc("PeekMessageW")
	dispatch := user.NewProc("DispatchMessageW")
	isWindow := user.NewProc("IsWindow")
	fmt.Println("ready")
	for {
		for {
			found, _, _ := peek.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 1)
			if found == 0 {
				break
			}
			if msg.message == 0x10 && msg.hwnd == main {
				user.NewProc("DestroyWindow").Call(main)
			} else {
				dispatch.Call(uintptr(unsafe.Pointer(&msg)))
			}
		}
		if live, _, _ := isWindow.Call(main); live == 0 {
			os.Exit(0)
		}
		select {
		case action := <-input:
			switch action {
			case "refresh":
				text, _ := windows.UTF16PtrFromString("Updated output")
				user.NewProc("SetWindowTextW").Call(heading, uintptr(unsafe.Pointer(text)))
				user.NewProc("UpdateWindow").Call(heading)
				windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmFlush").Call()
			case "reuse":
				// Same numeric HWND and owner, synthetic lifecycle notifications.
				notify := user.NewProc("NotifyWinEvent")
				notify.Call(eventDestroy, main, 0, 0)
				notify.Call(eventCreate, main, 0, 0)
			case "dialog":
				dialog = makeWindow(main, "WinRei   |   Dialog sample", 240)
			case "dismiss":
				user.NewProc("DestroyWindow").Call(dialog)
			case "protect":
				ok, _, _ := user.NewProc("SetWindowDisplayAffinity").Call(main, 0x11)
				if ok == 0 {
					os.Exit(3)
				}
			case "unprotect":
				user.NewProc("SetWindowDisplayAffinity").Call(main, 0)
			case "minimize":
				user.NewProc("ShowWindow").Call(main, 7)
			default:
				os.Exit(4)
			}
			fmt.Println(action)
		case <-time.After(time.Millisecond * 10):
		}
	}
}

type sample struct {
	h    windows.Handle
	cmd  *exec.Cmd
	send func(string)
	w    Window
}

// DWM may temporarily cloak newly visible windows.
func awaitWindows(t *testing.T, h windows.Handle, count int) ([]Window, error) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		list, err := List(h)
		if err != nil || len(list) >= count || time.Now().After(deadline) {
			return list, err
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func launchSample(t *testing.T) sample {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	c := exec.CommandContext(ctx, exe, "-test.run=^TestNativeSample$", "--")
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	out, err := c.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	in, err := c.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if c.ProcessState == nil {
			cancel()
			c.Wait()
		}
	})
	h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(c.Process.Pid))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { windows.CloseHandle(h) })
	sc := bufio.NewScanner(out)
	send := func(cmd string) {
		t.Helper()
		if cmd != "ready" {
			fmt.Fprintln(in, cmd)
		}
		if !sc.Scan() || sc.Text() != cmd {
			t.Fatalf("child failed: %s (%v)", cmd, sc.Err())
		}
	}
	send("ready")
	list, err := awaitWindows(t, h, 1)
	if err != nil || len(list) != 1 || list[0].Title != "WinRei   |   Window sample   |   한글" {
		t.Fatalf("initial window: %v count %d", err, len(list))
	}
	return sample{h, c, send, list[0]}
}

// Opt in on an unlocked test desktop. Save only synthetic windows
// into new files in a caller-supplied directory if requested.
func TestInteractiveWindows(t *testing.T) {
	if os.Getenv("WINREI_TEST_DESKTOP") != "1" {
		t.Skip("set WINREI_TEST_DESKTOP=1 for interactive native Windows tests")
	}
	if err := Ready(); err != nil {
		t.Fatal(err)
	}
	a, b := launchSample(t), launchSample(t)
	blocked := func(h windows.Handle, w Window, want error) {
		t.Helper()
		data, err := Capture(h, w)
		if !errors.Is(err, want) || data != nil {
			t.Fatalf("wanted %v, got %v and %d bytes", want, err, len(data))
		}
	}
	capture := func(name string, w Window, width, height int) []byte {
		t.Helper()
		data, err := Capture(a.h, w)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		// The invisible border counts for the bounds but is not in the image.
		var now Window
		var want image.Point
		err = withPixels(func() (err error) {
			now, err = w.current(a.h)
			want = now.visible().Size()
			return
		})
		size := img.Bounds().Size()
		if err != nil || now.Width != width || now.Height != height || size != want || width-size.X > 32 || height-size.Y > 16 {
			t.Fatal("invalid frame", size, want, now.Width, now.Height, err)
		}
		t.Logf("%s: %v of %dx%d, %d PNG bytes", name, size, width, height, len(data))
		if dir := os.Getenv("WINREI_TEST_EVIDENCE"); dir != "" {
			f, err := os.OpenFile(filepath.Join(dir, name+".png"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				t.Fatal(err)
			}
			_, err = f.Write(data)
			if closeErr := f.Close(); err != nil || closeErr != nil {
				t.Fatal(err, closeErr)
			}
		}
		return data
	}
	blocked(b.h, a.w, errStale)
	forged := a.w
	forged.Handle = b.w.Handle
	blocked(a.h, forged, errStale)
	if Move(a.h, b.w, 100, 150, 300, 150) == nil || Move(a.h, a.w, 100, 100, -1, 100) == nil {
		t.Fatal("unsafe move")
	}
	if err := Move(a.h, a.w, 120, 140, 520, 200); err != nil {
		t.Fatal(err)
	}
	initial := capture("sample", a.w, 520, 200)
	a.send("refresh")
	if bytes.Equal(initial, capture("updated", a.w, 520, 200)) {
		t.Fatal("stale frame returned after text change")
	}
	a.send("dialog")
	list, err := awaitWindows(t, a.h, 2)
	if err != nil || len(list) != 2 || Close(a.h) == nil {
		t.Fatalf("ambiguous state, %d windows: %v", len(list), err)
	}
	dialog := list[0]
	if dialog.Handle == a.w.Handle {
		dialog = list[1]
	}
	capture("dialog", dialog, dialog.Width, dialog.Height)
	a.send("dismiss")
	blocked(a.h, dialog, errStale)
	a.send("protect")
	blocked(a.h, a.w, errProtected)
	a.send("unprotect")
	a.send("minimize")
	blocked(a.h, a.w, errMinimized)
	if err := Close(a.h); err != nil {
		t.Fatal(err)
	}
	if err := a.cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	blocked(a.h, a.w, errStale)
	if list, err = awaitWindows(t, b.h, 1); err != nil || len(list) != 1 || list[0] != b.w {
		t.Fatalf("other instance changed %v (%d): %+v -> %+v", err, len(list), b.w, list)
	}
	if err = Close(b.h); err != nil {
		t.Fatal(err)
	}
	if err = b.cmd.Wait(); err != nil {
		t.Fatal(err)
	}
}
