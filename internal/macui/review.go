package macui

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/client"
	"github.com/skt-t1-byungi/winrei/internal/design"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

type reviewer interface {
	Review(context.Context, string, int) (client.Comparison, error)
	SaveCopy(context.Context, string, int, string) error
	Settle(context.Context, string, []client.Side) error
}

func (d snapshot) record(id string) activity.Entry {
	for _, j := range d.jobs {
		if id == "" || j.RequestID == id {
			return j
		}
	}
	return activity.Entry{}
}

// pending holds the conflicts of a receipt that nobody decided on.
func pending(entry activity.Entry) []int {
	var left []int
	for i, f := range entry.Conflicts {
		if !slices.Contains(entry.Resolved, f.Path) {
			left = append(left, i)
		}
	}
	return left
}

// Choices live only while this receipt is open. An activity refresh that
// replaces the receipt invalidates the view and any pending comparison.
type reviewPane struct {
	*app
	service        reviewer
	entry          activity.Entry
	pc             string
	pending        []int
	current, retry *ui.Signal[int]
	choices        *ui.Signal[[]client.Side] // like the conflicts, "" where nothing is chosen
	checking       *ui.Signal[bool]
}

func (a *app) reviewWindow() {
	ui.Shortcut(ui.Cmd, ui.KeyBracketLeft, func() { a.navigate(jobs) })
	// A refresh for an unrelated CLI job must not reset ongoing decisions.
	type source struct {
		entry activity.Entry
		pc    string
	}
	current := ui.NewMemoFunc(func() source {
		d := a.data.Get()
		e := d.record(a.job.Get())
		return source{e, a.name(d, e.DeviceID)}
	}, func(x, y source) bool { return reflect.DeepEqual(x, y) })
	ui.Dynamic(func() {
		v := current.Get()
		ui.OnCleanup(a.dropCopies)
		a.reviewReceipt(v.entry, v.pc)
	})
}

// wayBack stands where the switch between the places is on the other pages.
func (a *app) wayBack() {
	ui.Row().DragWindow().Style(s.Width(s.Fill), s.Height(44), s.PaddingLeft(78), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		ui.ButtonBase().Label(a.t("작업 기록으로", "Back to activity")).OnClick(func() { a.navigate(jobs) }).Disabled(a.working).
			Style(selectable, s.Width(s.Auto), s.PaddingY(7)).Children(func() {
			design.Icon("back", 16)
			ui.Text(a.t("작업 기록", "Activity")).Style(s.FontSize(13))
			ui.Text("⌘[").Style(mono, s.TextColor(design.Muted))
		})
	})
}

func (a *app) reviewReceipt(entry activity.Entry, pc string) {
	t := a.t
	r := reviewPane{app: a, entry: entry, pc: pc, pending: pending(entry),
		choices: ui.NewSignalFunc(make([]client.Side, len(entry.Conflicts)), slices.Equal[[]client.Side])}
	if entry.State == "conflict" && len(r.pending) > 0 && entry.ProjectRoot != "" {
		r.service = a.reviewFor(entry)
	}
	if r.service == nil {
		a.reviewed(entry)
		return
	}
	r.current = ui.NewSignal(r.pending[0])
	r.retry = ui.NewSignal(0)
	r.checking = ui.NewSignal(true)
	title := t(fmt.Sprintf("파일 %d개 충돌", len(r.pending)), plural(len(r.pending), "file conflict"))
	sub := t("PC에서 바뀐 파일이 있어 멈췄습니다. 파일마다 남길 버전을 고르세요.", "Files changed on the PC, so WinRei stopped. Choose the version to keep for each file.")
	if len(r.pending) == 1 {
		sub = t("PC에서 바뀐 파일이 있어 멈췄습니다. 남길 버전을 고르세요.", "A file changed on the PC, so WinRei stopped. Choose the version to keep.")
	}
	// Three levels, from the outside in: the job on top and at the bottom,
	// the files on the left, and one file with its two answers on the right.
	ui.Column().Style(s.Size(s.Fill, s.Fill)).Children(func() {
		a.wayBack()
		plate(a.project(entry), title, sub, "", "stop")
		ui.Row().Style(s.Width(s.Fill), s.Height(0), s.Grow(1), s.Align(s.Stretch)).Children(func() {
			var left float32 = 32
			if len(r.pending) > 1 {
				r.files()
				left = 20
			}
			ui.Column().Style(design.Grow, s.Padding(14, 32, 16, left)).Children(func() {
				ui.DynamicOn(func() [2]int { return [2]int{r.current.Get(), r.retry.Get()} }, func(at [2]int) { r.file(at[0]) })
			})
		})
		r.footer()
	})
}

