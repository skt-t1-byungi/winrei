package macui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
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
	ApplyMac(context.Context, string, []int) error
}

func (d snapshot) record(id string) activity.Entry {
	for _, j := range d.jobs {
		if id == "" || j.RequestID == id {
			return j
		}
	}
	return activity.Entry{}
}

// Choices live only while this receipt is open. An activity refresh that
// replaces the receipt invalidates the view and any pending comparison.
type reviewPane struct {
	*app
	service              reviewer
	entry                activity.Entry
	pc                   string
	current, retry       *ui.Signal[int]
	choices              *ui.Signal[[]int]
	confirming, checking *ui.Signal[bool]
}

func (a *app) reviewWindow() {
	ui.Shortcut(ui.Cmd, ui.KeyBracketLeft, func() { a.navigate(jobs) })
	// A refresh for an unrelated CLI job must not reset ongoing decisions.
	type source struct {
		entry  activity.Entry
		device devices.Device
	}
	current := ui.NewMemoFunc(func() source {
		d := a.data.Get()
		e := d.record(a.job.Get())
		return source{e, d.find(e.DeviceID)}
	}, func(a, b source) bool { return a.device == b.device && reflect.DeepEqual(a.entry, b.entry) })
	ui.Dynamic(func() {
		v := current.Get()
		a.reviewReceipt(v.entry, v.device.Alias)
	})
}

func (a *app) backToActivity() {
	t := a.t
	link("back", t("작업 기록", "Activity"), "⌘[", func() { a.navigate(jobs) }).
		Label(t("작업 기록으로", "Back to activity")).Disabled(a.working)
}

func (a *app) reviewReceipt(entry activity.Entry, pc string) {
	t := a.t
	if pc == "" {
		pc = entry.DeviceID
	}
	r := reviewPane{app: a, entry: entry, pc: pc, choices: ui.NewSignalFunc([]int{}, slices.Equal[[]int]), confirming: ui.NewSignal(false)}
	if a.reviewFor != nil {
		r.service = a.reviewFor(entry)
	}
	resolved := make(map[string]bool, len(entry.Resolved))
	for _, path := range entry.Resolved {
		resolved[path] = true
	}
	pending := make([]int, 0, len(entry.Conflicts))
	for i, f := range entry.Conflicts {
		if !resolved[f.Path] {
			pending = append(pending, i)
		}
	}
	if len(pending) == 0 || entry.State != "conflict" || r.service == nil || entry.ProjectRoot == "" {
		ui.Column().Style(s.Size(s.Fill, s.Fill), s.Padding(44, 0, 24)).Children(func() {
			label, reason := t("비교할 수 없는 기록", "Comparison unavailable"), t("이 기록에 파일을 비교할 정보가 없습니다.", "This record has no reviewable versions.")
			if entry.State == "resolved" {
				label = t("충돌 해결 완료", "Conflicts resolved")
				reason = t("선택한 파일을 PC에 반영했습니다. 명령은 다시 실행하지 않았습니다.", "Selected files were updated on the PC. No command was rerun.")
			}
			ui.Column().Style(s.Width(211), s.Padding(0, 16, 20)).Children(a.backToActivity)
			plate(pc, label, reason, "", "")
			ui.Spacer()
			inset(a.notice)
		})
		return
	}
	r.current = ui.NewSignal(pending[0])
	r.retry = ui.NewSignal(0)
	r.checking = ui.NewSignal(true)
	title := fmt.Sprintf(t("파일 %d개 충돌", "%d file conflicts"), len(pending))
	if len(pending) == 1 {
		title = t("파일 1개 충돌", "1 file conflict")
	}
	ui.Row().Style(s.Size(s.Fill, s.Fill)).Children(func() {
		ui.Column().Style(s.Width(212), s.Height(s.Fill), s.Padding(0, 16, 24), s.Background(design.Rail), s.BorderWidth(0, 1, 0, 0), s.BorderColor(design.Line)).Children(func() {
			ui.Box().DragWindow().Style(s.Width(s.Fill), s.Height(44))
			a.backToActivity()
			ui.Text(t("충돌 검토", "Review conflicts")).Style(design.Small, s.Margin(22, 8, 9))
			list := ui.List(pending, func(i int) int { return i }, func(i int, row ui.ListRow) {
				file := entry.Conflicts[i]
				status := func() string {
					if slices.Contains(r.choices.Get(), i) {
						return t("Mac 버전 선택", "Mac version selected")
					}
					return a.changeLabel(file)
				}
				row.Element().Description(status).Tooltip(file.Path)
				ui.Row().Style(selectable, s.PaddingY(12), s.When(row.Selected, chosen)).Children(func() {
					design.Icon("log", 16)
					ui.Column().Style(design.Grow, s.Gap(5)).Children(func() {
						ui.Text(file.Path).Style(s.FontSize(12), s.MaxLines(2), s.Ellipsis("…"))
						ui.Text(status).Style(design.Small)
					})
				})
			}).Select(r.current).Label(t("충돌 파일", "Conflicting files")).RowLabel(func(i int) string { return entry.Conflicts[i].Path }).
				SelectionColor(selected).SelectionTextColor(design.Ink).EstimatedRowHeight(60).Style(listScroll)
			list.Disabled(func() bool { return a.working() || r.confirming.Get() })
			initial := true
			ui.Watch(r.current.Get, func(i, prev int) {
				if initial {
					initial = false // Keep the outcome when an updated receipt reopens.
					return
				}
				r.note.Set("")
				r.checking.Set(true)
				list.ScrollTo(slices.Index(pending, i), 0)
			})
		})
		ui.Column().Style(design.Grow, s.Height(s.Fill), s.PaddingBottom(24)).Children(func() {
			ui.Box().DragWindow().Style(s.Width(s.Fill), s.Height(32))
			ui.ScrollView().Style(scroll).Children(func() {
				plate(filepath.Base(entry.ProjectRoot)+" · "+pc, title, t("PC의 변경 사항을 보호하기 위해 전송을 멈췄습니다.", "Work stopped before any files were overwritten."), "", "stop")
				inset(func() {
					ui.Dynamic(func() {
						if r.confirming.Get() {
							r.summary()
							return
						}
						r.retry.Get()
						r.file(r.current.Get(), pending)
					})
				})
			})
			inset(func() { a.notice(); r.footer() })
		})
	})
}

