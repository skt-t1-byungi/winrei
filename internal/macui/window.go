package macui

import (
	"cmp"
	"context"
	"fmt"
	"reflect"
	"slices"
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
	if a.more {
		plate(a.t("PC 연결", "Connect a PC"), title, sub, "", "")
		return
	}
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
	if step == 3 {
		end = pc.Alias
	} else if step == 2 {
		end = a.goal.Peek().name
	}
	ui.Row().Style(design.Row, s.Align(s.Start)).Children(func() {
		ui.Column().Style(s.Align(s.Center), s.Gap(5), s.NoShrink(true)).Children(func() { design.Icon("mac", 18); mutedText(a.t("이 Mac", "This Mac")) })
		ui.Box().Style(design.Grow, s.Height(20)).Draw(func(p *ui.Painter, r ui.Rect) {
			if step == 3 && pc.State == "ready" {
				p.Fill(ui.Rect{X: r.X, Y: r.Y + 9, W: r.W, H: 1}, design.Ink, 0)
				return
			}
			for x := r.X; x < r.X+r.W; x += 5 {
				p.Fill(ui.Rect{X: x, Y: r.Y + 9, W: 3, H: 1}, design.Faint, 0)
			}
		})
		ui.Column().Style(s.Align(s.Center), s.Gap(5), s.MaxWidth(104)).Children(func() {
			design.Icon("mark-color", 18)
			ui.Text(end).Style(design.Small, s.SingleLine(true), s.Ellipsis("…"))
		})
	})
}

// view is what a page shows. Nothing else may rebuild it, or a job that ends
// takes the focus away.
type view struct {
	page     page
	selected string
	data     snapshot
}

func (a *app) view() view {
	v := view{page: a.screen.Get()}
	d := a.data.Get()
	switch v.page {
	case conflict: // follows its own record
		return v
	case settings: // follows its PC in parts
		v.selected = a.selected.Get()
		return v
	case tools: // only whether there is a PC, or its state would undo the choices
		v.data.setup = d.setup
		v.data.pcs = make([]devices.Device, min(len(d.pcs), 1))
		return v
	case jobs:
		v.data.jobs = d.jobs
	default:
		v.selected = a.selected.Get()
	}
	v.data.pcs, v.data.defaultID = unchecked(d.pcs), d.defaultID // age binds to the time
	return v
}

func (a *app) window() {
	design.Theme(13)
	ui.Shortcut(ui.Cmd, ui.KeyQ, a.quit)
	ui.Shortcut(ui.Cmd, ui.KeyW, a.hide)
	ui.Shortcut(ui.Cmd, ui.KeyComma, func() { a.navigate(settings) })
	ui.Shortcut(0, ui.KeyEscape, a.leave)
	shown := ui.NewMemoFunc(a.view, func(x, y view) bool { return reflect.DeepEqual(x, y) })
	// The first connection goes through four steps. Later there are two places
	// with a switch between them, and only a review takes the whole window.
	frame := func() string {
		switch v := shown.Get(); {
		case v.page == conflict:
			return "review"
		case v.page == ready, (v.page == pick || v.page == code) && !a.more, v.page == tools && len(v.data.pcs) == 0 && a.canPair():
			return "steps"
		}
		return "places"
	}
	ui.DynamicOn(frame, func(frame string) {
		if frame == "review" {
			a.reviewWindow()
			return
		}
		ui.Row().Style(s.Size(s.Fill, s.Fill)).Children(func() {
			ui.Column().Style(s.Width(202), s.Height(s.Fill), s.Padding(0, 16, 24), s.Background(design.Rail), s.BorderWidth(0, 1, 0, 0), s.BorderColor(design.Line)).Children(func() {
				ui.Row().DragWindow().Style(design.Row, s.Padding(57, 6, 36)).Children(brand)
				if frame == "steps" {
					ui.Dynamic(func() {
						v := shown.Get()
						a.progress(map[page]int{pick: 1, code: 2, ready: 3}[v.page], v.data.find(v.selected))
					})
					return
				}
				a.places()
				ui.DynamicOn(func() bool { return shown.Get().page == jobs }, func(history bool) {
					if history {
						ui.Dynamic(func() { a.historyRail(shown.Get().data) })
						return
					}
					a.deviceRail()
				})
			})
			ui.Column().Style(design.Grow, s.Height(s.Fill), s.PaddingBottom(24)).Children(func() {
				ui.Box().DragWindow().Style(s.Width(s.Fill), s.Height(32))
				ui.Dynamic(func() { a.page(shown.Get()) })
			})
		})
	})
}