// reviewed is the page after the files are settled, and the one of a record
// that can't be compared.
func (a *app) reviewed(entry activity.Entry) {
	t := a.t
	solved := entry.State == "resolved"
	title, sub, close := t("비교할 수 없는 기록", "Nothing to compare"), t("이 기록에는 파일을 비교할 정보가 없습니다. 명령을 다시 실행하면 새로 비교합니다.", "This record has nothing to compare. Run the command again to compare the files anew."), t("닫기", "Close")
	if solved {
		title, sub, close = t("충돌 해결됨", "Conflicts resolved"), t("명령은 아직 실행하지 않았습니다. 터미널이나 에이전트에서 다시 실행하세요.", "The command hasn’t run yet. Run it again from the terminal or your agent."), t("완료", "Done")
	}
	ui.Column().Style(s.Size(s.Fill, s.Fill), s.PaddingBottom(24)).Children(func() {
		a.wayBack()
		plate(a.project(entry), title, sub, "", "")
		ui.ScrollView().KeepScrollbars(true).Style(scroll).Children(func() {
			inset(func() {
				ui.Box().Style(s.Height(12))
				if solved {
					a.outcomes(entry)
				}
			})
		})
		inset(func() {
			a.notice()
			ui.Row().Style(design.Row, s.PaddingTop(16), s.Justify(s.End)).Children(func() {
				// The button stands near the one that applied the choices. A
				// double click there must not close the window unread.
				shown := ui.Current().Now()
				button(close, solved, func() {
					if ui.Current().Now().Sub(shown) > 500*time.Millisecond {
						a.hide()
					}
				}).Disabled(a.working)
			})
		})
	})
}

func (r *reviewPane) files() {
	t, entry := r.t, r.entry
	ui.Column().Style(s.Width(226), s.Padding(14, 14, 0, 16), s.Background(design.Rail), s.BorderWidth(0, 1, 0, 0), s.BorderColor(design.Line)).Children(func() {
		list := ui.List(r.pending, func(i int) int { return i }, func(i int, row ui.ListRow) {
			file := entry.Conflicts[i]
			status := func() string {
				switch r.choices.Get()[i] {
				case client.KeepMac:
					return t("Mac 버전 사용", "Use Mac version")
				case client.KeepPC:
					return t("PC 버전 사용", "Use PC version")
				}
				return r.changeLabel(file)
			}
			row.Element().Description(status).Tooltip(file.Path)
			ui.Row().Style(selectable, s.PaddingY(12), s.When(row.Selected, chosen)).Children(func() {
				ui.Box().Style(s.Size(16), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.DynamicOn(func() bool { return r.choices.Get()[i] != "" }, func(done bool) {
						if done {
							mark("succeeded")
							return
						}
						design.Icon("log", 16)
					})
				})
				ui.Column().Style(design.Grow, s.Gap(5)).Children(func() {
					ui.Text(file.Path).Style(s.FontSize(12), s.SingleLine(true), s.Ellipsis("…"))
					ui.Text(status).Style(design.Small)
				})
			})
		}).Select(r.current).Label(t("충돌 파일", "Conflicting files")).RowLabel(func(i int) string { return entry.Conflicts[i].Path }).
			SelectionColor(selected).SelectionTextColor(design.Ink).EstimatedRowHeight(60).Style(listScroll)
		list.Disabled(r.working)
		initial := true
		ui.Watch(r.current.Get, func(i, _ int) {
			if initial {
				initial = false // Keep the outcome when an updated receipt reopens.
				return
			}
			r.note.Set("")
			r.checking.Set(true)
			list.ScrollTo(slices.Index(r.pending, i), 0)
		})
	})
}

