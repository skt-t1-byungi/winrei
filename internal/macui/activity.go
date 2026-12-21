package macui

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/devices"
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
	ui.ScrollView().Style(listScroll).Children(func() {
		for i, j := range d.jobs {
			title := d.find(j.DeviceID).Alias
			if title == "" {
				title = abbreviated(j.DeviceID)
			}
			el := ui.ButtonBase().Style(selectable, s.When(func() bool { id := a.job.Get(); return id == j.RequestID || (i == 0 && id == "") }, chosen))
			el.OnClick(func() {
				a.job.Set(j.RequestID)
				a.note.Set("")
				if j.State == "conflict" {
					a.navigate(conflict)
				}
			}).Children(func() { detail("log", title, a.jobState(j)); badge(j.State, "") })
		}
	})
}

// The clipboard may be pasted into a shell. Never interpolate paths or
// unrestricted strings from the local activity file.
var safeID = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$")

func (a *app) receipt(d snapshot, id string) {
	t := a.t
	entry := d.record(id)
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
	inset(func() {
		if isConflict {
			section(1, t("충돌한 파일", "Conflicting files"))
			path := entry.Path
			for _, f := range entry.Conflicts {
				if !slices.Contains(entry.Resolved, f.Path) {
					path = f.Path
					break
				}
			}
			item("folder", path, fmt.Sprintf(t("검토할 파일 %d개", "%d remaining"), max(1, len(entry.Conflicts)-len(entry.Resolved))), func() {
				button(t("충돌 검토", "Review conflicts"), true, func() { a.job.Set(entry.RequestID); a.navigate(conflict) })
			})
			return
		}
		if entry.State == "resolved" {
			section(1, t("적용한 파일", "Files updated"))
			for _, name := range entry.Resolved {
				item("folder", name, "", nil)
			}
			return
		}
		section(1, t("작업 정보", "Request details"))
		item("log", t("요청 ID", "Request ID"), entry.RequestID, nil)
		item("display", t("기기 ID", "Device ID"), entry.DeviceID, nil)
		if entry.RunID != "" {
			item("terminal", t("실행 ID", "Run ID"), entry.RunID, nil)
		}
		section(2, t("프로젝트 폴더에서 실행", "Run from the project folder"))
		if !safeID.MatchString(entry.DeviceID) || !safeID.MatchString(entry.RequestID) {
			mutedText(t("기록의 ID를 확인하세요.", "Check the recorded IDs."))
			return
		}
		action := func(icon, title, op string) {
			cmd := "winrei " + op + " --target " + entry.DeviceID + " " + entry.RequestID
			item(icon, title, "winrei "+op, func() {
				button(t("명령 복사", "Copy command"), false, func() {
					ui.Current().Clipboard().SetText(cmd)
					a.note.Set(t("명령을 복사했습니다.", "Command copied."))
				}).Label(title + " · " + t("명령 복사", "Copy command"))
			})
		}
		action("refresh", t("현재 상태 확인", "Check current status"), "status")
		action("log", t("로그 확인", "Read logs"), "logs")
	})
}

// The current PC stays visible while the device and job lists scroll.
func (a *app) menuPC(pc devices.Device, d snapshot) {
	t := a.t
	kind := surface(pc.State)
	role := t("페어링된 PC", "Paired PC")
	title := pc.Alias
	if pc.ID == "" {
		role, kind = "Windows", ""
		title = t("연결된 PC 없음", "No paired PCs")
		if len(d.pcs) > 0 {
			title = t("PC 선택", "Choose a PC")
		}
	} else if d.defaultID != "" {
		role = t("기본 PC", "Default PC")
	}
	if pc.ID != "" && pc.State != "identity-changed" {
		role += t(" · 마지막 확인 결과", " · Last known status")
	}
	if pc.State == "identity-changed" {
		role += t(" · PC에서 기기 ID를 확인하세요", " · Check the device ID on the PC")
	}
	plateRule(kind)
	header := ui.Column().Style(s.Width(s.Fill), s.Padding(11, 0, 14), s.Gap(5))
	if kind != "" {
		header.Draw(platePattern(kind))
	}
	header.Children(func() {
		ui.Row().Style(row).Children(func() {
			mutedText(role)
			ui.Spacer()
			ui.Text(strings.ToUpper(pc.Arch)).Style(mono, s.FontSize(10), s.LetterSpacing(1.6), s.TextColor(muted))
		})
		ui.Text(title).Tooltip(title).Style(s.Width(s.Fill), s.Font(face), s.FontSize(26), s.FontWeight(s.Black), s.SingleLine(true), s.Ellipsis("…"))
		if pc.ID == "" {
			if !a.canPair() && len(d.pcs) == 0 {
				mutedText(t("이 버전에서는 새 PC를 연결할 수 없습니다.", "Pairing new PCs is unavailable in this version."))
			}
			return
		}
		ui.Row().Style(row, s.Gap(16), s.PaddingTop(3)).Children(func() {
			badge(pc.State, a.state(pc.State))
			if pc.Desktop == "locked" && pc.State != "identity-changed" {
				ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
					icon("lock", 14)
					mutedText(a.state(pc.Desktop))
				})
			}
		})
	})
}

