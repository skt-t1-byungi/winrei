package macui

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/client"
	"github.com/skt-t1-byungi/winrei/internal/setup"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

type reviewStub struct {
	review  func(context.Context, int) (client.Comparison, error)
	saved   []string
	applied [][]int
}

func (f *reviewStub) Review(ctx context.Context, _ string, i int) (client.Comparison, error) {
	if f.review != nil {
		return f.review(ctx, i)
	}
	return client.Comparison{Mac: "left", Windows: "right"}, nil
}
func (f *reviewStub) SaveCopy(_ context.Context, id string, i int, path string) error {
	if id != "req" || i != 1 {
		return client.ErrScope
	}
	f.saved = append(f.saved, path)
	return nil
}
func (f *reviewStub) ApplyMac(_ context.Context, id string, indices []int) error {
	if id != "req" {
		return client.ErrScope
	}
	f.applied = append(f.applied, slices.Clone(indices))
	return nil
}

func settle(tt *ui.Tester) {
	synctest.Wait()
	tt.Frame()
}

func reviewScreen(t *testing.T, stub *reviewStub) (*app, *ui.Tester) {
	e := activity.Entry{DeviceID: "pc", RequestID: "req", ProjectRoot: "/demo", State: "conflict"}
	for _, path := range []string{"first.txt", "src/last.cs"} {
		m := &workspace.File{Path: path}
		e.Conflicts = append(e.Conflicts, workspace.Conflict{Path: path, Owned: m, Mac: m, Windows: &workspace.File{Path: path, Size: 3}})
	}
	d := snapshot{jobs: []activity.Entry{e}}
	a := newApp(false, d)
	a.reviewFor = func(activity.Entry) reviewer { return stub }
	a.load = func() (snapshot, error) { return d, nil }
	a.screen.Set(conflict)
	tt := render(t, a.window)
	settle(tt)
	return a, tt
}

func TestReviewRequiresSeparateConfirmation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &reviewStub{}
		a, tt := reviewScreen(t, f)
		click(t, tt, "Use Mac version")
		d := a.data.Peek()
		d.jobs = append(d.jobs, activity.Entry{RequestID: "unrelated"})
		a.data.Set(d)
		settle(tt)
		click(t, tt, "src/last.cs")
		settle(tt)
		click(t, tt, "Use Mac version")
		if !tt.HasText("Apply (2)…") {
			t.Fatalf("choices lost: %v", tt.Texts())
		}
		click(t, tt, "Deselect")
		trigger, ok := tt.Find("Apply (1)…")
		if !ok {
			t.Fatal("missing action")
		}
		tt.ClickAt(trigger.Center())
		confirm, ok := tt.Find("Replace on PC")
		if !ok || !trigger.Intersect(confirm).Empty() {
			t.Fatal("repeated click can confirm overwrite")
		}
		click(t, tt, "Cancel")
		settle(tt)
		if len(f.applied) != 0 || !tt.HasText("Apply (1)…") {
			t.Fatal("cancel must preserve choices without applying")
		}
		click(t, tt, "Apply (1)…")
		click(t, tt, "Replace on PC")
		settle(tt)
		if len(f.applied) != 1 || !slices.Equal(f.applied[0], []int{0}) {
			t.Fatalf("applied %v", f.applied)
		}
	})
}

func TestCopyAndDeferNeverApply(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &reviewStub{}
		a, tt := reviewScreen(t, f)
		click(t, tt, "Later")
		settle(tt)
		a.savePath = func(string) (string, error) { return "", nil }
		click(t, tt, "Save PC copy…")
		settle(tt)
		if len(f.saved) != 0 {
			t.Fatal("cancelled save wrote a copy")
		}
		a.savePath = func(s string) (string, error) { return "/outside/" + s, nil }
		click(t, tt, "Save PC copy…")
		settle(tt)
		click(t, tt, "Back to activity")
		if !slices.Equal(f.saved, []string{"/outside/last (Windows).cs"}) || len(f.applied) != 0 || a.screen.Peek() != jobs {
			t.Fatal("unexpected write or navigation", f.saved)
		}
	})
}

