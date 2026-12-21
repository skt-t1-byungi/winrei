package hostui

import (
	"embed"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed assets/*
var assets embed.FS

func asset(name string) []byte {
	b, err := assets.ReadFile("assets/" + name)
	if err != nil {
		panic(err)
	}
	return b
}

const face = "WinRei Display"

var (
	ink       = s.Hex("#1B1F24")
	paper     = s.Hex("#FFFFFF")
	panel     = s.Hex("#F2F6F9")
	rule      = s.Hex("#E2E8ED")
	slate     = s.Hex("#586878")
	red       = s.Hex("#C8323C")
	row       = s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(8))
	grow      = s.Of(s.Width(0), s.Grow(1))
	bottom    = s.Of(s.BorderWidth(0, 0, 1, 0), s.BorderColor(rule))
	small     = s.Of(s.FontSize(12), s.TextColor(slate))
	secondary = s.Of(s.Height(34), s.MinWidth(88), s.PaddingX(16), s.Background(paper), s.BorderWidth(1), s.BorderColor(s.Hex("#CFD8E0")), s.Radius(3), s.Hover(s.Background(panel)), s.Pressed(s.Background(rule)), s.Focused(s.BorderColor(ink), s.BorderWidth(2)))
	icons     = map[string]*ui.SVG{}
	wordmark  *ui.Bitmap
)

func init() {
	files, _ := assets.ReadDir("assets")
	for _, f := range files {
		if name, ok := strings.CutSuffix(f.Name(), ".svg"); ok {
			icons[name] = ui.MustParseSVG(asset(f.Name()))
		}
	}
	var err error
	wordmark, err = ui.DecodeBitmap(asset("wordmark-inapp.png"))
	if err != nil {
		panic(err)
	}
}

func icon(id string) { ui.Image(icons[id]).Style(s.Size(16), s.NoShrink(true)) }

func (a *app) button(label string, primary bool, action func()) ui.Element {
	el := ui.ButtonBase().Label(label).OnClick(action).Disabled(a.busy).Style(secondary, s.Disabled(s.Opacity(.62)))
	fg := ink
	if primary {
		fg = paper
		el.Style(s.MinWidth(112), s.Background(ink), s.BorderWidth(0), s.Hover(s.Background(slate)), s.Pressed(s.Background(s.Hex("#384859"))), s.Focused(s.BorderWidth(2), s.BorderColor(slate))).DrawOver(func(p *ui.Painter, r ui.Rect) {
			var path ui.Path
			path.MoveTo(r.X+r.W-8, r.Y).LineTo(r.X+r.W, r.Y).LineTo(r.X+r.W, r.Y+8).Close()
			p.FillPath(&path, panel)
		})
	}
	return el.Children(func() { ui.Text(label).Style(s.TextColor(fg), s.SingleLine(true)) })
}

func (a *app) view() {
	ui.Shortcut(ui.Ctrl, ui.KeyQ, a.quit)
	t := ui.LightTheme().WithAccent(ink)
	t.Background = paper
	t.Text = ink
	ui.Current().SetTheme(t)
	ui.Current().Root().Style(s.Background(paper), s.FontSize(13), s.TextColor(ink))
	// Avoid flashing a busy indicator on the usual short read.
	slow := ui.NewSignal(false)
	ui.Watch(a.busy.Get, func(busy, _ bool) {
		if busy {
			ui.OnCleanup(ui.Current().After(300*time.Millisecond, func() { slow.Set(true) }))
		} else {
			slow.Set(false)
		}
	})
	guard := ui.NewSignal(false)
	ui.Row().DragWindow().Style(row, bottom, s.Height(42), s.PaddingX(20)).Children(func() {
		icon("mark-color")
		ui.Image(wordmark).Label("win:rei").Style(s.Size(58, 18))
		ui.Text("Windows "+strings.TrimPrefix(a.title, "WinRei ")).Style(small, s.MarginLeft(4))
		ui.Show(slow, func() {
			ui.Text(func() string { return a.data.Get().t("처리 중…", "Working…") }).Style(small)
		})
	})
	ui.Dynamic(func() {
		d := a.data.Get()
		ui.ScrollView().Style(s.Height(0), s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(20, 24, 16)).Children(func() {
				header(d)
				if d.failed {
					return
				}
				if d.Installed {
					a.macs(d)
				} else {
					changes(d)
				}
				checks(d)
			})
		})
		a.footer(d, guard)
	})
}

func header(d screen) {
	_, title, detail := d.status()
	color := ink
	if d.failed {
		color = red
	}
	ui.Row().Style(row, s.Gap(0)).Children(func() {
		ui.Box().Style(s.Size(28, 3), s.Background(color))
		ui.Box().Style(s.Size(6, 3), s.Background(red))
		ui.Box().Style(grow, s.Height(1), s.Background(color))
	})
	titlePanel := ui.Column().Style(s.Width(s.Fill), s.Padding(14, 0, 4), s.Gap(6))
	if d.Installed {
		titlePanel.Draw(cells(d.Paused))
	}
	titlePanel.Children(func() {
		ui.Row().Style(row).Children(func() {
			ui.Text(d.t("이 PC", "This PC")).Style(small, grow)
			ui.Text(strings.ToUpper(d.Arch)).Style(small, s.FontSize(11), s.LetterSpacing(1.5))
		})
		ui.Text(title).Style(s.Font(face), s.FontSize(32), s.FontWeight(s.Black), s.ScaleX(.84), s.Origin(0, .5), s.LetterSpacing(-.45))
		ui.Text(detail).Style(small)
	})
}

// Keep the cell field behind the right edge of the Host title, away from
// the descriptive text. Match the slate state of the paused tray glyph.
func cells(paused bool) func(*ui.Painter, ui.Rect) {
	tint := s.Hex("#91ABBF")
	if paused {
		tint = slate
	}
	return func(p *ui.Painter, r ui.Rect) {
		r.H = 72
		p.Clip(r, 0, func() {
			for i := range 14 {
				x := r.X + r.W - float32(i+1)*14
				var outline ui.Path
				for y := r.Y; y < r.Y+r.H; y += 24 {
					outline.MoveTo(x, y+4).LineTo(x+7, y).LineTo(x+14, y+4).LineTo(x+14, y+12).LineTo(x+7, y+16).LineTo(x, y+12)
					outline.MoveTo(x+7, y+16).LineTo(x+7, y+24)
				}
				p.StrokePath(&outline, .8, tint.Alpha(.22*float32(14-i)/14))
			}
		})
	}
}

func section(number, title string) {
	ui.Row().Style(row, bottom, s.MarginTop(20), s.PaddingBottom(10)).Children(func() {
		ui.Text(number).Style(s.Font(face), s.TextColor(slate))
		ui.Text(title).Style(s.FontWeight(s.Semibold))
	})
}

func item(iconID, label string, content func()) {
	ui.Row().Style(row, bottom, s.MinHeight(36), s.PaddingY(6)).Children(func() {
		icon(iconID)
		ui.Text(label).Style(grow)
		content()
	})
}

func checks(d screen) {
	t := d.t
	section("02", t("이 PC에서 확인한 항목", "Local checks"))
	found, missing := t("설치됨", "Found"), t("찾을 수 없음", "Not found")
	check := func(pic, label string, yes bool, on, off string) {
		item(pic, label, func() {
			point := ui.Box().Style(s.Size(7), s.BorderColor(slate), s.BorderWidth(1))
			if yes {
				point.Style(s.Background(ink))
				ui.Text(on)
			} else {
				ui.Text(off).Style(s.TextColor(slate))
			}
		})
	}
	check("terminal", "PowerShell", d.PowerShell, found, missing)
	check("folder", "Git", d.Git, found, missing)
	check("key", t("OpenSSH 서버", "OpenSSH server"), d.SSH, found, missing)
	check("transfer", t("SFTP 서버", "SFTP server"), d.SFTP, found, missing)
	check("window", t("데스크톱 세션", "Desktop session"), d.Desktop, t("사용 가능", "Available"), t("로그인 또는 잠금 해제 필요", "Sign in or unlock"))
	rdp := t("확인 안 됨", "Unverified")
	if d.RDPEnabled {
		rdp = t("켬 · 연결 미확인", "Enabled · unverified")
	}
	check("display", t("원격 데스크톱 (RDP 호스트)", "Remote Desktop (RDP host)"), d.RDP, t("확인됨", "Verified"), rdp)
}

func changes(d screen) {
	t := d.t
	section("01", t("설치 시 변경 사항", "Installation changes"))
	item("folder", t("호스트 앱", "Host app"), func() { ui.Text(t("현재 사용자만", "Current user only")) })
	item("power", t("로그인할 때", "At sign-in"), func() { ui.Text(t("트레이에서 자동 시작", "Start in the tray")) })
	ui.Text(t("SSH와 방화벽 설정은 유지됩니다. 이 버전에서는 Mac 연결을 지원하지 않습니다.", "SSH and firewall settings stay intact. Mac connections are unavailable in this preview.")).Style(small, s.MarginTop(14))
}

func (a *app) macs(d screen) {
	t := d.t
	section("01", t("등록된 Mac", "Registered Macs"))
	if len(d.Macs) == 0 {
		item("mac", t("등록된 Mac이 없습니다.", "No Macs registered."), func() {})
	}
	for _, mac := range d.Macs {
		ui.Row().Style(row, bottom, s.PaddingY(7)).Children(func() {
			icon("mac")
			ui.Column().Style(grow, s.Gap(2)).Children(func() {
				ui.Text(mac.Name).Style(s.SingleLine(true), s.Ellipsis("…"))
				ui.Text(mac.ID).Style(small)
			})
			confirm := ui.NewSignal(false)
			ui.Show(confirm, func() {
				a.button(t("권한 해제", "Revoke"), false, func() {
					a.apply(func() error { return a.backend.Revoke(mac.ID) })
					confirm.Set(false)
				})
			})
			// A repeated click or space on the initial button cancels.
			label := func() string {
				if confirm.Get() {
					return t("취소", "Cancel")
				}
				return t("권한 해제…", "Revoke…")
			}
			ui.ButtonBase().Label(func() string { return fmt.Sprintf("%s %s", label(), mac.Name) }).OnClick(func() { confirm.Set(!confirm.Peek()) }).Disabled(a.busy).Style(secondary, s.Width(108)).Children(func() { ui.Text(label) })
		})
	}
	msg := t("일시 중지해도 실행 중인 작업과 개인 SSH는 계속 사용할 수 있습니다.", "Pausing keeps running jobs and personal SSH available.")
	if d.Paused {
		msg = t("재시작해도 일시 중지는 유지됩니다. 이 PC에서 접근을 재개할 수 있습니다.", "The pause survives a restart. Resume access on this PC.")
	}
	ui.Text(msg).Style(small, s.MarginTop(12))
}

func (a *app) footer(d screen, guard *ui.Signal[bool]) {
	t := d.t
	ui.Show(a.rejected, func() {
		ui.Text(t("변경하지 못했습니다. 설정 권한을 확인하고 다시 시도하세요.", "Could not apply the change. Check settings permissions and try again.")).Style(small, s.Padding(8, 24))
	})
	ui.Row().Style(row, s.Background(panel), s.Padding(14, 24), s.BorderColor(rule), s.BorderWidth(1, 0, 0, 0)).Children(func() {
		if !d.failed {
			a.button(t("English", "한국어"), false, func() {
				a.apply(func() error { return a.backend.SetLanguage(t("en", "ko")) })
			})
		}
		ui.Spacer()
		a.button(t("다시 확인", "Refresh"), false, func() { a.apply(func() error { return nil }) })
		switch {
		case d.failed:
			a.button(t("종료", "Quit"), false, a.quit)
		case !d.Installed:
			a.button(t("취소", "Cancel"), false, a.quit)
			a.button(t("설치", "Install"), true, func() { a.apply(a.backend.Install) })
		default:
			a.button(d.toggle(), true, func() {
				// Ignore the second press of a double-click on Pause.
				if !d.Paused {
					guard.Set(true)
					ui.Current().After(500*time.Millisecond, func() { guard.Set(false) })
				}
				a.pause(!d.Paused)
			}).Disabled(func() bool { return a.busy.Get() || guard.Get() })
		}
	})
}