func (a *app) changeLabel(f workspace.Conflict) string {
	switch f.Change() {
	case workspace.Unsent:
		return a.t("PC에 원래 있던 파일", "Already on the PC")
	case workspace.DeletedPC:
		return a.t("PC에서 삭제됨", "Deleted on the PC")
	case workspace.DeletedMac:
		return a.t("Mac에서 삭제됨", "Deleted on the Mac")
	case workspace.LeftOutMac:
		return a.t("Mac에서 더는 보내지 않는 파일", "No longer sent from the Mac")
	case workspace.ChangedPC:
		return a.t("PC에서만 수정", "Changed on the PC")
	default:
		return a.t("양쪽에서 수정", "Changed on both")
	}
}

// brief names the first files by their ends, which tell them apart. The
// footer has room for a few lines only.
func (r *reviewPane) brief(paths ...string) string {
	const files, length = 2, 32
	var named []string
	for _, name := range paths[:min(len(paths), files)] {
		if all := []rune(name); len(all) > length {
			name = "…\u2060" + string(all[len(all)-length:]) // a line must not end after the …
		}
		named = append(named, name)
	}
	list := strings.Join(named, ", ")
	if n := len(paths) - files; n > 0 {
		list += fmt.Sprintf(r.t(" 외 %d개", " and %d more"), n)
	}
	return list
}

func (r *reviewPane) failure(err error) string {
	t := r.t
	// The errors of Settle first. They also carry their cause, which would
	// sound as if nothing had been replaced.
	if left, ok := errors.AsType[client.NotRestored](err); ok {
		return fmt.Sprintf(t("적용하지 못했고, Mac에서 이 파일을 되돌리지 못했습니다: %s. 바뀌기 전 파일은 휴지통에 있습니다.", "Couldn’t apply this, or undo it on the Mac for: %s. The replaced files are in the Trash."), r.brief(left.Paths...))
	}
	if refused, ok := errors.AsType[client.Refused](err); ok {
		return fmt.Sprintf(t("이 Mac이 보내지 않는 파일이라 PC 버전을 쓸 수 없습니다: %s. 아무것도 바꾸지 않았습니다.", "This Mac doesn’t send %s, so it can’t use the PC version. Nothing was replaced."), r.brief(refused.Path))
	}
	switch {
	case errors.Is(err, client.ErrUnconfirmed):
		return t("PC가 적용을 마쳤는지 알 수 없습니다. 명령을 다시 실행하면 확인합니다. 바뀌기 전 파일은 휴지통에 있습니다.", "The PC didn’t confirm the change. Run the command again to check. The replaced files are in the Trash.")
	case errors.Is(err, client.ErrTrash):
		return t("바뀔 파일을 휴지통에 넣지 못해 아무것도 바꾸지 않았습니다.", "Couldn’t move the replaced files to the Trash, so nothing was replaced.")
	case errors.Is(err, client.ErrNoAdopt):
		return t("PC에 원래 있던 파일을 바꾸려면 PC의 WinRei를 업데이트하세요. 아무것도 바꾸지 않았습니다.", "Update WinRei on the PC to replace a file that was already there. Nothing was replaced.")
	case errors.Is(err, client.ErrNotApplied):
		return t("PC가 파일을 바꾸지 못했습니다. PC에서 열려 있거나 읽기 전용인지 확인하세요. 아무것도 바꾸지 않았습니다.", "The PC couldn’t replace the files. Check if one is open or read-only there. Nothing was replaced.")
	case errors.Is(err, client.ErrReviewIncomplete):
		return t("PC에서 바뀐 파일이 더 있어 아무것도 바꾸지 않았습니다. 명령을 다시 실행하면 함께 비교합니다.", "More files changed on the PC, so nothing was replaced. Run the command again to compare them all.")
	case errors.Is(err, client.ErrConflictChanged):
		note := t("비교한 뒤 파일이 또 바뀌어 아무것도 바꾸지 않았습니다. ", "A file changed after the comparison, so nothing was replaced. ")
		if !reflect.DeepEqual(r.data.Peek().record(r.entry.RequestID).Conflicts, r.entry.Conflicts) { // the command ran again meanwhile
			return note + t("새 버전을 보고 다시 고르세요.", "Choose again from the new versions.")
		}
		return note + t("명령을 다시 실행하면 새로 비교합니다.", "Run the command again to compare the new versions.")
	case errors.Is(err, devices.ErrCheckRequired):
		return t("‘기기’에서 연결을 다시 확인하세요.", "Check the connection in Devices first.")
	case errors.Is(err, client.ErrReceipt):
		return t("적용했지만 결과를 기록하지 못했습니다. 명령을 다시 실행하세요.", "Applied, but the outcome wasn’t recorded. Run the command again.")
	case errors.Is(err, client.ErrScope), errors.Is(err, devices.ErrIdentity):
		return t("프로젝트나 PC가 바뀌었습니다. 명령을 다시 실행하면 새로 비교합니다.", "The project or the PC changed. Run the command again to compare the files anew.")
	case errors.Is(err, devices.ErrOffline), errors.Is(err, context.DeadlineExceeded):
		return t("PC가 응답하지 않습니다. PC의 전원과 네트워크를 확인하세요.", "The PC isn’t responding. Check its power and network.")
	case errors.Is(err, client.ErrUnavailable), errors.Is(err, devices.ErrProtocol):
		return t("이 버전에서는 아직 할 수 없습니다.", "This version can’t do that yet.")
	default:
		return t("작업을 마치지 못했습니다. PC 연결과 파일 접근 권한을 확인하세요.", "Couldn’t finish. Check the PC connection and file permissions.")
	}
}