func TestLateComparisonCannotEnableBinaryReplacement(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cancelled := make(chan struct{})
		f := &reviewStub{review: func(ctx context.Context, i int) (client.Comparison, error) {
			if i == 0 {
				<-ctx.Done()
				close(cancelled)
				return client.Comparison{Mac: "stale"}, nil
			}
			return client.Comparison{Binary: true}, nil
		}}
		_, tt := reviewScreen(t, f)
		click(t, tt, "src/last.cs")
		settle(tt)
		select {
		case <-cancelled:
		default:
			t.Fatal("old comparison still running")
		}
		_ = tt.Click("Use Mac version")
		if !tt.HasText("No text preview") || tt.HasText("Apply (1)…") {
			t.Fatalf("unsafe choice: %v", tt.Texts())
		}
	})
}

func TestToolStatusOffersOnlyRelevantActions(t *testing.T) {
	a := newApp(false, snapshot{setup: setup.Status{CLIState: setup.Installed, CodexState: setup.Repair, ClaudeState: setup.Blocked}})
	tt := render(t, a.window)
	if !tt.HasText("Installed") || !tt.HasText("Check the installation path") || tt.HasText("Repair") {
		t.Fatal(tt.Texts())
	}
	for _, label := range []string{"winrei command Reinstall", "Claude Code Reinstall"} {
		if _, ok := tt.Find(label); ok {
			t.Fatal(label)
		}
	}
	var shown string
	a.reveal = func(s string) error { shown = s; return nil }
	click(t, tt, "Claude Code · Show in Finder")
	if shown != "~/.claude/skills/winrei" {
		t.Fatal(shown)
	}
	click(t, tt, "Codex Reinstall")
	if !tt.HasText("Apply changes") {
		t.Fatal(tt.Texts())
	}
}

func TestInstallMessageTracksCurrentState(t *testing.T) {
	d := snapshot{setup: setup.Status{CLIState: setup.Installed, CodexState: setup.Installed, ClaudeState: setup.Installed}}
	a := newApp(false, d)
	tt := render(t, a.window)
	if !tt.HasText("Installation complete") || tt.HasText("Reinstall") {
		t.Fatal(tt.Texts())
	}
	d.setup.ClaudeState, d.setup.CodexState = setup.Repair, setup.Repair
	a.data.Set(d)
	tt.Frame()
	if tt.HasText("Installation complete") || !tt.HasText("agents share this skill") {
		t.Fatal(tt.Texts())
	}
}

func TestBackReturnsToSameReceiptWithoutApplying(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &reviewStub{}
		a, tt := reviewScreen(t, f)
		a.job.Set("req")
		tt.Frame()
		settle(tt)
		click(t, tt, "Use Mac version")
		tt.Key(ui.Cmd, ui.KeyBracketLeft)
		if a.screen.Peek() != jobs || a.job.Peek() != "req" || !tt.HasText("2 remaining") {
			t.Fatal(tt.Texts())
		}
		click(t, tt, "Review conflicts")
		settle(tt)
		if tt.HasText("Apply (1)…") {
			t.Fatal("a previous decision survived leaving the review")
		}
		back, ok := tt.Find("Back to activity")
		first, found := tt.Find("first.txt")
		if !ok || !found || back.Y+back.H >= first.Y {
			t.Fatal("return control must precede file list")
		}
		click(t, tt, "Back to activity")
		if a.screen.Peek() != jobs || len(f.applied) != 0 || len(f.saved) != 0 {
			t.Fatal("return unexpectedly changed files")
		}
	})
}

