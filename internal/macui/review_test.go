package macui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/client"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/setup"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

type reviewStub struct {
	review  func(context.Context, int) (client.Comparison, error)
	save    func(path string) error
	settle  func() error
	applied [][]client.Side
}

func (f *reviewStub) Review(ctx context.Context, _ string, i int) (client.Comparison, error) {
	if f.review != nil {
		return f.review(ctx, i)
	}
	return client.Comparison{Mac: "left", Windows: "right"}, nil
}

func (f *reviewStub) SaveCopy(_ context.Context, id string, _ int, path string) error {
	if id != "req" {
		return client.ErrScope
	}
	return f.save(path)
}

func (f *reviewStub) Settle(_ context.Context, id string, sides []client.Side) error {
	if id != "req" {
		return client.ErrScope
	}
	f.applied = append(f.applied, sides)
	if f.settle != nil {
		return f.settle()
	}
	return nil
}

func settle(tt *ui.Tester) {
	synctest.Wait()
	tt.Frame()
}

func conflictEntry(paths ...string) activity.Entry {
	e := activity.Entry{DeviceID: "pc", RequestID: "req", ProjectRoot: "/src/demo", State: "conflict"}
	for _, path := range paths {
		m := &workspace.File{Path: path}
		e.Conflicts = append(e.Conflicts, workspace.Conflict{Path: path, Owned: m, Mac: m, Windows: &workspace.File{Path: path, Size: 3}})
	}
	return e
}

func reviewScreen(t *testing.T, stub *reviewStub, e activity.Entry) (*app, *ui.Tester) {
	d := snapshot{pcs: []devices.Device{{ID: "pc", Alias: "desk"}}, jobs: []activity.Entry{e}}
	a := newApp("en", d)
	a.reviewFor = func(activity.Entry) reviewer { return stub }
	a.load = func() (snapshot, error) { return a.data.Peek(), nil }
	a.screen.Set(conflict)
	tt := render(t, a.window)
	settle(tt)
	return a, tt
}

func apply(t *testing.T, tt *ui.Tester, label string) ui.AccessInfo {
	t.Helper()
	b, ok := tt.AccessByRole(ui.RoleButton, label)
	if !ok {
		t.Fatal("missing", label, tt.Texts())
	}
	return b
}

// The list repeats what was chosen, so look for the button.
func choose(t *testing.T, tt *ui.Tester, side string) {
	t.Helper()
	b, ok := tt.AccessByRole(ui.RoleRadio, side)
	if !ok {
		t.Fatal("missing", side, tt.Texts())
	}
	tt.ClickAt(b.Bounds.Center())
}

func TestEveryFileNeedsAChoice(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &reviewStub{}
		a, tt := reviewScreen(t, f, conflictEntry("first.txt", "src/last.cs"))
		for _, side := range []string{"Use Mac version", "Use PC version"} {
			if b, ok := tt.AccessByRole(ui.RoleRadio, side); !ok || b.Checked {
				t.Fatal("a side is chosen beforehand", b)
			}
		}
		button := apply(t, tt, "Apply all 2")
		choose(t, tt, "Use Mac version")
		if !button.Disabled || !apply(t, tt, "Apply all 2").Disabled || !tt.HasText("2 files, 1 chosen") {
			t.Fatal("applies files that nobody looked at")
		}
		// Another job and a new check of the PC leave the choices alone.
		d := a.data.Peek()
		d.jobs = append(slices.Clone(d.jobs), activity.Entry{RequestID: "unrelated"})
		d.pcs = []devices.Device{{ID: "pc", Alias: "desk", Checked: time.Now()}}
		a.data.Set(d)
		settle(tt)
		click(t, tt, "Next file")
		settle(tt)
		choose(t, tt, "Use PC version")
		if b := apply(t, tt, "Apply all 2"); b.Disabled || b.Bounds != button.Bounds {
			t.Fatal("off or moved", b, tt.Texts())
		}
		f.settle = func() error {
			e := d.jobs[0]
			e.State, e.Resolved, e.UsedPC, e.Trash = "resolved", []string{"first.txt", "src/last.cs"}, []string{"src/last.cs"}, "~/.Trash/WinRei 2026-12-01 12.00.00"
			d.jobs = []activity.Entry{e}
			a.load = func() (snapshot, error) { return d, nil }
			return nil
		}
		hidden := false
		a.hide = func() { hidden = true }
		tt.ClickAt(button.Bounds.Center())
		settle(tt)
		if len(f.applied) != 1 || !slices.Equal(f.applied[0], []client.Side{client.KeepMac, client.KeepPC}) {
			t.Fatal(f.applied)
		}
		for _, text := range []string{"Conflicts resolved", "Run it again", "“WinRei 2026-12-01 12.00.00”", "Used the Mac version", "Used the PC version"} {
			if !tt.HasText(text) {
				t.Fatal(text, tt.Texts())
			}
		}
		// The second click of a double click must not close the page unread.
		click(t, tt, "Done")
		if hidden {
			t.Fatal("closed by a double click")
		}
		tt.Advance(time.Second)
		click(t, tt, "Done")
		if !hidden || len(f.applied) != 1 {
			t.Fatal(hidden, f.applied)
		}
		a.screen.Set(jobs)
		tt.Frame()
		if !tt.HasText("Used the PC version") || !tt.HasText("In the Trash") {
			t.Fatal("lost in Activity", tt.Texts())
		}
	})
}

