package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"slices"
	"sync/atomic"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/localfs"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

// New binds the CLI and GUI to the same route and checkout checks. No network
// access occurs until the client requests an authenticated operation.
func New(store *devices.Store, root, target string) Client {
	c := Client{Registry: store, Root: root, Target: target, Trash: localfs.Trash}
	c.Host = &remote{open: func(ctx context.Context, k contract.Key, caps []string) (channel, error) {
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
		// The key is only for the exact, still-approved generation.
		cfg, err := store.SSHConfig(ctx, d.ID, d.Enrollment)
		if err != nil {
			return nil, err
		}
		if cfg.DeviceID != k.DeviceID {
			return nil, devices.ErrIdentity
		}
		conn, err := sshwire.Dial(ctx, cfg, caps)
		if err != nil {
			return nil, err
		}
		if slices.Contains(caps, v1.InlineCapability) {
			return &watchConnection{
				channel: conn, selector: target, address: cfg.Address, user: cfg.User,
				device: cfg.DeviceID, enrollment: d.Enrollment,
				host: cfg.HostKey, mac: cfg.Signer.PublicKey().Marshal(),
			}, nil
		}
		return conn, nil
	}}
	return c
}

type channel interface {
	Call(context.Context, string, any, any) error
	Upload(context.Context, v1.Slot, io.Reader) error
	Download(context.Context, v1.Slot, io.Writer) error
	Close() error
}

// Only a copy for one Run or Settle may hold a lease. Evidence and lookup
// always open a fresh, independently scoped connection.
type remote struct {
	session  *watchSession
	watching bool
	open     func(context.Context, contract.Key, []string) (channel, error)
	launch   *Launch
	settling bool
	adopt    bool // also settle files that WinRei never sent
	lease    *wireLease
	noTail   atomic.Bool // the Host is older and keeps the start of long output
}

// openTail also asks the Host to keep the end of long output. An older one
// refuses the connection for that, so nothing has started yet.
func (h *remote) openTail(ctx context.Context, k contract.Key, caps []string) (conn channel, tail bool, err error) {
	conn, err = h.open(ctx, k, append(slices.Clone(caps), "tail"))
	if !errors.Is(err, sshwire.Fault("unsupported")) {
		return conn, true, err
	}
	h.noTail.Store(true)
	conn, err = h.open(ctx, k, caps)
	return conn, false, err
}

func (h *remote) acquire(ctx context.Context, k contract.Key, caps []string) (*wireLease, error) {
	conn, err := h.open(ctx, k, caps)
	if err != nil {
		return nil, err
	}
	return reserve(ctx, conn, k, nil)
}

func reserve(ctx context.Context, conn channel, k contract.Key, replace *v1.Replacement) (*wireLease, error) {
	var ref v1.Lease
	if err := conn.Call(ctx, "acquire", &v1.Acquire{DeviceID: k.DeviceID, WorkspaceID: k.WorkspaceID, Replace: replace}, &ref); err != nil {
		conn.Close()
		return nil, err
	}
	return &wireLease{conn: conn, ref: ref}, nil
}

