package macui

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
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
		return t("다른 PC가 응답함", "Different PC")
	case "denied":
		return t("연결 해제됨", "Disconnected")
	case "disabled":
		return t("꺼짐", "Off")
	case "unsupported":
		return t("지원 안 됨", "Not supported")
	case "unavailable":
		return t("사용 불가", "Unavailable")
	case "disconnected":
		return t("연결 끊김", "Disconnected")
	}
	return t("미확인", "Not checked")
}

// held tells the states that have their own explanation on the PC's page.
func held(state string) bool {
	return slices.Contains([]string{"paused", "offline", "identity-changed", "denied"}, state)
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

// name is what this Mac calls a PC. An ID would tell nobody which one it was.
func (a *app) name(d snapshot, id string) string {
	return cmp.Or(d.find(id).Alias, a.t("연결 해제한 PC", "Disconnected PC"))
}

// elsewhere leaves the page for another one. A search may go on in vain, but
// nothing else can be left while it runs.
func (a *app) elsewhere(p page) {
	if a.screen.Peek() == pick {
		a.cancelWork()
	}
	a.navigate(p)
}

func (a *app) locked() bool { return a.working() && a.screen.Get() != pick }

// places stays at the top of the rail, so that both parts of the window are
// one click away and the window always tells where it is.
func (a *app) places() {
	t := a.t
	ui.Row().Role(ui.RoleTabList).Label("WinRei").FocusGroup(ui.Horizontal).Style(s.Width(s.Fill), s.Height(32), s.Padding(2), s.Gap(2), s.MarginBottom(14), s.Background(selected), s.Radius(5), s.NoShrink(true)).Children(func() {
		for _, p := range []page{settings, jobs} {
			label := t("기기", "Devices")
			if p == jobs {
				label = t("작업 기록", "Activity")
			}
			on := func() bool { return (a.screen.Get() == jobs) == (p == jobs) }
			ui.ButtonBase().Role(ui.RoleTab).AccessSelected(on).Label(label).Disabled(a.locked).OnClick(func() { a.elsewhere(p) }).
				Style(design.Grow, s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Radius(4), s.BorderWidth(1), s.BorderColor(selected), s.When(on, s.Background(design.Paper)), s.Focused(s.BorderColor(design.Ink))).
				Children(func() {
					ui.Text(label).Style(s.FontSize(12), s.TextColor(design.Muted), s.When(on, s.TextColor(design.Ink), s.FontWeight(s.Semibold)))
				})
		}
	})
}

func (a *app) deviceRail() {
	t := a.t
	list := a.known()
	ui.ScrollView().FocusGroup(ui.Vertical).Style(listScroll).Children(func() {
		ui.Dynamic(func() {
			d := list.Get()
			for _, pc := range d.pcs {
				sub := ""
				if len(d.pcs) > 1 && pc.ID == d.defaultID {
					sub = t("기본 PC", "Default PC")
				}
				if pc.State != "ready" {
					sub = a.state(pc.State)
				}
				on := func() bool { return a.selected.Get() == pc.ID && a.screen.Get() == settings }
				ui.ButtonBase().Label(pc.Alias+" · "+a.state(pc.State)).Description(sub).AccessSelected(on).Style(selectable, s.When(on, chosen)).Disabled(a.locked).
					OnClick(func() { a.selected.Set(pc.ID); a.elsewhere(settings) }).Children(func() {
					ui.Row().Style(s.Width(14), s.Justify(s.Center)).Children(func() { badge(pc.State, "") })
					ui.Column().Style(design.Grow, s.Gap(5)).Children(func() {
						ui.Text(pc.Alias).Style(s.FontSize(13), s.SingleLine(true), s.Ellipsis("…"))
						if sub != "" {
							mutedText(sub)
						}
					})
				})
			}
		})
	})
	design.Hairline()
	entry := func(icon, label string, p page, here func() bool) {
		link(icon, label, "", func() { a.elsewhere(p) }).AccessSelected(here).Style(s.When(here, chosen)).Disabled(a.locked)
	}
	if a.canPair() {
		entry("plus", t("PC 연결", "Connect a PC"), pick, func() bool { p := a.screen.Get(); return p == pick || p == code })
	}
	entry("terminal", t("도구 설치", "Install tools"), tools, func() bool { return a.screen.Get() == tools })
}

// known follows the PCs and the default one, and nothing else.
func (a *app) known() *ui.Memo[snapshot] {
	return ui.NewMemoFunc(func() snapshot {
		d := a.data.Get()
		return snapshot{pcs: unchecked(d.pcs), defaultID: d.defaultID}
	}, func(x, y snapshot) bool { return reflect.DeepEqual(x, y) })
}

// unchecked leaves out when the PCs were checked, which changes all the time.
func unchecked(pcs []devices.Device) []devices.Device {
	pcs = slices.Clone(pcs)
	for i := range pcs {
		pcs[i].Checked = time.Time{}
	}
	return pcs
}

func (a *app) checks(pc devices.Device, development bool) {
	t := a.t
	type cell struct{ icon, title, state, help string }
	capture := cell{"window", t("화면 캡처", "Capture"), pc.Desktop, ""}
	if pc.Desktop == "locked" && !development {
		capture.help = t("PC 잠금을 풀면 됩니다.", "Unlock the PC.")
	}
	cells := []cell{{"terminal", t("명령과 파일 전송", "Commands and files"), pc.State, ""}, capture}
	if development {
		cells = []cell{{"terminal", t("명령 실행", "Commands"), pc.State, ""}, {"transfer", t("파일 전송", "Files"), pc.State, ""}, capture}
	}
	ui.Row().Style(s.Width(s.Fill), s.BorderWidth(1, 0), s.BorderColor(design.Line), s.Align(s.Stretch)).Children(func() {
		for i, c := range cells {
			b := ui.Column().Style(design.Grow, s.Gap(7), s.Padding(14, 12))
			if i > 0 {
				b.Style(s.BorderWidth(0, 0, 0, 1), s.BorderColor(design.Line))
			}
			if c.state == "locked" || c.state == "paused" {
				b.Draw(design.Stripes(design.Line, 8))
			}
			b.Children(func() {
				ui.Row().Style(design.Row, s.Gap(6)).Children(func() { design.Icon(c.icon, 14); mutedText(c.title) })
				ui.Row().Style(design.Row).Children(func() {
					badge(c.state, a.state(c.state))
					if c.help != "" {
						ui.Text(c.help).Style(design.Small, design.Grow, s.TextAlign(s.End))
					}
				})
			})
		}
	})
}

// trouble replaces the checks while the PC can't be used: what is wrong, and
// the one step that helps.
func (a *app) trouble(pc devices.Device) {
	t := a.t
	title, help := t("연결을 확인하지 못했습니다", "Couldn’t check the connection"), t("다시 확인해 보세요.", "Try again.")
	again := false
	switch pc.State {
	case "paused":
		title, help = t("PC가 일시 중지돼 있습니다", "The PC is paused"), t("PC의 WinRei Host에서 ‘접근 재개’를 누르세요.", "Choose Resume access in WinRei Host on the PC.")
	case "offline":
		title, help = t("PC가 응답하지 않습니다", "The PC isn’t responding"), t("PC의 전원과 네트워크를 확인하세요.", "Check the PC’s power and network.")
	case "identity-changed":
		again = true
		title, help = t("다른 PC가 응답했습니다", "A different PC responded"), t("PC를 다시 설치했다면 새 코드로 연결하세요. 프로젝트 설정은 그대로 이어집니다.", "If you reinstalled the PC, connect it with a new code. Its projects stay set up.")
	case "denied":
		again = true
		title, help = t("PC에서 이 Mac의 연결을 해제했습니다", "The PC disconnected this Mac"), t("계속 쓰려면 새 코드로 연결하세요. 프로젝트 설정은 그대로 이어집니다.", "To keep using it, connect with a new code. Its projects stay set up.")
	}
	again = again && a.canPair()
	ui.Row().Style(design.Row, s.Background(design.Panel), s.Padding(14), s.Gap(14)).Children(func() {
		badge(pc.State, "")
		ui.Column().Role(ui.RoleStatus).Style(design.Grow, s.Gap(5)).Children(func() {
			ui.Text(title).Style(s.FontWeight(s.Semibold))
			ui.Text(func() string {
				if pc.State == "unknown" {
					return cmp.Or(a.note.Get(), help) // the reason belongs here, not at the bottom
				}
				return help
			}).Style(design.Small)
		})
		if again {
			button(t("다시 연결…", "Reconnect…"), true, func() { a.address.Set(pc.Address); a.navigate(pick) }).Disabled(a.working)
		} else {
			button(t("다시 확인", "Check again"), true, func() { a.check(pc.ID) }).Disabled(a.working)
		}
	})
}

// The first PC becomes the default by itself and stays it. So the question
// only comes up on another PC.
func (a *app) whereCommandsRun(pc devices.Device, d snapshot) {
	t := a.t
	if len(d.pcs) < 2 || pc.ID == d.defaultID {
		return
	}
	now := t("아직 기본 PC가 없습니다.", "There is no default PC yet.")
	if to := d.target(); to.ID != "" {
		now = fmt.Sprintf(t("지금은 ‘%s’에서 실행합니다.", "They run on “%s” now."), to.Alias)
	}
	item("display", t("명령을 실행할 기본 PC", "Default PC for commands"), now, func() {
		button(t("이 PC로 변경", "Use this PC"), false, func() { a.makeDefault(pc.ID, nil) }).Disabled(a.working)
	})
}

// attempt changes with the account, so advice never reaches another one.
func attempt(pc devices.Device) string {
	return strings.Join([]string{pc.ID, pc.Enrollment, pc.Account.Name}, "\n")
}

// setPassword opens the place where the password is made or changed. WinRei
// never sees it. A Microsoft account keeps it on the web, a local one on the PC.
func (a *app) setPassword(pc devices.Device) {
	t := a.t
	if pc.Account.Microsoft {
		a.openURL("https://account.live.com/password/Change")
		// The PC goes on accepting the old password, and doesn't know one that
		// was never used there, until somebody signs in at the PC with it.
		a.next.Set(t("Windows PC에서 비밀번호로 한 번 로그인하세요.", "Then sign in once on the Windows PC with it."))
		return
	}
	a.next.Set("")
	a.run(t("Windows PC에서 설정 여는 중…", "Opening Settings on the Windows PC…"), func(ctx context.Context) (func(), error) {
		next := t("Windows PC 화면에 설정을 열었습니다.", "Settings is open on the Windows PC.")
		switch err := a.signInOptions(ctx, pc); {
		case errors.Is(err, devices.ErrScreen):
			next = t("Windows PC 잠금을 푼 뒤 다시 누르세요.", "Unlock the Windows PC and try again.")
		case err != nil:
			return nil, err
		}
		return func() { a.next.Set(next) }, nil
	})
}

// openWindowsApp is the whole of Windows App on this Mac. The login belongs to
// it, so it is a line of the same row. People know their PIN, and that does not
// work there. The way to the password shows only once somebody has tried.
func (a *app) openWindowsApp(pc devices.Device) {
	t := a.t
	tried := func() bool { return a.tried.Get() == attempt(pc) }
	how := t("의 Windows 비밀번호로 로그인 (PIN 아님)", ": Windows password, not the PIN")
	if pc.Account.Microsoft {
		how = t("의 Microsoft 비밀번호로 로그인 (PIN 아님)", ": Microsoft password, not the PIN")
	}
	ui.Row().Style(design.Row, design.Bottom, s.PaddingY(12), s.MinHeight(48)).Children(func() {
		design.Icon("window", 16)
		ui.Column().Role(ui.RoleStatus).Style(design.Grow, s.Gap(5)).Children(func() {
			ui.Text("Windows App").Style(s.FontSize(13))
			mutedText(t("닫으면 Windows PC가 잠깁니다.", "Closing it locks the Windows PC."))
			ui.Dynamic(func() {
				if next := a.next.Get(); tried() && next != "" {
					ui.Text(next).Style(design.Small, s.SingleLine(true), s.Ellipsis("…"))
					return
				}
				// A long name gives way, never which password it is.
				ui.Row().Style(s.Width(s.Fill)).Children(func() {
					ui.Text(pc.Account.Name).Style(design.Small, s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1))
					ui.Text(how).Style(design.Small, s.SingleLine(true), s.NoShrink(true))
				})
			})
		})
		ui.Show(tried, func() {
			button(t("비밀번호 설정…", "Set password…"), false, func() { a.setPassword(pc) }).Style(fade()).Disabled(a.working)
		})
		button(t("열기", "Open"), false, func() { a.handOff(pc, nil) }).Label("Windows App · " + t("열기", "Open")).Disabled(a.working)
	})
}

