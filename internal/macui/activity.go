package macui

import (
	"fmt"
	"regexp"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

func (a *app) jobState(j activity.Entry) string {
	if j.ExitCode != nil {
		return fmt.Sprintf("exit %d", *j.ExitCode)
	}
	return a.state(j.State)
}

func abbreviated(id string) string {
	if len(id) > 18 {
		return id[:8] + "…" + id[len(id)-6:]
	}
	return id
}

func (a *app) historyRail(d snapshot) {
	ui.Text(a.t("작업 기록", "Activity")).Style(small, s.Margin(0, 8, 8))
	ui.ScrollView().Style(scroll).Children(func() {
		for i, j := range d.jobs {
			title := d.find(j.DeviceID).Alias
			if title == "" {
				title = abbreviated(j.DeviceID)
			}
			el := ui.ButtonBase().Style(selectable, s.When(func() bool { id := a.job.Get(); return id == j.RequestID || (i == 0 && id == "") }, chosen))
			el.OnClick(func() { a.job.Set(j.RequestID); a.note.Set("") }).Children(func() { detail("log", title, a.jobState(j)); badge(j.State, "") })
		}
	})
}

// The clipboard may be pasted into a shell. Never interpolate paths or
// unrestricted strings from the local activity file.
var safeID = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$")

func (a *app) receipt(d snapshot, id string) {
	t := a.t
	var entry activity.Entry
	for _, j := range d.jobs {
		if id == "" || j.RequestID == id {
			entry = j
			break
		}
	}
	if entry.RequestID == "" {
		plate(t("작업 기록", "Activity"), t("작업 기록 없음", "No jobs yet"), t("CLI에서 실행한 작업의 결과가 여기에 표시됩니다.", "Jobs started with the CLI appear here."), "", "")
		return
	}
	pc := d.find(entry.DeviceID).Alias
	if pc == "" {
		pc = abbreviated(entry.DeviceID)
	}
	isConflict := entry.State == "conflict"
	title, kind, info := a.jobState(entry), "", entry.Updated.Local().Format("2006-01-02 15:04 MST")
	if isConflict {
		kind = "stop"
		info = t("덮어쓰기 전에 멈췄습니다. 아무것도 실행하지 않았습니다.", "Stopped before overwriting. No command was run.")
	}
	if entry.State == "unknown" || entry.State == "submitting" {
		info = t("결과를 확인할 수 없습니다. 명령을 다시 실행하지 마세요.", "Outcome unknown. Do not rerun the command.")
	}
	plate(pc, title, info, "", kind)
	section(1, t("작업 정보", "Request details"))
	if isConflict {
		item("folder", t("충돌 파일", "Conflicting file"), entry.Path, nil)
	}
	if isConflict && entry.Conflict != nil {
		ui.Row().Style(s.Width(s.Fill), s.Background(panel), s.Align(s.Stretch)).Children(func() {
			for _, v := range []struct {
				name string
				file *workspace.File
			}{{"Mac", entry.Conflict.Mac}, {"Windows", entry.Conflict.Windows}} {
				ui.Column().Style(grow, s.Padding(12), s.Gap(5)).Children(func() {
					ui.Text(v.name)
					if v.file == nil {
						mutedText(t("파일 없음", "No file"))
						return
					}
					mutedText(fmt.Sprintf("%d bytes", v.file.Size))
					ui.Text("SHA-256  "+abbreviated(v.file.SHA256)).Style(mono, s.FontSize(11))
				})
			}
		})
	} else {
		item("log", t("요청 ID", "Request ID"), entry.RequestID, nil)
		item("display", t("기기 ID", "Device ID"), entry.DeviceID, nil)
		if entry.RunID != "" {
			item("terminal", t("실행 ID", "Run ID"), entry.RunID, nil)
		}
	}
	section(2, t("프로젝트 폴더에서 실행", "Run from the project folder"))
	if !safeID.MatchString(entry.DeviceID) || !safeID.MatchString(entry.RequestID) {
		mutedText(t("기록의 ID를 확인하세요.", "Check the recorded IDs."))
		return
	}
	action := func(icon, title, op, extra string) {
		cmd := "winrei " + op + " --target " + entry.DeviceID + extra + " " + entry.RequestID
		item(icon, title, "winrei "+op, func() {
			button(t("명령 복사", "Copy command"), false, func() {
				ui.Current().Clipboard().SetText(cmd)
				a.note.Set(t("명령을 복사했습니다.", "Command copied."))
			}).Label(title + " · " + t("명령 복사", "Copy command"))
		})
	}
	if isConflict {
		// Keep private patches and recovered files out of subsequent source syncs.
		save := ` --out "$HOME/Library/Application Support/WinRei/` + entry.RequestID
		if c := entry.Conflict; c != nil && c.Windows != nil && c.Mac != nil {
			action("log", t("두 버전 비교", "Compare versions"), "diff", save+`.diff"`)
		} else {
			action("log", t("두 버전 비교", "Compare versions"), "conflict", "")
		}
		if entry.Conflict != nil && entry.Conflict.Windows != nil {
			action("transfer", t("PC 사본을 WinRei 폴더에 저장", "Save PC copy in WinRei folder"), "recover", save+`.recovered"`)
		}
	} else {
		action("refresh", t("현재 상태 확인", "Check current status"), "status", "")
		action("log", t("로그 확인", "Read logs"), "logs", "")
	}
}

func (a *app) menu() {
	theme()
	ui.Shortcut(ui.Cmd, ui.KeyQ, a.quit)
	ui.Shortcut(ui.Cmd, ui.KeyComma, func() { a.open(settings) })
	t := a.t
	ui.Dynamic(func() {
		d := a.data.Get()
		pc := d.find(d.defaultID)
		if d.defaultID == "" && len(d.pcs) == 1 {
			pc = d.pcs[0]
		}
		ui.Column().Style(s.Size(s.Fill, s.Fill), s.Padding(16, 16, 8)).Children(func() {
			ui.Row().Style(row, s.PaddingBottom(12)).Children(func() { brand(); ui.Spacer(); mutedText("Mac") })
			ui.ScrollView().Style(scroll).Children(func() {
				if pc.ID == "" {
					label := t("연결된 PC 없음", "No paired PCs")
					if len(d.pcs) > 0 {
						label = t("PC 선택", "Choose a PC")
					}
					plate("Windows", label, "", "", "")
				} else {
					role := t("페어링된 PC", "Paired PC")
					if d.defaultID != "" {
						role = t("기본 PC", "Default PC")
					}
					plate(role, pc.Alias, "", strings.ToUpper(pc.Arch), surface(pc.State))
					ui.Row().Style(row).Children(func() {
						badge(pc.State, a.state(pc.State))
						if pc.Desktop == "locked" {
							icon("lock", 14)
							mutedText(a.state(pc.Desktop))
						}
					})
					if pc.State == "identity-changed" {
						mutedText(a.message(devices.ErrIdentity))
					}
				}
				sectionNumber := 1
				if len(d.pcs) > 1 || (len(d.pcs) > 0 && pc.ID == "") {
					sectionNumber++
					section(1, t("기기", "Devices"))
					for _, other := range d.pcs {
						if other.ID == pc.ID {
							continue
						}
						ui.ButtonBase().Style(selectable).OnClick(func() { a.selected.Set(other.ID); a.open(settings) }).Children(func() {
							detail("display", other.Alias, other.Arch)
							badge(other.State, a.state(other.State))
						})
					}
				}
				section(sectionNumber, t("최근 작업", "Recent jobs"))
				for _, j := range d.jobs[:min(3, len(d.jobs))] {
					ui.ButtonBase().Style(selectable).OnClick(func() { a.job.Set(j.RequestID); a.open(jobs) }).Children(func() {
						detail("log", abbreviated(j.RequestID), d.find(j.DeviceID).Alias)
						badge(j.State, a.jobState(j))
					})
				}
				if len(d.jobs) == 0 {
					mutedText(t("작업 기록이 없습니다.", "No recent jobs."))
				}
			})
			hairline()
			link("log", t("작업 기록", "All activity"), "", func() { a.job.Set(""); a.open(jobs) })
			if pc.ID != "" {
				link("window", t("Windows App 설정", "Windows App settings"), "", func() { a.selected.Set(pc.ID); a.open(settings) })
			}
			link("plus", t("PC 추가…", "Add PC…"), "", func() { a.open(pick) })
			link("gear", t("설정…", "Settings…"), "⌘,", func() { a.open(settings) })
			link("power", t("win:rei 종료", "Quit win:rei"), "⌘Q", a.quit)
		})
	})
}