type comparisonResult struct {
	client.Comparison
	err error
}

func size(n int64) string {
	switch {
	case n < 1<<10:
		return fmt.Sprintf("%d B", n)
	case n < 1<<20:
		return fmt.Sprintf("%d KB", n>>10)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
}

func (r *reviewPane) file(i int) {
	t, f := r.t, r.entry.Conflicts[i]
	// What belongs to one file stays in its pane, also the way to the next.
	ui.Row().Style(design.Row, s.Height(30), s.NoShrink(true)).Children(func() {
		ui.Text(f.Path).Tooltip(f.Path).Style(design.Grow, s.FontWeight(s.Semibold), s.SingleLine(true), s.Ellipsis("…"))
		if n := len(r.pending); n > 1 {
			at := slices.Index(r.pending, i)
			ui.Textf("%d / %d", at+1, n).Style(design.Small)
			button(t("다음 파일", "Next file"), false, func() { r.current.Set(r.pending[(at+1)%n]) }).Disabled(r.working)
		}
	})
	result := ui.NewSignal[*comparisonResult](nil)
	slow := ui.NewSignal(false)
	c := ui.Current()
	ui.OnCleanup(c.After(160*time.Millisecond, func() { slow.Set(true) }))
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	go func() {
		deadline, stop := context.WithTimeout(ctx, 30*time.Second)
		defer stop()
		data, err := r.service.Review(deadline, r.entry.RequestID, i)
		c.Post(func() {
			if ctx.Err() == nil {
				if err != nil {
					r.choose(i, "")
				}
				result.Set(&comparisonResult{data, err})
				r.checking.Set(false)
			}
		})
	}()
	pane := s.Of(s.Width(s.Fill), s.Height(0), s.Grow(1))
	ui.Dynamic(func() {
		v := result.Get()
		ui.Column().Style(pane, s.MarginTop(10), s.BorderWidth(1), s.BorderColor(design.Line)).Children(func() {
			ui.Row().Style(design.Row, s.Gap(0), s.Background(design.Panel), design.Bottom).Children(func() {
				for _, name := range []string{"Mac", r.pc} {
					ui.Text(name).Style(design.Grow, s.Padding(8, 12), s.SingleLine(true), s.Ellipsis("…"))
				}
			})
			switch {
			case v == nil:
				ui.Column().Style(pane, s.Padding(16), s.Justify(s.Center)).Children(func() {
					ui.Show(slow, func() { mutedText(t("파일 비교 중…", "Comparing files…")) })
				})
			case v.err != nil:
				ui.Column().Style(pane, s.Padding(16), s.Gap(12), s.Justify(s.Center)).Children(func() {
					if errors.Is(v.err, client.ErrConflictChanged) { // comparing the same record again can't help
						ui.Text(t("멈춘 뒤에 이 파일이 또 바뀌었습니다. 명령을 다시 실행하면 새로 비교합니다.", "This file changed again after WinRei stopped. Run the command again to compare the new versions."))
						return
					}
					ui.Text(r.failure(v.err))
					ui.Row().Children(func() {
						button(t("다시 비교", "Compare again"), false, r.again).Disabled(r.working)
					})
				})
			case v.Binary || v.TooLarge:
				reason := t("글자가 아닌 파일이라 여기서 비교할 수 없습니다.", "This isn’t a text file, so it can’t be compared here.")
				if v.TooLarge {
					reason = t("파일이 커서 여기서 비교할 수 없습니다.", "The file is too large to compare here.")
				}
				ui.Column().Style(pane, s.Justify(s.Center), s.Gap(14)).Children(func() {
					ui.Text(reason).Style(design.Small, s.PaddingX(12))
					ui.Row().Style(design.Row, s.Gap(0)).Children(func() {
						r.opaque(i, client.KeepMac, f.Mac)
						r.opaque(i, client.KeepPC, f.Windows)
					})
				})
			default:
				diff := &editor.DiffState{Old: editor.NewBuffer(v.Mac), New: editor.NewBuffer(v.Windows), Wrap: true, Font: editor.Font{Family: "monospace", Size: 12}, LineHeight: 2.1, Theme: &editor.Theme{Text: design.Ink, Added: s.Hex("#447697"), Deleted: s.Hex("#647489"), Background: design.Paper}}
				editor.DiffView(diff).Label(t("Mac과 PC 파일 비교", "Compare Mac and PC files")).Style(pane)
			}
		})
		// The two answers stand below the versions they keep.
		ui.Row().Role(ui.RoleRadioGroup).Label(t("남길 버전", "Version to keep")).FocusGroup(ui.Horizontal).Style(design.Row, s.MarginTop(12), s.Gap(12), s.Align(s.Stretch), s.NoShrink(true)).Children(func() {
			mac, pc := t("PC의 파일을 바꿉니다", "Replaces the file on the PC"), t("Mac의 파일을 바꿉니다", "Replaces the file on the Mac")
			switch f.Change() {
			case workspace.DeletedPC:
				mac, pc = t("PC에 다시 만듭니다", "Creates it on the PC again"), t("Mac에서도 지웁니다", "Deletes it on the Mac too")
			case workspace.DeletedMac:
				mac, pc = t("PC에서도 지웁니다", "Deletes it on the PC too"), t("Mac에 다시 만듭니다", "Creates it on the Mac again")
			case workspace.LeftOutMac:
				mac, pc = t("PC에서만 지웁니다", "Deletes it on the PC only"), t("Mac에서 보내지 않는 파일이라 쓸 수 없습니다", "Not possible, the Mac no longer sends this file")
			}
			unseen := v == nil || v.err != nil
			r.answer(i, client.KeepMac, t("Mac 버전 사용", "Use Mac version"), mac, unseen)
			r.answer(i, client.KeepPC, t("PC 버전 사용", "Use PC version"), pc, unseen || f.LeftOut)
		})
	})
}

func (r *reviewPane) opaque(i int, side client.Side, f *workspace.File) {
	ui.Row().Style(design.Grow, s.PaddingX(12), s.Gap(10), s.Align(s.Center)).Children(func() {
		if f == nil {
			if r.entry.Conflicts[i].LeftOut {
				mutedText(r.t("보내지 않음", "Not sent"))
				return
			}
			mutedText(r.t("없음", "Deleted"))
			return
		}
		ui.Text(size(f.Size))
		label := r.t("열어 보기", "Open")
		where := "Mac"
		if side == client.KeepPC {
			where = "PC"
		}
		button(label, false, func() { r.open(i, side) }).Label(where + " · " + label).Disabled(r.working)
	})
}

func (r *reviewPane) answer(i int, side client.Side, label, effect string, unseen bool) {
	on := func() bool { return r.choices.Get()[i] == side }
	ui.ButtonBase().Role(ui.RoleRadio).Checked(on).Label(label).Description(effect).Disabled(func() bool { return unseen || r.working() }).OnClick(func() { r.note.Set(""); r.choose(i, side) }).
		Style(design.Grow, design.Outlined, s.Padding(10, 12), s.Gap(10), s.Align(s.Center), s.Justify(s.Start), s.Focused(s.BorderColor(design.Ink)), s.When(on, s.Background(selected), s.BorderColor(design.Ink))).
		Children(func() {
			ui.Box().Style(s.Size(14), s.NoShrink(true), s.Radius(7), s.BorderWidth(1.25), s.BorderColor(design.Ink), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Show(on, func() { ui.Box().Style(s.Size(7), s.Radius(3.5), s.Background(design.Ink)) })
			})
			ui.Column().Style(design.Grow, s.Gap(4)).Children(func() {
				ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Semibold))
				ui.Text(effect).Style(design.Small)
			})
		})
}

