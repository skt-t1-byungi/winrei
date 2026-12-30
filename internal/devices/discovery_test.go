package devices

import (
	"context"
	"errors"
	"strings"
	"testing"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
)

func TestHandoff(t *testing.T) {
	for _, tc := range []struct{ address, want string }{
		{"pc.local", "rdp://full%20address=s%3Apc.local"},
		{"192.0.2.1", "rdp://full%20address=s%3A192.0.2.1"},
		{"2001:db8::1", "rdp://full%20address=s%3A%5B2001%3Adb8%3A%3A1%5D"},
	} {
		d := Device{Address: tc.address, State: "paused", RDP: "ready"}
		if uri, err := desktopURI(d); err != nil || uri != tc.want {
			t.Errorf("paused handoff for %q: got %q, %v; want %q", tc.address, uri, err, tc.want)
		}
	}
	for name, want := range map[string]string{
		"demo": "demo", "demo+pc@example.com": "demo%2Bpc%40example.com", "김 데모": "%EA%B9%80%20%EB%8D%B0%EB%AA%A8",
		"demo=full address;s:other": "demo%3Dfull%20address%3Bs%3Aother",
	} {
		d := Device{Address: "pc.local", RDP: "ready", Account: v1.Account{Name: name}}
		if uri, err := desktopURI(d); err != nil || uri != "rdp://full%20address=s%3Apc.local&username=s%3A"+want {
			t.Errorf("%q: %q %v", name, uri, err)
		}
	}
	for _, name := range []string{"demo&full address=s:other", "demo%26full%20address=s:other", "a\nb", ""} {
		d := Device{Address: "pc.local", RDP: "ready", Account: v1.Account{Name: name}}
		if uri, err := desktopURI(d); err != nil || uri != "rdp://full%20address=s%3Apc.local" {
			t.Errorf("%q: %q %v", name, uri, err)
		}
	}
	d := Device{State: "ready", RDP: "ready"}
	for _, address := range []string{"pc.local&username=s:other", "pc.local%26username%3Ds%3Aother", "fe80::1%en0"} {
		d.Address = address
		if _, err := desktopURI(d); err != ErrAddress {
			t.Errorf("accepted invalid address %q: %v", address, err)
		}
	}
	d.Address = "pc.local"
	d.State = "identity-changed"
	if _, err := desktopURI(d); err != ErrIdentity {
		t.Fatal("changed identity ignored")
	}
}

func TestOpenDesktop(t *testing.T) {
	gone, stop := context.WithCancel(t.Context())
	stop()
	for _, tc := range []struct {
		rdp     string
		ctx     context.Context
		answers bool
		open    error
		want    error
		asked   bool
	}{
		{rdp: "ready", answers: true, asked: true},
		{rdp: "ready", want: ErrRDPNoAnswer, asked: true},
		{rdp: "unavailable", answers: true, asked: true}, // it answers by now
		{rdp: "unavailable", want: ErrRDPNoAnswer, asked: true},
		{rdp: "ready", answers: true, open: errors.New("exit status 1"), want: ErrDesktop, asked: true},
		{rdp: "ready", ctx: gone, want: context.Canceled, asked: true},
		{rdp: "disabled", want: ErrRDPOff},
		{rdp: "unsupported", want: ErrRDPUnsupported},
		{rdp: "unknown", want: ErrRDP},
		{want: ErrRDP},
	} {
		if tc.ctx == nil {
			tc.ctx = t.Context()
		}
		asked, opened := false, false
		err := openDesktop(tc.ctx, &Device{Address: "pc.local", RDP: tc.rdp}, func(_ context.Context, address string) bool {
			asked = address == "pc.local"
			return tc.answers
		}, new(Store).prove, func(string) error { opened = true; return tc.open })
		if err != tc.want || asked != tc.asked || opened != tc.answers {
			t.Errorf("%+v: %v", tc, err)
		}
	}
}

