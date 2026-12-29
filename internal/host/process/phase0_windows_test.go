package process

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	"github.com/skt-t1-byungi/winrei/testdata/phase0"
)

// These are local observations of the draft examples, not a network adapter.
// Elapsed time and opaque references are supplied by each harness.
func TestPhase0(t *testing.T) {
	cases := phase0.Cases()
	if len(cases) != 10 {
		t.Fatalf("review changed examples (%d)", len(cases))
	}
	for name, ex := range cases {
		t.Run(name, func(t *testing.T) {
			req := ex.Request
			dir := filepath.Join(t.TempDir(), req.Dir)
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			got := contract.Result{Key: req.Key}
			var visual string
			switch name {
			case "offline":
				got.State, got.Reason = contract.TransportFailed, "Disconnected before transfer."
			case "unsupported":
				got.State, got.Reason = contract.Unsupported, "Peer cannot run this request."
			case "denied":
				got.State, got.Reason = contract.Denied, "Access denied."
			default:
				for i, file := range ex.Files {
					path := filepath.Join(dir, file.Name)
					if err := os.WriteFile(path, []byte(file.Received), 0600); err != nil {
						t.Fatal(err)
					}
					b, err := os.ReadFile(path)
					if err != nil {
						t.Fatal(err)
					}
					if string(b) != file.Source {
						if i != 1 {
							t.Fatal("unexpected mismatch")
						}
						got.State, got.Reason = contract.TransferFailed, "Second file incomplete."
						break
					}
				}
				if got.State != "" {
					break
				}
				got.VerifiedInputID = req.InputID
				probe, mode := probePath(t), "ok"
				switch name {
				case "launch":
					probe = filepath.Join(dir, req.Program)
				case "stdout":
					mode = "raw"
				case "exit-7", "lost-ack":
					mode = "failure"
				case "locked":
					visual = "Desktop locked. Unlock to check the window." // simulated session
				case "capture-error":
					mode = "inherit"
				}
				p, err := run(dir, probe, append([]string{"-test.run=^TestProbe$", "--", mode}, req.Args...)...)
				if p == nil {
					if err == nil || name != "launch" {
						t.Fatalf("unexpected launch failure: %v", err)
					}
					got.State, got.Reason = contract.LaunchFailed, "Executable missing."
					break
				}
				if p.State == nil || (err != nil && name != "capture-error") {
					t.Fatal("missing process evidence", err)
				}
				got.State, got.RunID = contract.Exited, "run-"+name
				stream := func(out Output) contract.Stream {
					b := out.Bytes
					if len(b) == 0 {
						b = nil
					}
					omitted := name == "capture-error" && len(b) > 1
					if omitted {
						b = b[:1]
					}
					return contract.Stream{Bytes: b, Truncated: omitted || len(out.End) > 0, Incomplete: out.Err != nil}
				}
				got.Exit = &contract.Exit{Code: uint32(p.State.ExitCode()), Elapsed: p.Elapsed, Stdout: stream(p.Stdout), Stderr: stream(p.Stderr)}
				if name == "exit-7" {
					got.Exit.LogRef = "log-7"
				} // simulated log store
				if name == "lost-ack" {
					records := map[contract.Key]contract.Result{got.Key: got}
					got = contract.Result{Key: req.Key, State: contract.Unknown, Reason: "Look up the original request.", VerifiedInputID: req.InputID}
					if saved := records[req.Key]; saved.Exit == nil || saved.Exit.Code != 7 || saved.Validate(req) != nil {
						t.Fatal("lookup failed")
					}
				}
			}
			b, err := os.ReadFile(filepath.Join(dir, "launches"))
			if name == "exit-7" || name == "lost-ack" {
				if err != nil || !bytes.Equal(b, []byte("started\n")) {
					t.Fatal("expected one launch")
				}
			} else if !errors.Is(err, fs.ErrNotExist) {
				t.Fatal("unexpected side effect")
			}
			if err := got.Validate(req); err != nil {
				t.Fatal(err)
			}
			if got.Exit != nil && ex.Want.Exit != nil {
				ex.Want.Exit.Elapsed = got.Exit.Elapsed
			}
			if !reflect.DeepEqual(got, ex.Want) || visual != ex.VisualBlock {
				t.Fatalf("example mismatch: %+v exit %+v", got, got.Exit)
			}
		})
	}
}

func TestNativeFileConstraints(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "Mixed-한글.txt")
	if err := os.WriteFile(name, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if f, err := os.OpenFile(filepath.Join(dir, "mixed-한글.TXT"), os.O_CREATE|os.O_EXCL, 0600); !errors.Is(err, fs.ErrExist) {
		if f != nil {
			f.Close()
		}
		t.Fatal("expected case collision on default Windows volume", err)
	}
	if err := os.Chmod(name, 0400); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(name, 0600)
	if err := os.WriteFile(name, nil, 0600); !errors.Is(err, fs.ErrPermission) {
		t.Fatal("read-only write", err)
	}
	if b, err := os.ReadFile(name); err != nil || string(b) != "keep" {
		t.Fatal("original changed")
	}
}