func (a *app) changeLabel(f workspace.Conflict) string {
	switch {
	case f.Owned == nil:
		return a.t("PC에 있던 파일", "Unmanaged PC file")
	case f.Windows == nil:
		return a.t("PC에서 삭제됨", "Deleted on PC")
	case f.Mac == nil:
		return a.t("Mac 버전 없음", "No Mac version")
	case *f.Mac == *f.Owned:
		return a.t("PC에서만 수정", "Changed on PC")
	default:
		return a.t("양쪽에서 수정", "Both changed")
	}
}

func (r *reviewPane) failure(err error) string {
	t := r.t
	switch {
	case errors.Is(err, client.ErrReviewIncomplete):
		return t("PC에서 바뀐 다른 파일이 있습니다. 변경된 파일을 모두 검토해 함께 선택하거나 PC에서 먼저 정리하세요.", "Review and select all changed files together, or resolve the remaining edits on the PC first.")
	case errors.Is(err, devices.ErrCheckRequired):
		return t("기기 설정에서 연결을 다시 확인하세요.", "Check the connection in Devices first.")
	case errors.Is(err, client.ErrReceipt):
		return t("PC 반영 여부를 기록하지 못했습니다. 다시 적용하기 전에 PC 파일을 확인하세요.", "Couldn’t record the outcome. Check the PC files before applying again.")
	case errors.Is(err, client.ErrConflictChanged):
		return t("검토한 뒤 파일이 바뀌었습니다. 최신 버전을 다시 확인하세요.", "The files changed. Review the latest versions.")
	case errors.Is(err, client.ErrScope), errors.Is(err, devices.ErrIdentity):
		return t("프로젝트나 PC 정보가 바뀌었습니다. 연결과 작업 기록을 확인하세요.", "Check the project, PC and original request.")
	case errors.Is(err, os.ErrExist):
		return t("이미 있는 파일입니다. 다른 이름을 선택하세요.", "File already exists. Choose another name.")
	case errors.Is(err, client.ErrUnavailable), errors.Is(err, devices.ErrProtocol):
		return t("이 버전에서는 아직 Windows PC에 연결할 수 없습니다.", "This preview can’t connect to a Windows PC yet.")
	default:
		return t("작업을 마치지 못했습니다. PC 연결과 파일 접근 권한을 확인하세요.", "Couldn’t finish. Check the PC connection and file permissions.")
	}
}

type comparisonResult struct {
	client.Comparison
	err error
}

