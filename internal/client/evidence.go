package client

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/contract"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

type Window struct {
	ID, Title string
	Bounds    Rect
}
type Rect struct{ X, Y, Width, Height int }
type Image struct {
	Key             contract.Key
	RunID, WindowID string
	PNG             []byte
}

// Choose reports the open windows when an action names none of them.
type Choose struct{ Windows []Window }

func (Choose) Error() string { return "select one current window from this run" }

func programHash(dir, program string) string {
	return fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%q %q", dir, program)))
}

func (c Client) replacement(ctx context.Context, k contract.Key, dir, program string) (string, error) {
	entries, e := activity.Recent()
	if e != nil {
		return "", e
	}
	var live string
	for _, r := range entries {
		if r.WorkspaceID != k.WorkspaceID || r.DeviceID != k.DeviceID || !r.GUI || r.ProgramHash != programHash(dir, program) {
			continue
		}
		switch r.State {
		case "running", "unknown", "submitting":
			latest, err := c.Status(ctx, r.RequestID)
			if err != nil {
				return "", ErrReplace
			}
			if latest.State == contract.Running {
				if live != "" {
					return "", ErrReplace
				}
				live = latest.RunID
			}
		}
	}
	if live == "" {
		return "", ErrReplace
	}
	return live, nil
}

// Closed is an ErrClosed with the last result of the run. A canceled one may
// have no exit.
type Closed struct{ contract.Result }

func (Closed) Error() string { return ErrClosed.Error() }
func (Closed) Unwrap() error { return ErrClosed }

func (c Client) open(ctx context.Context, id string) (contract.Result, error) {
	job, err := c.Status(ctx, id)
	if err != nil {
		return job, err
	}
	switch job.State {
	case contract.Running:
		return job, nil
	case contract.Exited, contract.Cancelled:
		return job, Closed{job}
	}
	return job, fmt.Errorf("this run is %s and has no windows to show", job.State)
}

// explain finds out whether a window request failed because the app has
// closed since. Every other failure keeps its own reason.
func (c Client) explain(ctx context.Context, id string, err error) error {
	if err == nil {
		return nil
	}
	if _, now := c.open(ctx, id); errors.Is(now, ErrClosed) {
		return now
	}
	return err
}

func (c Client) windows(ctx context.Context, id string) (contract.Result, []Window, error) {
	job, e := c.open(ctx, id)
	if e != nil {
		return job, nil, e
	}
	if _, e = c.ready(ctx, job.Key, true); e != nil {
		return job, nil, e
	}
	windows, e := c.Host.Windows(ctx, job.Key, job.RunID)
	if e != nil {
		return job, nil, c.explain(ctx, id, e)
	}
	seen := map[string]bool{}
	for _, w := range windows {
		if w.ID == "" || seen[w.ID] {
			return job, nil, ErrScope
		}
		seen[w.ID] = true
	}
	return job, windows, nil
}

func (c Client) Windows(ctx context.Context, id string) ([]Window, error) {
	_, w, e := c.windows(ctx, id)
	return w, e
}

// WindowAction requires a scoped live window. A nil rect requests a capture.
func (c Client) WindowAction(ctx context.Context, id, window, dest string, rect *Rect) error {
	job, windows, err := c.windows(ctx, id)
	if err != nil {
		return err
	}
	if window == "" && len(windows) == 1 {
		window = windows[0].ID
	}
	for _, w := range windows {
		if w.ID != window {
			continue
		}
		if rect != nil {
			if rect.Width < 1 || rect.Height < 1 {
				return errors.New("invalid window size")
			}
			return c.explain(ctx, id, c.Host.Place(ctx, job.Key, job.RunID, window, *rect))
		}
		return saveNew(dest, func(dst io.Writer) error {
			img, e := c.Host.Capture(ctx, job.Key, job.RunID, window)
			if e != nil {
				return c.explain(ctx, id, e)
			}
			if img.Key != job.Key || img.RunID != job.RunID || img.WindowID != window {
				return ErrScope
			}
			return writePNG(dst, img.PNG, 0, 0)
		})
	}
	return Choose{windows}
}

// A coordinate reference is safe to expose only for its exact image size.
func writePNG(dst io.Writer, data []byte, width, height int) error {
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || int64(cfg.Width)*int64(cfg.Height) > 36000000 ||
		width != 0 && (cfg.Width != width || cfg.Height != height) {
		return errors.New("invalid window image")
	}
	if _, err = png.Decode(bytes.NewReader(data)); err != nil {
		return errors.New("incomplete window image")
	}
	_, err = dst.Write(data)
	return err
}

func (c Client) Pull(ctx context.Context, path, dest string) error {
	path = strings.ReplaceAll(path, `\`, "/")
	path = strings.TrimPrefix(path, "./")
	if !fs.ValidPath(path) || path == "." || strings.ContainsAny(path, ":\x00") {
		return errors.New("choose a workspace-relative file")
	}
	_, k, e := c.scope()
	if e != nil {
		return e
	}
	if _, e = c.ready(ctx, k, false); e != nil {
		return e
	}
	return saveNew(dest, func(dst io.Writer) error {
		hash := sha256.New()
		want, e := c.Host.Pull(ctx, k, path, io.MultiWriter(dst, hash))
		if e != nil {
			return e
		}
		if fmt.Sprintf("%x", hash.Sum(nil)) != want {
			return errors.New("artifact failed byte verification")
		}
		return nil
	})
}

var errNewOutput = errors.New("choose a new output file")

func checkNewOutput(dest string) error {
	if dest == "" {
		return errors.New("specify an output file")
	}
	if _, err := os.Lstat(dest); !errors.Is(err, fs.ErrNotExist) {
		return errNewOutput
	}
	return nil
}

// Publish only after verification. A concurrent local edit always wins.
func saveNew(dest string, write func(io.Writer) error) error {
	if err := checkNewOutput(dest); err != nil {
		return err
	}
	f, e := os.CreateTemp(filepath.Dir(dest), ".winrei-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	e = write(f)
	if err := f.Close(); e == nil {
		e = err
	}
	if e != nil {
		return e
	}
	return os.Link(f.Name(), dest)
}

// Diff writes an explicitly requested comparison into a new private file.
// Source bytes never enter the model-facing receipt.
func (c Client) Diff(ctx context.Context, id, dest string) error {
	return saveNew(dest, func(w io.Writer) error {
		opts, k, err := c.scope()
		if err != nil {
			return err
		}
		conflict, err := conflictAt(k, id)
		if err != nil {
			return err
		}
		if _, err = c.ready(ctx, k, false); err != nil {
			return err
		}
		opts.CheckAccess = func() error { return c.checkScope(ctx, k) }
		return workspace.Diff(ctx, opts, c.Host, *conflict, w)
	})
}
