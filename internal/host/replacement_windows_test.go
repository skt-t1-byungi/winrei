package host

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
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
	child, err := process.Start(dir, r.Program, false, nil, r.Args...)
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
		if err := child.WaitFamily(nil); err != nil {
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
		if err := h.checkReplacement(p, req, o); !errors.Is(err, ErrInstance) {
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
			if err := h.checkReplacement(who, req, opts); !errors.Is(err, ErrInstance) {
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
	if err := h.checkReplacement(who, next, opts); !errors.Is(err, access.ErrDenied) {
		t.Fatal("pause", err)
	}
	if err := h.Policy.Pause(false); err != nil {
		t.Fatal(err)
	}
	h.active.Delete(base)
	deny(who, next, opts)
}

// Run a second Host process against the same protected policy. The active
// job may already be gone, so only the writer reservation can block it.
func TestReplacementWriterReservation(t *testing.T) {
	if len(os.Args) == 5 && os.Args[2] == "--" {
		h := &Host{Policy: access.Policy{Dir: os.Args[3]}}
		s, err := h.Policy.Snapshot()
		if err != nil {
			t.Fatal(err)
		}
		g := s.Macs["tester"]
		who := access.Principal{Device: s.Device, Mac: "tester", Fingerprint: g.Fingerprint, Generation: g.Generation}
		r := crashRequest(s.Device)
		r.WorkspaceID = os.Args[4]
		r.Args[2] = "exit-7"
		j, _, err := h.Start(who, r, Input{}, Options{})
		if j != nil {
			j.Wait()
		}
		if !errors.Is(err, ErrBusy) {
			t.Fatal("writer entered during replacement", err)
		}
		return
	}
	for _, event := range []string{"short", "disconnect", "pause", "retired"} {
		t.Run(event, func(t *testing.T) {
			h, who, r, in := fixture(t, "wait")
			old, _, err := h.Start(who, r, in, Options{})
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				select {
				case <-old.Done():
				default:
					old.child.Process().Kill()
					<-old.Done()
				}
			}()
			// Synthetic GUI marker on a windowless worker. Each case must
			// fail before any desktop operation or new launch.
			old.gui = true
			next := r
			next.RequestID = "replacement"
			opt := Options{GUI: true, Replace: old}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			rd, wr := io.Pipe()
			defer wr.Close()
			name := in.Files[1].Path
			payload := in.Payload[name]
			delete(in.Payload, name)
			in.Streams = map[string]io.Reader{name: rd}
			done := make(chan error, 1)
			go func() {
				defer rd.Close()
				_, _, err := h.start(ctx, who, next, in, opt)
				done <- err
			}()
			if _, err = wr.Write(payload[:1]); err != nil {
				t.Fatal("stream not accepted", err)
			}
			if _, _, err = h.Start(who, next, in, opt); !errors.Is(err, ErrBusy) {
				t.Fatal("two concurrent replacements", err)
			}
			switch event {
			case "retired":
				if err = old.child.Process().Kill(); err != nil {
					t.Fatal(err)
				}
				if _, err = old.Wait(); err != nil {
					t.Fatal(err)
				}
				cmd := exec.Command(os.Args[0], "-test.run=^TestReplacementWriterReservation$", "--", h.Policy.Dir, r.WorkspaceID)
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("competing writer: %v %s", err, out)
				}
			case "disconnect":
				cancel()
			case "pause":
				if err = h.Policy.Pause(true); err != nil {
					t.Fatal(err)
				}
			}
			if event != "short" {
				if _, err = wr.Write(payload[1:]); err != nil {
					t.Fatal(err)
				}
			}
			wr.Close()
			err = <-done
			if err == nil || event == "disconnect" && !errors.Is(err, context.Canceled) || event == "pause" && !errors.Is(err, access.ErrDenied) || event == "retired" && !errors.Is(err, ErrInstance) {
				t.Fatal("unexpected replacement outcome", err)
			}
			base := h.base(who, r.Key)
			assertNoStaging(t, base)
			if _, err = os.Stat(receipt(base, next.Key)); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("replacement was submitted")
			}
			if event == "retired" {
				fresh := r
				fresh.RequestID = "after-cleanup"
				fresh.Args[2] = "exit-7"
				j, _, err := h.Start(who, fresh, Input{}, Options{Existing: true})
				if err != nil {
					t.Fatal("reservation not released", err)
				}
				if got, err := j.Wait(); err != nil || got.Exit == nil || got.Exit.Code != 7 {
					t.Fatal("existing input damaged", err)
				}
				return
			}
			if event == "pause" && h.Policy.Pause(false) != nil {
				t.Fatal("resume")
			}
			if _, live, err := h.Lookup(who, r.Key); err != nil || live != old {
				t.Fatal("lost incumbent", err)
			}
		})
	}
}
