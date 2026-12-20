package macui

import (
	"context"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/devices"
)

func (a *app) steps() []string {
	return []string{a.t("도구 연결", "Connect tools"), a.t("PC 선택", "Choose a PC"), a.t("코드 입력", "Enter code"), a.t("준비 확인", "Check access")}
}

func (a *app) step(index int, title, sub string) {
	plate(a.steps()[index], title, sub, fmt.Sprintf("%02d / 04", index+1), "")
	hairline()
}

func (a *app) progress(step int, pc devices.Device) {
	ui.Column().Style(s.Margin(4, 0, 0, 6), s.PaddingLeft(16), s.BorderWidth(0, 0, 0, 1), s.BorderColor(border)).Draw(func(p *ui.Painter, r ui.Rect) {
		for y := r.Y; y < r.Y+r.H; y += 9 {
			p.Fill(ui.Rect{X: r.X - 4, Y: y, W: 4, H: 1}, border, 0)
		}
	}).Children(func() {
		for idx, label := range a.steps() {
			ui.Row().Style(row, s.Gap(6), s.Height(36)).Children(func() {
				fg := muted
				number := ui.Box().Style(s.Size(23, 24), s.Align(s.Center), s.Justify(s.Center))
				if idx == step {
					fg = paper
					number.Style(s.Background(ink)).DrawOver(cut(rail))
				}
				number.Children(func() { ui.Text(fmt.Sprintf("%02d", idx+1)).Style(s.Font(face), s.TextColor(fg), s.FontSize(13)) })
				txt := ui.Text(label)
				if idx == step {
					txt.Style(s.FontWeight(s.Semibold))
				} else {
					txt.Style(s.TextColor(muted))
				}
				if idx < step {
					ui.Spacer()
					mutedText("✓")
				}
			})
		}
	})
	ui.Spacer()
	end := "PC"
	if pc.ID != "" {
		end = pc.Alias
	} else if step == 2 {
		end = a.address.Peek()
	}
	ui.Row().Style(row, s.Align(s.Start)).Children(func() {
		ui.Column().Style(s.Align(s.Center), s.Gap(5)).Children(func() { icon("mac", 18); mutedText(a.t("이 Mac", "This Mac")) })
		ui.Box().Style(grow, s.Height(20)).Draw(func(p *ui.Painter, r ui.Rect) {
			if pc.State == "ready" {
				p.Fill(ui.Rect{X: r.X, Y: r.Y + 9, W: r.W, H: 1}, ink, 0)
				return
			}
			for x := r.X; x < r.X+r.W; x += 5 {
				p.Fill(ui.Rect{X: x, Y: r.Y + 9, W: 3, H: 1}, faint, 0)
			}
		})
		ui.Column().Style(s.Align(s.Center), s.Gap(5), s.MaxWidth(76)).Children(func() { icon("mark-color", 18); ui.Text(end).Style(small, s.SingleLine(true), s.Ellipsis("…")) })
	})
}

func (a *app) window() {
	theme()
	ui.Shortcut(ui.Cmd, ui.KeyQ, a.quit)
	ui.Shortcut(ui.Cmd, ui.KeyW, a.hide)
	ui.Shortcut(ui.Cmd, ui.KeyComma, func() { a.navigate(settings) })
	ui.Dynamic(func() {
		screen := a.screen.Get()
		data := a.data.Get()
		pc := data.find(a.selected.Get())
		step, setup := map[page]int{tools: 0, pick: 1, code: 2, ready: 3}[screen]
		if setup && step < 3 {
			pc = devices.Device{}
		}
		ui.Row().Style(s.Size(s.Fill, s.Fill)).Children(func() {
			ui.Column().Style(s.Width(202), s.Height(s.Fill), s.Padding(0, 16, 24), s.Background(rail), s.BorderWidth(0, 1, 0, 0), s.BorderColor(line)).Children(func() {
				ui.Row().DragWindow().Style(row, s.Padding(57, 6, 32)).Children(brand)
				if setup {
					a.progress(step, pc)
				} else if screen == jobs || screen == conflict {
					a.historyRail(data)
				} else {
					a.deviceRail(data, pc)
				}
			})
			ui.Column().Style(grow, s.Height(s.Fill), s.Padding(0, 32, 24)).Children(func() {
				ui.Box().DragWindow().Style(s.Width(s.Fill), s.Height(32))
				ui.ScrollView().Style(scroll).Children(func() {
					switch screen {
					case tools:
						a.setup(data)
					case pick:
						a.pick()
					case code:
						a.code()
					case ready:
						a.ready(pc, data)
					case settings:
						a.settings(pc, data)
					case jobs, conflict:
						ui.Dynamic(func() { a.receipt(data, a.job.Get()) })
					}
				})
				a.notice()
				a.footer(screen, pc, data)
			})
		})
	})
}

