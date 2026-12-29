package host

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"github.com/skt-t1-byungi/winrei/testdata/phase0"
	"golang.org/x/crypto/ssh"
)

func TestWorker(t *testing.T) {
	if len(os.Args) < 4 || os.Args[2] != "--" {
		return
	}
	f, err := os.OpenFile("launches", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		os.Exit(101)
	}
	fmt.Fprintln(f, "once")
	f.Close()
	switch os.Args[3] {
	case "edit":
		if err := os.WriteFile("first.bin", []byte("edited"), 0600); err != nil {
			fmt.Fprint(os.Stderr, err)
			os.Exit(93)
		}
		os.Exit(0)
	case "spawn":
		cmd := exec.Command(os.Args[0], "-test.run=^TestWorker$", "--", "descendant")
		if cmd.Start() != nil {
			os.Exit(97)
		}
		os.Exit(0)
	case "descendant", "crash-worker":
		for range 500 {
			if _, err := os.Stat("release"); err == nil {
				if os.Args[3] == "crash-worker" && os.WriteFile("completed", nil, 0600) != nil {
					os.Exit(95)
				}
				os.Exit(0)
			}
			time.Sleep(20 * time.Millisecond)
		}
		os.Exit(96)
	case "wait":
		time.Sleep(25 * time.Second)
		os.Exit(99)
	case "large":
		os.Stdout.Write(bytes.Repeat([]byte{0xfc}, 100000))
		os.Exit(0)
	case "numbered":
		os.Stdout.Write(numbered())
		fmt.Fprint(os.Stderr, "error: short")
		os.Exit(7)
	case "exit-7":
		fmt.Printf("%q", os.Args[4:])
		fmt.Fprint(os.Stderr, "실패")
		os.Exit(7)
	default:
		b, err := os.ReadFile("first.bin")
		if err != nil {
			os.Exit(98)
		}
		os.Stdout.Write(b)
		os.Exit(0)
	}
}

func approve(t *testing.T, h *Host, name string) access.Principal {
	t.Helper()
	return approveAs(t, h.Policy, name, "test-"+name, name)
}

// approveKey also stores the key, so this Mac can connect over SSH.
func approveKey(t *testing.T, p access.Policy, mac string, key ssh.PublicKey) access.Principal {
	t.Helper()
	who := approveAs(t, p, mac, ssh.FingerprintSHA256(key), "Synthetic Mac")
	if err := p.StoreCredential(who, key.Marshal()); err != nil {
		t.Fatal(err)
	}
	return who
}

func approveAs(t *testing.T, p access.Policy, mac, fingerprint, name string) access.Principal {
	t.Helper()
	e, err := p.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err = e.Attempt(func() (string, string, error) { return mac, fingerprint, nil }); err != nil {
		t.Fatal(err)
	}
	who, err := e.Decide(name, true)
	if err != nil {
		t.Fatal(err)
	}
	return who
}

