// A second UI-04 target with custom-drawn controls and no WPF dependencies.
package main

import (
	"log"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func profile() {
	name := ui.NewSignal("")
	notify := ui.NewSignal(false)
	result := ui.NewSignal("변경 전")
	ui.Column().Style(s.Width(s.Fill), s.Padding(24), s.Gap(14)).Children(func() {
		ui.Text("프로필 설정").Style(s.FontSize(22), s.FontWeight(s.Bold))
		ui.Text("표시 이름")
		ui.TextInput(name).Label("표시 이름")
		ui.Checkbox(notify, "알림 받기")
		ui.PrimaryButton("적용").OnClick(func() {
			state := "알림 끔"
			if notify.Peek() {
				state = "알림 켬"
			}
			result.Set(name.Peek() + " · " + state)
		})
		ui.Text(result)
	})
}

func main() {
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title: "프로필 설정 · MyGo", Width: 420, Height: 320, Content: ui.View(profile),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
