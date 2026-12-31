package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestProfile(t *testing.T) {
	tt := ui.NewTester(profile, 420, 320)
	defer tt.Close()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	click("표시 이름")
	tt.Type("봄날")
	click("알림 받기")
	click("적용")
	if _, ok := tt.Find("봄날 · 알림 켬"); !ok {
		t.Fatal(tt.Texts())
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatal(tt.Untracked(), tt.StaticEffects())
	}
}
