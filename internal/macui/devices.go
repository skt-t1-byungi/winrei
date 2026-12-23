package macui

import (
	"context"
	"errors"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/design"
	"github.com/skt-t1-byungi/winrei/internal/devices"
)

func (a *app) state(v string) string {
	t := a.t
	switch v {
	case "ready":
		return t("준비됨", "Ready")
	case "locked":
		return t("PC 잠김", "PC locked")
	case "paused":
		return t("일시 중지됨", "Paused")
	case "offline":
		return t("오프라인", "Offline")
	case "identity-changed":
		return t("다른 기기가 응답함", "Identity changed")
	case "denied":
		return t("접근 거부", "Access denied")
	case "disabled":
		return t("꺼짐", "Disabled")
	case "unsupported":
		return t("지원 안 됨", "Unsupported")
	case "unavailable":
		return t("사용 불가", "Unavailable")
	case "disconnected":
		return t("연결 끊김", "Disconnected")
	case "running":
		return t("실행 중", "Running")
	case "exited":
		return t("종료됨", "Exited")
	case "resolved":
		return t("충돌 해결됨", "Resolved")
	case "conflict":
		return t("파일 충돌", "File conflict")
	case "submitting":
		return t("접수 확인 중", "Submitting")
	case "interrupted":
		return t("중단됨", "Interrupted")
	case "transport-failed":
		return t("연결 실패", "Connection failed")
	case "transfer-failed":
		return t("전송 실패", "Transfer failed")
	case "launch-failed":
		return t("실행 실패", "Launch failed")
	case "canceled", "cancelled":
		return t("취소됨", "Canceled")
	case "failed":
		return t("실패", "Failed")
	}
	return t("미확인", "Unknown")
}

func surface(state string) string {
	switch state {
	case "ready":
		return "available"
	case "identity-changed", "conflict":
		return "stop"
	default:
		return "hold"
	}
}

func (a *app) deviceRail(d snapshot, current devices.Device) {
	t := a.t
	ui.Text(t("기기", "Devices")).Style(design.Small, s.Margin(0, 8, 8))
	ui.ScrollView().Style(listScroll).Children(func() {
		for _, pc := range d.pcs {
			name := pc.Arch
			if pc.ID == d.defaultID {
				name += " · " + t("기본", "Default")
			}
			ax := pc.Alias + " · " + name + " · " + a.state(pc.State)
			if pc.State != "ready" {
				name = a.state(pc.State)
			}
			el := ui.ButtonBase().Label(ax).Style(selectable).Disabled(a.working)
			if current.ID == pc.ID {
				el.Style(chosen)
			}
			el.OnClick(func() { a.selected.Set(pc.ID); a.note.Set("") }).Children(func() { detail("display", pc.Alias, name); badge(pc.State, "") })
		}
	})
	design.Hairline()
	if a.canPair() {
		link("plus", t("PC 추가", "Add PC"), "", func() { a.navigate(pick) })
	}
	link("terminal", t("도구 설치", "Install tools"), "", func() { a.navigate(tools) })
	link("log", t("작업 기록", "Activity"), "", func() { a.job.Set(""); a.navigate(jobs) })
}

func (a *app) checks(pc devices.Device, development bool) {
	t := a.t
	type cell struct{ icon, title, state, help string }
	desktop := cell{"display", t("데스크톱", "Desktop"), pc.Desktop, ""}
	if pc.Desktop == "locked" {
		desktop.help = t("PC 잠금을 푸세요.", "Unlock the PC.")
	}
	cells := []cell{{"terminal", t("개발", "Development"), pc.State, t("명령과 파일 전송", "Commands and files")}, desktop, {"window", t("원격 데스크톱", "Remote Desktop"), pc.RDP, "Windows App"}}
	if development {
		cells = []cell{{"terminal", t("명령 실행", "Command"), pc.State, ""}, {"transfer", t("파일 전송", "File transfer"), pc.State, ""}, desktop}
		if pc.State == "ready" {
			cells[1].help = t("파일 일치", "Contents matched")
		}
	}
	ui.Row().Style(s.Width(s.Fill), s.BorderWidth(1, 0), s.BorderColor(design.Line), s.Align(s.Stretch)).Children(func() {
		for i, c := range cells {
			b := ui.Column().Style(design.Grow, s.Gap(7), s.Padding(14, 12), s.MinHeight(96))
			if i > 0 {
				b.Style(s.BorderWidth(0, 0, 0, 1), s.BorderColor(design.Line))
			}
			if c.state == "locked" || c.state == "paused" {
				b.Draw(design.Stripes(design.Line, 8))
			}
			b.Children(func() {
				ui.Row().Style(design.Row, s.Gap(6)).Children(func() { design.Icon(c.icon, 14); mutedText(c.title) })
				badge(c.state, a.state(c.state))
				if c.help != "" {
					mutedText(c.help)
				}
			})
		}
	})
}

