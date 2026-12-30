package hostui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/locale"
)

func (p *pairTest) Rename(mac Mac, name string) error {
	if p.writeErr != nil {
		return p.writeErr
	}
	p.Macs = slices.Clone(p.Macs)
	for i := range p.Macs {
		if p.Macs[i].Enrollment == mac.Enrollment {
			p.Macs[i].Alias = name
		}
	}
	return nil
}

func registered(id, name, label string) Mac {
	return Mac{ID: id, Name: name, Label: label, Enrollment: access.Principal{Mac: id, Fingerprint: "SHA256:" + strings.Repeat("ab", 21) + "c", Generation: "g-" + id}}
}

// part finds the first text that contains s. Find wants all of it.
func part(tt *ui.Tester, s string) (ui.Rect, bool) {
	for _, text := range tt.Texts() {
		if strings.Contains(text, s) {
			return tt.Find(text)
		}
	}
	return ui.Rect{}, false
}

func inside(r ui.Rect, w float32) bool { return r.X >= 0 && r.X+r.W <= w && r.W > 0 }

// The name that a Mac claims can be long. The short one that never changes
// stays readable next to it, in the list and in a notice.
func TestLongNameKeepsGeneratedName(t *testing.T) {
	for _, lang := range locale.Tags() {
		for _, size := range [][2]float32{{width, 900}, {484, 900}} {
			for _, label := range []string{"Studio", strings.Repeat("W", 64), strings.Repeat("맥", 64)} {
				f := &pairTest{fake: &fake{Installed: true, Pair: &access.PairView{}}}
				f.join(registered("one", "Mac AAAA", label))
				f.Macs = append(f.Macs, registered("two", "Mac BBBB", label))
				a, tt := renderIn(t, lang, f, size[0], size[1])
				short, ok := part(tt, "· Mac BBBB")
				button, ok1 := tt.Find(a.words.Rename + " · " + label + " · two")
				long, ok2 := part(tt, "· Mac AAAA")
				if !ok || !ok1 || !ok2 || !inside(short, button.X) || !inside(long, size[0]-48) || short.W < 50 || long.W < 50 {
					t.Fatal(lang, size, len(label), short, long, button)
				}
			}
		}
	}
}

// A row keeps its place while it asks, is edited or waits.
func TestRowsStandStill(t *testing.T) {
	for _, lang := range locale.Tags() {
		for _, administrator := range []bool{false, true} {
			for _, size := range [][2]float32{{width, height}, {484, 700}} {
				synctest.Test(t, func(t *testing.T) {
					coming := registered("one", "Mac AAAA", "Studio")
					coming.Waiting = time.Now().Add(time.Minute)
					f := &pairTest{fake: &fake{Installed: true, Administrator: administrator, Pair: &access.PairView{}, Macs: []Mac{coming, registered("two", "Mac BBBB", "")}}}
					a, tt := renderIn(t, lang, f, size[0], size[1])
					m := a.words
					below := m.Disconnect + "… · Mac BBBB · two"
					want, _ := tt.Find(below)
					half := float32(34)
					if size[0] < 560 {
						half = 48
					}
					still := func(step, text string) {
						t.Helper()
						tt.Advance(200 * time.Millisecond)
						if r, _ := tt.Find(below); r != want {
							t.Error(lang, size, step, "moved the next row", want, r)
						}
						r, ok := part(tt, text)
						if !ok || !inside(r, size[0]) || r.Y+r.H > want.Center().Y-half {
							t.Error(lang, size, administrator, step, text, r, want, tt.Texts())
						}
					}
					still("list", m.Connecting+" · "+fmt.Sprintf(m.TimeLeft, "1:00"))
					click(t, tt, m.Disconnect+"… · Studio · one")
					question := m.DisconnectAsk
					if administrator {
						question = m.DisconnectAdmin
					}
					still("question", question)
					click(t, tt, m.Cancel+" · Studio · one")
					click(t, tt, m.Rename+" · Studio · one")
					still("rename", fmt.Sprintf(m.OnlyHere, "Studio"))
				})
			}
		}
	}
}

func TestOwnerRenamesMac(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &pairTest{fake: &fake{Installed: true, Pair: &access.PairView{}, Macs: []Mac{registered("one", "Mac AAAA", "Studio"), registered("two", "Mac BBBB", "")}}}
		a, tt := render(t, f, width, height)
		click(t, tt, "Rename · Studio · one")
		if !tt.Focused("Name on this PC") || !tt.HasText("Only this PC shows it") {
			t.Fatal(tt.Texts())
		}
		if b, ok := tt.AccessByRole(ui.RoleButton, "Save · Studio · one"); !ok || !b.Disabled {
			t.Fatal("offered to save nothing")
		}
		a.draft.Set("bad\u202ename")
		tt.Frame()
		if b, ok := tt.AccessByRole(ui.RoleButton, "Save · Studio · one"); !ok || !b.Disabled || !tt.HasText("visible characters") {
			t.Fatal("offered an unusable name", tt.Texts())
		}
		// Neither a changed snapshot nor a failed write discards what the
		// owner is typing.
		a.draft.Set(" Living room ")
		d := a.data.Peek()
		d.Administrator = !d.Administrator
		a.data.Set(d)
		tt.Frame()
		f.writeErr = errors.New("private")
		click(t, tt, "Save · Studio · one")
		if !tt.HasText("Couldn’t save the name") || a.draft.Peek() != " Living room " || a.opened.Peek() != "one" || tt.HasText("private") {
			t.Fatal(tt.Texts())
		}
		f.writeErr = nil
		tt.Key(0, ui.KeyEnter)
		settle(tt)
		if f.Macs[0].Alias != "Living room" || !tt.HasText("Living room") || !tt.HasText("Mac AAAA") || tt.HasText("Couldn’t save") {
			t.Fatal(f.Macs[0].Alias, tt.Texts())
		}
		tt.Frame()
		if !tt.Focused("Rename · Living room · one") {
			t.Fatal("the focus is lost")
		}
		click(t, tt, "Rename · Living room · one")
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		if a.opened.Peek() != "" || !tt.Focused("Rename · Living room · one") {
			t.Fatal("Escape")
		}
		click(t, tt, "Rename · Living room · one")
		if !tt.HasText("Original name: Studio") {
			t.Fatal(tt.Texts())
		}
		a.draft.Set("")
		tt.Frame()
		click(t, tt, "Save · Living room · one")
		if f.Macs[0].Alias != "" || !tt.HasText("Studio") || f.Macs[1].Alias != "" {
			t.Fatal(tt.Texts())
		}
	})
}

// What replaces something fades in, unless Windows asks for less motion.
func TestFade(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			f := &pairTest{fake: &fake{Installed: true, Pair: &access.PairView{}, Macs: []Mac{registered("one", "Mac AAAA", "")}}}
			_, tt := render(t, f, width, height)
			tt.SetReduceMotion(reduced)
			if tt.Animating() {
				t.Fatal("the page itself fades")
			}
			click(t, tt, "Disconnect… · Mac AAAA · one")
			if tt.Animating() == reduced {
				t.Fatal("reduced motion", reduced)
			}
			tt.Advance(200 * time.Millisecond)
			if tt.Animating() {
				t.Fatal("still moving")
			}
		})
	}
}