func (a *app) windowsApp(pc devices.Device) {
	t := a.t
	if pc.RDP == "ready" && pc.Account.Name != "" {
		a.openWindowsApp(pc)
		return
	}
	help, label := t("‘다시 확인’을 누르면 확인합니다.", "Choose Check again to find out."), a.state(pc.RDP)
	switch pc.RDP {
	case "ready":
		help = t("닫으면 PC가 잠겨, 화면 캡처 전에 잠금을 풀어야 합니다.", "Closing it leaves the PC locked. Unlock the PC before a capture.")
	case "disabled":
		help = t("PC의 설정 > 시스템 > 원격 데스크톱에서 켜세요.", "On the PC, turn it on in Settings > System > Remote Desktop.")
	case "unsupported":
		help = t("Windows Home에서는 쓸 수 없습니다.", "Windows Home doesn’t support it.")
	case "unavailable":
		help = t("켜져 있지만 응답이 없습니다. PC의 방화벽과 네트워크를 확인하세요.", "It’s on but doesn’t answer. Check the PC’s firewall and network.")
		label = t("응답 없음", "No answer")
	}
	item("window", "Windows App", help, func() {
		if pc.RDP == "ready" {
			button(t("열기", "Open"), false, func() { a.handOff(pc, nil) }).Label("Windows App · " + t("열기", "Open")).Disabled(a.working)
			return
		}
		badge(pc.RDP, label)
	})
}

