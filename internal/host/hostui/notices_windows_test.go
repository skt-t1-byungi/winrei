package hostui

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
)

func added(id, name, label string, made time.Time) Mac {
	m := registered(id, name, label)
	m.Made = made
	return m
}

// Connecting until the first verified sign-in, and only then connected. A
// grant that lapses was never used, and nobody is sent to pair again.
func TestNoticeStates(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mac := added("one", "Mac AAAA", "", time.Now())
		mac.Waiting = time.Now().Add(90 * time.Second)
		f := &pairTest{fake: &fake{Installed: true, Pair: &access.PairView{}}}
		a, tt := render(t, f, width, height)
		opened := 0
		a.show = func() { opened++ }
		sync := func() { a.poll(); settle(tt); tt.Advance(600 * time.Millisecond) }
		f.join(mac)
		sync()
		if opened != 1 || !tt.HasText("Check the new Mac") || !tt.HasText("Connecting") || tt.HasExactText("Connected") || !tt.HasText("Programs it already started may keep running") {
			t.Fatal(opened, tt.Texts())
		}
		if a.data.Peek().connecting() == false {
			t.Fatal("polls too slowly to see it connect")
		}
		mac.Waiting = time.Time{}
		f.Macs, f.Notices = []Mac{mac}, []Notice{{Mac: mac, Live: true, Used: true}}
		sync()
		if !tt.HasExactText("Connected") || tt.HasText("Connecting") || opened != 1 {
			t.Fatal(opened, tt.Texts())
		}
		f.Macs, f.Notices = nil, []Notice{{Mac: mac, Used: true}}
		sync()
		if tt.HasExactText("Connected") || !tt.HasText("can no longer access this PC") || slices.ContainsFunc(tt.Texts(), func(s string) bool { return strings.HasPrefix(s, "Disconnect ·") }) {
			t.Fatal(tt.Texts())
		}
		f.Notices = []Notice{{Mac: mac}}
		sync()
		if !tt.HasText("without being used") || !tt.HasText("Earlier registrations stay") || tt.HasText("Connect it again") || tt.HasText("pair again") || opened != 1 {
			t.Fatal(tt.Texts())
		}
	})
}

// Each new grant brings a hidden window back once. Neither a poll, a restart
// of the window nor another code takes a notice away.
func TestNoticeStaysUntilDismissed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		now := time.Now()
		first, second := added("one", "Mac AAAA", "", now), added("two", "Mac BBBB", "", now.Add(time.Minute))
		f := &pairTest{fake: &fake{Installed: true, Pair: &access.PairView{}}}
		f.join(first) // it signed in between two polls or before a restart
		a, tt := render(t, f, width, 960)
		opened := 0
		a.show = func() { opened++ }
		for range 3 {
			a.poll()
			settle(tt)
		}
		if opened != 0 || !tt.HasExactText("Connected") || !a.told[first.Enrollment] {
			t.Fatal(opened, tt.Texts())
		}
		click(t, tt, "Connect a new Mac")
		if !tt.HasText("000 000") || !tt.HasText("haven’t confirmed yet: 1") || len(f.Notices) != 1 {
			t.Fatal("another code took the notice away", tt.Texts())
		}
		f.join(second)
		a.poll()
		settle(tt)
		if opened != 1 || !tt.HasText("Mac AAAA") || !tt.HasText("Mac BBBB") {
			t.Fatal(opened, tt.Texts())
		}
		ok := "OK · Mac AAAA · " + stamp(first.Made)
		r, found := tt.Find(ok)
		if !found {
			t.Fatal(tt.Texts())
		}
		tt.ClickAt(r.Center()) // it moved under the pointer
		settle(tt)
		if len(f.Notices) != 2 {
			t.Fatal("dismissed by a click for something else")
		}
		tt.Advance(600 * time.Millisecond)
		click(t, tt, ok)
		if len(f.Notices) != 1 || f.Notices[0].Mac.Enrollment != second.Enrollment || len(f.Macs) != 2 {
			t.Fatal("wrong notice, or access changed")
		}
		// A failed write keeps it.
		f.writeErr = errors.New("private")
		tt.Advance(600 * time.Millisecond)
		held := slices.Clone(f.Notices)
		f.Notices = held
		a.apply(a.data.Peek().words.DismissFailure, func() error { return f.writeErr })
		settle(tt)
		if !tt.HasText("Couldn’t close this notice") || !tt.HasText("Mac BBBB") || tt.HasText("private") {
			t.Fatal(tt.Texts())
		}
	})
}