func (a *app) page(v view) {
	pc, d := v.data.find(v.selected), v.data
	footer := func() { a.footer(v.page, pc, d) }
	// The bar shows that a page goes on below its edge.
	ui.ScrollView().KeepScrollbars(true).Style(scroll).Children(func() {
		switch v.page {
		case tools:
			footer = a.setup(d)
		case pick:
			a.pick()
		case code:
			a.code()
		case ready:
			a.ready(pc, d)
		case settings:
			footer = a.settings(v.selected)
		case jobs:
			ui.Dynamic(func() { a.receipt(d, a.job.Get()) })
		}
	})
	inset(func() {
		a.notice()
		footer()
	})
}

func (a *app) notice() {
	line := func(icon func(), text string) {
		ui.Row().Role(ui.RoleStatus).Style(design.Row, s.Padding(9, 10), s.Background(design.Panel), s.MarginTop(6)).Children(func() {
			icon()
			ui.Text(text).Style(s.FontSize(12), design.Grow)
		})
	}
	ui.Dynamic(func() {
		if doing := a.doing.Get(); doing != "" {
			line(func() { badge("running", "") }, doing)
			return
		}
		note := a.note.Get()
		if a.screen.Peek() == settings && a.data.Get().find(a.selected.Get()).State == "unknown" {
			return // the page itself says it
		}
		if note != "" {
			line(func() { design.Icon("shield", 16) }, note)
		}
	})
}

func (a *app) footer(p page, pc devices.Device, d snapshot) {
	t := a.t
	ui.Row().Style(design.Row, s.PaddingTop(16), s.Justify(s.End)).Children(func() {
		switch p {
		case pick:
			back := t("이전", "Back")
			if a.more {
				back = t("취소", "Cancel")
			}
			button(back, false, a.leave)
			button(t("계속", "Continue"), true, a.enter).Disabled(func() bool { return a.working() || a.chosen().Address == "" })
		case code:
			button(t("취소", "Cancel"), false, a.leave)
			button(t("연결", "Connect"), true, a.pair).Disabled(func() bool { return a.working() || len(a.pin.Get()) != 6 })
		case ready:
			if pc.State != "ready" {
				button(t("닫기", "Close"), false, a.hide).Disabled(a.working)
				button(t("다시 확인", "Check again"), true, func() { a.check(pc.ID) }).Disabled(a.working)
				return
			}
			if cmp.Or(pc.RDP, "unknown") == "unknown" { // the page asks for it
				button(t("다시 확인", "Check again"), false, func() { a.check(pc.ID) }).Disabled(a.working)
			}
			button(t("완료", "Done"), true, a.hide).Disabled(a.working)
		case settings:
			if pc.State == "ready" {
				button(t("다시 확인", "Check again"), false, func() { a.check(pc.ID) }).Disabled(a.working)
			}
			ui.Text(func() string {
				age := a.age(a.data.Get().find(pc.ID))
				if pc.ID == "" || age == "" {
					return ""
				}
				return fmt.Sprintf(t("%s에 확인한 상태입니다.", "Checked %s."), age)
			}).Style(design.Small, design.Grow)
			button(t("닫기", "Close"), false, a.hide)
		case jobs:
			button(t("닫기", "Close"), false, a.hide)
			ui.Dynamic(func() {
				if entry := d.record(a.job.Get()); entry.State == "conflict" {
					button(t("충돌 정리", "Resolve"), true, func() { a.job.Set(entry.RequestID); a.navigate(conflict) }).Disabled(a.working)
				}
			})
		}
	})
}