func (a *app) ready(pc devices.Device, d snapshot) {
	t := a.t
	title := t("개발 준비 완료", "Ready to develop")
	if pc.State != "ready" {
		title = t("아직 준비되지 않음", "Not ready yet")
	}
	a.step(3, title, pc.Alias)
	inset(func() {
		ui.Box().Style(s.Height(20))
		a.checks(pc, true)
		if pc.State != "ready" {
			return
		}
		if pc.Desktop == "locked" {
			ui.Text(t("PC가 잠겨 있어도 명령 실행과 파일 전송은 됩니다. 화면 캡처는 잠금을 푼 뒤에 할 수 있습니다.", "Commands and file transfers work while the PC is locked. Unlock it to capture a window.")).Style(design.Small, s.MarginTop(10))
		}
		ui.Box().Style(s.Height(20))
		a.whereCommandsRun(pc, d)
		a.windowsApp(pc)
	})
}

// settings follows the PC, except that its title waits while a name is typed
// there. It returns the footer.
func (a *app) settings(id string) func() {
	t, known := a.t, a.known()
	type title struct {
		pc     devices.Device
		label  string
		typing bool
	}
	current := ui.NewMemoFunc(func() title {
		d := known.Get()
		v := title{d.find(id), t("연결한 PC", "Connected PC"), a.naming.Get() == id}
		if len(d.pcs) > 1 && d.defaultID == id {
			v.label = t("기본 PC", "Default PC")
		}
		return v
	}, func(shown, now title) bool { return now.typing && now.pc.ID != "" || shown == now })
	ui.DynamicOn(current.Get, func(v title) {
		if v.pc.ID == "" {
			plate(t("기기", "Devices"), t("PC 선택", "Choose a PC"), t("왼쪽 목록에서 PC를 선택하세요.", "Select a PC in the list on the left."), "", "")
			return
		}
		a.identity(v.pc, v.label)
	})
	ui.Show(func() bool { return known.Get().find(id).ID != "" }, func() {
		inset(func() {
			ui.Box().Style(s.Height(16))
			ui.Dynamic(func() {
				d := known.Get()
				pc := d.find(id)
				if pc.State == "ready" {
					a.checks(pc, false)
				} else {
					a.trouble(pc)
				}
				ui.Box().Style(s.Height(6))
				if pc.State != "denied" && pc.State != "identity-changed" { // those have to be connected again first
					a.whereCommandsRun(pc, d)
				}
				if pc.State == "ready" {
					a.windowsApp(pc)
				}
			})
			a.disconnect(id) // a question here stays while the PC changes
		})
	})
	return func() {
		ui.Dynamic(func() { d := known.Get(); a.footer(settings, d.find(id), d) })
	}
}

