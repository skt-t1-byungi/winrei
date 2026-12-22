package hostui

import (
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/skt-t1-byungi/winrei/internal/host/access"
)

func (p *pairTest) Rename(mac Mac, name string) error {
	p.Macs = slices.Clone(p.Macs)
	for i := range p.Macs {
		if p.Macs[i].Enrollment == mac.Enrollment {
			p.Macs[i].Alias = name
		}
	}
	return p.writeErr
}

func registered(id, name, label string) Mac {
	return Mac{ID: id, Name: name, Label: label, Enrollment: access.Principal{Mac: id, Fingerprint: "SHA256:" + strings.Repeat("ab", 21) + "c", Generation: "g-" + id}}
}

func TestMacsComeBeforeAdding(t *testing.T) {
	for _, size := range [][2]float32{{width, height}, {484, 411}} {
		f := &pairTest{fake: &fake{State: State{Installed: true, Pair: &access.PairView{}, Macs: []Mac{registered("one", "Mac AAAA", "Studio"), registered("two", "Mac BBBB", "Studio")}}}}
		_, tt := render(t, f, size[0], size[1])
		add, ok := tt.Find("Connect a new Mac")
		first, ok1 := tt.Find("Mac AAAA")
		last, ok2 := tt.Find("Mac BBBB")
		if !ok || !ok1 || !ok2 {
			t.Fatal("equal names must stay distinct", tt.Texts())
		}
		if first.Y >= last.Y || last.Y+last.H > add.Y {
			t.Fatal("adding looks like a registered Mac", first, last, add)
		}
		if tt.HasText("Another Mac") || tt.HasText("SHA256:") {
			t.Fatal(tt.Texts())
		}
	}
}

func TestOwnerRenamesMac(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &pairTest{fake: &fake{State: State{Installed: true, Pair: &access.PairView{}, Macs: []Mac{registered("one", "Mac AAAA", "Studio")}}}}
		a, tt := render(t, f, width, height)
		click(t, tt, "Details · Studio · one")
		if !tt.HasText("SHA256:") || !tt.HasText("Registration name") {
			t.Fatal(tt.Texts())
		}
		a.draft.Set("bad\u202ename")
		tt.Frame()
		if b, ok := tt.AccessByRole(ui.RoleButton, "Save"); !ok || !b.Disabled || !tt.HasText("visible characters") {
			t.Fatal("offered an unusable name", tt.Texts())
		}
		// A changed snapshot must not discard what the owner is typing.
		a.draft.Set(" Living room ")
		d := a.data.Peek()
		d.Desktop = !d.Desktop
		a.data.Set(d)
		tt.Frame()
		click(t, tt, "Save")
		if f.Macs[0].Alias != "Living room" || !tt.HasText("Living room") || !tt.HasText("Mac AAAA") || tt.HasText("SHA256:") {
			t.Fatal(f.Macs[0].Alias, tt.Texts())
		}
		click(t, tt, "Details · Living room · one")
		if !tt.HasText("Name sent by the Mac") || !tt.HasText("Studio") {
			t.Fatal(tt.Texts())
		}
		a.draft.Set("")
		tt.Frame()
		click(t, tt, "Save")
		if f.Macs[0].Alias != "" || !tt.HasText("Studio") {
			t.Fatal(tt.Texts())
		}
	})
}

// Allow is only one half. Say what is missing, and say when time ran out.
func TestApprovalWaitsForMac(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mac := registered("one", "Mac AAAA", "")
		mac.Waiting = time.Now().Add(90 * time.Second)
		f := &pairTest{fake: &fake{State: State{Installed: true, Pair: &access.PairView{}, Macs: []Mac{mac}}}}
		a, tt := render(t, f, width, height)
		sync := func() { a.poll(); synctest.Wait(); tt.Frame() }
		if !tt.HasText("Confirm on your Mac too") || !tt.HasText("1:30") || tt.HasText("Connect a new Mac") {
			t.Fatal(tt.Texts())
		}
		time.Sleep(time.Second)
		tt.Advance(time.Second)
		if !tt.HasText("1:29") {
			t.Fatal("no countdown", tt.Texts())
		}
		// Confirmed.
		f.Macs = []Mac{registered("one", "Mac AAAA", "")}
		sync()
		if tt.HasText("Confirm on your Mac too") || tt.HasText("wasn’t confirmed") || !tt.HasText("Connect a new Mac") {
			t.Fatal(tt.Texts())
		}
		// Removed here before the deadline.
		f.Macs = []Mac{mac}
		sync()
		f.Macs = nil
		sync()
		if tt.HasText("wasn’t confirmed") {
			t.Fatal("blamed the Mac", tt.Texts())
		}
		// Not confirmed in time. A new prompt clears the notice.
		f.Macs = []Mac{mac}
		sync()
		time.Sleep(90 * time.Second)
		tt.Advance(90 * time.Second)
		f.Macs = nil
		sync()
		if !tt.HasText("Mac AAAA wasn’t confirmed") || !tt.HasText("No Macs registered") {
			t.Fatal(tt.Texts())
		}
		click(t, tt, "Connect a new Mac")
		if a.lapsed.Peek() != "" {
			t.Fatal("stale notice")
		}
	})
}