func (r *reviewPane) choose(i int, side client.Side) {
	next := slices.Clone(r.choices.Peek())
	next[i] = side
	r.choices.Set(next)
}

func (r *reviewPane) again() {
	r.note.Set("")
	r.checking.Set(true)
	r.retry.Set(r.retry.Peek() + 1)
}

// open shows a private copy of one version, never the file in the project.
func (r *reviewPane) open(i int, side client.Side) {
	if r.copies == "" {
		dir, err := os.MkdirTemp("", "winrei-review-")
		if err != nil {
			r.note.Set(r.failure(err))
			return
		}
		r.copies = dir
	}
	dir := filepath.Join(r.copies, strconv.Itoa(i))
	r.run(r.t("파일 여는 중…", "Opening the file…"), func(ctx context.Context) (func(), error) {
		file, err := r.copy(ctx, dir, i, side)
		return func() {
			if err == nil {
				err = r.preview(file)
			}
			if err != nil {
				r.note.Set(r.failure(err))
			}
		}, nil
	})
}

func (r *reviewPane) copy(ctx context.Context, dir string, i int, side client.Side) (string, error) {
	name := path.Base(r.entry.Conflicts[i].Path)
	ext := path.Ext(name)
	label := "Mac"
	if side == client.KeepPC {
		label = "PC"
	}
	file := filepath.Join(dir, strings.TrimSuffix(name, ext)+" ("+label+")"+ext)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	var err error
	if side == client.KeepPC {
		err = r.service.SaveCopy(ctx, r.entry.RequestID, i, file)
	} else {
		err = copyOut(r.entry.ProjectRoot, r.entry.Conflicts[i].Path, file)
	}
	if err == nil {
		err = os.Chmod(file, 0600)
	}
	if err == nil {
		// It may be a program from the PC. macOS asks before it runs one that
		// carries this mark.
		mark := fmt.Sprintf("0081;%x;WinRei;", time.Now().Unix())
		err = exec.CommandContext(ctx, "/usr/bin/xattr", "-w", "com.apple.quarantine", mark, file).Run()
	}
	if err != nil {
		os.Remove(file)
		return "", err
	}
	return file, nil
}

