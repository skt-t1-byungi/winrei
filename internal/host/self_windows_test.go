package host

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/desktop"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

// TestSelfHost copies just the tracked Windows app inputs to a disposable
// workspace. Inspect the built EXE without installing it, then exercise the
// same views with synthetic state and a separate single-instance identity.
func TestSelfHost(t *testing.T) {
	if os.Getenv("WINREI_TEST_SELF") != "1" {
		t.Skip("requires an unlocked test desktop, Go, Git and the module cache")
	}
	t.Setenv("GOWORK", "off")
	t.Setenv("GOPROXY", "off")
	t.Setenv("MYGO_AUTOMATION", "")
	h, who, r, _ := fixture(t, "build")
	r.Dir = "."
	in := trackedHostInput(t)
	r.InputID = workspace.InputID(in.Files)
	run := func(id, prog string, args ...string) {
		t.Helper()
		r.RequestID, r.Program, r.Args = id, prog, args
		j, _, err := h.Start(who, r, in, Options{})
		if err != nil {
			t.Fatal(id, err)
		}
		result, err := j.Wait()
		if err != nil || result.Validate(r) != nil || result.Exit == nil || result.Exit.Code != 0 {
			t.Fatal(id, err, result.State)
		}
		if id == "pair-check" && (!bytes.Contains(result.Exit.Stdout.Bytes, []byte(`"Ready":false`)) || !bytes.Contains(result.Exit.Stdout.Bytes, []byte(`"Enrollment":"unsupported"`))) {
			t.Fatal("unverified pair marked ready")
		}
		if id == "inspect" && !bytes.Contains(result.Exit.Stdout.Bytes, []byte("Desktop")) {
			t.Fatal("missing inspection")
		}
		if id == "check" && !bytes.Contains(result.Exit.Stdout.Bytes, []byte("8f86eb2161c9b83f388937b7f29596fc0bf46d3a31a4e51a39a99a5e53921c3c")) {
			t.Fatal("self-check did not verify both files")
		}
		t.Logf("%s exit 0 (%v)", id, result.Exit.Elapsed)
		in.Payload = nil
	}
	run("build", "go", "build", "-mod=readonly", "-tags", "mygo_noinspector", "-ldflags", "-H windowsgui", "-o", "candidate.exe", "./cmd/winrei-host")
	run("inspect", ".\\candidate.exe", "--inspect")
	run("pair-check", ".\\candidate.exe", "--pair-check")
	run("check", ".\\candidate.exe", "--self-check")
	run("view-build", "go", "build", "-mod=readonly", "-tags", "e2e", "-ldflags", "-H windowsgui", "-o", "preview.exe", "./internal/host/hostui/preview")
	r.RequestID, r.Program, r.Args = "view", ".\\preview.exe", []string{"setup", "en"}
	launch := func(old *Job) (*Job, desktop.Window) {
		t.Helper()
		j, _, err := h.Start(who, r, in, Options{GUI: true, Replace: old})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			select {
			case <-j.done:
				return
			default:
			}
			j.child.Process().Kill()
			<-j.done
		})
		deadline := time.Now().Add(8 * time.Second)
		for time.Now().Before(deadline) {
			list, e := h.Windows(who, j.key, j.id)
			if e == nil && len(list) == 1 && list[0].Title == "WinRei Host QA" {
				return j, list[0]
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("no matching window")
		return nil, desktop.Window{}
	}
	j, w := launch(nil)
	session, err := h.Bind(who)
	if err != nil {
		t.Fatal(err)
	}
	targets, err := session.List(j.key, j.id)
	if err != nil || len(targets) != 1 {
		t.Fatal("window list", err)
	}
	ref := targets[0].Ref
	other, err := h.Bind(who)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = other.Capture(ref); err == nil {
		t.Fatal("reference crossed session")
	}
	if err = session.Move(ref, 88, 100, 600, 720); err != nil {
		t.Fatal(err)
	}
	// Mac lists once to select, then again (possibly on a fresh connection)
	// before acting. The lifetime and authenticated enrollment must still match.
	for _, current := range []*Session{session, other} {
		again, e := current.List(j.key, j.id)
		if e != nil || len(again) != 1 || again[0].Ref != ref {
			t.Fatal("lost selected window on relist", e)
		}
		if e = current.Move(ref, 88, 100, 600, 720); e != nil {
			t.Fatal("move after relist", e)
		}
		if _, e = current.Capture(ref); e != nil {
			t.Fatal("capture after relist", e)
		}
	}
	stranger, e := h.Bind(approve(t, h, "different-mac"))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = stranger.List(j.key, j.id); e == nil {
		t.Fatal("listed another enrollment's windows")
	}
	if _, e = stranger.Capture(ref); e == nil {
		t.Fatal("captured using another enrollment's selection")
	}
	if _, err = session.List(j.key, "wrong-run"); err == nil {
		t.Fatal("listed an unrelated run")
	}
	if _, err = session.Capture(ref); err == nil {
		t.Fatal("reference survived failed relist")
	}
	if err = h.Policy.Pause(true); err != nil {
		t.Fatal(err)
	}
	if _, err = h.Capture(who, j.key, j.id, w); err == nil {
		t.Fatal("paused capture")
	}
	if err = h.Policy.Pause(false); err != nil {
		t.Fatal(err)
	}
	capture := func(j *Job, w desktop.Window, name string) {
		t.Helper()
		time.Sleep(250 * time.Millisecond)
		data, err := h.Capture(who, j.key, j.id, w)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		t.Log(name, img.Bounds().Size(), len(data), "bytes")
		if dir := os.Getenv("WINREI_TEST_EVIDENCE"); dir != "" {
			f, e := os.OpenFile(filepath.Join(dir, name+".png"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if e != nil {
				t.Fatal(e)
			}
			_, e = f.Write(data)
			if closeErr := f.Close(); e != nil || closeErr != nil {
				t.Fatal(e, closeErr)
			}
		}
	}
	capture(j, w, "self-en")
	r.RequestID, r.Args = "replacement", []string{"setup", "ko"}
	// An additional streamed edit exercises staged one-shot replacement.
	edit := []byte("updated")
	in.Files = append(in.Files, workspace.File{Path: "updated.txt", Size: int64(len(edit)), SHA256: fmt.Sprintf("%x", sha256.Sum256(edit))})
	in.Streams = map[string]io.Reader{"updated.txt": bytes.NewReader(edit)}
	r.InputID = workspace.InputID(in.Files)
	next, nw := launch(j)
	if got, e := h.Pull(who, next.key, "updated.txt"); e != nil || !bytes.Equal(got, edit) {
		t.Fatal("replacement stream", e)
	}
	if _, e := other.Capture(ref); e == nil {
		t.Fatal("captured replacement with prior selection")
	}
	updated, e := other.List(next.key, next.id)
	if e != nil || len(updated) != 1 || updated[0].Ref == ref {
		t.Fatal("replacement reused reference", e)
	}
	if e = other.Move(ref, 88, 100, 600, 720); e == nil {
		t.Fatal("moved replacement via stale ref")
	}
	if _, err = h.Capture(who, j.key, j.id, w); err == nil {
		t.Fatal("stale target")
	}
	capture(next, nw, "self-ko")
	if err = h.Cancel(who, next.key, next.id, false); err != nil {
		t.Fatal(err)
	}
	for _, job := range []*Job{j, next} {
		out, e := job.Wait()
		if e != nil || out.State != contract.Exited || out.Exit.Code != 0 {
			t.Fatal("graceful shutdown", e)
		}
	}
}

func trackedHostInput(t *testing.T) Input {
	t.Helper()
	root := filepath.Join("..", "..")
	list := exec.Command("git", "ls-files", "-z", "--", "go.mod", "go.sum", "cmd/winrei-host", "internal/host", "internal/platform/windows", "internal/workspace", "internal/projectpath", "internal/contract")
	list.Dir = root
	paths, err := list.Output()
	if err != nil {
		t.Fatal(err)
	}
	in := Input{Payload: map[string][]byte{}}
	for _, name := range strings.Split(string(paths), "\x00") {
		if name == "" || strings.HasSuffix(name, "_test.go") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		in.Files = append(in.Files, workspace.File{Path: name, Size: int64(len(b)), SHA256: fmt.Sprintf("%x", sha256.Sum256(b))})
		in.Payload[name] = b
	}
	return in
}