func (a *app) common(pc devices.Device, d snapshot) {
	t := a.t
	item("display", t("기본 PC로 사용", "Use as default PC"), t("PC를 따로 지정하지 않은 프로젝트에 사용합니다.", "For projects without a mapped PC."), func() {
		on := pc.ID == d.defaultID
		text := t("기본으로 설정", "Set default")
		if on {
			text = t("기본값 해제", "Clear default")
		}
		button(text, false, func() {
			id := pc.ID
			if on {
				id = ""
			}
			a.run(t("저장 중…", "Saving…"), func(context.Context) (func(), error) { return nil, a.store.SetDefault(id) })
		}).Disabled(func() bool { return a.working() || (!on && pc.State != "ready") })
	})
	canOpen := pc.RDP == "ready" && pc.State != "identity-changed"
	help := t("PC 화면을 보려면 원격 데스크톱 설정을 확인하세요.", "To view the PC, check its Remote Desktop settings.")
	if pc.RDP == "unsupported" {
		help = t("이 PC는 원격 데스크톱을 지원하지 않습니다.", "Remote Desktop is unsupported on this PC.")
	}
	if canOpen {
		help = t("이 Mac에서 PC 화면을 엽니다.", "View the PC from this Mac.")
	}
	item("window", "Windows App", help, func() {
		if canOpen {
			button(t("열기", "Open"), false, func() {
				a.run(t("Windows App 여는 중…", "Opening Windows App…"), func(ctx context.Context) (func(), error) { return nil, a.desktop(ctx, pc) })
			}).Disabled(a.working)
		} else {
			badge(pc.RDP, a.state(pc.RDP))
		}
	})
}

func (a *app) ready(pc devices.Device, d snapshot) {
	t := a.t
	title := t("개발 준비 완료", "Ready to develop")
	if pc.State != "ready" {
		title = t("아직 준비되지 않음", "Not ready yet")
	}
	a.step(3, title, pc.Alias+" · "+pc.OS+" · "+pc.Arch)
	inset(func() {
		section(1, t("확인 결과", "Access checks"))
		a.checks(pc, true)
		ui.Row().Style(design.Row, s.MarginTop(10)).Children(func() {
			if pc.State == "ready" && pc.Desktop == "locked" {
				ui.Text(t("PC가 잠겨 있어도 명령 실행과 파일 전송이 가능합니다.", "Commands and transfers work while the PC is locked.")).Style(design.Small, design.Grow)
			} else {
				ui.Spacer()
			}
			button(t("다시 확인", "Check again"), false, func() { a.check(pc.ID) }).Disabled(a.working)
		})
		section(2, t("설정", "Settings"))
		a.common(pc, d)
	})
}

func (a *app) settings(pc devices.Device, d snapshot) {
	t := a.t
	if pc.ID == "" {
		if !a.canPair() && len(d.pcs) == 0 {
			plate(t("기기 설정", "Devices"), t("연결된 PC 없음", "No paired PCs"), t("이 버전에서는 새 PC를 연결할 수 없습니다.", "Pairing new PCs is unavailable in this version."), "", "")
			return
		}
		plate(t("기기 설정", "Devices"), t("PC 선택", "Choose a PC"), t("왼쪽 목록에서 PC를 선택하세요.", "Select a PC in the sidebar."), "", "")
		if a.canPair() {
			inset(func() { link("plus", t("PC 추가…", "Add PC…"), "", func() { a.navigate(pick) }) })
		}
		return
	}
	label := t("페어링된 PC", "Paired PC")
	if d.defaultID == pc.ID {
		label = t("기본 PC", "Default PC")
	}
	plate(label, pc.Alias, pc.OS+" · "+pc.Address+" · "+pc.ID, strings.ToUpper(pc.Arch), surface(pc.State))
	inset(func() {
		ui.Box().Style(s.Height(16))
		a.checks(pc, false)
		// A PC that was installed again, or that removed this Mac.
		if pc.State == "identity-changed" || pc.State == "denied" {
			item("refresh", t("다시 연결", "Reconnect"), t("PC를 다시 설치했거나 PC에서 이 Mac을 지웠다면 새 코드로 다시 연결하세요. 주소가 같으면 기본 PC와 프로젝트 연결을 이어받습니다.", "If you reinstalled the PC or removed this Mac there, pair again with a new code. At the same address, the default and project links carry over."), func() {
				button(t("다시 연결…", "Reconnect…"), false, func() { a.address.Set(pc.Address); a.navigate(pick) }).Disabled(func() bool { return a.working() || !a.canPair() })
			})
		}
		section(1, t("일반", "General"))
		a.common(pc, d)
		section(2, t("보안", "Security"))
		confirming := ui.NewSignal(false)
		item("key", t("이 Mac의 접근 권한", "Access from this Mac"), t("다른 Mac의 연결과 개인 SSH 설정은 유지됩니다.", "Other Macs and personal SSH are unaffected."), func() {
			ui.Show(confirming, func() {
				button(t("해제", "Unpair"), true, func() {
					// A PC that answers confirms well within this time. The
					// store finishes the removal later for one that does not.
					a.runFor(3*time.Second, t("해제하는 중…", "Unpairing…"), func(ctx context.Context) (func(), error) {
						err := a.store.Revoke(ctx, pc.ID)
						note := t("페어링 해제됨", "Unpaired")
						if errors.Is(err, devices.ErrPending) || errors.Is(err, devices.ErrLocalRemoval) {
							note, err = a.message(err), nil
						}
						if err != nil {
							return nil, err
						}
						return func() { a.selected.Set(""); a.note.Set(note) }, nil
					}, nil)
				}).Disabled(a.working)
			})
			// Keep the original button's identity, focus and hit area. Repeating
			// Space or double-clicking now cancels instead of revoking access.
			name := func() string {
				if confirming.Get() {
					return t("취소", "Cancel")
				}
				return t("페어링 해제…", "Unpair…")
			}
			ui.ButtonBase().Label(name).OnClick(func() { confirming.Set(!confirming.Peek()) }).Disabled(a.working).Style(secondary, s.Width(116)).Children(func() { ui.Text(name).Style(s.FontSize(13)) })
		})
	})
}
