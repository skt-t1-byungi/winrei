package macui

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/internal/design"
	"github.com/skt-t1-byungi/winrei/internal/devices"
)

// jobState gives an outcome its mark and its word. The exit code stays in the
// details.
func (a *app) jobState(j activity.Entry) (kind, label string) {
	t := a.t
	switch {
	case j.ExitCode != nil && *j.ExitCode == 0:
		return "succeeded", t("성공", "Succeeded")
	case j.ExitCode != nil:
		return "failed", t("실패", "Failed")
	}
	switch j.State {
	case "running", "submitting": // a command in the foreground submits until its result is there
		return "running", t("실행 중", "Running")
	case "conflict":
		return "conflict", t("파일 충돌", "Conflict")
	case "resolved":
		return "succeeded", t("해결됨", "Resolved")
	case "interrupted":
		return "interrupted", t("중단됨", "Interrupted")
	case "canceled", "cancelled":
		return "interrupted", t("취소됨", "Canceled")
	case "transport-failed":
		return "failed", t("연결 실패", "No connection")
	case "transfer-failed":
		return "failed", t("전송 실패", "Not transferred")
	case "launch-failed":
		return "failed", t("실행 실패", "Not started")
	case "failed":
		return "failed", t("실패", "Failed")
	}
	return "unknown-outcome", t("결과 모름", "Unknown")
}

func (a *app) project(j activity.Entry) string {
	if j.ProjectRoot == "" { // from before the folder was kept
		return a.t("이전 작업", "Earlier job")
	}
	return filepath.Base(j.ProjectRoot)
}

func midnight(t time.Time) time.Time {
	y, m, d := t.Local().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.Local)
}

// when names a recent day, so that a row stays short.
func (a *app) when(at time.Time) string {
	at = at.Local()
	clock := at.Format(" 15:04")
	switch day, today := midnight(at), a.today.Get(); {
	case day.Equal(today):
		return a.t("오늘", "Today") + clock
	case day.Equal(today.AddDate(0, 0, -1)):
		return a.t("어제", "Yesterday") + clock
	case at.Year() != today.Year():
		return at.Format(a.t("2006년 1월 2일", "Jan 2, 2006"))
	}
	return at.Format(a.t("1월 2일", "Jan 2")) + clock
}

