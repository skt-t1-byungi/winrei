// Package workspacetest simulates workspace operations on a disposable
// filesystem. It is for client tests only. Locks and ownership are in memory;
// this does not emulate Windows, crash recovery or process lifetime.
package workspacetest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

// Home gives the test an empty user settings directory of its own.
func Home(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
}

// Write replaces one file below dir and creates its folders.
func Write(t *testing.T, dir, name, text string) {
	t.Helper()
	file := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

// Check requires exactly this text in one file below dir.
func Check(t *testing.T, dir, name, text string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil || string(b) != text {
		t.Fatalf("unexpected bytes in %s: %q %v", name, b, err)
	}
}

type Host struct {
	Adopt    bool // approvals can cover files that were never sent
	deviceID string
	t        testing.TB
	mu       sync.Mutex
	copies   map[string]*copyState
}

type copyState struct {
	dir   string
	lock  chan struct{}
	owned map[string]workspace.File
}

func New(t testing.TB, deviceID string) *Host {
	return &Host{t: t, deviceID: deviceID, copies: make(map[string]*copyState)}
}

func (h *Host) state(id string) *copyState {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.copies[id] == nil {
		h.copies[id] = &copyState{dir: h.t.TempDir(), lock: make(chan struct{}, 1)}
	}
	return h.copies[id]
}

// Dir returns the disposable execution directory, e.g. to simulate edits.
func (h *Host) Dir(id string) string { return h.state(id).dir }

func (h *Host) Acquire(ctx context.Context, deviceID, id string) (workspace.Lease, error) {
	if deviceID == "" || deviceID != h.deviceID || id == "" {
		return nil, errors.New("unknown device or workspace")
	}
	state := h.state(id)
	select {
	case state.lock <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	root, err := os.OpenRoot(state.dir)
	if err != nil {
		<-state.lock
		return nil, err
	}
	return &lease{copyState: state, root: root, adopt: h.Adopt, staged: make(map[string][]byte)}, nil
}

type lease struct {
	*copyState
	root   *os.Root
	adopt  bool
	staged map[string][]byte
	closed bool
}

func (l *lease) Close() error {
	if l.closed {
		return nil
	}
	l.closed = true
	defer func() { <-l.lock }()
	return l.root.Close()
}

func (l *lease) read(name string) ([]byte, error) {
	if !fs.ValidPath(name) || strings.Contains(name, `\`) {
		return nil, errors.New("invalid path")
	}
	for p := name; p != "."; p = path.Dir(p) {
		fi, err := l.root.Lstat(p)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		if err == nil && (fi.Mode()&fs.ModeSymlink != 0 || (p == name && !fi.Mode().IsRegular())) {
			return nil, errors.New("unsafe destination")
		}
	}
	return l.root.ReadFile(name)
}

func file(name string, data []byte) workspace.File {
	return workspace.File{Path: name, Size: int64(len(data)), SHA256: fmt.Sprintf("%x", sha256.Sum256(data))}
}

func (l *lease) Inspect(ctx context.Context, files []workspace.File) (workspace.Inventory, error) {
	current := make(map[string]workspace.File)
	names := make(map[string]workspace.File)
	maps.Copy(names, l.owned)
	for _, f := range files {
		names[f.Path] = f
	}
	for name := range names {
		if ctx.Err() != nil {
			return workspace.Inventory{}, ctx.Err()
		}
		b, err := l.read(name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return workspace.Inventory{}, err
		}
		current[name] = file(name, b)
	}
	l.staged = make(map[string][]byte) // staged for an earlier proposal
	return workspace.Inventory{Owned: maps.Clone(l.owned), Current: current}, nil
}

func (l *lease) Stage(ctx context.Context, f workspace.File, r io.Reader) error {
	b, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	if file(f.Path, b) != f {
		return errors.New("incomplete or corrupt stage")
	}
	l.staged[f.Path] = b
	return ctx.Err()
}

// Commit checks the proposal like the Windows Host. It does not trust the
// lists of writes and removals that the client derived for itself.
func (l *lease) Commit(ctx context.Context, changes workspace.ChangeSet) error {
	staged := l.staged
	inv, err := l.Inspect(ctx, changes.Files)
	if err != nil {
		return err
	}
	l.staged = staged
	if !maps.Equal(inv.Owned, changes.Before.Owned) || !maps.Equal(inv.Current, changes.Before.Current) {
		return errors.New("workspace changed since inspection")
	}
	want := workspace.Index(changes.Files)
	paths := maps.Clone(want)
	maps.Copy(paths, inv.Owned)
	var approved, send, remove []string
	for _, name := range slices.Sorted(maps.Keys(paths)) {
		owned, managed := inv.Owned[name]
		current, exists := inv.Current[name]
		next, wanted := want[name]
		if owned != current && (wanted || exists) {
			if !managed && !l.adopt {
				return errors.New("foreign file")
			}
			approved = append(approved, name)
		}
		if wanted && next != current {
			if data, ok := l.staged[name]; !ok || next != file(name, data) {
				return errors.New("missing verified stage")
			}
			send = append(send, name)
		} else if !wanted && exists {
			remove = append(remove, name)
		}
	}
	if !slices.Equal(approved, slices.Sorted(slices.Values(changes.UseMac))) {
		return errors.New("stale or missing approval")
	}
	if len(l.staged) != len(send) {
		return errors.New("unexpected stage")
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	for _, name := range send {
		if err := l.root.MkdirAll(path.Dir(name), 0700); err != nil {
			return err
		}
		if err := l.replace(name, l.staged[name]); err != nil {
			return err
		}
	}
	for _, name := range remove {
		if err := l.root.Remove(name); err != nil {
			return err
		}
	}
	l.owned = want
	return nil
}

func (l *lease) replace(name string, b []byte) error {
	f, err := os.CreateTemp(l.dir, ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return l.root.Rename(filepath.Base(f.Name()), name)
}

func (l *lease) Read(ctx context.Context, f workspace.File, w io.Writer) error {
	b, err := l.read(f.Path)
	if err != nil {
		return err
	}
	if file(f.Path, b) != f {
		return errors.New("stale recovery")
	}
	_, err = io.Copy(w, bytes.NewReader(b))
	if err != nil {
		return err
	}
	return ctx.Err()
}