func TestOneFileNeedsNoList(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, tt := reviewScreen(t, &reviewStub{}, conflictEntry("only.txt"))
		if tt.HasText("Next file") || tt.HasText("1 / 1") || tt.HasText("chosen") || !tt.HasText("1 file conflict") {
			t.Fatal(tt.Texts())
		}
		if _, ok := tt.AccessNamed("Conflicting files"); ok {
			t.Fatal("list of one")
		}
		choose(t, tt, "Use PC version")
		if apply(t, tt, "Apply").Disabled {
			t.Fatal("off")
		}
	})
}

// A receipt from an older version can be settled in part.
func TestOnlyOpenFilesAreAsked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &reviewStub{}
		e := conflictEntry("done.txt", "open.txt")
		e.Resolved = []string{"done.txt"}
		_, tt := reviewScreen(t, f, e)
		if tt.HasText("done.txt") {
			t.Fatal(tt.Texts())
		}
		choose(t, tt, "Use Mac version")
		click(t, tt, "Apply")
		settle(tt)
		if len(f.applied) != 1 || !slices.Equal(f.applied[0], []client.Side{"", client.KeepMac}) {
			t.Fatal(f.applied)
		}
	})
}

func TestChoicesSayWhatTheyDo(t *testing.T) {
	file := &workspace.File{Size: 1}
	for name, tc := range map[string]struct {
		workspace.Conflict
		texts []string
	}{
		"unsent":          {workspace.Conflict{Mac: file, Windows: file}, []string{"Replaces the file on the PC", "Replaces the file on the Mac"}},
		"deleted on PC":   {workspace.Conflict{Owned: file, Mac: file}, []string{"Creates it on the PC again", "Deletes it on the Mac too"}},
		"deleted on Mac":  {workspace.Conflict{Owned: file, Windows: file}, []string{"Deletes it on the PC too", "Creates it on the Mac again"}},
		"left out":        {workspace.Conflict{Owned: file, Windows: file, LeftOut: true}, []string{"Deletes it on the PC only", "Not possible, the Mac no longer sends this file"}},
		"changed on both": {workspace.Conflict{Owned: &workspace.File{}, Mac: file, Windows: file}, []string{"Replaces the file on the PC", "Replaces the file on the Mac"}},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				for _, binary := range []bool{false, true} {
					e := conflictEntry()
					tc.Path = "file.bin"
					e.Conflicts = []workspace.Conflict{tc.Conflict}
					_, tt := reviewScreen(t, &reviewStub{review: func(context.Context, int) (client.Comparison, error) { return client.Comparison{Binary: binary}, nil }}, e)
					for _, text := range tc.texts {
						if !tt.HasText(text) {
							t.Error(text, tt.Texts())
						}
					}
					for label, f := range map[string]*workspace.File{"Mac · Open": tc.Mac, "PC · Open": tc.Windows} {
						if _, ok := tt.AccessNamed(label); ok != (binary && f != nil) {
							t.Error(label, ok)
						}
					}
				}
			})
		})
	}
}