func (h *remote) Acquire(ctx context.Context, device, id string) (workspace.Lease, error) {
	k := contract.Key{DeviceID: device, WorkspaceID: id}
	caps := []string{"workspace"}
	cmd := h.launch
	if h.settling {
		if h.adopt {
			caps = append(caps, "adopt")
		}
		l, err := h.acquire(ctx, k, caps)
		if h.adopt && errors.Is(err, sshwire.Fault("unsupported")) {
			return nil, ErrNoAdopt
		}
		if err != nil {
			return nil, err
		}
		h.lease = l
		return l, nil
	}
	if cmd == nil {
		return h.acquire(ctx, k, caps)
	}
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
	if cmd.Live {
		caps = append(caps, v1.SyncCapability)
	}
	if cmd.Control {
		caps = controlCaps(caps, cmd.Input)
	}
	var replace *v1.Replacement
	if cmd.ReplaceRun != "" {
		incumbent, err := find(k, cmd.ReplaceRun)
		if err != nil || incumbent.RunID != cmd.ReplaceRun || !incumbent.GUI || incumbent.State != "running" || incumbent.ProgramHash != programHash(cmd.Dir, cmd.Program) {
			return nil, ErrReplace
		}
		replace = &v1.Replacement{Incumbent: v1.Target{Key: keyFor(incumbent), RunID: cmd.ReplaceRun}, Dir: cmd.Dir, Program: cmd.Program}
		caps = append(caps, "replace")
	}
	conn, _, err := h.openTail(ctx, k, caps)
	if cmd.Live && errors.Is(err, sshwire.Fault("unsupported")) {
		return nil, ErrNoSync
	}
	if cmd.Control && errors.Is(err, sshwire.Fault("unsupported")) {
		if cmd.Input {
			return nil, ErrNoInput
		}
		return nil, ErrNoControl
	}
	if err != nil {
		return nil, err
	}
	l, err := reserve(ctx, conn, k, replace)
	if err != nil {
		return nil, err
	}
	h.lease = l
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
	if cmd.Input {
		mode = "input"
	} else if cmd.Control {
		mode = "control"
	} else if cmd.GUI {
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
	live            bool // reservation for an already running live job
	inspected       time.Time
	reuse           *watchSession
	checkEvents     func() error
	changes         bool
	paths           []string
	delta           bool
	base            []workspace.File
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
	err := conn.Call(ctx, "close", &l.ref, &v1.Empty{})
	// This deadline is local to closing the lease. A live watcher can
	// discard the session and reconcile on a fresh connection.
	if l.live && errors.Is(err, context.DeadlineExceeded) {
		err = errors.Join(sshwire.ErrConnection, err)
	}
	if err == nil && l.reuse != nil {
		l.reuse.idle = conn
		l.reuse.until = time.Now().Add(90 * time.Second)
	} else {
		conn.Close()
	}
	return err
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
	if l.delta {
		var err error
		if inv, err = l.inspectDelta(ctx, files); err != nil {
			return workspace.Inventory{}, err
		}
	}
	if inv.SnapshotID == "" {
		l.inspected = time.Now()
		if err := l.conn.Call(ctx, "inspect", &v1.Inspect{LeaseID: l.ref.LeaseID, Files: files}, &inv); err != nil {
			return workspace.Inventory{}, err
		}
	}
	l.snapshot, l.proposal, l.owned = inv.SnapshotID, slices.Clone(files), inv.Owned
	return workspace.Inventory{Owned: workspace.Index(inv.Owned), Current: workspace.Index(inv.Current)}, nil
}

func (l *wireLease) transfer(ctx context.Context, op string, f workspace.File) (v1.Slot, error) {
	var slot v1.Slot
	err := l.conn.Call(ctx, op, &v1.Transfer{LeaseID: l.ref.LeaseID, SnapshotID: l.snapshot, File: f}, &slot)
	return slot, err
}

func (l *wireLease) Stage(ctx context.Context, f workspace.File, r io.Reader) error {
	if l.reuse != nil && len(l.paths) == 1 && l.paths[0] == f.Path && f.Size <= v1.MaxInline {
		data, err := io.ReadAll(io.LimitReader(r, v1.MaxInline+1))
		if err != nil {
			return err
		}
		defer clear(data)
		q := v1.Inline{Transfer: v1.Transfer{LeaseID: l.ref.LeaseID, SnapshotID: l.snapshot, File: f}, Data: data}
		return l.conn.Call(ctx, "stage-inline", &q, &v1.Empty{})
	}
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
	if l.checkEvents != nil {
		if err := l.checkEvents(); err != nil {
			return err
		}
	}
	q := v1.Commit{LeaseID: l.ref.LeaseID, SnapshotID: l.snapshot, InputID: workspace.InputID(changes.Files), UseMac: changes.UseMac}
	l.snapshot = ""
	var v v1.Verified
	if err := l.conn.Call(ctx, "commit", &q, &v); err != nil {
		if l.live && err == sshwire.Fault("conflict") {
			if len(l.paths) > 0 {
				return errReinspect
			}
			// Full reconciliation has already been attempted. Permit only
			// an inventory read for conflict review, never another commit.
			l.delta = false
			return errors.Join(err, workspace.ErrCommitConflict)
		}
		return err
	}
	l.input = v.InputID
	return nil
}

func (h *remote) Pull(ctx context.Context, k contract.Key, path string, w io.Writer) (hash string, err error) {
	l, err := h.acquire(ctx, k, []string{"workspace", "pull"})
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

// observe is a call whose reply can contain output.
func (h *remote) observe(ctx context.Context, k contract.Key, caps []string, op string, q, r any) (tail bool, err error) {
	conn, tail, err := h.openTail(ctx, k, caps)
	if err != nil {
		return tail, err
	}
	defer conn.Close()
	return tail, conn.Call(ctx, op, q, r)
}

func (h *remote) Lookup(ctx context.Context, k contract.Key) (contract.Result, error) {
	var r contract.Result
	e, err := find(k, k.RequestID)
	if err != nil || keyFor(e) != k || e.InputID == "" {
		return r, ErrScope
	}
	// A foreground run also outlives a lost observer. Without live the Host
	// may only call it unknown, and it could never be cancelled.
	_, err = h.observe(ctx, k, []string{"foreground", "live"}, "lookup", &v1.Lookup{Key: k, InputID: e.InputID, RunID: e.RunID}, &r)
	return r, err
}

func (h *remote) Cancel(ctx context.Context, k contract.Key, id string, force bool) (contract.Result, error) {
	var r contract.Result
	op, caps := "cancel", []string{"foreground", "live"}
	if force {
		op, caps = "stop", append(caps, "force")
	}
	_, err := h.observe(ctx, k, caps, op, &v1.Target{Key: k, RunID: id}, &r)
	return r, err
}

func (h *remote) Logs(ctx context.Context, k contract.Key, id string) (logs v1.Logs, err error) {
	r, err := h.Lookup(ctx, k)
	if err != nil {
		return logs, err
	}
	if r.RunID != id || r.Exit == nil || r.Exit.LogRef == "" {
		return logs, errors.New("no retained logs for this run")
	}
	q := v1.Log{Target: v1.Target{Key: k, RunID: id}, LogRef: r.Exit.LogRef}
	tail, err := h.observe(ctx, k, []string{"logs"}, "logs", &q, &logs)
	if err != nil {
		return logs, err
	}
	if logs.Stdout.Truncated || logs.Stderr.Truncated {
		err = ErrLogStart
		if !tail {
			err = ErrOldHost
		}
	}
	// What an older Host stored, or a capture that failed, may have no end.
	if logs.Stdout.Incomplete || logs.Stderr.Incomplete {
		err = errors.Join(err, ErrLogEnd)
	}
	return logs, err
}

func (h *remote) CodePage(ctx context.Context, k contract.Key) (uint32, error) {
	var r v1.Console
	err := h.call(ctx, k, []string{"console"}, "console", &v1.Empty{}, &r)
	return r.CodePage, err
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
	data, err := downloadImage(ctx, conn, img.PNG)
	if err != nil {
		return Image{}, err
	}
	return Image{Key: k, RunID: id, WindowID: window, PNG: data}, nil
}

func (h *remote) Snapshot(ctx context.Context, q v1.Snapshot) (v1.Shot, []byte, error) {
	conn, err := h.open(ctx, q.Selection.Target.Key, controlCaps(desktopCaps(), true))
	if err != nil {
		return v1.Shot{}, nil, err
	}
	defer conn.Close()
	var shot v1.Shot
	if err := conn.Call(ctx, "snapshot", &q, &shot); err != nil {
		return v1.Shot{}, nil, err
	}
	if !q.Accepts(&shot) {
		return v1.Shot{}, nil, v1.ErrFrame
	}
	data, err := downloadImage(ctx, conn, shot.PNG)
	return shot, data, err
}

func downloadImage(ctx context.Context, conn channel, slot v1.Slot) ([]byte, error) {
	if slot.Size > 160<<20 {
		return nil, errors.New("the window image is too large")
	}
	var data bytes.Buffer
	if err := conn.Download(ctx, slot, &data); err != nil {
		return nil, err
	}
	return data.Bytes(), nil
}
