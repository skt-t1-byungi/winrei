//go:build unix

package client

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/contract"
	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
	"github.com/skt-t1-byungi/winrei/internal/workspace/workspacetest"
)

func TestRunTellsWhatHappened(t *testing.T) {
	c, _ := scripted(t)
	for name, text := range map[string]string{".env": "A=1", "deploy/server.pem": "x", "config.txt": "password" + "=synthetic", ".DS_Store": "", "node_modules/x": "", "skip": ""} {
		workspacetest.Write(t, c.Root, name, text)
	}
	var steps []Step
	c.Progress = func(d devices.Device, s Step) {
		if d.Alias != "STUDIO-PC" || d.Arch != "x64" {
			t.Error("unnamed PC", d)
		}
		steps = append(steps, s)
	}
	for _, opt := range []Options{{Exclude: []string{"skip"}}, {Background: true}, {GUI: true}, {Exec: true}} {
		steps = nil
		opt.Program, opt.Dir = "secret-command", "."
		o, err := c.Run(t.Context(), opt)
		if err != nil || o.PC != "STUDIO-PC" {
			t.Fatal(o, err)
		}
		want := []Step{StepConnect, StepSend, StepRun}
		withheld := []string{".env", "config.txt", "deploy/server.pem"}
		if opt.Exec {
			want, withheld = []Step{StepConnect, StepRun}, nil
		}
		if !slices.Equal(steps, want) || !slices.Equal(o.Withheld, withheld) {
			t.Fatal(steps, o.Withheld)
		}
		e, err := find(o.Key, o.RequestID)
		if err != nil || e.ProjectRoot != c.Root {
			t.Fatal("job without its project", e, err)
		}
	}
	c.Registry.(*reviewHost).device.Desktop = "locked"
	steps = nil
	if o, err := c.Run(t.Context(), Options{Program: "app", Dir: ".", GUI: true}); err != ErrDesktop || o.PC != "STUDIO-PC" || !slices.Equal(steps, []Step{StepConnect}) {
		t.Fatal(o, err, steps)
	}
}

func TestLaunchReasonIsUnchanged(t *testing.T) {
	c, pc := scripted(t)
	pc.outlive = true // so that the reply comes from the lookup
	for _, reason := range []string{contract.BatchFile, contract.ProgramNotFound, contract.NotStarted, "A sentence from an older Host."} {
		pc.launchFailed = reason
		o, err := c.Run(t.Context(), Options{Program: "npm", Dir: "."})
		if err != nil || o.State != contract.LaunchFailed || o.Reason != reason {
			t.Fatal(o, err)
		}
	}
}

func TestWhichPartOfTheOutputIsMissing(t *testing.T) {
	for _, tc := range []struct {
		name                       string
		old, truncated, incomplete bool
		start, end                 bool
	}{
		{name: "complete"},
		{name: "complete, old Host", old: true},
		{name: "long", truncated: true, start: true},
		{name: "long, old Host", old: true, truncated: true, end: true},
		{name: "stored by an old Host", incomplete: true, end: true},
		{name: "capture failed after long output", truncated: true, incomplete: true, start: true, end: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, pc := scripted(t)
			pc.old = tc.old
			pc.logs.Stdout = contract.Stream{Bytes: []byte("out\n"), Truncated: tc.truncated, Incomplete: tc.incomplete}
			o, err := c.Run(t.Context(), Options{Program: "app", Dir: "."})
			if err != nil || o.NoTail != tc.old || o.Exit.Stdout.Truncated != tc.truncated {
				t.Fatal(o, err)
			}
			r, err := c.Report(t.Context(), o.RequestID)
			if err != nil || r.NoTail != tc.old || r.PC != o.PC || r.Arch != o.Arch || r.RunID != o.RunID {
				t.Fatal(r, err)
			}
			var b bytes.Buffer
			err = c.Logs(t.Context(), o.RequestID, &b)
			if b.String() != "out\n실패" || errors.Is(err, ErrLogStart) != tc.start || errors.Is(err, ErrLogEnd) != tc.end || errors.Is(err, ErrOldHost) != (tc.old && tc.truncated) || (err == nil) == (tc.start || tc.end) {
				t.Fatal(b.String(), err)
			}
		})
	}
}

