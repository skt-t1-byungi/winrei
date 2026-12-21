package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/host"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

// Exercise this exact binary without touching installed grants or accepting
// arbitrary paths, commands, credentials or network input.
func selfCheck(out io.Writer) (err error) {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "winrei-check-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	h := &host.Host{Policy: access.Policy{Dir: dir}}
	if err = h.Policy.Initialize(); err != nil {
		return err
	}
	e, err := h.Policy.Begin()
	if err != nil {
		return err
	}
	if err = e.Attempt(func() (string, string, error) { return "local", "diagnostic", nil }); err != nil {
		return err
	}
	who, err := e.Decide("Local diagnostic", true)
	if err != nil {
		return err
	}
	s, err := h.Bind(who)
	if err != nil {
		return err
	}
	in := host.Input{Payload: map[string][]byte{"first.bin": {'a', 0, 0xfe}, "둘.txt": []byte("two")}}
	for _, name := range []string{"first.bin", "둘.txt"} {
		b := in.Payload[name]
		in.Files = append(in.Files, workspace.File{Path: name, Size: int64(len(b)), SHA256: fmt.Sprintf("%x", sha256.Sum256(b))})
	}
	req := contract.Request{Key: contract.Key{DeviceID: who.Device, WorkspaceID: "check", RequestID: "help"}, InputID: workspace.InputID(in.Files), Dir: ".", Program: exe, Args: []string{"--help"}}
	r, err := verifyLaunch(h, who, req, in)
	if err != nil || r.Validate(req) != nil || r.Exit == nil || r.Exit.Code != 0 || !bytes.Contains(r.Exit.Stdout.Bytes, []byte("WinRei Host")) {
		return errors.New("execution check failed")
	}
	for name, want := range in.Payload {
		b, err := h.Pull(who, req.Key, name)
		if err != nil || !bytes.Equal(b, want) {
			return errors.New("readback failed")
		}
	}
	saved, err := s.Lookup(req.Key)
	if err != nil || saved.Validate(req) != nil || saved.Exit == nil || saved.Exit.Code != 0 || saved.RunID != r.RunID {
		return errors.New("receipt mismatch")
	}
	if _, err = s.Foreground(context.Background(), req, in); !errors.Is(err, host.ErrLookup) {
		return errors.New("duplicate accepted")
	}
	if err = verifyRetirement(h, who, req, in.Files); err != nil {
		return err
	}
	if err = h.Policy.Pause(true); err != nil {
		return err
	}
	if _, err = s.Lookup(req.Key); !errors.Is(err, access.ErrDenied) {
		return errors.New("pause failed")
	}
	if h.Policy.Pause(false) != nil || h.Policy.Revoke(who.Mac) != nil {
		return access.ErrDenied
	}
	if _, err = s.Lookup(req.Key); !errors.Is(err, access.ErrDenied) {
		return errors.New("revocation failed")
	}
	return json.NewEncoder(out).Encode(struct {
		Scope, InputID                                                        string
		Exit                                                                  uint32
		Readback, Lookup, DuplicateBlocked, Pause, Revocation, Lease, Retired bool
	}{"local-only", r.VerifiedInputID, r.Exit.Code, true, true, true, true, true, true, true})
}

// Exercise the same transaction and admission as a v1 worker, entirely
// inside the disposable local policy. Never open a socket for self-check.
func verifyLaunch(h *host.Host, who access.Principal, req contract.Request, in host.Input) (result contract.Result, err error) {
	l, err := h.Acquire(who, v1.Acquire{DeviceID: req.DeviceID, WorkspaceID: req.WorkspaceID})
	if err != nil {
		return result, err
	}
	defer func() { err = errors.Join(err, l.Close()) }()
	inspect := v1.Inspect{LeaseID: l.ID, Files: in.Files}
	view, err := l.Inspect(inspect)
	if err != nil || len(view.Owned)+len(view.Current) != 0 {
		return result, errors.New("probe workspace not empty")
	}
	uploads := map[string]io.Reader{}
	for path, b := range in.Payload {
		uploads[path] = bytes.NewReader(b)
	}
	verified, err := l.Commit(context.Background(), v1.Commit{LeaseID: l.ID, SnapshotID: view.SnapshotID, InputID: req.InputID}, uploads)
	if err != nil || verified.InputID != req.InputID {
		return result, errors.New("probe commit failed")
	}
	view, err = l.Inspect(inspect)
	if err != nil || len(view.Owned) != len(in.Files) || len(view.Current) != len(in.Files) {
		return result, errors.New("probe inventory failed")
	}
	for _, file := range in.Files {
		reader, err := l.Read(v1.Transfer{LeaseID: l.ID, SnapshotID: view.SnapshotID, File: file})
		if err != nil {
			return result, err
		}
		b, err := io.ReadAll(io.LimitReader(reader, file.Size+1))
		if reader.Close() != nil || err != nil || !bytes.Equal(b, in.Payload[file.Path]) {
			return result, errors.New("probe verification failed")
		}
	}
	j, ack, err := l.Start(context.Background(), v1.Start{LeaseID: l.ID, Request: req, Mode: "foreground"})
	if err != nil || j == nil {
		return result, errors.New("probe start failed")
	}
	result, err = j.Wait()
	if ack.RunID != result.RunID || ack.VerifiedInputID != req.InputID {
		return result, errors.New("probe handoff failed")
	}
	return result, err
}

func verifyRetirement(h *host.Host, who access.Principal, req contract.Request, files []workspace.File) (err error) {
	l, err := h.Acquire(who, v1.Acquire{DeviceID: req.DeviceID, WorkspaceID: req.WorkspaceID})
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, l.Close()) }()
	current, err := l.Current()
	if err != nil || current.InputID != req.InputID {
		return errors.New("probe input changed")
	}
	view, err := l.Inspect(v1.Inspect{LeaseID: l.ID})
	if err != nil {
		return err
	}
	if _, err = l.Commit(context.Background(), v1.Commit{LeaseID: l.ID, SnapshotID: view.SnapshotID, InputID: workspace.InputID(nil)}, nil); err != nil {
		return err
	}
	view, err = l.Inspect(v1.Inspect{LeaseID: l.ID, Files: files})
	if err != nil || len(view.Owned)+len(view.Current) != 0 {
		return errors.New("probe cleanup failed")
	}
	return nil
}