func digestOf(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

func fileOf(path string, b []byte) workspace.File {
	return workspace.File{Path: path, Size: int64(len(b)), SHA256: digestOf(b)}
}

// killLive ends a run that a failed test may have left behind.
func killLive(j *Job) {
	select {
	case <-j.Done():
	default:
		j.child.Process().Kill()
		<-j.Done()
	}
}

func fixture(t *testing.T, mode string) (*Host, access.Principal, contract.Request, Input) {
	t.Helper()
	h := &Host{Policy: access.Policy{Dir: t.TempDir()}}
	if err := h.Policy.Initialize(); err != nil {
		t.Fatal(err)
	}
	who := approve(t, h, "tester")
	ex := phase0.Cases()["exit-7"]
	r := ex.Request
	r.DeviceID = who.Device
	r.RequestID = mode
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	r.Program = path
	r.Args = append([]string{"-test.run=^TestWorker$", "--", mode}, r.Args...)
	in := Input{Payload: map[string][]byte{}}
	for _, file := range ex.Files {
		name := r.Dir + "/" + file.Name
		data := []byte(file.Source)
		in.Files = append(in.Files, fileOf(name, data))
		in.Payload[name] = data
	}
	r.InputID = workspace.InputID(in.Files)
	return h, who, r, in
}

func (h *Host) Start(who access.Principal, req contract.Request, in Input, opts Options) (*Job, contract.Result, error) {
	return h.start(context.Background(), who, req, in, opts)
}

func TestRoundTrip(t *testing.T) {
	for _, mode := range []string{"stdout", "exit-7", "launch", "incomplete", "large", "no-retain"} {
		t.Run(mode, func(t *testing.T) {
			h, who, r, in := fixture(t, mode)
			if mode == "launch" {
				r.Program = "missing-probe.exe"
			}
			if mode == "incomplete" {
				in.Payload[in.Files[1].Path] = []byte("tw")
			}
			j, res, err := h.Start(who, r, in, Options{NoRetain: mode == "no-retain"})
			if e := res.Validate(r); e != nil {
				t.Fatal(e)
			}
			if mode == "launch" || mode == "incomplete" {
				want := contract.LaunchFailed
				if mode == "incomplete" {
					want = contract.TransferFailed
				}
				if err == nil || j != nil || res.State != want {
					t.Fatalf("expected %s, got %v, %v", want, res, err)
				}
				if _, err = h.Pull(who, r.Key, r.Dir+"/launches"); err == nil {
					t.Fatal("launch despite failure")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			res, err = j.Wait()
			if err != nil || res.Validate(r) != nil || res.Exit == nil {
				t.Fatal(res, err)
			}
			if mode == "exit-7" {
				ex := phase0.Cases()["exit-7"].Want.Exit
				if res.Exit.Code != 7 || !bytes.Equal(res.Exit.Stdout.Bytes, ex.Stdout.Bytes) || !bytes.Equal(res.Exit.Stderr.Bytes, ex.Stderr.Bytes) {
					t.Fatal("bad streams")
				}
			} else if res.Exit.Code != 0 {
				t.Fatal("unexpected exit", res.Exit.Code)
			}
			file := in.Files[0].Path
			b, err := h.Pull(who, r.Key, file)
			if err != nil || !bytes.Equal(b, in.Payload[file]) {
				t.Fatal("round trip")
			}
			if mode == "stdout" && !bytes.Equal(b, res.Exit.Stdout.Bytes) {
				t.Fatal("wrong working directory")
			}
			reopened := &Host{Policy: h.Policy}
			got, live, err := reopened.Lookup(who, r.Key)
			if err != nil || live != nil || got.Validate(r) != nil || got.Exit == nil || got.Exit.Code != res.Exit.Code || got.RunID != j.ID() {
				t.Fatal("lost acknowledgement", err)
			}
			logs, err := reopened.Logs(who, r.Key, j.ID())
			if mode == "no-retain" {
				if err == nil || got.Exit.LogRef != "" || got.Exit.Stdout.Bytes != nil {
					t.Fatal("retained output")
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if mode == "large" && (!res.Exit.Stdout.Truncated || len(logs.Stdout.Bytes) != 100000 || logs.Stdout.Truncated) {
				t.Fatal("log bounds")
			}
			if _, _, err = reopened.Start(who, r, in, Options{}); !errors.Is(err, ErrLookup) {
				t.Fatal("duplicate accepted", err)
			}
			b, err = h.Pull(who, r.Key, r.Dir+"/launches")
			if err != nil || string(b) != "once\n" {
				t.Fatal("wrong launch count")
			}
		})
	}
}

func TestOwnershipAndPause(t *testing.T) {
	h, who, r, in := fixture(t, "wait")
	j, _, err := h.Start(who, r, in, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { j.child.Process().Kill(); <-j.Done() }()
	if _, live, err := h.Lookup(who, r.Key); err != nil || live != j {
		t.Fatal("lost live job")
	}
	deny := func(p access.Principal) {
		if _, _, err := h.Lookup(p, r.Key); err == nil {
			t.Fatal("lookup crossed scope")
		}
		if _, err := h.Pull(p, r.Key, in.Files[0].Path); err == nil {
			t.Fatal("read crossed scope")
		}
		if h.Cancel(p, r.Key, j.ID(), true) == nil {
			t.Fatal("cancellation crossed scope")
		}
	}
	deny(approve(t, h, "other"))
	if h.Policy.Pause(true) != nil {
		t.Fatal("pause")
	}
	deny(who)
	if _, _, err = h.Start(who, r, in, Options{}); !errors.Is(err, access.ErrDenied) {
		t.Fatal("pause bypass")
	}
	if h.Policy.Pause(false) != nil {
		t.Fatal("resume")
	}
	next := r
	next.RequestID = "next"
	if _, _, err = h.Start(who, next, in, Options{}); !errors.Is(err, ErrBusy) {
		t.Fatal("lease", err)
	}
	next.WorkspaceID = "other"
	next.Args[2] = "stdout"
	other, _, err := h.Start(who, next, in, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if out, err := other.Wait(); err != nil || out.Exit.Code != 0 {
		t.Fatal("independent workspace")
	}
	if h.Cancel(who, next.Key, j.ID(), true) == nil || h.Cancel(who, r.Key, "wrong", true) == nil {
		t.Fatal("wrong target")
	}
	if err = h.Cancel(who, r.Key, j.ID(), true); err != nil {
		t.Fatal(err)
	}
	if out, err := j.Wait(); err != nil || out.Exit == nil || out.Exit.Code == 0 {
		t.Fatal("expected observed forced stop")
	}
	if h.Cancel(who, r.Key, j.ID(), true) == nil {
		t.Fatal("stale instance")
	}
	next.WorkspaceID = r.WorkspaceID
	existing, _, err := h.Start(who, next, Input{}, Options{Existing: true})
	if err != nil {
		t.Fatal(err)
	}
	if out, err := existing.Wait(); err != nil || out.Exit.Code != 0 {
		t.Fatal("existing input")
	}
	if err = h.Policy.Revoke(who.Mac); err != nil {
		t.Fatal(err)
	}
	deny(who)
}

func TestUncertainPriorRun(t *testing.T) {
	h, who, r, in := fixture(t, "stdout")
	base := h.base(who, r.Key)
	if err := os.MkdirAll(base, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "active"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := h.Start(who, r, in, Options{}); !errors.Is(err, ErrBusy) {
		t.Fatal("ignored unresolved run", err)
	}
}