// The address alone may belong to another machine by now.
func TestAccountOnlyForTheSamePC(t *testing.T) {
	s, h := testStore(t), host("one")
	d := enroll(t, s, h)
	d.RDP, h.facts.rdp = "ready", "ready"
	s.learn(&d, "", &v1.Account{Name: "demo"})
	now := d
	for _, tc := range []struct {
		name   string
		change func()
		want   error
		uri    string
	}{
		{"itself", func() {}, nil, "s%3Aone.local&username=s%3Ademo"},
		{"paused", func() { h.facts.access = "paused" }, nil, "s%3Aone.local&username=s%3Ademo"},
		{"moved", func() { h.facts.access, h.facts.address = "allowed", "192.0.2.7" }, nil, "s%3A192.0.2.7&username=s%3Ademo"},
		{"another user by now", func() { s.learn(&now, "", &v1.Account{Name: "demo2"}) }, nil, "s%3A192.0.2.7&username=s%3Ademo2"},
		{"turned off by now", func() { h.facts.rdp = "disabled" }, ErrRDPOff, ""},
		{"no account by now", func() { h.facts.rdp = "ready"; s.learn(&now, "", &v1.Account{}) }, nil, "s%3A192.0.2.7"},
		{"no answer", func() { s.learn(&now, "", &v1.Account{Name: "demo"}); h.connectErr = ErrOffline }, nil, "s%3Aone.local"},
		{"removed there", func() { h.connectErr = ErrDenied }, nil, "s%3Aone.local"},
		{"another PC", func() { h.connectErr = ErrIdentity }, ErrIdentity, ""},
		{"removed here", func() { h.connectErr = ErrOffline; _ = s.Revoke(t.Context(), h.ID) }, ErrPending, ""},
	} {
		tc.change()
		asked, got := "", ""
		pc := d
		err := openDesktop(t.Context(), &pc, func(_ context.Context, address string) bool { asked = address; return true }, s.prove, func(uri string) error { got = uri; return nil })
		got = strings.TrimPrefix(got, "rdp://full%20address=s%3A")
		if address, _, _ := strings.Cut(got, "&"); err != tc.want || got != strings.TrimPrefix(tc.uri, "s%3A") || asked != address {
			t.Errorf("%s: %q after %q %v", tc.name, got, asked, err)
		}
		told := "demo" // as shown before, unless another one was handed off
		if _, name, ok := strings.Cut(got, "&username=s%3A"); ok {
			told = name
		}
		if err == nil && (pc.Account.Name != told || pc.Address != asked) {
			t.Errorf("%s: told %q at %q", tc.name, pc.Account.Name, pc.Address)
		}
	}
}

func TestEveryPCIsProven(t *testing.T) {
	s, h := testStore(t), host("one")
	d := enroll(t, s, h)
	d.RDP, h.connectErr = "ready", ErrIdentity
	err := openDesktop(t.Context(), &d, func(context.Context, string) bool { return true }, s.prove, func(string) error { t.Error("opened another PC"); return nil })
	if err != ErrIdentity || d.Account.Name != "" {
		t.Fatal(err)
	}
}

// slow lets something happen while the PC proves itself.
type slow struct {
	*fakeHost
	during func()
}

func (h slow) connect(context.Context, pairing) (session, error) { return h, nil }
func (h slow) status(context.Context) (status, error)            { h.during(); return h.facts, nil }

func TestAccountClearedDuringTheProof(t *testing.T) {
	s, h := testStore(t), host("one")
	d := enroll(t, s, h)
	d.RDP, h.facts.rdp = "ready", "ready"
	s.learn(&d, "", &v1.Account{Name: "demo"})
	s.host = slow{h, func() {
		other := d
		s.learn(&other, "", &v1.Account{})
	}}
	if now, err := s.prove(t.Context(), d); err != nil || now.Account.Name != "" {
		t.Fatal("handed off a cleared account", err)
	}
}

func TestAnnouncedAddress(t *testing.T) {
	for ip4, want := range map[string]string{
		"192.0.2.7": "192.0.2.7", "": "pc.local.", "127.0.0.1": "pc.local.", "0.0.0.0": "pc.local.",
		"224.0.0.251": "pc.local.", "2001:db8::1": "pc.local.", "::ffff:192.0.2.7": "pc.local.", "192.0.2.7:80": "pc.local.", "other.local": "pc.local.",
	} {
		if got := announced("pc.local.", ip4); got != want {
			t.Errorf("%q: got %q", ip4, got)
		}
	}
}