// Nothing is replaced after a change. The user compares and chooses again.
func TestChangeResetsChoices(t *testing.T) {
	for _, refreshed := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			f, reviews, stale := &reviewStub{}, 0, false
			f.review = func(context.Context, int) (client.Comparison, error) {
				reviews++
				if stale {
					return client.Comparison{}, client.ErrConflictChanged
				}
				return client.Comparison{Mac: "left", Windows: "right"}, nil
			}
			a, tt := reviewScreen(t, f, conflictEntry("only.txt"))
			before := apply(t, tt, "Apply")
			f.settle = func() error {
				if refreshed { // the record has the new versions now
					d := a.data.Peek()
					e := conflictEntry("only.txt")
					e.Conflicts[0].Windows = &workspace.File{Path: "only.txt", Size: 9}
					d.jobs = []activity.Entry{e}
					a.load = func() (snapshot, error) { return d, nil }
				} else {
					stale = true
				}
				return client.ErrConflictChanged
			}
			choose(t, tt, "Use PC version")
			click(t, tt, "Apply")
			settle(tt)
			settle(tt)
			after := apply(t, tt, "Apply")
			if reviews < 2 || !after.Disabled || after.Bounds != before.Bounds || !tt.HasText("nothing was replaced") {
				t.Fatal(refreshed, reviews, after, tt.Texts())
			}
			if tt.HasText("Run the command again to compare") == refreshed {
				t.Fatal(tt.Texts())
			}
			// The page and the footer agree on the way out.
			if strings.Contains(a.note.Peek(), "Run the command again") == refreshed || tt.HasText("Compare again") {
				t.Fatal(a.note.Peek(), tt.Texts())
			}
			choose(t, tt, "Use Mac version")
			if apply(t, tt, "Apply").Disabled != !refreshed {
				t.Fatal("choice on an unseen version", tt.Texts())
			}
		})
	}
}

func TestFailedApplyKeepsChoices(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &reviewStub{settle: func() error { return devices.ErrOffline }}
		_, tt := reviewScreen(t, f, conflictEntry("only.txt"))
		choose(t, tt, "Use Mac version")
		before := apply(t, tt, "Apply")
		tt.ClickAt(before.Bounds.Center())
		settle(tt)
		if after := apply(t, tt, "Apply"); after.Disabled || after.Bounds != before.Bounds || !tt.HasText("The PC isn’t responding") {
			t.Fatal(after, tt.Texts())
		}
	})
}

// Neither many nor long paths push the footer out of its place.
func TestLongFailureFits(t *testing.T) {
	long := strings.Repeat("긴 폴더 이름/", 30) + "WWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWW"
	for _, lang := range languages {
		for _, failure := range []error{
			client.NotRestored{Paths: []string{long + "1", long + "2", long, long}, Err: client.ErrConflictChanged},
			client.NotRestored{Paths: []string{"a.txt"}, Err: devices.ErrOffline},
			client.Refused{Path: long},
			client.ErrUnconfirmed, client.ErrNotApplied, client.ErrReviewIncomplete, client.ErrConflictChanged,
		} {
			synctest.Test(t, func(t *testing.T) {
				a := newApp(lang, snapshot{jobs: []activity.Entry{conflictEntry("one.txt", "two.txt")}})
				a.reviewFor = func(activity.Entry) reviewer { return &reviewStub{} }
				a.screen.Set(conflict)
				tt := renderAt(t, a.window, minWidth, minHeight)
				settle(tt)
				label := fmt.Sprintf(a.t("%d개 모두 적용", "Apply all %d"), 2)
				before := apply(t, tt, label).Bounds
				r := &reviewPane{app: a, entry: a.data.Peek().jobs[0]}
				a.note.Set(r.failure(failure))
				tt.Frame()
				text, ok := tt.Find(a.note.Peek())
				after := apply(t, tt, label).Bounds
				if !ok || after != before || text.Y < minHeight-76 || text.Y+text.H > minHeight || text.X+text.W > after.X {
					t.Errorf("%v at %v, button %v, was %v", a.note.Peek(), text, after, before)
				}
				if left, ok := errors.AsType[client.NotRestored](failure); ok && strings.Contains(a.note.Peek(), fmt.Sprintf(a.t(" 외 %d개", " and %d more"), 2)) != (len(left.Paths) == 4) {
					t.Error(a.note.Peek())
				}
			})
		}
	}
}

