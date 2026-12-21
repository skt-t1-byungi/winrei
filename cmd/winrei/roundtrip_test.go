//go:build darwin

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/client"
	"github.com/skt-t1-byungi/winrei/internal/contract"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"github.com/skt-t1-byungi/winrei/testdata/phase0"
)

// The only executable is a fixed, locally built sample. Exercise the CLI
// across a stream boundary without choosing a protocol for Windows.
type probeHost struct {
	*fake
	binary string
	want   workspace.Manifest
	cut    bool
}

type probeLease struct {
	workspace.Lease
	cut bool
}

func (h *probeHost) Acquire(ctx context.Context, device, id string) (workspace.Lease, error) {
	if id != h.want.WorkspaceID {
		return nil, client.ErrScope
	}
	l, err := h.fake.Acquire(ctx, device, id)
	if err != nil {
		return nil, err
	}
	return probeLease{l, h.cut}, nil
}

func (l probeLease) Stage(ctx context.Context, f workspace.File, src io.Reader) error {
	if l.cut && f.Path == "둘.txt" {
		src = io.LimitReader(src, f.Size-1)
	}
	r, w := io.Pipe()
	done := make(chan error, 1)
	go func() {
		_, err := io.Copy(w, src)
		w.CloseWithError(err)
		done <- err
	}()
	err := l.Lease.Stage(ctx, f, r)
	r.Close()
	return errors.Join(err, <-done)
}

func (h *probeHost) Start(ctx context.Context, l client.Launch) (contract.Result, error) {
	h.starts = append(h.starts, l)
	if l.DeviceID != h.device.ID || l.WorkspaceID != h.want.WorkspaceID || l.InputID != h.want.InputID || l.Program != "probe.exe" || l.Dir != "." {
		return contract.Result{}, client.ErrScope
	}
	dir := h.Dir(l.WorkspaceID)
	m, err := workspace.Preview(ctx, workspace.Options{Root: dir})
	if err != nil || m.InputID != l.InputID {
		return contract.Result{}, errors.New("unexpected execution copy")
	}
	cmd := exec.CommandContext(ctx, h.binary, l.Args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	if err != nil && (cmd.ProcessState == nil || cmd.ProcessState.ExitCode() < 0) {
		return contract.Result{}, err
	}
	exit := &contract.Exit{Code: uint32(cmd.ProcessState.ExitCode()), Stdout: contract.Stream{Bytes: stdout.Bytes()}, Stderr: contract.Stream{Bytes: stderr.Bytes()}}
	return contract.Result{Key: l.Key, State: contract.Exited, VerifiedInputID: l.InputID, RunID: "probe-" + l.RequestID, Exit: exit}, nil
}

func TestStreamRoundTrip(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "probe")
	if out, err := exec.CommandContext(t.Context(), "go", "build", "-mod=readonly", "-o", bin, "../../testdata/projects/console/main.go").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	r := newRig(t)
	if err := os.Remove(filepath.Join(r.root, "source.txt")); err != nil {
		t.Fatal(err)
	}
	x := phase0.Cases()["interrupted"]
	for _, f := range x.Files {
		if err := os.WriteFile(filepath.Join(r.root, f.Name), []byte(f.Source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	r.cli.Target = r.f.device.ID
	m, err := r.cli.Preview(t.Context(), nil)
	if err != nil || len(m.Files) != 2 {
		t.Fatalf("preview: %v", err)
	}
	h := &probeHost{fake: r.f, binary: bin, want: m, cut: true}
	r.cli.Host = h
	_, failure := r.call(1, "run", "--", "probe.exe")
	if !strings.Contains(failure, "incomplete or corrupt stage") || len(h.starts) != 0 {
		t.Fatalf("unexpected partial transfer outcome: %s", failure)
	}
	h.cut = false
	for _, code := range []int{0, 7} {
		args := slices.Clone(x.Request.Args)
		wantErr := ""
		if code == 7 {
			args = append([]string{"--fail"}, args...)
			wantErr = "expected failure\n"
		}
		out, stderr := r.call(code, append([]string{"run", "--raw", "--", "probe.exe"}, args...)...)
		if out != fmt.Sprintf("console-A %q\n", args) || stderr != wantErr {
			t.Fatalf("streams changed: %q %q", out, stderr)
		}
	}
	if len(h.starts) != 2 {
		t.Fatal("unexpected launch count")
	}
	lease, err := h.Acquire(t.Context(), h.device.ID, m.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	for i, f := range m.Files {
		var returned bytes.Buffer
		if err := lease.Read(t.Context(), f, &returned); err != nil || returned.String() != x.Files[i].Source {
			t.Fatalf("readback %s: %v", f.Path, err)
		}
	}
	t.Log("two files verified, partial stream blocked, two explicit launches, exits 0 and 7")
}