func copyOut(project, name, dest string) error {
	root, err := os.OpenRoot(project)
	if err != nil {
		return err
	}
	defer root.Close()
	name = filepath.FromSlash(name)
	if info, err := root.Lstat(name); err != nil {
		return err
	} else if !info.Mode().IsRegular() {
		return client.ErrConflictChanged
	}
	in, err := root.Open(name)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}

func (a *app) dropCopies() {
	if a.copies != "" {
		os.RemoveAll(a.copies)
		a.copies = ""
	}
}

const shownFiles = 50 // of a job; a longer list helps nobody

func (a *app) andMore(n int) {
	if n > shownFiles {
		ui.Text(fmt.Sprintf(a.t("외 %d개", "and %d more"), n-shownFiles)).Style(design.Small, s.PaddingY(12))
	}
}

// outcomes lists what stayed, and where the replaced files are.
func (a *app) outcomes(entry activity.Entry) {
	t := a.t
	if entry.Trash != "" {
		item("folder", t("바뀌기 전 파일", "Replaced files"), fmt.Sprintf(t("휴지통의 ‘%s’ 폴더에 있습니다.", "In the Trash, in the folder “%s”."), path.Base(entry.Trash)), func() {
			button(t("휴지통 열기", "Open Trash"), false, func() {
				if a.openTrash() != nil {
					a.note.Set(t("휴지통을 열지 못했습니다. Finder에서 여세요.", "Couldn’t open the Trash. Open it in Finder."))
				}
			}).Disabled(a.working)
		})
	}
	for _, name := range entry.Resolved[:min(len(entry.Resolved), shownFiles)] {
		label := t("Mac 버전 사용", "Used the Mac version")
		if slices.Contains(entry.UsedPC, name) {
			label = t("PC 버전 사용", "Used the PC version")
		}
		item("log", name, label, nil)
	}
	a.andMore(len(entry.Resolved))
}

