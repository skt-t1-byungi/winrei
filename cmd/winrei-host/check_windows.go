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
	r, err := s.Foreground(context.Background(), req, in)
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
		Scope, InputID                                        string
		Exit                                                  uint32
		Readback, Lookup, DuplicateBlocked, Pause, Revocation bool
	}{"local-only", r.VerifiedInputID, r.Exit.Code, true, true, true, true, true})
}