// Two grants of one Mac look the same. The button acts on the one it is on.
func TestNoticeDisconnectsExactGrant(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		now := time.Now()
		older, newer := added("one", "Mac AAAA", "Studio", now.Add(-time.Hour)), added("two", "Mac AAAA", "Studio", now)
		newer.Waiting = now.Add(time.Minute) // before its first sign-in too
		f := &pairTest{fake: &fake{Installed: true, Pair: &access.PairView{}, Macs: []Mac{older}}}
		f.join(newer)
		_, tt := render(t, f, width, height)
		tt.Advance(600 * time.Millisecond)
		click(t, tt, "Disconnect · Studio · "+stamp(newer.Made))
		if f.enrollment != newer.Enrollment || len(f.Macs) != 1 || len(f.Notices) != 0 || tt.HasText("Check the new Mac") {
			t.Fatal("wrong grant", f.enrollment)
		}
	})
}

func TestTooManyNoticesComeFirst(t *testing.T) {
	f := &pairTest{fake: &fake{Installed: true, Pair: &access.PairView{}}}
	for i := range access.MaxNotices {
		f.Notices = append(f.Notices, Notice{Mac: added(string(rune('a'+i)), "Mac AAAA", "", time.Now())})
	}
	synctest.Test(t, func(t *testing.T) {
		_, tt := render(t, f, width, 4000)
		tt.Advance(600 * time.Millisecond)
		click(t, tt, "Connect a new Mac")
		if f.starts != 0 || !tt.HasText("Check the new Macs above") {
			t.Fatal(tt.Texts())
		}
	})
}

func TestNoticeFitsSmallWindow(t *testing.T) {
	for _, lang := range []string{"en", "ko"} {
		mac := added("one", "Mac AAAA", strings.Repeat("W", 64), time.Now())
		f := &pairTest{fake: &fake{Installed: true, Language: lang, Pair: &access.PairView{}}}
		f.join(mac)
		a, tt := render(t, f, 484, 411)
		tt.Advance(600 * time.Millisecond)
		m := a.data.Peek().words
		for _, label := range []string{m.Connected, m.Disconnect + " · " + mac.title() + " · " + stamp(mac.Made), m.Dismiss + " · " + mac.title() + " · " + stamp(mac.Made)} {
			r, ok := tt.Find(label)
			if !ok || r.Y < 40 || r.Y+r.H > 342 || r.X < 0 || r.X+r.W > 484 {
				t.Error(lang, label, r)
			}
		}
		if info, ok := tt.AccessByRole(ui.RoleButton, m.Disconnect+" · "+mac.title()+" · "+stamp(mac.Made)); !ok || info.Disabled {
			t.Error("cannot disconnect")
		}
	}
}

// The date tells the old entry of a Mac from its new one. An entry without a
// date is the oldest and says so.
func TestListShowsDates(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		made := time.Date(2026, 12, 24, 14, 3, 0, 0, time.Local)
		f := &pairTest{fake: &fake{Installed: true, Pair: &access.PairView{}, Macs: []Mac{added("one", "Mac AAAA", "Studio", made), registered("two", "Mac AAAA", "Studio"), registered("three", "Mac CCCC", "")}}}
		_, tt := render(t, f, width, height)
		date, ok1 := tt.Find("2026-12-24 14:03")
		first, ok2 := tt.Find("Mac AAAA")
		if !ok1 || !ok2 || date.Y != first.Y || !tt.HasExactText("Added before dates were recorded") {
			t.Fatal(tt.Texts())
		}
		if tt.HasText("may keep running") {
			t.Fatal("shown without need")
		}
		click(t, tt, "Revoke… · Studio · one")
		if !tt.HasText("Programs it already started may keep running") {
			t.Fatal("revoking hides its limit", tt.Texts())
		}
	})
}