func (a *app) notice() {
	ui.Dynamic(func() {
		msg := a.note.Get()
		if busy := a.busy.Get(); busy != "" {
			msg = busy
		}
		if msg == "" {
			return
		}
		ui.Row().Style(row, s.Padding(9, 10), s.Background(panel), s.MarginTop(6)).Children(func() {
			if a.working() {
				badge("running", "")
			} else {
				icon("shield", 16)
			}
			ui.Text(msg).Style(s.FontSize(12), grow)
		})
	})
}

func (a *app) footer(p page, pc devices.Device, d snapshot) {
	t := a.t
	ui.Row().Style(row, s.PaddingTop(16), s.Justify(s.End)).Children(func() {
		if p != settings && p != jobs && p != conflict && len(d.pcs) > 0 {
			button(t("기기", "Devices"), false, func() { a.navigate(settings) }).Disabled(a.working)
			ui.Spacer()
		}
		switch p {
		case tools:
			button(t("나중에", "Later"), false, a.hide)
			button(t("계속", "Continue"), true, func() { a.navigate(pick) }).Disabled(a.working)
		case pick:
			button(t("이전", "Back"), false, func() { a.navigate(tools) }).Disabled(a.working)
			button(t("계속", "Continue"), true, func() { a.navigate(code) }).Disabled(func() bool { return a.working() || strings.TrimSpace(a.address.Get()) == "" })
		case code:
			button(t("취소", "Cancel"), false, func() {
				a.cancelWork()
				a.navigate(pick)
			})
			button(t("승인 요청", "Request approval"), true, a.pair).Disabled(func() bool { return a.working() || len(a.pin.Get()) != 6 })
		case ready:
			button(t("완료", "Done"), true, a.hide).Disabled(pc.State != "ready")
		case settings:
			button(t("닫기", "Close"), false, a.hide)
		case jobs, conflict:
			button(t("기기 설정", "Devices"), false, func() { a.navigate(settings) })
			button(t("닫기", "Close"), false, a.hide)
		}
	})
}

func (a *app) setup(data snapshot) {
	t, d := a.t, data.setup
	a.step(0, t("터미널과 에이전트", "Terminal and agents"), t("셸 설정과 프로젝트 파일은 그대로 둡니다.", "Shell settings and project files stay untouched."))
	cli, codex, claude := ui.NewSignal(!d.CLI), ui.NewSignal(d.CodexDetected && !d.Codex), ui.NewSignal(d.ClaudeDetected && !d.Claude)
	option := func(ic, name, path string, installed, found bool, value *ui.Signal[bool]) {
		item(ic, name, path, func() {
			if installed {
				badge("ready", t("연결됨", "Linked"))
			}
			label := t("연결", "Link")
			if installed {
				label = t("복구", "Repair")
			} else if !found {
				label = t("직접 선택", "Select")
			}
			ui.Checkbox(value, label).Label(name + " " + label).Disabled(a.working)
		})
	}
	section(1, t("명령줄", "Command line"))
	option("terminal", "winrei", "~/.local/bin/winrei", d.CLI, true, cli)
	if d.CLI && !d.OnPath {
		mutedText(t("앱의 PATH에서 찾지 못했습니다. 터미널에서 winrei를 찾지 못하면 위 경로로 실행하세요.", "Not on the app’s PATH. If your terminal can’t find winrei, use the path above."))
	}
	section(2, t("에이전트 스킬", "Agent skill"))
	option("folder", "Claude Code", "~/.claude/skills/winrei", d.Claude, d.ClaudeDetected, claude)
	option("folder", "Codex", "~/.agents/skills/winrei", d.Codex, d.CodexDetected, codex)
	ui.Row().Style(row, s.MarginTop(14)).Children(func() {
		ui.Text(t("이미 있는 다른 도구나 폴더는 덮어쓰지 않습니다.", "Existing tools and folders are preserved.")).Style(grow, small)
		button(t("선택 적용", "Apply selection"), false, func() {
			x, y, z := cli.Peek(), codex.Peek(), claude.Peek()
			a.run(t("설치 중…", "Installing…"), func(context.Context) (func(), error) {
				_, err := a.install(x, y, z)
				if err != nil {
					return func() {
						a.note.Set(t("설치 위치에 기존 도구나 폴더가 있는지 확인하세요. 앱을 응용 프로그램 폴더에서 실행하세요.", "Check for existing tools or folders at the selected paths and launch WinRei from Applications."))
					}, nil
				}
				return func() { a.note.Set(t("선택한 도구를 연결했습니다.", "Selected tools linked.")) }, nil
			})
		}).Disabled(func() bool { return a.working() || !(cli.Get() || codex.Get() || claude.Get()) })
	})
}