// A version that can't be compared here opens as a private copy that nothing
// can run by accident, and it is gone after the review.
func TestOpenedVersions(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("the Mac app")
	}
	root := t.TempDir()
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)
	if err := errors.Join(os.Mkdir(filepath.Join(root, "bin"), 0700), os.WriteFile(filepath.Join(root, "bin", "run.command"), []byte("mac"), 0755), os.Symlink("run.command", filepath.Join(root, "bin", "link"))); err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		f := &reviewStub{review: func(context.Context, int) (client.Comparison, error) { return client.Comparison{Binary: true}, nil }}
		f.save = func(path string) error {
			if _, err := os.Lstat(path); err == nil {
				return os.ErrExist // as the real one does
			}
			return os.WriteFile(path, []byte("pc"), 0755)
		}
		e := conflictEntry("bin/run.command", "bin/link")
		e.ProjectRoot = root
		a, tt := reviewScreen(t, f, e)
		var shown []string
		a.preview = func(path string) error { shown = append(shown, path); return nil }
		for _, label := range []string{"Mac · Open", "PC · Open", "PC · Open"} {
			click(t, tt, label)
			settle(tt)
		}
		if len(shown) != 3 || filepath.Base(shown[0]) != "run (Mac).command" || filepath.Base(shown[2]) != "run (PC).command" {
			t.Fatal(shown, tt.Texts())
		}
		for path, want := range map[string]string{shown[0]: "mac", shown[2]: "pc"} {
			data, err := os.ReadFile(path)
			info, e := os.Stat(path)
			mark, e2 := exec.Command("/usr/bin/xattr", "-p", "com.apple.quarantine", path).Output()
			if errors.Join(err, e, e2) != nil || string(data) != want || info.Mode().Perm() != 0600 || len(mark) == 0 || !strings.HasPrefix(path, temp) {
				t.Fatal(path, string(data), info.Mode(), string(mark), err, e, e2)
			}
		}
		folder, err := os.Stat(a.copies)
		if err != nil || folder.Mode().Perm() != 0700 {
			t.Fatal(folder, err)
		}
		f.save = func(path string) error { return errors.Join(os.WriteFile(path, nil, 0600), devices.ErrOffline) }
		click(t, tt, "PC · Open")
		settle(tt)
		if _, err := os.Lstat(shown[2]); len(shown) != 3 || err == nil || !tt.HasText("The PC isn’t responding") {
			t.Fatal("left a partial copy", shown, tt.Texts())
		}
		click(t, tt, "Next file")
		settle(tt)
		click(t, tt, "Mac · Open") // became a link since
		settle(tt)
		if len(shown) != 3 || a.note.Peek() == "" {
			t.Fatal("followed a link", shown)
		}
		click(t, tt, "Back to activity")
		if left, err := os.ReadDir(temp); err != nil || len(left) != 0 || len(f.applied) != 0 {
			t.Fatal("copies stayed", left, err)
		}
		if data, err := os.ReadFile(filepath.Join(root, "bin", "run.command")); err != nil || string(data) != "mac" {
			t.Fatal("changed the project", err)
		}
	})
}

func TestLateComparisonCannotLeak(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		canceled := make(chan struct{})
		f := &reviewStub{review: func(ctx context.Context, i int) (client.Comparison, error) {
			if i == 0 {
				<-ctx.Done()
				close(canceled)
				return client.Comparison{Mac: "stale"}, nil
			}
			return client.Comparison{Binary: true}, nil
		}}
		_, tt := reviewScreen(t, f, conflictEntry("first.txt", "src/last.cs"))
		_ = tt.Click("Use Mac version") // not before the versions are there
		click(t, tt, "src/last.cs")
		settle(tt)
		select {
		case <-canceled:
		default:
			t.Fatal("old comparison still running")
		}
		if !tt.HasText("isn’t a text file") || tt.HasText("stale") || !tt.HasText("0 chosen") {
			t.Fatalf("unsafe choice: %v", tt.Texts())
		}
	})
}

