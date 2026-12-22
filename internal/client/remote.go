package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"maps"
	"math"
	"slices"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

// Credentials supplies a key only for the exact, still-approved generation.
type Credentials interface {
	Registry
	SSHConfig(context.Context, string, string) (sshwire.Config, error)
}

// New binds the CLI and GUI to the same route and checkout checks. No network
// access occurs until the client requests an authenticated operation.
func New(store Credentials, root, target string) Client {
	c := Client{Registry: store, Root: root, Target: target}
	h := &remote{open: func(ctx context.Context, k contract.Key, caps []string) (channel, error) {
		d, err := store.Resolve(target, root)
		if err != nil {
			return nil, err
		}
		_, scope, err := c.deviceScope(d)
		if err != nil {
			return nil, err
		}
		if k.DeviceID != scope.DeviceID || k.WorkspaceID != scope.WorkspaceID {
			return nil, devices.ErrIdentity
		}
		cfg, err := store.SSHConfig(ctx, d.ID, d.Enrollment)
		if err != nil {
			return nil, err
		}
		if cfg.DeviceID != k.DeviceID {
			return nil, devices.ErrIdentity
		}
		conn, err := sshwire.Dial(ctx, cfg, caps)
		return conn, err
	}}
	c.Host = h
	return c
}

type channel interface {
	Call(context.Context, string, any, any) error
	Upload(context.Context, v1.Slot, io.Reader) error
	Download(context.Context, v1.Slot, io.Writer) error
	Close() error
}

// Only a per-Run copy may hold a launch reservation. Evidence and lookup
// always open a fresh, independently scoped connection.
type remote struct {
	open   func(context.Context, contract.Key, []string) (channel, error)
	launch *Launch
	lease  *wireLease
}

func (h *remote) acquire(ctx context.Context, k contract.Key, caps []string, replace *v1.Replacement) (*wireLease, error) {
	conn, err := h.open(ctx, k, caps)
	if err != nil {
		return nil, err
	}
	var ref v1.Lease
	if err = conn.Call(ctx, "acquire", &v1.Acquire{DeviceID: k.DeviceID, WorkspaceID: k.WorkspaceID, Replace: replace}, &ref); err != nil {
		conn.Close()
		return nil, err
	}
	return &wireLease{conn: conn, ref: ref}, nil
}

func (h *remote) Acquire(ctx context.Context, device, id string) (workspace.Lease, error) {
	k := contract.Key{DeviceID: device, WorkspaceID: id}
	caps := []string{"workspace"}
	var replace *v1.Replacement
	if cmd := h.launch; cmd != nil {
		if h.lease != nil || cmd.DeviceID != device || cmd.WorkspaceID != id {
			return nil, ErrScope
		}
		caps = append(caps, "foreground")
		if cmd.Background || cmd.GUI {
			caps = append(caps, "live")
		}
		if cmd.GUI {
			caps = append(caps, "desktop")
		}
		if cmd.ReplaceRun != "" {
			incumbent, err := find(k, cmd.ReplaceRun)
			if err != nil || incumbent.RunID != cmd.ReplaceRun || !incumbent.GUI || incumbent.State != "running" || incumbent.ProgramHash != programHash(cmd.Dir, cmd.Program) {
				return nil, ErrReplace
			}
			replace = &v1.Replacement{Incumbent: v1.Target{Key: keyFor(incumbent), RunID: cmd.ReplaceRun}, Dir: cmd.Dir, Program: cmd.Program}
			caps = append(caps, "replace")
		}
	}
	l, err := h.acquire(ctx, k, caps, replace)
	if err != nil {
		return nil, err
	}
	if h.launch != nil {
		h.lease = l
	}
	return l, nil
}

func (h *remote) CurrentInput(ctx context.Context, k contract.Key) (string, error) {
	if h.launch == nil || h.launch.Key != k {
		return "", ErrScope
	}
	if _, err := h.Acquire(ctx, k.DeviceID, k.WorkspaceID); err != nil {
		return "", err
	}
	l := h.lease
	var v v1.Verified
	if err := l.conn.Call(ctx, "current", &l.ref, &v); err != nil {
		return "", err
	}
	l.input = v.InputID
	return l.input, nil
}

func (cmd Launch) startRequest(id string) v1.Start {
	mode := "foreground"
	if cmd.GUI {
		mode = "gui"
	} else if cmd.Background {
		mode = "background"
	}
	return v1.Start{LeaseID: id, Request: cmd.Request, Mode: mode, Architecture: cmd.RequestedArch, NoRetain: cmd.NoRetain}
}

func (h *remote) preflight(input, arch string) error {
	cmd := *h.launch
	cmd.InputID, cmd.RequestedArch = input, arch
	q := cmd.startRequest(h.lease.ref.LeaseID)
	_, err := v1.Encode(v1.Frame{Version: v1.Version, Seq: ^uint32(0), Op: "start", Body: &q})
	return err
}