func TestSlowReviewIsStableAndCannotApplyStaleChoice(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var revisit bool
		release := make(chan struct{})
		f := &reviewStub{review: func(ctx context.Context, i int) (client.Comparison, error) {
			if i == 0 && revisit {
				select {
				case <-release:
				case <-ctx.Done():
				}
				return client.Comparison{}, client.ErrConflictChanged
			}
			return client.Comparison{Mac: "before", Windows: "after"}, nil
		}}
		_, tt := reviewScreen(t, f)
		if tt.HasText("Comparing files") {
			t.Fatal("flashed progress after immediate response")
		}
		click(t, tt, "Use Mac version")
		click(t, tt, "src/last.cs")
		settle(tt)
		before, ok := tt.Find("Save PC copy…")
		if !ok {
			t.Fatal("missing action row")
		}
		revisit = true
		click(t, tt, "first.txt")
		for frame := 0; frame < 20; frame++ {
			tt.Frame()
			if pos, ok := tt.Find("Save PC copy…"); !ok || pos.Y != before.Y {
				t.Fatalf("action shifted on frame %d from %v to %v", frame, before, pos)
			}
			if frame < 5 && tt.HasText("Comparing files") {
				t.Fatalf("progress flashed at frame %d", frame)
			}
			if a, ok := tt.AccessByRole(ui.RoleButton, "Apply (1)…"); !ok || !a.Disabled {
				t.Fatalf("unreviewed choice became applicable on frame %d", frame)
			}
		}
		if !tt.HasText("Comparing files") {
			t.Fatal("missing slow host feedback")
		}
		close(release)
		settle(tt)
		after, ok := tt.Find("Save PC copy…")
		t.Logf("20 frames, save action y before %.2f after %.2f", before.Y, after.Y)
		if !ok || after.Y != before.Y || tt.HasText("Apply (1)…") || !tt.HasText("The files changed") {
			t.Fatalf("failed review retained decision or moved controls %v", tt.Texts())
		}
	})
}

func conflictList(n int) *app {
	e := activity.Entry{RequestID: "req", DeviceID: "pc", ProjectRoot: "/demo", State: "conflict"}
	for i := range n {
		file := &workspace.File{Path: fmt.Sprintf("src/subfolder/file_%05d.cs", i)}
		e.Conflicts = append(e.Conflicts, workspace.Conflict{Path: file.Path, Owned: file, Mac: file, Windows: file})
	}
	stub := &reviewStub{review: func(ctx context.Context, _ int) (client.Comparison, error) {
		<-ctx.Done()
		return client.Comparison{}, ctx.Err()
	}}
	a := newApp(false, snapshot{jobs: []activity.Entry{e}})
	a.reviewFor = func(activity.Entry) reviewer { return stub }
	a.screen.Set(conflict)
	return a
}

func TestConflictListKeyboardAndBoundedRendering(t *testing.T) {
	a := conflictList(1000)
	tt := render(t, a.window)
	if tt.HasText("file_00999") || len(tt.Texts()) > 100 {
		t.Fatal("offscreen rows were mounted")
	}
	click(t, tt, "src/subfolder/file_00000.cs")
	tt.Key(0, ui.KeyDown)
	if info, ok := tt.AccessByRole(ui.RoleListItem, "src/subfolder/file_00001.cs"); !ok || !info.Selected {
		t.Fatalf("arrow did not select next file %+v", info)
	}
	tt.Key(0, ui.KeyEnd)
	tt.Frame()
	if info, ok := tt.AccessByRole(ui.RoleListItem, "src/subfolder/file_00999.cs"); !ok || !info.Selected {
		t.Fatalf("End did not reach last conflict %+v", info)
	}
	tt.Key(0, ui.KeyHome)
	tt.Frame()
	if info, ok := tt.AccessByRole(ui.RoleListItem, "src/subfolder/file_00000.cs"); !ok || !info.Selected {
		t.Fatalf("Home did not return to first conflict %+v", info)
	}
}

func BenchmarkOpenConflictList(b *testing.B) {
	for _, n := range []int{50, 1000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			a := conflictList(n)
			b.ReportAllocs()
			for b.Loop() {
				tt := ui.NewTester(a.window, width, height)
				tt.Frame()
				tt.Close()
			}
		})
	}
}

func TestReviewActionDoesNotMoveUnderPointer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &reviewStub{}
		a, tt := reviewScreen(t, f)
		a.savePath = func(string) (string, error) { t.Error("choice moved under pointer"); return "", nil }
		before, ok := tt.Find("Use Mac version")
		if !ok {
			t.Fatal(tt.Texts())
		}
		point := before.Center()
		point.X = before.X + 6
		tt.ClickAt(point)
		settle(tt)
		after, ok := tt.Find("Deselect")
		if !ok || before != after {
			t.Fatalf("action moved: %+v -> %+v", before, after)
		}
		tt.ClickAt(point)
		settle(tt)
		if tt.HasText("Deselect") || len(f.saved) > 0 || len(f.applied) > 0 {
			t.Fatal(tt.Texts())
		}
	})
}
