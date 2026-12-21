package host

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/desktop"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

// TestNativeSamples runs only the reviewed project blobs from b6ca2f3.
// See packaging/windows/samples.md. Keep the client fixtures out of this branch.
func TestNativeSamples(t *testing.T) {
	dir := os.Getenv("WINREI_TEST_PROJECTS")
	if dir == "" {
		t.Skip("set WINREI_TEST_PROJECTS to the approved sample archive directory")
	}
	t.Setenv("GOWORK", "off")
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOTOOLCHAIN", "local")
	t.Run("console", func(t *testing.T) {
		testSample(t, dir, "console", "main.go", "",
			[]string{"go", "build", "-o", "console.exe", "main.go"}, `.\console.exe`)
	})
	t.Run("dialog", func(t *testing.T) {
		testSample(t, dir, "dialog", "main_windows.go", "Go dialog",
			[]string{"go", "build", "-ldflags=-H=windowsgui", "-o", "dialog.exe", "main_windows.go"}, `.\dialog.exe`)
	})
	t.Run("wpf", func(t *testing.T) {
		if os.Getenv("WINREI_TEST_WPF") != "1" {
			t.Skip("requires .NET 10 desktop SDK")
		}
		// Keep package restore offline and compiler servers out of the job.
		home := t.TempDir()
		t.Setenv("DOTNET_CLI_HOME", home)
		t.Setenv("DOTNET_CLI_TELEMETRY_OPTOUT", "1")
		t.Setenv("DOTNET_GENERATE_ASPNET_CERTIFICATE", "false")
		t.Setenv("DOTNET_ADD_GLOBAL_TOOLS_TO_PATH", "false")
		t.Setenv("DOTNET_CLI_WORKLOAD_UPDATE_NOTIFY_DISABLE", "true")
		t.Setenv("NUGET_PACKAGES", filepath.Join(home, "packages"))
		t.Setenv("RestoreSources", t.TempDir())
		t.Setenv("NuGetAudit", "false")
		t.Setenv("MSBUILDDISABLENODEREUSE", "1")
		t.Setenv("UseSharedCompilation", "false")
		testSample(t, dir, "wpf", "Program.cs", "WPF sample",
			[]string{"dotnet", "build", "WindowSample.csproj", "-o", "out"}, `.\out\WindowSample.exe`)
	})
}

func sampleFile(t *testing.T, dir, name string) []byte {
	t.Helper()
	hashes := map[string]string{
		"console/main.go":         "f1a4ace9800f41a91e5f92a49f9a1ee7f6ea47e088022d14f1a4c9692830a6a4",
		"dialog/main_windows.go":  "8cb9fe09ef9cca9aafce90b2e4b5f8446b18c1e7a270470a276687ea90236ee2",
		"wpf/Program.cs":          "6a96997ec825bbad5e6378cafa928c62ed80e91ac22ec1f1ab4bd021b12397fe",
		"wpf/WindowSample.csproj": "e0f4ec94c56eecda67534a8b811f20934111b0dff3f9f610b00e1d5ff23c427d",
	}
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%x", sha256.Sum256(b)) != hashes[name] {
		t.Fatalf("unreviewed %s bytes, check revision and LF endings", name)
	}
	return b
}