func (h *remote) Start(ctx context.Context, cmd Launch) (contract.Result, error) {
	var out contract.Result
	l := h.lease
	if h.launch == nil || l == nil || l.conn == nil || l.input == "" || l.input != cmd.InputID || h.launch.Key != cmd.Key {
		return out, ErrScope
	}
	q := cmd.startRequest(l.ref.LeaseID)
	l.input = "" // Even a lost acknowledgement consumes this launch.
	err := l.conn.Call(ctx, "start", &q, &out)
	if err != nil {
		// A lost response invalidates this observer. The next action is a
		// fresh lookup. Never let a second write on a dead stream mask it.
		l.conn.Close()
		l.conn = nil
	}
	return out, err
}

type wireLease struct {
	conn            channel
	ref             v1.Lease
	snapshot, input string
	proposal        []workspace.File
	owned           []workspace.File
}

func (l *wireLease) Close() error {
	if l.conn == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn := l.conn
	l.conn = nil
	defer conn.Close()
	return conn.Call(ctx, "close", &l.ref, &v1.Empty{})
}

func (l *wireLease) authorize(ctx context.Context, desktop bool) (v1.Status, error) {
	var st v1.Status
	if err := l.conn.Call(ctx, "status", &v1.Empty{}, &st); err != nil {
		return st, err
	}
	switch st.Access {
	case "allowed":
	case "paused":
		return st, devices.ErrPaused
	default:
		return st, devices.ErrDenied
	}
	if desktop && st.Desktop != "ready" {
		return st, ErrDesktop
	}
	return st, nil
}

func (l *wireLease) Inspect(ctx context.Context, files []workspace.File) (workspace.Inventory, error) {
	var inv v1.Inventory
	l.snapshot = ""
	if err := l.conn.Call(ctx, "inspect", &v1.Inspect{LeaseID: l.ref.LeaseID, Files: files}, &inv); err != nil {
		return workspace.Inventory{}, err
	}
	l.snapshot, l.proposal, l.owned = inv.SnapshotID, slices.Clone(files), inv.Owned
	index := func(files []workspace.File) map[string]workspace.File {
		set := make(map[string]workspace.File, len(files))
		for _, f := range files {
			set[f.Path] = f
		}
		return set
	}
	return workspace.Inventory{Owned: index(inv.Owned), Current: index(inv.Current)}, nil
}

func (l *wireLease) transfer(ctx context.Context, op string, f workspace.File) (v1.Slot, error) {
	var slot v1.Slot
	err := l.conn.Call(ctx, op, &v1.Transfer{LeaseID: l.ref.LeaseID, SnapshotID: l.snapshot, File: f}, &slot)
	return slot, err
}

func (l *wireLease) Stage(ctx context.Context, f workspace.File, r io.Reader) error {
	slot, err := l.transfer(ctx, "stage", f)
	if err != nil {
		return err
	}
	return l.conn.Upload(ctx, slot, r)
}

func (l *wireLease) Read(ctx context.Context, f workspace.File, w io.Writer) error {
	slot, err := l.transfer(ctx, "read", f)
	if err != nil {
		return err
	}
	return l.conn.Download(ctx, slot, w)
}

func (l *wireLease) Commit(ctx context.Context, changes workspace.ChangeSet) error {
	inspect := v1.Inspect{LeaseID: l.ref.LeaseID, Files: l.proposal}
	if l.snapshot == "" || !slices.Equal(changes.Files, l.proposal) || inspect.Preflight(l.owned) != nil {
		return v1.ErrFrame
	}
	q := v1.Commit{LeaseID: l.ref.LeaseID, SnapshotID: l.snapshot, InputID: workspace.InputID(changes.Files), UseMac: changes.UseMac}
	l.snapshot = ""
	var v v1.Verified
	if err := l.conn.Call(ctx, "commit", &q, &v); err != nil {
		return err
	}
	l.input = v.InputID
	return nil
}

func (h *remote) Pull(ctx context.Context, k contract.Key, path string, w io.Writer) (hash string, err error) {
	l, err := h.acquire(ctx, k, []string{"workspace", "pull"}, nil)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, l.Close()) }()
	var slot v1.Slot
	if err = l.conn.Call(ctx, "pull", &v1.Pull{LeaseID: l.ref.LeaseID, Path: path}, &slot); err != nil {
		return "", err
	}
	return slot.SHA256, l.conn.Download(ctx, slot, w)
}

func (h *remote) call(ctx context.Context, k contract.Key, caps []string, op string, q, r any) error {
	conn, err := h.open(ctx, k, caps)
	if err != nil {
		return err
	}
	defer conn.Close()
	return conn.Call(ctx, op, q, r)
}