// identity is the plate of a PC. The name is changed where it stands, and the
// one that the PC goes by stays visible under another one.
func (a *app) identity(pc devices.Device, label string) {
	t := a.t
	inset(func() {
		titlePanel(surface(pc.State), s.Of(s.Padding(16, 0, 24), s.Gap(6), s.When(small, s.Padding(12, 0, 14), s.Gap(4))), func() {
			ui.Row().Style(design.Row).Children(func() {
				ui.Text(label).Style(design.Small, design.Grow)
				ui.Text(strings.ToUpper(pc.Arch)).Style(design.Tag, s.Background(design.Paper), s.PaddingX(3))
			})
			ui.DynamicOn(func() bool { return a.naming.Get() == pc.ID }, func(editing bool) {
				if editing {
					a.nameField(pc)
					return
				}
				ui.Row().Style(design.Row, s.MinHeight(39)).Children(func() {
					if surface(pc.State) == "stop" {
						design.Icon("stop", 28)
					}
					ui.Text(pc.Alias).Role(ui.RoleHeading).Level(1).Style(design.Grow, design.Title)
					rename := button(t("이름 변경", "Rename"), false, func() { a.newName.Set(pc.Alias); a.naming.Set(pc.ID) }).Disabled(a.working)
					if a.renamed {
						rename.AutoFocus() // where the keyboard was before
						ui.Current().After(0, func() { a.renamed = false })
					}
				})
				sub := pc.OS + " · " + pc.Address
				if pc.PCName != "" && pc.PCName != pc.Alias {
					sub = fmt.Sprintf(t("PC에서 쓰는 이름 %s · ", "Named %s on the PC · "), pc.PCName) + sub
				}
				mutedText(sub)
			})
		})
	})
	design.Hairline()
}