// The footer is about the whole job. Its button and its height never change;
// a problem takes the place of the progress.
func (r *reviewPane) footer() {
	t, n := r.t, len(r.pending)
	left := func() (left int) {
		for _, i := range r.pending {
			if r.choices.Get()[i] == "" {
				left++
			}
		}
		return left
	}
	ui.Row().Style(design.Row, s.Height(76), s.NoShrink(true), s.PaddingX(32), s.BorderWidth(1, 0, 0, 0), s.BorderColor(design.Line), s.Background(design.Paper)).Children(func() {
		ui.Column().Role(ui.RoleStatus).Style(design.Grow, s.Gap(5)).Children(func() {
			ui.Dynamic(func() {
				doing, note := r.doing.Get(), r.note.Get()
				if doing+note != "" {
					ui.Row().Style(design.Row).Children(func() {
						if doing != "" {
							badge("running", "")
						} else {
							design.Icon("shield", 16)
						}
						ui.Text(cmp.Or(doing, note)).Style(design.Grow, s.FontSize(12))
					})
					return
				}
				if n > 1 {
					ui.Text(fmt.Sprintf(t("%d개 중 %d개 선택함", "%d files, %d chosen"), n, n-left())).Style(s.FontSize(13), s.FontWeight(s.Semibold))
				}
				mutedText(t("바뀌거나 지워지는 파일은 이 Mac의 휴지통에 들어갑니다.", "Replaced and deleted files go to the Trash on this Mac."))
			})
		})
		button(t("닫기", "Close"), false, r.hide).Disabled(r.working)
		label := t("적용", "Apply")
		if n > 1 {
			label = fmt.Sprintf(t("%d개 모두 적용", "Apply all %d"), n)
		}
		button(label, true, func() {
			sides := r.choices.Peek()
			r.run(t("파일 적용 중…", "Applying…"), func(ctx context.Context) (func(), error) {
				err := r.service.Settle(ctx, r.entry.RequestID, sides)
				if err == nil {
					return nil, nil
				}
				return func() {
					if errors.Is(err, client.ErrConflictChanged) && !errors.Is(err, client.ErrReviewIncomplete) {
						r.choices.Set(make([]client.Side, len(sides)))
						r.again()
					}
					r.note.Set(r.failure(err))
				}, nil
			})
		}).Disabled(func() bool { return left() > 0 || r.working() || r.checking.Get() })
	})
}