func (a *app) pick() {
	t := a.t
	a.step(1, t("페어링할 PC 선택", "Choose a PC to pair"), t("PC에서 ‘Mac 연결’을 누르면 코드가 나타납니다.", "Choose Connect Mac in the Windows Host to display a code."))
	section(1, t("주변 PC", "Nearby PCs"))
	ui.Dynamic(func() {
		list := a.nearby.Get()
		for _, c := range list {
			ui.ButtonBase().Label(c.Name+" "+c.Address).Style(selectable, s.When(func() bool { return a.address.Get() == c.Address }, chosen)).OnClick(func() { a.address.Set(c.Address) }).Children(func() {
				detail("display", c.Name, c.OS+" · "+c.Arch)
				ui.Text(c.Address).Style(mono, s.MaxWidth(200), s.SingleLine(true), s.Ellipsis("…"))
			})
		}
		if len(list) == 0 && !a.working() {
			item("display", t("주변에서 찾은 PC가 없습니다.", "No PCs found nearby."), "", nil)
		}
	})
	ui.Row().Style(row, s.MarginTop(10)).Children(func() {
		button(t("다시 찾기", "Search again"), false, a.search).Disabled(a.working)
		button(t("로컬 네트워크 설정 열기", "Local Network settings"), false, func() {
			ui.Current().OpenURL("x-apple.systempreferences:com.apple.preference.security?Privacy_LocalNetwork")
		})
	})
	section(2, t("주소로 찾기", "Connect by address"))
	ui.Row().Style(row, s.PaddingY(10)).Children(func() {
		ui.TextInput(a.address).MaxLength(254).Placeholder("lab-pc.local").OnSubmit(func() {
			if strings.TrimSpace(a.address.Peek()) != "" {
				a.navigate(code)
			}
		}).Label(t("PC 주소", "PC address")).Style(grow, mono, s.Height(32))
	})
	mutedText(t("호스트 이름, IP 또는 VPN 주소를 입력하세요. 직접 입력해도 PC의 승인이 필요합니다.", "Enter a hostname, IP or VPN address. Approval on the PC is still required."))
}

func (a *app) code() {
	t := a.t
	a.step(2, t("페어링 코드 입력", "Enter pairing code"), strings.TrimSpace(a.address.Peek()))
	section(1, t("PC 화면에 표시된 여섯 자리 숫자", "Six digits displayed on the PC"))
	ui.Row().Style(row, s.Padding(16, 5)).Children(func() {
		ui.OneTimeCodeInput(a.pin).Groups(3, 3).OnSubmit(a.pair).Label(t("페어링 코드", "Pairing code")).Style(s.Font(face), s.FontSize(24), s.Radius(3), s.Gap(6)).Disabled(a.working)
	})
	mutedText(t("PC에서 요청한 Mac이 맞는지 확인한 뒤 승인하세요.", "Verify the requesting Mac on the PC before approving."))
	section(2, t("승인하면 이 Mac은", "What this Mac can do"))
	item("terminal", t("명령 실행", "Run commands"), t("작업 폴더 밖에서도 Windows 계정 권한으로 명령을 실행합니다.", "Use the Windows account’s privileges, even outside the workspace."), nil)
	item("transfer", t("파일 전송", "Transfer files"), t("프로젝트를 보내고 결과를 받습니다.", "Send project files and retrieve results."), nil)
	item("window", t("화면 캡처", "Capture windows"), t("요청한 앱 창을 확인합니다.", "Inspect the requested app window."), nil)
}