func TestToolStatusOffersOnlyRelevantActions(t *testing.T) {
	a := newApp("en", snapshot{setup: setup.Status{CLIState: setup.Installed, CodexState: setup.Repair, ClaudeState: setup.Blocked}})
	a.store = testStore{}
	tt := render(t, a.window)
	if !tt.HasText("Installed") || !tt.HasText("This skill was edited or isn’t WinRei’s, so it was left alone.") || tt.HasText("Repair") {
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
	a := newApp("en", d)
	a.store = testStore{}
	tt := render(t, a.window)
	if !tt.HasText("Everything is installed.") || tt.HasText("Reinstall") {
		t.Fatal(tt.Texts())
	}
	d.setup.ClaudeState, d.setup.CodexState = setup.Repair, setup.Repair
	a.data.Set(d)
	tt.Frame()
	if tt.HasText("Everything is installed.") || !tt.HasText("agents share this skill") {
		t.Fatal(tt.Texts())
	}
}

func TestBackReturnsToSameReceiptWithoutApplying(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &reviewStub{}
		a, tt := reviewScreen(t, f, conflictEntry("first.txt"))
		a.job.Set("req")
		tt.Frame()
		settle(tt)
		choose(t, tt, "Use Mac version")
		tt.Key(ui.Cmd, ui.KeyBracketLeft)
		if a.screen.Peek() != jobs || a.job.Peek() != "req" || !tt.HasText("first.txt") {
			t.Fatal(tt.Texts())
		}
		click(t, tt, "Resolve")
		settle(tt)
		label, _ := tt.Find("Activity")
		if keys, ok := tt.Find("⌘["); !ok || keys.X-label.X-label.W > 12 {
			t.Fatal("the shortcut stands away from its label", label, keys)
		}
		if !apply(t, tt, "Apply").Disabled {
			t.Fatal("a previous decision survived leaving the review")
		}
		click(t, tt, "Back to activity")
		if a.screen.Peek() != jobs || len(f.applied) != 0 {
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
		_, tt := reviewScreen(t, f, conflictEntry("first.txt", "src/last.cs"))
		if tt.HasText("Comparing files") {
			t.Fatal("flashed progress after immediate response")
		}
		choose(t, tt, "Use Mac version")
		click(t, tt, "src/last.cs")
		settle(tt)
		choose(t, tt, "Use Mac version")
		before, ok := tt.Find("Use PC version")
		if !ok || apply(t, tt, "Apply all 2").Disabled {
			t.Fatal("missing action row")
		}
		revisit = true
		click(t, tt, "first.txt")
		for frame := range 20 {
			tt.Frame()
			if pos, ok := tt.Find("Use PC version"); !ok || pos.Y != before.Y {
				t.Fatalf("action shifted on frame %d from %v to %v", frame, before, pos)
			}
			if frame < 5 && tt.HasText("Comparing files") {
				t.Fatalf("progress flashed at frame %d", frame)
			}
			if !apply(t, tt, "Apply all 2").Disabled {
				t.Fatalf("unreviewed choice became applicable on frame %d", frame)
			}
		}
		if !tt.HasText("Comparing files") {
			t.Fatal("missing slow host feedback")
		}
		close(release)
		settle(tt)
		after, ok := tt.Find("Use PC version")
		if !ok || after.Y != before.Y || !apply(t, tt, "Apply all 2").Disabled || !tt.HasText("2 files, 1 chosen") || !tt.HasText("This file changed again") {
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
	a := newApp("en", snapshot{jobs: []activity.Entry{e}})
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

func TestJobRows(t *testing.T) {
	code := func(n uint32) *uint32 { return &n }
	for _, tc := range []struct {
		state string
		exit  *uint32
		kind  string
		ko    string
	}{
		{"exited", code(0), "succeeded", "성공"},
		{"exited", code(3), "failed", "실패"},
		{"submitting", nil, "running", "실행 중"},
		{"unknown", nil, "unknown-outcome", "결과 모름"},
		{"something new", nil, "unknown-outcome", "결과 모름"},
		{"interrupted", nil, "interrupted", "중단됨"},
		{"transfer-failed", nil, "failed", "전송 실패"},
	} {
		a := newApp("ko", snapshot{jobs: []activity.Entry{{DeviceID: "pc", RequestID: "req", ProjectRoot: "/src/demo", State: tc.state, ExitCode: tc.exit}}})
		if kind, label := a.jobState(a.data.Peek().jobs[0]); kind != tc.kind || label != tc.ko {
			t.Error(tc.state, kind, label)
		}
		a.screen.Set(jobs)
		tt := render(t, a.window)
		// The number is for the details of a failure only.
		if tt.HasText("종료 코드") != (tc.kind == "failed" && tc.exit != nil) || tt.HasText("현재 상태 확인") != (tc.exit == nil) || !tt.HasText("demo · "+tc.ko) {
			t.Error(tc.state, tt.Texts())
		}
	}
	a := newApp("en", snapshot{})
	noon := time.Date(2026, 3, 1, 12, 0, 0, 0, time.Local)
	a.tick(noon)
	for at, want := range map[time.Time]string{noon.Add(-12 * time.Hour): "Today 00:00", noon.Add(-13 * time.Hour): "Yesterday 23:00", noon.AddDate(0, 0, -2): "Feb 27 12:00", noon.AddDate(-1, 0, 0): "Mar 1, 2025"} {
		if got := a.when(at); got != want {
			t.Error(got, want)
		}
	}
}