func (a *app) historyRail(d snapshot) {
	ui.ScrollView().FocusGroup(ui.Vertical).Style(listScroll).Children(func() {
		for i, j := range d.jobs {
			kind, label := a.jobState(j)
			sub := a.when(j.Updated)
			if len(d.pcs) > 1 {
				sub += " · " + a.name(d, j.DeviceID)
			}
			on := func() bool { id := a.job.Get(); return id == j.RequestID || i == 0 && id == "" }
			ui.ButtonBase().Label(a.project(j)+" · "+label).Description(sub).AccessSelected(on).Style(selectable, s.When(on, chosen)).Disabled(a.working).OnClick(func() {
				a.job.Set(j.RequestID)
				a.note.Set("")
				if j.State == "conflict" {
					a.navigate(conflict)
				}
			}).Children(func() {
				ui.Column().Style(design.Grow, s.Gap(5)).Children(func() {
					ui.Row().Style(design.Row).Children(func() {
						ui.Text(a.project(j)).Style(s.FontSize(13), design.Grow, s.SingleLine(true), s.Ellipsis("…"))
						badge(kind, label)
					})
					ui.Text(sub).Style(design.Small, s.Width(s.Fill), s.SingleLine(true), s.Ellipsis("…"))
				})
			})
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
		plate(t("작업 기록", "Activity"), t("작업 기록 없음", "No jobs yet"), t("터미널이나 에이전트에서 실행한 작업의 결과가 여기에 나옵니다.", "Jobs you or an agent run from the terminal appear here."), "", "")
		return
	}
	state, title := a.jobState(entry)
	kind, info := "", a.when(entry.Updated)+" · "+a.name(d, entry.DeviceID)
	switch state {
	case "conflict":
		kind = "stop"
		title = t("파일 충돌", "File conflict")
		info = t("PC에서 바뀐 파일이 있어 덮어쓰기 전에 멈췄습니다. 명령은 실행하지 않았습니다.", "Files changed on the PC, so WinRei stopped before overwriting them. The command didn’t run.")
	case "running":
		if entry.State == "submitting" {
			info = t("결과를 기다립니다. 터미널을 이미 닫았다면 명령을 다시 실행하기 전에 현재 상태부터 확인하세요.", "Waiting for the result. If you closed the terminal, check the status before you run the command again.")
		}
	case "unknown-outcome":
		title = t("결과 모름", "Outcome unknown")
		info = t("끝났는지 알 수 없습니다. 명령을 다시 실행하기 전에 현재 상태부터 확인하세요.", "It isn’t known whether the job finished. Check the status before you run the command again.")
	case "interrupted":
		info = t("작업이 끝나기 전에 멈췄습니다.", "The job stopped before it finished.")
	}
	if entry.State == "resolved" {
		title = t("충돌 해결됨", "Conflicts resolved")
	}
	plate(a.project(entry), title, info, "", kind)
	inset(func() {
		ui.Box().Style(s.Height(12))
		if state == "conflict" {
			left := pending(entry)
			for _, i := range left[:min(len(left), shownFiles)] {
				item("log", entry.Conflicts[i].Path, a.changeLabel(entry.Conflicts[i]), nil)
			}
			a.andMore(len(left))
			if len(left) == 0 && entry.Path != "" {
				item("log", entry.Path, "", nil)
			}
			return
		}
		if entry.State == "resolved" {
			a.outcomes(entry)
			return
		}
		if state == "failed" && entry.ExitCode != nil {
			item("terminal", t("종료 코드", "Exit code"), "", func() { ui.Textf("%d", *entry.ExitCode).Style(mono) })
		}
		if !safeID.MatchString(entry.DeviceID) || !safeID.MatchString(entry.RequestID) {
			mutedText(t("기록이 손상돼 명령을 만들 수 없습니다.", "The record is damaged, so there is no command to copy."))
			return
		}
		action := func(icon, title, op string) {
			cmd := "winrei " + op + " --target " + entry.DeviceID + " " + entry.RequestID
			item(icon, title, "", func() {
				button(t("명령 복사", "Copy command"), false, func() {
					ui.Current().Clipboard().SetText(cmd)
					note := t("복사했습니다. 터미널에 붙여 넣으세요.", "Copied. Paste it into a terminal.")
					if entry.ProjectRoot == "" { // a record from an earlier version
						note = t("복사했습니다. 터미널로 프로젝트 폴더에 가서 붙여 넣으세요.", "Copied. Paste it into a terminal in the project folder.")
					}
					a.note.Set(note)
				}).Label(title + " · " + t("명령 복사", "Copy command"))
			})
		}
		// A finished job has no other status than the one above.
		if entry.ExitCode == nil {
			action("refresh", t("현재 상태 확인", "Check current status"), "status")
		}
		action("log", t("로그 보기", "Read logs"), "logs")
	})
}

// The current PC stays visible while the device and job lists scroll.
func (a *app) menuPC(pc devices.Device, d snapshot) {
	t := a.t
	kind := surface(pc.State)
	role := t("연결한 PC", "Connected PC")
	title := pc.Alias
	if pc.ID == "" {
		role, kind = "", ""
		title = t("연결한 PC 없음", "No PCs yet")
		if len(d.pcs) > 0 {
			title = t("PC 선택", "Choose a PC")
		}
	} else if len(d.pcs) > 1 {
		role = t("기본 PC", "Default PC")
	}
	titlePanel(kind, s.Of(s.Padding(11, 0, 14), s.Gap(5)), func() {
		if role != "" {
			ui.Row().Style(design.Row).Children(func() {
				mutedText(role)
				ui.Spacer()
				ui.Show(func() bool { return a.age(pc) != "" }, func() {
					ui.Text(func() string { return fmt.Sprintf(t("%s 확인", "%s"), a.age(pc)) }).Style(design.Small, s.Background(design.Paper), s.PaddingX(4))
				})
			})
		}
		ui.Text(title).Role(ui.RoleHeading).Level(1).Tooltip(title).Style(s.Width(s.Fill), s.Font(design.Face), s.FontSize(26), s.FontWeight(s.Black), s.SingleLine(true), s.Ellipsis("…"))
		if pc.ID == "" {
			switch {
			case len(d.pcs) > 0:
				mutedText(t("명령을 실행할 기본 PC를 고르세요.", "Choose the default PC for commands."))
			case a.canPair():
				mutedText(t("PC에서 ‘Mac 연결’을 눌러 코드를 받으세요.", "On the PC, choose Connect a Mac to get a code."))
				ui.Row().Style(s.PaddingTop(8)).Children(func() { button(t("PC 연결", "Connect a PC"), true, func() { a.open(pick) }) })
			default:
				mutedText(t("이 버전에서는 새 PC를 연결할 수 없습니다.", "This version can’t connect a new PC."))
			}
			return
		}
		ui.Row().Style(design.Row, s.Gap(16), s.PaddingTop(3)).Children(func() {
			badge(pc.State, a.state(pc.State))
			if pc.Desktop == "locked" && pc.State == "ready" {
				ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
					design.Icon("lock", 14)
					mutedText(a.state(pc.Desktop))
				})
			}
		})
		switch pc.State {
		case "paused":
			mutedText(t("PC의 WinRei Host에서 ‘접근 재개’를 누르세요.", "Choose Resume access in WinRei Host on the PC."))
		case "offline":
			mutedText(t("PC의 전원과 네트워크를 확인하세요.", "Check the PC’s power and network."))
		case "denied", "identity-changed":
			help := t("PC에서 이 Mac의 연결을 해제했습니다.", "The PC disconnected this Mac.")
			if pc.State == "identity-changed" {
				help = t("PC를 다시 설치했다면 새 코드로 연결하세요.", "If you reinstalled the PC, connect it again.")
			}
			mutedText(help)
			ui.Row().Style(s.PaddingTop(8)).Children(func() {
				button(t("다시 연결…", "Reconnect…"), true, func() { a.selected.Set(pc.ID); a.open(settings) })
			})
		}
	})
}