func menuDetail(iconName, title, subtitle string) {
	icon(iconName, 16)
	ui.Column().Style(grow, s.Gap(4)).Children(func() {
		ui.Text(title).Style(s.FontSize(13), s.Width(s.Fill), s.SingleLine(true), s.Ellipsis("…"))
		if subtitle != "" {
			ui.Text(subtitle).Style(small, s.Width(s.Fill), s.SingleLine(true), s.Ellipsis("…"))
		}
	})
}

// Size the flyout only when it opens. Keep controls stationary if a job
// arrives while it is open; the middle list can then scroll.
func (a *app) flyoutHeight() int {
	d := a.data.Peek()
	if len(d.pcs) == 0 && len(d.jobs) == 0 {
		return 404
	}
	return menuHeight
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
			a.menuPC(pc, d)
			ui.ScrollView().Style(listScroll, s.MarginBottom(20), s.PaddingBottom(6)).Children(func() {
				sectionNumber := 1
				if len(d.pcs) > 1 || (len(d.pcs) > 0 && pc.ID == "") {
					sectionNumber++
					heading := t("다른 PC", "Other PCs")
					if pc.ID == "" {
						heading = t("기기", "Devices")
					}
					sectionHeader(1, heading, 12)
					for _, other := range d.pcs {
						if other.ID == pc.ID {
							continue
						}
						ui.ButtonBase().Tooltip(other.Alias).Style(selectable).Disabled(a.working).OnClick(func() { a.selected.Set(other.ID); a.open(settings) }).Children(func() {
							menuDetail("display", other.Alias, other.Arch)
							badge(other.State, a.state(other.State))
						})
					}
				}
				sectionHeader(sectionNumber, t("최근 작업", "Recent jobs"), 14)
				for _, j := range d.jobs[:min(3, len(d.jobs))] {
					ui.ButtonBase().Tooltip(j.RequestID).Style(selectable).Disabled(a.working).OnClick(func() {
						a.job.Set(j.RequestID)
						if j.State == "conflict" {
							a.open(conflict)
						} else {
							a.open(jobs)
						}
					}).Children(func() {
						menuDetail("log", abbreviated(j.RequestID), d.find(j.DeviceID).Alias)
						badge(j.State, a.jobState(j))
					})
				}
				if len(d.jobs) == 0 {
					ui.Box().Style(s.Height(12))
					mutedText(t("작업 기록이 없습니다.", "No recent jobs."))
				}
			})
			hairline()
			ui.Box().Style(s.Height(5))
			link("log", t("작업 기록", "All activity"), "", func() { a.job.Set(""); a.open(jobs) }).Disabled(a.working)
			if pc.ID != "" {
				link("window", t("Windows App 설정", "Windows App settings"), "", func() { a.selected.Set(pc.ID); a.open(settings) }).Disabled(a.working)
			}
			if a.canPair() {
				link("plus", t("PC 추가…", "Add PC…"), "", func() { a.open(pick) })
			} else {
				link("terminal", t("도구 설치…", "Install tools…"), "", func() { a.open(tools) })
			}
			link("gear", t("설정…", "Settings…"), "⌘,", func() { a.open(settings) })
			link("power", t("win:rei 종료", "Quit win:rei"), "⌘Q", a.quit)
		})
	})
}