func testSample(t *testing.T, dir, name, source, title string, build []string, exe string) {
	h, who, r, _ := fixture(t, "build")
	r.Dir = "작업 공간"
	src := sampleFile(t, dir, name+"/"+source)
	in := Input{}
	start := func(id string, opts Options, cmd ...string) *Job {
		t.Helper()
		r.RequestID, r.Program, r.Args = id, cmd[0], cmd[1:]
		j, res, err := h.Start(who, r, in, opts)
		if err != nil {
			t.Fatal(id, res.State, err)
		}
		t.Cleanup(func() {
			select {
			case <-j.Done():
			default:
				if err := h.Cancel(who, j.key, j.ID(), true); err != nil {
					t.Error("cleanup", err)
				}
			}
		})
		if res.Validate(r) != nil || res.RunID != j.ID() {
			t.Fatal("invalid start receipt", id)
		}
		t.Logf("%s input=%s run=%s", id, r.InputID, j.ID())
		in.Payload = nil
		return j
	}
	wait := func(j *Job, code uint32) *contract.Exit {
		t.Helper()
		select {
		case <-j.Done():
		case <-time.After(90 * time.Second):
			t.Fatal("job timed out", r.RequestID)
		}
		res, err := j.Wait()
		if err != nil || res.Validate(r) != nil || res.State != contract.Exited || res.RunID != j.ID() {
			t.Fatal(r.RequestID, res.State, err, res.Validate(r))
		}
		if res.Exit.Code != code {
			t.Fatalf("%s exit=%d, expected %d, stdout=%.512q stderr=%.512q", r.RequestID, res.Exit.Code, code, res.Exit.Stdout.Bytes, res.Exit.Stderr.Bytes)
		}
		t.Logf("%s exit=%d", r.RequestID, res.Exit.Code)
		return res.Exit
	}
	var previous *Job
	var last desktop.Window
	for _, suffix := range []string{"A", "B"} {
		marker := name + "-" + suffix
		old := r.InputID
		in = Input{Payload: map[string][]byte{}}
		add := func(file string, data []byte) {
			path := r.Dir + "/" + file
			in.Files = append(in.Files, workspace.File{Path: path, Size: int64(len(data)), SHA256: fmt.Sprintf("%x", sha256.Sum256(data))})
			in.Payload[path] = data
		}
		data := bytes.Replace(src, []byte(name+"-A"), []byte(marker), 1)
		add(source, data)
		if name == "wpf" {
			add("WindowSample.csproj", sampleFile(t, dir, "wpf/WindowSample.csproj"))
		}
		r.InputID = workspace.InputID(in.Files)
		if old == r.InputID || len(data) != len(src) {
			t.Fatal("expected distinct same-size input")
		}
		wait(start("build-"+marker, Options{}, build...), 0)
		got, err := h.Pull(who, r.Key, r.Dir+"/"+source)
		if err != nil || !bytes.Equal(got, data) {
			t.Fatal("source round trip", err)
		}
		if name == "console" {
			out := wait(start(marker, Options{}, exe, "한 글", "", `"quoted"`), 0)
			checkSampleOutput(t, out, marker+` ["한 글" "" "\"quoted\""]`+"\n", "")
			continue
		}
		j := start(marker, Options{GUI: true}, exe)
		w := inspectSample(t, h, who, j, title, marker, name == "wpf")
		if previous != nil {
			denySampleCapture(t, h, who, previous, last)
		}
		if err := h.Cancel(who, j.key, j.ID(), false); err != nil {
			t.Fatal(err)
		}
		wait(j, 0)
		denySampleCapture(t, h, who, j, w)
		previous, last = j, w
	}
	if name == "console" {
		in = Input{}
		out := wait(start("failure", Options{Existing: true}, exe, "--fail"), 7)
		checkSampleOutput(t, out, `console-B ["--fail"]`+"\n", "expected failure\n")
	}
}

func checkSampleOutput(t *testing.T, out *contract.Exit, stdout, stderr string) {
	t.Helper()
	check := func(label string, s contract.Stream, want string) {
		t.Helper()
		if s.Truncated || s.Incomplete || string(s.Bytes) != want {
			t.Fatalf("%s mismatch %q", label, s.Bytes)
		}
	}
	check("stdout", out.Stdout, stdout)
	check("stderr", out.Stderr, stderr)
}

func denySampleCapture(t *testing.T, h *Host, who access.Principal, j *Job, w desktop.Window) {
	t.Helper()
	if img, err := h.Capture(who, j.key, j.ID(), w); !errors.Is(err, ErrInstance) || len(img) != 0 {
		t.Fatal("stale capture", err)
	}
	t.Logf("%s stale capture denied", j.key.RequestID)
}

func inspectSample(t *testing.T, h *Host, who access.Principal, j *Job, title, marker string, resize bool) desktop.Window {
	window := func() desktop.Window {
		t.Helper()
		for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
			list, err := h.Windows(who, j.key, j.ID())
			if err != nil {
				t.Fatal(err)
			}
			if len(list) == 1 && list[0].Title == title {
				return list[0]
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("missing window", title)
		return desktop.Window{}
	}
	capture := func(w desktop.Window, label string) {
		t.Helper()
		// Allow the initial paint and any asynchronous layout to settle.
		time.Sleep(400 * time.Millisecond)
		pngBytes, err := h.Capture(who, j.key, j.ID(), w)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(pngBytes))
		if err != nil || img.Bounds().Dx() != w.Width || img.Bounds().Dy() != w.Height {
			t.Fatal("capture dimensions", err)
		}
		t.Logf("%s %dx%d sha256=%x", label, w.Width, w.Height, sha256.Sum256(pngBytes))
		if out := os.Getenv("WINREI_TEST_EVIDENCE"); out != "" {
			f, err := os.OpenFile(filepath.Join(out, label+".png"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				t.Fatal(err)
			}
			_, err = f.Write(pngBytes)
			if e := errors.Join(err, f.Close()); e != nil {
				t.Fatal(e)
			}
		}
	}
	w := window()
	capture(w, marker)
	if resize {
		if err := h.Move(who, j.key, j.ID(), w, 80, 80, 640, 360); err != nil {
			t.Fatal(err)
		}
		moved := window()
		if moved.Handle != w.Handle || moved.X != 80 || moved.Y != 80 || moved.Width != 640 || moved.Height != 360 {
			t.Fatal("incorrect placement")
		}
		capture(moved, marker+"-resized")
	}
	return w
}