// Size the flyout only when it opens. Keep controls stationary if a job
// arrives while it is open; the middle list can then scroll.
func (a *app) flyoutHeight() int {
	d := a.data.Peek()
	if len(d.pcs) == 0 && len(d.jobs) == 0 {
		if a.canPair() {
			return 380 // the header already offers Connect a PC
		}
		return 410
	}
	pc := d.target()
	h := 358 + 31*min(3, len(d.jobs))
	switch pc.State {
	case "ready":
		if pc.RDP == "ready" {
			h += 29
		}
	case "paused", "offline":
		h += 20
	case "denied", "identity-changed":
		h += 60
	}
	if n := len(d.pcs); n > 1 {
		h += 48 + 31*min(5, n-1)
	}
	return h
}

func (a *app) menu() {
	design.Theme(13)
	ui.Shortcut(ui.Cmd, ui.KeyQ, a.quit)
	ui.Shortcut(ui.Cmd, ui.KeyComma, func() { a.open(settings) })
	t := a.t
	ui.Dynamic(func() {
		d := a.data.Get()
		pc := d.target()
		ui.Column().Style(s.Size(s.Fill, s.Fill), s.Padding(16, 16, 8)).Children(func() {
			ui.Row().Style(design.Row, s.PaddingBottom(12)).Children(func() { brand(); ui.Spacer(); mutedText("Mac") })
			a.menuPC(pc, d)
			ui.ScrollView().Style(listScroll, s.MarginBottom(20), s.PaddingBottom(6)).Children(func() {
				sectionNumber := 1
				if len(d.pcs) > 1 {
					sectionNumber++
					heading := t("다른 PC", "Other PCs")
					if pc.ID == "" {
						heading = t("기기", "Devices")
					}
					design.Section(1, heading, 12)
					for _, other := range d.pcs {
						if other.ID == pc.ID {
							continue
						}
						onPage := func() { a.selected.Set(other.ID); a.elsewhere(settings) }
						ui.ButtonBase().Label(other.Alias + " · " + a.state(other.State)).Tooltip(other.Alias).Style(selectable).Disabled(a.locked).OnClick(func() {
							if pc.ID == "" { // the menu asks which one is to be the default
								a.within(func() { a.makeDefault(other.ID, func() { a.show(); onPage() }) })
								return
							}
							a.show()
							a.within(onPage)
						}).Children(func() {
							design.Icon("display", 16)
							ui.Text(other.Alias).Style(design.Grow, s.FontSize(13), s.SingleLine(true), s.Ellipsis("…"))
							badge(other.State, a.state(other.State))
						})
					}
				}
				design.Section(sectionNumber, t("최근 작업", "Recent jobs"), 14)
				var marks float32 = 74 // keeps the marks below each other
				if a.lang == "en" {
					marks = 88
				}
				for _, j := range d.jobs[:min(3, len(d.jobs))] {
					kind, label := a.jobState(j)
					ui.ButtonBase().Label(strings.Join([]string{a.project(j), label, a.when(j.Updated)}, " · ")).Style(selectable).Disabled(a.locked).OnClick(func() {
						a.job.Set(j.RequestID)
						if j.State == "conflict" {
							a.open(conflict)
						} else {
							a.open(jobs)
						}
					}).Children(func() {
						ui.Text(a.project(j)).Style(s.FontSize(13), design.Grow, s.SingleLine(true), s.Ellipsis("…"))
						mutedText(a.when(j.Updated))
						ui.Row().Style(s.MinWidth(marks)).Children(func() { badge(kind, label) })
					})
				}
				if len(d.jobs) == 0 {
					ui.Box().Style(s.Height(12))
					mutedText(t("작업 기록이 없습니다.", "No jobs yet."))
				}
			})
			design.Hairline()
			ui.Box().Style(s.Height(5))
			link("log", t("작업 기록", "All activity"), "", func() { a.job.Set(""); a.open(jobs) }).Disabled(a.locked)
			if pc.State == "ready" && pc.RDP == "ready" {
				note := t("닫으면 PC가 잠깁니다", "Closing locks the PC")
				link("window", t("Windows App으로 열기", "Open in Windows App"), "", func() {
					a.within(func() { a.handOff(pc, func() { a.show(); a.selected.Set(pc.ID); a.navigate(settings) }) })
				}).Description(note).Disabled(a.working).Children(func() { mutedText(note) })
			}
			if !a.canPair() {
				link("terminal", t("도구 설치…", "Install tools…"), "", func() { a.open(tools) }).Disabled(a.locked)
			} else if len(d.pcs) > 0 {
				link("plus", t("PC 연결…", "Connect a PC…"), "", func() { a.open(pick) }).Disabled(a.locked)
			}
			link("gear", t("설정…", "Settings…"), "⌘,", func() { a.open(settings) })
			link("power", t("win:rei 종료", "Quit win:rei"), "⌘Q", a.quit)
		})
	})
}
