package macui

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/design"
	"github.com/skt-t1-byungi/winrei/internal/devices"
	"github.com/skt-t1-byungi/winrei/internal/setup"
)

func (a *app) steps() []string {
	return []string{a.t("도구 설치", "Install tools"), a.t("PC 선택", "Choose a PC"), a.t("코드 입력", "Enter code"), a.t("연결 확인", "Check access")}
}

func (a *app) step(index int, title, sub string) {
	plate(a.steps()[index], title, sub, fmt.Sprintf("%02d / 04", index+1), "")
}

func (a *app) progress(step int, pc devices.Device) {
	ui.Column().Style(s.Margin(4, 0, 0, 6), s.PaddingLeft(16), s.BorderWidth(0, 0, 0, 1), s.BorderColor(design.Border)).Draw(func(p *ui.Painter, r ui.Rect) {
		for y := r.Y; y < r.Y+r.H; y += 9 {
			p.Fill(ui.Rect{X: r.X - 4, Y: y, W: 4, H: 1}, design.Border, 0)
		}
	}).Children(func() {
		for idx, label := range a.steps() {
			ui.Row().Style(design.Row, s.Gap(6), s.Height(40)).Children(func() {
				fg := design.Muted
				number := ui.Box().Style(s.Size(23, 24), s.Align(s.Center), s.Justify(s.Center))
				if idx == step {
					fg = design.Paper
					number.Style(s.Background(design.Ink)).DrawOver(design.CutCorner(design.Rail))
				}
				number.Children(func() {
					ui.Text(fmt.Sprintf("%02d", idx+1)).Style(s.Font(design.Face), s.TextColor(fg), s.FontSize(13))
				})
				txt := ui.Text(label)
				if idx == step {
					txt.Style(s.FontWeight(s.Semibold))
				} else {
					txt.Style(s.TextColor(design.Muted))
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
	ui.Row().Style(design.Row, s.Align(s.Start)).Children(func() {
		ui.Column().Style(s.Align(s.Center), s.Gap(5)).Children(func() { design.Icon("mac", 18); mutedText(a.t("이 Mac", "This Mac")) })
		ui.Box().Style(design.Grow, s.Height(20)).Draw(func(p *ui.Painter, r ui.Rect) {
			if pc.State == "ready" {
				p.Fill(ui.Rect{X: r.X, Y: r.Y + 9, W: r.W, H: 1}, design.Ink, 0)
				return
			}
			for x := r.X; x < r.X+r.W; x += 5 {
				p.Fill(ui.Rect{X: x, Y: r.Y + 9, W: 3, H: 1}, design.Faint, 0)
			}
		})
		ui.Column().Style(s.Align(s.Center), s.Gap(5), s.MaxWidth(76)).Children(func() {
			design.Icon("mark-color", 18)
			ui.Text(end).Style(design.Small, s.SingleLine(true), s.Ellipsis("…"))
		})
	})
}

func (a *app) window() {
	design.Theme(13)
	ui.Shortcut(ui.Cmd, ui.KeyQ, a.quit)
	ui.Shortcut(ui.Cmd, ui.KeyW, a.hide)
	ui.Shortcut(ui.Cmd, ui.KeyComma, func() { a.navigate(settings) })
	ui.Dynamic(func() {
		screen := a.screen.Get()
		if screen == conflict {
			a.reviewWindow()
			return
		}
		data := a.data.Get()
		pc := data.find(a.selected.Get())
		step, setup := map[page]int{tools: 0, pick: 1, code: 2, ready: 3}[screen]
		if setup && step < 3 {
			pc = devices.Device{}
		}
		ui.Row().Style(s.Size(s.Fill, s.Fill)).Children(func() {
			ui.Column().Style(s.Width(202), s.Height(s.Fill), s.Padding(0, 16, 24), s.Background(design.Rail), s.BorderWidth(0, 1, 0, 0), s.BorderColor(design.Line)).Children(func() {
				ui.Row().DragWindow().Style(design.Row, s.Padding(57, 6, 36)).Children(brand)
				if setup && !a.canPair() {
					ui.Text(a.t("이 Mac", "This Mac")).Style(design.Small, s.Margin(0, 8, 8))
					link("terminal", a.t("도구 설치", "Install tools"), "", func() { a.navigate(tools) }).Style(chosen)
					link("log", a.t("작업 기록", "Activity"), "", func() { a.job.Set(""); a.navigate(jobs) }).Disabled(a.working)
					if len(data.pcs) > 0 {
						link("display", a.t("기기 설정", "Devices"), "", func() { a.navigate(settings) }).Disabled(a.working)
					}
					ui.Spacer()
				} else if setup {
					a.progress(step, pc)
				} else if screen == jobs {
					a.historyRail(data)
				} else {
					a.deviceRail(data, pc)
				}
			})
			ui.Column().Style(design.Grow, s.Height(s.Fill), s.PaddingBottom(24)).Children(func() {
				ui.Box().DragWindow().Style(s.Width(s.Fill), s.Height(32))
				var installer func()
				ui.ScrollView().Style(scroll).Children(func() {
					switch screen {
					case tools:
						installer = a.setup(data)
					case pick:
						a.pick()
					case code:
						a.code()
					case ready:
						a.ready(pc, data)
					case settings:
						a.settings(pc, data)
					case jobs:
						ui.Dynamic(func() { a.receipt(data, a.job.Get()) })
					}
				})
				inset(func() {
					a.notice()
					if installer != nil {
						installer()
					} else {
						a.footer(screen, pc, data)
					}
				})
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
		ui.Row().Style(design.Row, s.Padding(9, 10), s.Background(design.Panel), s.MarginTop(6)).Children(func() {
			if a.working() {
				badge("running", "")
			} else {
				design.Icon("shield", 16)
			}
			ui.Text(msg).Style(s.FontSize(12), design.Grow)
		})
	})
}

func (a *app) footer(p page, pc devices.Device, d snapshot) {
	t := a.t
	ui.Row().Style(design.Row, s.PaddingTop(16), s.Justify(s.End)).Children(func() {
		if p != settings && p != jobs && len(d.pcs) > 0 {
			button(t("기기", "Devices"), false, func() { a.navigate(settings) }).Disabled(a.working)
			ui.Spacer()
		}
		switch p {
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
			button(t("완료", "Done"), true, a.hide).Disabled(func() bool { return a.working() || pc.State != "ready" })
		case settings:
			if pc.ID != "" {
				button(t("연결 다시 확인", "Check connection"), false, func() { a.check(pc.ID) }).Disabled(a.working)
				ui.Spacer()
			}
			button(t("닫기", "Close"), false, a.hide)
		case jobs:
			button(t("기기 설정", "Devices"), false, func() { a.navigate(settings) })
			button(t("닫기", "Close"), false, a.hide)
		}
	})
}

func (a *app) setup(data snapshot) func() {
	t, d := a.t, data.setup
	sub := t("이 Mac에 설치할 항목을 선택하세요.", "Choose what to install on this Mac.")
	if d.CLIState == setup.Installed && d.CodexState == setup.Installed && d.ClaudeState == setup.Installed {
		sub = t("설치를 마쳤습니다.", "Installation complete.")
	}
	title := t("터미널과 에이전트", "Terminal and agents")
	if a.canPair() {
		a.step(0, title, sub)
	} else {
		plate(t("도구 설치", "Install tools"), title, sub, "Mac", "")
	}
	var cli, codex, claude *ui.Signal[bool]
	option := func(ic, name, path, state string, found bool) *ui.Signal[bool] {
		description := path
		pick := ui.NewSignal(state == setup.Missing && found)
		label := t("설치", "Install")
		switch state {
		case setup.Repair:
			label = t("다시 설치", "Reinstall")
			if ic == "terminal" {
				description = t("명령어 파일이 없거나 실행 권한이 없습니다.", "The command is missing or can’t be executed.")
			} else {
				description = t("스킬 파일을 찾을 수 없습니다.", "The skill file is missing.")
			}
		case setup.Update:
			label = t("업데이트", "Update")
			description = t("설치된 버전이 이 앱에 포함된 버전과 다릅니다.", "The app includes a different version.")
		case setup.Blocked:
			description = t("설치 경로를 확인하세요. ", "Check the installation path at ") + path
		}
		item(ic, name, description, func() {
			switch state {
			case setup.Installed:
				ui.Text(t("✓  설치됨", "✓  Installed")).Style(s.FontWeight(s.Semibold), s.FontSize(12))
			case setup.Blocked:
				label := t("Finder에서 보기", "Show in Finder")
				button(label, false, func() {
					if a.reveal == nil || a.reveal(path) != nil {
						a.note.Set(t("Finder에서 이 경로를 찾을 수 없습니다. ", "Couldn’t find this path in Finder. ") + path)
					}
				}).Label(name + " · " + label).Disabled(a.working)
			default:
				ui.Checkbox(pick, label).Label(name + " " + label).Disabled(a.working)
			}
		})
		return pick
	}
	inset(func() {
		section(1, t("터미널", "Terminal"))
		cli = option("terminal", t("winrei 명령어", "winrei command"), "~/.local/bin/winrei", d.CLIState, true)
		if d.CLI && !d.OnPath {
			mutedText(t("터미널에서 winrei를 찾지 못하면 ~/.local/bin/winrei로 실행하세요.", "If your terminal can’t find winrei, run ~/.local/bin/winrei."))
		}
		section(2, t("에이전트용 WinRei 스킬", "WinRei skill for agents"))
		claude = option("folder", "Claude Code", "~/.claude/skills/winrei", d.ClaudeState, d.ClaudeDetected)
		codex = option("folder", "Codex", "~/.agents/skills/winrei", d.CodexState, d.CodexDetected)
		ui.Box().Style(s.Height(16))
		if d.ClaudeState == setup.Repair && d.CodexState == setup.Repair {
			mutedText(t("두 에이전트가 함께 사용하는 스킬입니다. 다시 설치하면 두 곳에서 사용할 수 있습니다.", "The agents share this skill. Reinstalling it restores access for both."))
		} else if a.canPair() {
			mutedText(t("PC를 연결하면 에이전트에 Windows 빌드와 테스트를 맡길 수 있습니다.", "After pairing, ask your agent to build and test on Windows."))
		}
		if !a.canPair() {
			ui.Row().Style(design.Row, s.Background(design.Panel), s.Padding(14)).Children(func() {
				design.Icon("display", 16)
				ui.Text(t("이 버전에서는 새 PC를 연결할 수 없습니다. 이 Mac에 도구를 설치해 둘 수 있습니다.", "Pairing new PCs is unavailable in this version. You can still install the tools on this Mac.")).Style(design.Grow, design.Small)
			})
		}
	})
	return func() {
		ui.Row().Style(design.Row, s.Justify(s.End), s.PaddingTop(20)).Children(func() {
			ui.Dynamic(func() {
				selected := cli.Get() || codex.Get() || claude.Get()
				if !a.canPair() {
					button(t("닫기", "Close"), !selected, a.hide).Disabled(a.working)
					if !selected {
						return
					}
				} else if !selected {
					button(t("나중에", "Later"), false, a.hide).Disabled(a.working)
					button(t("계속", "Continue"), true, func() { a.navigate(pick) }).Disabled(a.working)
					return
				} else {
					button(t("건너뛰기", "Skip"), false, func() { a.navigate(pick) }).Disabled(a.working)
				}
				label := t("선택 항목 설치", "Install selected")
				if cli.Get() && d.CLIState != setup.Missing || codex.Get() && d.CodexState != setup.Missing || claude.Get() && d.ClaudeState != setup.Missing {
					label = t("선택 항목 적용", "Apply changes")
				}
				button(label, true, func() {
					x, y, z := cli.Peek(), codex.Peek(), claude.Peek()
					a.run(t("설치 중…", "Installing…"), func(context.Context) (func(), error) {
						_, err := a.install(x, y, z)
						if err != nil {
							return func() {
								a.note.Set(t("설치를 마치지 못했습니다. 대상 폴더의 기존 파일과 쓰기 권한을 확인하세요.", "Couldn’t finish installation. Check existing files and write permissions."))
							}, nil
						}
						// The refreshed installation state supplies the success message.
						return nil, nil
					})
				}).Disabled(a.working)
			})
		})
	}
}

func (a *app) pick() {
	t := a.t
	a.step(1, t("연결할 PC 선택", "Select a Windows PC"), t("Windows PC의 WinRei에서 ‘Mac 연결’을 눌러 코드를 확인하세요.", "Choose Connect Mac in the Windows Host to display a code."))
	inset(func() {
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
		ui.Row().Style(design.Row, s.MarginTop(10)).Children(func() {
			button(t("다시 찾기", "Search again"), false, a.search).Disabled(a.working)
			button(t("로컬 네트워크 설정 열기", "Local Network settings"), false, func() {
				ui.Current().OpenURL("x-apple.systempreferences:com.apple.preference.security?Privacy_LocalNetwork")
			})
		})
		section(2, t("주소 직접 입력", "Enter an address"))
		ui.Row().Style(design.Row, s.PaddingY(12)).Children(func() {
			ui.TextInput(a.address).MaxLength(254).Placeholder("lab-pc.local").OnSubmit(func() {
				if strings.TrimSpace(a.address.Peek()) != "" {
					a.navigate(code)
				}
			}).Label(t("PC 주소", "PC address")).Style(design.Grow, mono, s.Height(32))
		})
		mutedText(t("PC 이름이나 IP 주소를 입력하세요. 연결하려면 PC에서 승인해야 합니다.", "Enter a hostname, IP or VPN address. Approval on the PC is still required."))
	})
}

func (a *app) code() {
	t := a.t
	a.step(2, t("페어링 코드 입력", "Enter pairing code"), strings.TrimSpace(a.address.Peek()))
	inset(func() {
		section(1, t("PC 화면에 표시된 여섯 자리 숫자", "Six digits displayed on the PC"))
		ui.Row().Style(design.Row, s.Padding(16, 5)).Children(func() {
			ui.OneTimeCodeInput(a.pin).Groups(3, 3).OnSubmit(a.pair).Label(t("페어링 코드", "Pairing code")).Style(s.Font(design.Face), s.FontSize(24), s.Radius(3), s.Gap(6)).Disabled(a.working)
		})
		ui.Dynamic(func() {
			q := a.request.Get()
			if q.Check == "" {
				mutedText(t("다음 단계에서 PC와 같은 확인 문자가 보이는지 비교합니다.", "Next, compare the check letters with the PC."))
				return
			}
			item("key", q.Name, t("PC에도 이 문자가 보이면 [PC와 같음]을 누르고 PC에서 승인하세요. 다르면 양쪽 모두 취소하세요.", "If the PC shows these letters, choose Same on PC here and approve there. If not, cancel on both."), func() {
				if q.same != nil {
					button(t("PC와 같음", "Same on PC"), true, a.same)
				} else {
					ui.Text(t("✓  확인함", "✓  Compared")).Style(s.FontWeight(s.Semibold), s.FontSize(12))
				}
			})
			ui.Text(q.Check).Style(mono, s.Width(s.Fill), s.PaddingTop(10), s.TextAlign(s.Center), s.FontSize(24), s.FontWeight(s.Semibold))
			if note := a.caution(q.Request); note != "" {
				ui.Text(note).Style(design.Small, s.PaddingTop(10))
			}
		})
		section(2, t("이 Mac에 허용하는 작업", "What this Mac can do"))
		item("terminal", t("명령 실행", "Run commands"), t("작업 폴더 밖에서도 Windows 계정 권한으로 실행합니다. 관리자 계정이면 PC 전체를 제어할 수 있습니다.", "Use the Windows account’s privileges, even outside the workspace. An administrator account can control the whole PC."), nil)
		item("transfer", t("파일 전송", "Transfer files"), t("프로젝트를 보내고 결과를 받습니다.", "Send project files and retrieve results."), nil)
		item("window", t("화면 캡처", "Capture windows"), t("지정한 앱의 창을 캡처합니다.", "Inspect the requested app window."), nil)
	})
}

// caution tells which stored PC the user is about to give up. Every Host has
// the same name at first, so the choices and the ID have to tell them apart.
func (a *app) caution(q devices.Request) string {
	t := a.t
	old := q.Replaces
	if old == nil {
		if q.Leftover {
			return t("이 앱은 이 PC의 예전 키를 쓸 수 없습니다. PC의 Mac 목록에 이 Mac이 이미 있으면 취소하고, 거기서 지운 뒤 다시 연결하세요.", "This app can’t use its earlier key for this PC. If the PC already lists this Mac, cancel, remove it there and pair again.")
		}
		return ""
	}
	var moves []string
	if old.Default {
		moves = append(moves, t("기본 PC", "default PC"))
	}
	for i, root := range old.Projects {
		if i == 3 {
			moves = append(moves, fmt.Sprintf(t("외 %d개", "%d more"), len(old.Projects)-i))
			break
		}
		moves = append(moves, filepath.Base(root))
	}
	note := fmt.Sprintf(t("이 PC가 저장된 ‘%s’(%s)의 자리를 이어받습니다.", "This PC takes the place of “%s” (%s)."), old.Alias, old.ID)
	if len(moves) > 0 {
		note += fmt.Sprintf(t(" 옮겨지는 연결: %s.", " Moves along: %s."), strings.Join(moves, ", "))
	}
	if q.Leftover {
		return note + t(" 서로 다른 PC라면 취소하세요. 이 앱은 그 PC의 키를 쓸 수 없어 찾거나 권한을 지울 수 없습니다.", " If they are different PCs, cancel. This app can’t use its key for that PC, so it can’t find it or remove its access.")
	}
	return note + t(" 서로 다른 PC라면 취소하고, 저장된 PC를 켠 뒤 다시 연결하세요.", " If they are different PCs, cancel, turn the stored one on and pair again.")
}