func (a *app) setup(data snapshot) func() {
	t, d := a.t, data.setup
	later := len(data.pcs) > 0 || !a.canPair() // not a step on the way to the first PC
	sub := t("이 Mac에 설치할 항목을 선택하세요.", "Choose what to install on this Mac.")
	if d.CLIState == setup.Installed && d.CodexState == setup.Installed && d.ClaudeState == setup.Installed {
		sub = t("설치를 마쳤습니다.", "Everything is installed.")
	}
	title := t("터미널과 에이전트", "Terminal and agents")
	if later {
		plate(t("도구 설치", "Install tools"), title, sub, "", "")
	} else {
		plate(a.steps()[0], title, sub, "01 / 04", "")
	}
	var cli, codex, claude *ui.Signal[bool]
	var hasOptions bool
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
			description = t("직접 고쳤거나 WinRei가 설치하지 않은 스킬이라 그대로 두었습니다. 새 버전을 쓰려면 옮기거나 지운 뒤 설치하세요.", "This skill was edited or isn’t WinRei’s, so it was left alone. To use the new version, move or delete it, then install.")
			if ic == "terminal" {
				description = t("바뀐 파일이거나 다른 winrei 명령어가 있어 그대로 두었습니다.", "The file was changed or there is another winrei command, so it was left alone.")
			}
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
				hasOptions = true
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
		} else if !later {
			mutedText(t("PC를 연결하면 에이전트에 Windows 빌드와 테스트를 맡길 수 있습니다.", "Once a PC is connected, ask your agent to build and test on Windows."))
		}
		if !a.canPair() {
			ui.Row().Style(design.Row, s.Background(design.Panel), s.Padding(14)).Children(func() {
				design.Icon("display", 16)
				ui.Text(t("이 버전에서는 새 PC를 연결할 수 없습니다. 이 Mac에 도구를 설치해 둘 수 있습니다.", "This version can’t connect a new PC. You can still install the tools on this Mac.")).Style(design.Grow, design.Small)
			})
		}
	})
	return func() {
		ui.Row().Style(design.Row, s.Justify(s.End), s.PaddingTop(20)).Children(func() {
			ui.Dynamic(func() {
				selected := cli.Get() || codex.Get() || claude.Get()
				if later {
					button(t("닫기", "Close"), !selected, func() {
						if len(data.pcs) == 0 {
							a.hide()
							return
						}
						a.navigate(settings)
					}).Disabled(a.working)
				} else if !hasOptions {
					button(t("나중에", "Later"), false, a.hide).Disabled(a.working)
					button(t("계속", "Continue"), true, func() { a.navigate(pick) }).Disabled(a.working)
				} else {
					next := t("계속", "Continue")
					if selected {
						next = t("건너뛰기", "Skip")
					}
					button(next, !selected, func() { a.navigate(pick) }).Style(s.Width(104)).Disabled(a.working)
				}
				if !hasOptions {
					return
				}
				// Reserve the same two slots for every selection, including
				// the longer Japanese install label.
				installWidth := float32(136)
				if a.lang == "ja" {
					installWidth = 210
				}
				label := t("선택 항목 설치", "Install selected")
				if cli.Get() && d.CLIState != setup.Missing || codex.Get() && d.CodexState != setup.Missing || claude.Get() && d.ClaudeState != setup.Missing {
					label = t("선택 항목 적용", "Apply changes")
				}
				button(label, selected, func() {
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
				}).Style(s.Width(installWidth)).Disabled(func() bool { return !selected || a.working() })
			})
		})
	}
}

func (a *app) pick() {
	t := a.t
	a.step(1, t("연결할 PC 선택", "Choose a PC"), t("PC의 WinRei Host에서 ‘Mac 연결’을 누르세요.", "In WinRei Host on the PC, choose Connect a Mac."))
	inset(func() {
		section(1, t("주변 PC", "Nearby PCs"))
		ui.Dynamic(func() {
			list := a.nearby.Get()
			ui.Column().Role(ui.RoleRadioGroup).Label(t("주변 PC", "Nearby PCs")).FocusGroup(ui.Vertical).Style(s.Width(s.Fill)).Children(func() {
				for _, c := range list {
					address := ""
					if slices.ContainsFunc(list, func(other devices.Candidate) bool { return other != c && other.Name == c.Name }) {
						address = c.Address // nothing else tells them apart
					}
					on := func() bool { return a.picked.Get() == c }
					ui.ButtonBase().Role(ui.RoleRadio).Checked(on).Label(strings.TrimSpace(c.Name+" "+address)).Style(selectable, s.MinHeight(44), s.When(on, chosen)).
						OnClick(func() { a.address.Set(""); a.picked.Set(c) }).Children(func() { detail("display", c.Name, address) })
				}
			})
			if len(list) > 0 || a.working() {
				return
			}
			if a.blocked.Get() {
				item("lock", t("이 Mac에서 주변 PC를 찾을 권한이 없습니다.", "WinRei may not look for PCs on this network."), t("설정에서 WinRei의 로컬 네트워크 접근을 켠 뒤 다시 찾으세요.", "Allow Local Network access for WinRei in Settings, then search again."), nil)
			} else {
				item("display", t("주변에서 찾은 PC가 없습니다.", "No PCs found nearby."), t("일시 중지된 PC는 보이지 않습니다. PC에서 ‘접근 재개’나 ‘Mac 연결’을 누른 뒤 다시 찾으세요.", "A paused PC doesn’t appear. Choose Resume access or Connect a Mac there, then search again."), nil)
			}
		})
		ui.Row().Style(design.Row, s.MarginTop(10)).Children(func() {
			button(t("다시 찾기", "Search again"), false, a.search).Disabled(a.working)
			ui.Dynamic(func() {
				if len(a.nearby.Get()) == 0 && !a.working() {
					button(t("로컬 네트워크 설정 열기", "Local Network settings"), a.blocked.Get(), func() {
						ui.Current().OpenURL("x-apple.systempreferences:com.apple.preference.security?Privacy_LocalNetwork")
					})
				}
			})
		})
		section(2, t("목록에 없으면", "Not in the list?"))
		ui.Row().Style(design.Row, s.PaddingY(12)).Children(func() {
			ui.TextInput(a.address).MaxLength(254).Placeholder(t("PC 화면에 나온 주소", "Address shown on the PC")).
				OnChange(func() { a.picked.Set(devices.Candidate{}) }).OnSubmit(a.enter).
				Label(t("PC 주소", "PC address")).Style(design.Grow, s.Height(32))
		})
	})
}