func TestStatusTakesTheEndOfTheLog(t *testing.T) {
	c, pc := scripted(t)
	pc.logs.Stdout = contract.Stream{Bytes: []byte(strings.Repeat("a line\n", v1.MaxExcerpt/7) + "a line\nlast\n")}
	o, err := c.Run(t.Context(), Options{Program: "app", Dir: "."})
	if err != nil {
		t.Fatal(err)
	}
	all := len(pc.logs.Stdout.Bytes)
	for _, tc := range []struct {
		incomplete, old, cut bool
		size                 int
	}{{false, false, true, v1.MaxExcerpt}, {true, false, true, 0}, {false, true, false, all}} {
		pc.result.Exit = &contract.Exit{Code: 7, LogRef: "log-id", Stdout: contract.Stream{Truncated: true}, Stderr: contract.Stream{Truncated: true}}
		pc.logs.Stdout.Incomplete, pc.old = tc.incomplete, tc.old // stored by, or still, an earlier version
		r, err := c.Report(t.Context(), o.RequestID)
		if err != nil || string(r.Exit.Stderr.Bytes) != "실패" || r.Exit.Stderr.Truncated || r.Exit.Stdout.Truncated != tc.cut || r.Exit.Stdout.Incomplete || r.NoTail != tc.old {
			t.Fatal(r, err)
		}
		if b := r.Exit.Stdout.Bytes; len(b) != tc.size || tc.size > 0 && !strings.HasSuffix(string(b), "\nlast\n") {
			t.Fatal(tc, len(b))
		}
	}
}

func TestClosedAppIsNotALockedDesktop(t *testing.T) {
	start := func(t *testing.T) (Client, *scriptedPC, string) {
		c, pc := scripted(t)
		o, err := c.Run(t.Context(), Options{Program: "app", Dir: ".", GUI: true})
		if err != nil {
			t.Fatal(err)
		}
		return c, pc, o.RunID
	}
	exit := func(pc *scriptedPC) {
		pc.result.State, pc.result.Exit = contract.Exited, &contract.Exit{Code: 3}
	}
	actions := func(c Client, id string) map[string]error {
		out := filepath.Join(t.TempDir(), "shot.png")
		_, list := c.Windows(t.Context(), id)
		return map[string]error{
			"windows": list,
			"capture": c.WindowAction(t.Context(), id, "stable", out, nil),
			"move":    c.WindowAction(t.Context(), id, "stable", "", &Rect{0, 0, 10, 10}),
		}
	}
	t.Run("before", func(t *testing.T) {
		c, pc, id := start(t)
		exit(pc)
		for name, err := range actions(c, id) {
			closed, ok := errors.AsType[Closed](err)
			if !ok || !errors.Is(err, ErrClosed) || errors.Is(err, ErrDesktop) || closed.Exit.Code != 3 || closed.RunID != id {
				t.Fatal(name, err)
			}
		}
	})
	for _, op := range []string{"windows", "capture", "move"} {
		t.Run("during "+op, func(t *testing.T) {
			c, pc, id := start(t)
			calls := 0
			pc.windows = func() error {
				if calls++; calls == 1 && op != "windows" {
					return nil
				}
				exit(pc)
				return sshwire.Fault("not-found")
			}
			if err := actions(c, id)[op]; !errors.Is(err, ErrClosed) {
				t.Fatal(err)
			}
		})
	}
	t.Run("others", func(t *testing.T) {
		c, pc, id := start(t)
		pc.windows = func() error { return sshwire.Fault("unavailable") }
		for name, err := range actions(c, id) {
			if err != sshwire.Fault("unavailable") {
				t.Fatal("hid the reason", name, err)
			}
		}
		c.Registry.(*reviewHost).device.Desktop = "locked"
		for name, err := range actions(c, id) {
			if err != ErrDesktop {
				t.Fatal(name, err)
			}
		}
		// The run is not known to have ended, locked or not.
		pc.result.State = contract.Interrupted
		for name, err := range actions(c, id) {
			if err == nil || errors.Is(err, ErrClosed) || errors.Is(err, ErrDesktop) || !strings.Contains(err.Error(), "interrupted") {
				t.Fatal(name, err)
			}
		}
	})
	t.Run("unknown", func(t *testing.T) {
		c, pc, id := start(t)
		pc.missing = true
		for name, err := range actions(c, id) {
			if !errors.Is(err, ErrUnknown) || errors.Is(err, ErrClosed) {
				t.Fatal(name, err)
			}
		}
	})
}