func (a *app) nameField(pc devices.Device) {
	t := a.t
	done := func() { a.renamed = true; a.naming.Set("") }
	save := func() { a.rename(pc, a.newName.Peek(), done) }
	ui.Row().OnShortcut(0, ui.KeyEscape, done).Style(design.Row, s.MinHeight(39)).Children(func() {
		ui.TextInput(a.newName).MaxLength(64).Placeholder(pc.PCName).OnSubmit(save).SetTextSelection(0, 64).
			Label(t("PC 이름", "PC name")).Style(design.Grow, s.Height(34), s.FontSize(15), s.Background(design.Paper)).AutoFocus()
		button(t("취소", "Cancel"), false, done).Disabled(a.working)
		button(t("저장", "Save"), true, save).Disabled(a.working)
	})
	mutedText(t("이 Mac에서 보이는 이름만 바뀝니다. 비우면 PC의 이름을 씁니다.", "Changes the name on this Mac only. Leave it empty to use the PC’s own."))
}

// disconnect asks in its own row, which keeps its height. The button that
// was clicked becomes Cancel, so a double click can't disconnect.
func (a *app) disconnect(id string) {
	t := a.t
	asking := ui.NewSignal(false)
	text := func(title string, weight s.Weight, sub string) {
		ui.Column().Style(s.Width(s.Fill), s.Gap(5), fade()).Children(func() {
			ui.Text(title).Style(s.FontSize(13), s.FontWeight(weight))
			if sub != "" {
				mutedText(sub)
			}
		})
	}
	own := a.macName.Peek()
	if own != "" {
		own = fmt.Sprintf(t("PC에 표시되는 이름: %s", "Shown on the PC as %s"), own)
	}
	ui.Row().OnShortcut(0, ui.KeyEscape, func() { asking.Set(false) }).Style(design.Row, design.Bottom, s.Height(64), s.NoShrink(true)).Children(func() {
		design.Icon("key", 16)
		ui.Column().Role(ui.RoleStatus).Style(design.Grow).Children(func() {
			ui.Show(asking, func() {
				text(t("이 PC와 연결을 해제할까요?", "Disconnect this Mac from the PC?"), s.Semibold, t("이 Mac에서 명령, 파일 전송, 화면 캡처를 할 수 없게 됩니다. 다시 쓰려면 새 코드가 필요합니다.", "No more commands, file transfers or captures. Returning needs a new code."))
			})
			ui.Show(func() bool { return !asking.Get() }, func() {
				text(t("이 Mac의 연결", "This Mac’s connection"), 400, own)
			})
		})
		ui.Show(asking, func() {
			button(t("연결 해제", "Disconnect"), true, func() { a.revoke(id) }).Style(fade()).Disabled(a.working)
		})
		name := func() string {
			if asking.Get() {
				return t("취소", "Cancel")
			}
			return t("연결 해제…", "Disconnect…")
		}
		ui.ButtonBase().Label(name).OnClick(func() { asking.Set(!asking.Peek()) }).Disabled(a.working).Style(secondary, s.Width(112), s.Justify(s.Center)).Children(func() { ui.Text(name).Style(s.FontSize(13)) })
	})
}

func (a *app) revoke(id string) {
	a.runFor(3*time.Second, a.t("연결 해제하는 중…", "Disconnecting…"), func(ctx context.Context) (func(), error) {
		err := a.store.Revoke(ctx, id)
		note := a.t("연결을 해제했습니다.", "Disconnected.")
		if errors.Is(err, devices.ErrPending) || errors.Is(err, devices.ErrLocalRemoval) {
			note, err = a.message(err), nil
		}
		if err != nil {
			return nil, err
		}
		return func() {
			a.selected.Set("")
			a.note.Set(note)
		}, nil
	}, nil)
}