func (h *remote) Lookup(ctx context.Context, k contract.Key) (contract.Result, error) {
	var r contract.Result
	e, err := find(k, k.RequestID)
	if err != nil || keyFor(e) != k || e.InputID == "" {
		return r, ErrScope
	}
	caps := []string{"foreground"}
	if e.Background || e.GUI || e.State == "running" || e.State == "interrupted" || e.State == "cancelled" {
		caps = append(caps, "live")
	}
	err = h.call(ctx, k, caps, "lookup", &v1.Lookup{Key: k, InputID: e.InputID, RunID: e.RunID}, &r)
	return r, err
}

func (h *remote) Cancel(ctx context.Context, k contract.Key, id string, force bool) (contract.Result, error) {
	var r contract.Result
	op, caps := "cancel", []string{"foreground", "live"}
	if force {
		op, caps = "stop", append(caps, "force")
	}
	err := h.call(ctx, k, caps, op, &v1.Target{Key: k, RunID: id}, &r)
	return r, err
}

func (h *remote) Logs(ctx context.Context, k contract.Key, id string, w io.Writer) error {
	r, err := h.Lookup(ctx, k)
	if err != nil {
		return err
	}
	if r.RunID != id || r.Exit == nil || r.Exit.LogRef == "" {
		return errors.New("no retained logs for this run")
	}
	var logs v1.Logs
	q := v1.Log{Target: v1.Target{Key: k, RunID: id}, LogRef: r.Exit.LogRef}
	if err = h.call(ctx, k, []string{"logs"}, "logs", &q, &logs); err != nil {
		return err
	}
	for _, stream := range []contract.Stream{logs.Stdout, logs.Stderr} {
		if _, err := io.Copy(w, bytes.NewReader(stream.Bytes)); err != nil {
			return err
		}
	}
	if logs.Stdout.Truncated || logs.Stderr.Truncated || logs.Stdout.Incomplete || logs.Stderr.Incomplete {
		return errors.New("Host logs are incomplete or truncated")
	}
	return nil
}

func desktopCaps() []string { return []string{"foreground", "live", "desktop"} }
func (h *remote) Windows(ctx context.Context, k contract.Key, id string) ([]Window, error) {
	var list v1.List
	if err := h.call(ctx, k, desktopCaps(), "windows", &v1.Target{Key: k, RunID: id}, &list); err != nil {
		return nil, err
	}
	windows := make([]Window, len(list.Windows))
	for i, w := range list.Windows {
		b := w.Bounds
		windows[i] = Window{ID: w.ID, Title: w.Title, Bounds: Rect{int(b.X), int(b.Y), int(b.Width), int(b.Height)}}
	}
	return windows, nil
}

func (h *remote) Place(ctx context.Context, k contract.Key, id, window string, b Rect) error {
	for _, n := range []int{b.X, b.Y, b.Width, b.Height} {
		if n < math.MinInt32 || n > math.MaxInt32 {
			return ErrScope
		}
	}
	q := v1.Placement{Selection: v1.Selection{Target: v1.Target{Key: k, RunID: id}, WindowID: window}, Bounds: v1.Rect{X: int32(b.X), Y: int32(b.Y), Width: int32(b.Width), Height: int32(b.Height)}}
	return h.call(ctx, k, desktopCaps(), "place", &q, &v1.Empty{})
}

func (h *remote) Capture(ctx context.Context, k contract.Key, id, window string) (Image, error) {
	conn, err := h.open(ctx, k, desktopCaps())
	if err != nil {
		return Image{}, err
	}
	defer conn.Close()
	var img v1.Image
	q := v1.Selection{Target: v1.Target{Key: k, RunID: id}, WindowID: window}
	if err := conn.Call(ctx, "capture", &q, &img); err != nil {
		return Image{}, err
	}
	if img.PNG.Size > 160<<20 {
		return Image{}, ErrDesktop
	}
	var data bytes.Buffer
	if err := conn.Download(ctx, img.PNG, &data); err != nil {
		return Image{}, err
	}
	return Image{Key: k, RunID: id, WindowID: window, PNG: data.Bytes()}, nil
}

var ErrReviewIncomplete = errors.New("review all changed managed files before applying to this PC")

// The v1 Host commits a complete inventory. Never imply approval for an
// unchecked remote edit or upload a stale version to make a partial plan fit.
func (l *wireLease) PrepareReview(ctx context.Context, changes workspace.ChangeSet) error {
	selected := make(map[string]bool, len(changes.UseMac))
	for _, p := range changes.UseMac {
		selected[p] = true
	}
	for p, owned := range changes.Before.Owned {
		if !selected[p] && changes.Before.Current[p] != owned {
			return ErrReviewIncomplete
		}
	}
	fresh, err := l.Inspect(ctx, changes.Files)
	if err != nil {
		return err
	}
	if !maps.Equal(fresh.Owned, changes.Before.Owned) || !maps.Equal(fresh.Current, changes.Before.Current) {
		return ErrConflictChanged
	}
	return nil
}