func (a *app) code() {
	t, to := a.t, a.goal.Peek()
	a.step(2, t("연결 코드 입력", "Enter the connection code"), fmt.Sprintf(t("‘%s’ 화면에 보이는 숫자 여섯 자리를 입력하세요.", "Type the six digits shown on “%s”."), to.name))
	inset(func() {
		ui.Row().Style(design.Row, s.Padding(20, 5, 14), s.When(small, s.Padding(10, 5, 8))).Children(func() {
			input := ui.OneTimeCodeInput(a.pin).Groups(3, 3).OnSubmit(a.pair).Label(t("연결 코드", "Connection code")).Style(s.Font(design.Face), s.FontSize(24), s.Radius(3), s.Gap(6), s.When(small, s.FontSize(20))).Disabled(a.working).AutoFocus()
			ui.Watch(a.busy.Get, func(now, _ string) {
				if now == "" {
					input.Focus() // for the next try
				}
			})
		})
		mutedText(fmt.Sprintf(t("PC에 표시되는 이 Mac의 이름: %s", "Name of this Mac on the PC: %s"), a.macName.Peek()))
		if note := a.caution(to.former); note != "" {
			ui.Row().Style(design.Row, s.Background(design.Panel), s.Padding(10, 12), s.MarginTop(12), s.When(small, s.Padding(7, 12), s.MarginTop(8))).Children(func() {
				design.Icon("refresh", 16)
				ui.Text(note).Style(design.Grow, s.FontSize(12))
			})
		}
		ui.Text(t("연결하면 이 Mac이 할 수 있는 일", "What this Mac can do then")).Style(s.FontWeight(s.Semibold), s.MarginTop(22), s.MarginBottom(4), s.When(small, s.MarginTop(12), s.MarginBottom(0)))
		right := func(icon, name, scope string) {
			ui.Row().Style(design.Row, design.Bottom, s.MinHeight(34), s.When(small, s.MinHeight(27))).Children(func() {
				design.Icon(icon, 16)
				ui.Text(name).Style(s.SingleLine(true), s.NoShrink(true))
				ui.Text(scope).Style(design.Small, design.Grow, s.TextAlign(s.End))
			})
		}
		right("terminal", t("명령 실행", "Commands"), t("Windows 계정 권한으로, 프로젝트 폴더 밖에서도", "As the Windows account, also outside the project folder"))
		right("transfer", t("파일 전송", "Files"), t("프로젝트와 결과 파일", "The project and its results"))
		right("window", t("창 캡처와 조작", "Capture and control"), t("이 Mac이 실행한 앱의 창만", "Only windows of apps that this Mac started"))
		ui.Text(t("관리자 계정이면 PC 전체를 제어할 수 있습니다.", "With an administrator account, that is the whole PC.")).Style(s.FontSize(12), s.MarginTop(10), s.When(small, s.MarginTop(7)))
	})
}

// caution tells which stored PC the user may be about to give up, while
// Cancel still helps.
func (a *app) caution(old *devices.Former) string {
	if old == nil {
		return ""
	}
	t := a.t
	note := fmt.Sprintf(t("저장된 ‘%s’ PC를 다시 연결합니다.", "This connects the stored PC “%s” again."), old.Alias)
	if moves := a.moves(old); moves != "" {
		note += fmt.Sprintf(t(" %s도 옮겨집니다.", " It takes over %s."), moves)
	}
	if old.NoKey {
		return note + t(" 같은 PC인지 확인할 수 없으니, 그 PC가 맞을 때만 계속하세요.", " This Mac can’t tell whether it is the same PC. Continue only if it is.")
	}
	return note + t(" 다른 PC라면 취소하세요.", " Cancel if it is a different PC.")
}