func (r *reviewPane) file(i int, pending []int) {
	t := r.t
	f := r.entry.Conflicts[i]
	design.Section(slices.Index(pending, i)+1, f.Path, 20)
	result := ui.NewSignal[*comparisonResult](nil)
	c := ui.Current()
	size := c.Size()
	previewHeight := s.Height(func() float32 { return min(420, max(112, size.Get().Height-472)) })
	slow := ui.NewSignal(false)
	ui.OnCleanup(c.After(160*time.Millisecond, func() { slow.Set(true) }))
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	go func() {
		deadline, stop := context.WithTimeout(ctx, 30*time.Second)
		defer stop()
		data, err := r.service.Review(deadline, r.entry.RequestID, i)
		c.Post(func() {
			if ctx.Err() == nil {
				if (err != nil || data.Binary || data.TooLarge) && slices.Contains(r.choices.Peek(), i) {
					r.choose(i, false)
				}
				result.Set(&comparisonResult{data, err})
				r.checking.Set(false)
			}
		})
	}()
	ui.Dynamic(func() {
		v := result.Get()
		var reason string
		switch {
		case v == nil:
			// Keep the comparison and action rows in place even on a slow Host.
		case v.err != nil:
			reason = r.failure(v.err)
		case v.TooLarge:
			reason = t("256 KiB를 넘는 파일입니다. PC 사본을 저장해 비교하세요.", "Over 256 KiB. Save a PC copy for comparison.")
		case v.Binary:
			reason = t("텍스트로 비교할 수 없습니다. PC 사본을 저장해 확인하세요.", "No text preview. Save a PC copy to inspect it.")
		}
		ui.Column().Style(s.Width(s.Fill), s.MarginTop(16), s.BorderWidth(1), s.BorderColor(design.Line)).Children(func() {
			ui.Row().Style(design.Row, s.Gap(0), s.Background(design.Panel), design.Bottom).Children(func() {
				for _, name := range []string{"Mac", r.pc} {
					ui.Text(name).Style(design.Grow, s.Padding(8, 12), s.SingleLine(true), s.Ellipsis("…"))
				}
			})
			if v == nil {
				ui.Column().Style(previewHeight, s.Padding(16), s.Justify(s.Center)).Children(func() {
					ui.Show(slow, func() { mutedText(t("파일 비교 중…", "Comparing files…")) })
				})
				return
			}
			if reason != "" {
				ui.Column().Style(previewHeight, s.Padding(16), s.Gap(12), s.Justify(s.Center)).Children(func() {
					ui.Text(reason)
					if v.err != nil {
						button(t("다시 확인", "Retry"), false, func() { r.note.Set(""); r.checking.Set(true); r.retry.Set(r.retry.Peek() + 1) }).Disabled(r.working)
					}
				})
				return
			}
			diff := &editor.DiffState{Old: editor.NewBuffer(v.Mac), New: editor.NewBuffer(v.Windows), Wrap: true, Font: editor.Font{Family: "monospace", Size: 12}, LineHeight: 2.1, Theme: &editor.Theme{Text: design.Ink, Added: s.Hex("#447697"), Deleted: s.Hex("#647489"), Background: design.Paper}}
			editor.DiffView(diff).Label(t("Mac과 PC 파일 비교", "Compare Mac and PC files")).Style(s.Width(s.Fill), previewHeight)
		})
		ui.Row().Style(design.Row, s.MarginTop(24), s.Gap(8)).Children(func() {
			button(t("PC 버전을 사본으로 저장…", "Save PC copy…"), false, func() { r.save(i) }).Style(design.Grow).Disabled(func() bool { return r.working() || v == nil || f.Windows == nil })
			ui.Dynamic(func() {
				selected := r.choices.Get()
				on := slices.Contains(selected, i)
				label := t("Mac 버전 사용", "Use Mac version")
				if on {
					label = t("선택 취소", "Deselect")
				}
				button(label, on, func() {
					r.note.Set("")
					r.choose(i, !on)
				}).Style(s.Width(144)).Disabled(func() bool { return r.working() || v == nil || !on && (reason != "" || f.Mac == nil || f.Owned == nil) })
			})
			button(t("나중에", "Later"), false, func() {
				r.choose(i, false)
				r.note.Set("")
				if len(pending) > 1 {
					r.current.Set(pending[(slices.Index(pending, i)+1)%len(pending)])
				} else {
					r.navigate(jobs)
				}
			}).Disabled(r.working)
		})
		ui.Box().Style(s.Height(16))
		ui.Dynamic(func() {
			switch {
			case slices.Contains(r.choices.Get(), i):
				mutedText(t("적용하면 PC의 파일을 Mac 버전으로 바꿉니다.", "Applying replaces the PC file with the Mac version."))
			case f.Owned == nil:
				mutedText(t("WinRei가 만든 파일이 아니므로 덮어쓸 수 없습니다.", "WinRei cannot replace an unmanaged file."))
			case f.Mac == nil:
				mutedText(t("Mac에 보낼 버전이 없습니다. PC 파일은 그대로 둡니다.", "No Mac version to send. The PC file is preserved."))
			case f.Windows == nil:
				mutedText(t("Mac 버전을 선택하면 PC의 파일을 다시 만들 수 있습니다.", "Use the Mac version to restore the file on the PC."))
			default:
				mutedText(t("사본은 Mac에 별도 파일로 저장됩니다. 두 원본은 그대로 유지됩니다.", "Saving a copy keeps both originals intact."))
			}
		})
	})
}