func TestConflictNamesEveryFile(t *testing.T) {
	c, pc := reviewPair(t)
	workspacetest.Write(t, c.Root, "new", "mac")
	workspacetest.Write(t, pc, "new", "pc")
	workspacetest.Write(t, pc, "a", "pc")
	workspacetest.Write(t, pc, "b", "pc")
	workspacetest.Write(t, c.Root, "b", "mac")
	workspacetest.Write(t, c.Root, ".env", "A=1")
	o, err := c.Run(t.Context(), Options{Program: "test", Dir: "."})
	var all workspace.Conflicts
	if !errors.As(err, &all) {
		t.Fatal(err)
	}
	var got []string
	for _, f := range all {
		got = append(got, f.Path+": "+string(f.Change()))
	}
	if want := []string{"a: changed on the PC", "b: changed on both", "new: not sent by WinRei"}; !slices.Equal(got, want) || !slices.Equal(o.Withheld, []string{".env"}) {
		t.Fatal(got, o.Withheld)
	}
	if list, _ := activity.Recent(); len(list) != 1 || list[0].ProjectRoot != c.Root || len(list[0].Conflicts) != 3 {
		t.Fatal(list)
	}
}

// The same edit on both sides loses nothing, so nobody has to decide.
func TestSameChangeOnBothSides(t *testing.T) {
	c, pc := reviewPair(t)
	workspacetest.Write(t, c.Root, "a", "same")
	workspacetest.Write(t, pc, "a", "same")
	opts, _, err := c.scope()
	if err != nil {
		t.Fatal(err)
	}
	sync := func() error { return workspace.Sync(t.Context(), opts, c.Host, nil) }
	if err := sync(); err != nil {
		t.Fatal(err)
	}
	workspacetest.Write(t, c.Root, "a", "next")
	if err := sync(); err != nil {
		t.Fatal("not accepted", err)
	}
	workspacetest.Check(t, pc, "a", "next")
	workspacetest.Write(t, c.Root, "never sent", "same")
	workspacetest.Write(t, pc, "never sent", "same")
	if err := sync(); err == nil {
		t.Fatal("took a file that WinRei never sent")
	}
}

func TestCodePage(t *testing.T) {
	c, pc := scripted(t)
	if got := c.CodePage(t.Context()); got != 949 {
		t.Fatal(got)
	}
	pc.paused = true
	if got := c.CodePage(t.Context()); got != 0 {
		t.Fatal("paused", got)
	}
	pc.paused, pc.old = false, true
	if got := c.CodePage(t.Context()); got != 0 {
		t.Fatal("older Host", got)
	}
	synctest.Test(t, func(t *testing.T) { // the output waits for the answer
		c.Host = &remote{open: func(ctx context.Context, _ contract.Key, _ []string) (channel, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		}}
		start := time.Now()
		if got := c.CodePage(t.Context()); got != 0 || time.Since(start) > 5*time.Second {
			t.Fatal("silent PC", got, time.Since(start))
		}
	})
}
