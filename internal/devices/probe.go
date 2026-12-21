package devices

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

type channel interface {
	Call(context.Context, string, any, any) error
	Upload(context.Context, v1.Slot, io.Reader) error
	Download(context.Context, v1.Slot, io.Writer) error
	Close() error
}

type sshSession struct {
	channel   channel
	pair      pairing
	workspace string
	lease     v1.Lease
	file      workspace.File
}

func (s *sshSession) call(ctx context.Context, op string, q, r any) error {
	return wireError(s.channel.Call(ctx, op, q, r))
}

func (s *sshSession) acquire(ctx context.Context) error {
	return s.call(ctx, "acquire", &v1.Acquire{DeviceID: s.pair.ID, WorkspaceID: s.workspace}, &s.lease)
}

func (s *sshSession) release(ctx context.Context) error {
	if s.lease.LeaseID == "" {
		return nil
	}
	err := s.call(ctx, "close", &s.lease, &v1.Empty{})
	s.lease = v1.Lease{}
	if err != nil {
		return ErrCleanup
	}
	return nil
}

// A fresh probe never adopts or retires any other file, including one that
// happens to have the expected content but is absent from the owned set.
func (s *sshSession) inspect(ctx context.Context, want, expected []workspace.File) (string, error) {
	var inv v1.Inventory
	if err := s.call(ctx, "inspect", &v1.Inspect{LeaseID: s.lease.LeaseID, Files: want}, &inv); err != nil {
		return "", err
	}
	if !slices.Equal(inv.Owned, expected) || !slices.Equal(inv.Current, expected) {
		return "", ErrTransfer
	}
	return inv.SnapshotID, nil
}

func (s *sshSession) commit(ctx context.Context, snapshot string, files []workspace.File) error {
	return s.call(ctx, "commit", &v1.Commit{LeaseID: s.lease.LeaseID, SnapshotID: snapshot, InputID: workspace.InputID(files)}, &v1.Verified{})
}

func (s *sshSession) command(ctx context.Context) (err error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	s.workspace = "probe-" + rand.Text()
	if err = s.acquire(ctx); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, s.release(ctx)) }()
	snap, err := s.inspect(ctx, nil, nil)
	if err != nil {
		return err
	}
	if err = s.commit(ctx, snap, nil); err != nil {
		return err
	}
	if _, err = s.inspect(ctx, nil, nil); err != nil {
		return err
	}
	request := contract.Request{Key: contract.Key{DeviceID: s.pair.ID, WorkspaceID: s.workspace, RequestID: rand.Text()},
		Program: "cmd.exe", Args: []string{"/D", "/C", "exit", "0"}, Dir: ".", InputID: workspace.InputID(nil)}
	var result contract.Result
	if err = s.call(ctx, "start", &v1.Start{LeaseID: s.lease.LeaseID, Request: request, NoRetain: true, Mode: "foreground"}, &result); err != nil {
		return err
	}
	if result.State != contract.Exited || result.Validate(request) != nil || result.Exit.Code != 0 {
		return ErrCommand
	}
	return nil
}

func (s *sshSession) putTemp(ctx context.Context, name string, data []byte) error {
	if err := s.acquire(ctx); err != nil {
		return err
	}
	file := workspace.File{Path: name, Size: int64(len(data)), SHA256: fmt.Sprintf("%x", sha256.Sum256(data))}
	files := []workspace.File{file}
	snap, err := s.inspect(ctx, files, nil)
	if err != nil {
		return err
	}
	var slot v1.Slot
	if err = s.call(ctx, "stage", &v1.Transfer{LeaseID: s.lease.LeaseID, SnapshotID: snap, File: file}, &slot); err != nil {
		return err
	}
	if err = s.channel.Upload(ctx, slot, bytes.NewReader(data)); err != nil {
		return wireError(err)
	}
	// Even an interrupted commit may have changed the tree. Cleanup must
	// verify ownership before deletion or report that it was unsuccessful.
	s.file = file
	return s.commit(ctx, snap, files)
}

func (s *sshSession) getTemp(ctx context.Context, name string) ([]byte, error) {
	if name != s.file.Path {
		return nil, ErrTransfer
	}
	files := []workspace.File{s.file}
	snap, err := s.inspect(ctx, files, files)
	if err != nil {
		return nil, err
	}
	var slot v1.Slot
	if err = s.call(ctx, "read", &v1.Transfer{LeaseID: s.lease.LeaseID, SnapshotID: snap, File: s.file}, &slot); err != nil {
		return nil, err
	}
	var data bytes.Buffer
	if err = s.channel.Download(ctx, slot, &data); err != nil {
		return nil, wireError(err)
	}
	return data.Bytes(), nil
}

func (s *sshSession) removeTemp(ctx context.Context, name string) (err error) {
	defer func() { err = errors.Join(err, s.release(ctx)) }()
	if s.file.Path == "" {
		return nil
	}
	if name != s.file.Path {
		return ErrCleanup
	}
	files := []workspace.File{s.file}
	snap, err := s.inspect(ctx, nil, files)
	if err != nil {
		return err
	}
	if err = s.commit(ctx, snap, nil); err != nil {
		return err
	}
	_, err = s.inspect(ctx, files, nil)
	return err
}