func (r *reviewPane) choose(i int, on bool) {
	next := slices.Clone(r.choices.Peek())
	next = slices.DeleteFunc(next, func(v int) bool { return v == i })
	if on {
		next = append(next, i)
		slices.Sort(next)
	}
	r.choices.Set(next)
}

func (r *reviewPane) save(i int) {
	t := r.t
	name := filepath.Base(r.entry.Conflicts[i].Path)
	ext := filepath.Ext(name)
	suggestion := strings.TrimSuffix(name, ext) + " (Windows)" + ext
	r.run(t("사본 저장 중…", "Saving a copy…"), func(ctx context.Context) (func(), error) {
		path, err := r.savePath(suggestion)
		if err == nil && path == "" {
			return nil, nil
		}
		if err == nil {
			err = r.service.SaveCopy(ctx, r.entry.RequestID, i, path)
		}
		if err != nil {
			return func() { r.note.Set(r.failure(err)) }, nil
		}
		return func() {
			r.note.Set(fmt.Sprintf(t("‘%s’ 파일로 저장했습니다.", "Saved a copy as %s"), filepath.Base(path)))
		}, nil
	})
}

func (r *reviewPane) summary() {
	t := r.t
	section(1, t("PC에서 바꿀 파일", "Files to replace on the PC"))
	for _, i := range r.choices.Get() {
		item("folder", r.entry.Conflicts[i].Path, "", nil)
	}
	ui.Box().Style(s.Height(20))
	ui.Text(t("선택한 파일만 Mac 버전으로 덮어씁니다. PC의 변경 사항을 보관하려면 먼저 사본을 저장하세요.", "Only these files will be replaced. Save a copy first to keep your PC edits."))
}

func (r *reviewPane) footer() {
	t := r.t
	ui.Row().Style(design.Row, s.PaddingTop(16), s.Justify(s.End)).Children(func() {
		ui.Dynamic(func() {
			ids := r.choices.Get()
			if r.confirming.Get() {
				button(t("PC 파일 덮어쓰기", "Replace on PC"), true, func() {
					r.run(t("파일 적용 중…", "Applying changes…"), func(ctx context.Context) (func(), error) {
						err := r.service.ApplyMac(ctx, r.entry.RequestID, ids)
						return func() {
							r.checking.Set(true)
							r.confirming.Set(false)
							if !errors.Is(err, client.ErrReviewIncomplete) {
								r.choices.Set(nil)
							}
							if err != nil {
								r.note.Set(r.failure(err))
								return
							}
							r.note.Set(fmt.Sprintf(t("파일 %d개를 PC에 반영했습니다.", "Files updated on the PC: %d"), len(ids)))
						}, nil
					})
				}).Disabled(r.working)
				ui.Spacer()
				button(t("취소", "Cancel"), false, func() { r.checking.Set(true); r.confirming.Set(false) }).Disabled(r.working)
				return
			}
			button(t("닫기", "Close"), false, r.hide).Disabled(r.working)
			apply := t("적용", "Apply")
			if len(ids) > 0 {
				apply = fmt.Sprintf(t("%d개 적용…", "Apply (%d)…"), len(ids))
			}
			button(apply, len(ids) > 0, func() { r.note.Set(""); r.confirming.Set(true) }).Disabled(func() bool { return len(ids) == 0 || r.working() || r.checking.Get() })
		})
	})
}
