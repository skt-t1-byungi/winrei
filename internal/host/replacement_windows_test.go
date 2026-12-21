package host

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/process"
	"github.com/skt-t1-byungi/winrei/internal/host/tree"
)

// Register a windowless worker as a synthetic GUI job. Every rejected
// request must stop before desktop.Close and leave the original job live.
func TestReplacementGuards(t *testing.T) {
	h, who, r, in := fixture(t, "wait")
	base := h.base(who, r.Key)
	work, err := tree.Open(base)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := work.Dir(".")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, r.Dir), 0700); err != nil {
		t.Fatal(err)
	}
	child, err := process.Start(dir, r.Program, false, r.Args...)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := child.Process().Kill(); err != nil {
			t.Error("original worker was not live", err)
		}
		if _, err := child.Wait(); err != nil {
			t.Error(err)
		}
		if err := child.WaitFamily(); err != nil {
			t.Error(err)
		}
	}()
	if !child.MatchesLaunch(dir, r.Program) {
		t.Fatal("original launch did not match")
	}
	old := &Job{key: r.Key, who: who, child: child, gui: true, id: "live"}
	h.active.Store(base, old)
	next := r
	next.RequestID, next.Dir = "next", "."
	opts := Options{GUI: true, Replace: old}
	deny := func(p access.Principal, req contract.Request, o Options) {
		t.Helper()
		if err := h.replace(p, req, o, Input{}); !errors.Is(err, ErrInstance) {
			t.Fatal("expected refusal before close", err)
		}
	}
	deny(who, next, Options{Replace: old})
	deny(who, next, Options{GUI: true, Existing: true, Replace: old})
	deny(approve(t, h, "other"), next, opts)
	old.gui = false
	deny(who, next, opts)
	old.gui = true
	duplicate := *old
	deny(who, next, Options{GUI: true, Replace: &duplicate})
	for name, change := range map[string]func(*contract.Request){
		"program":           func(r *contract.Request) { r.Program = filepath.Join(dir, filepath.Base(r.Program)) },
		"working directory": func(req *contract.Request) { req.Dir = r.Dir },
		"traversal":         func(r *contract.Request) { r.Dir = "../work" },
		"device":            func(r *contract.Request) { r.DeviceID = "other" },
		"workspace":         func(r *contract.Request) { r.WorkspaceID = "other" },
		"request replay":    func(req *contract.Request) { req.RequestID = r.RequestID },
		"invalid argument":  func(r *contract.Request) { r.Args = []string{"bad\x00arg"} },
	} {
		t.Run(name, func(t *testing.T) {
			req := next
			change(&req)
			if err := h.replace(who, req, opts, Input{}); !errors.Is(err, ErrInstance) {
				t.Fatal("expected refusal before close", err)
			}
		})
	}
	in.Payload = nil
	if _, _, err := h.Start(who, next, in, opts); err == nil || errors.Is(err, ErrInstance) {
		t.Fatal("missing input must block replacement before close", err)
	}
	if err := h.Policy.Pause(true); err != nil {
		t.Fatal(err)
	}
	if err := h.replace(who, next, opts, Input{}); !errors.Is(err, access.ErrDenied) {
		t.Fatal("pause", err)
	}
	if err := h.Policy.Pause(false); err != nil {
		t.Fatal(err)
	}
	h.active.Delete(base)
	deny(who, next, opts)
}
