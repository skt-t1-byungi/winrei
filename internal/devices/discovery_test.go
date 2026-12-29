package devices

import (
	"context"
	"errors"
	"testing"
)

func TestHandoff(t *testing.T) {
	d := Device{Address: "pc.local", State: "paused", RDP: "ready"}
	if uri, err := desktopURI(d); uri != "rdp://full%20address=s:pc.local" || err != nil {
		t.Fatal("RDP should remain independent of pause")
	}
	d.Address = "pc.local&username=s:other"
	if _, err := desktopURI(d); err != ErrAddress {
		t.Fatal("unexpected RDP attributes accepted")
	}
	d.Address = "2001:db8::1"
	if uri, err := desktopURI(d); uri != "rdp://full%20address=s:[2001:db8::1]" || err != nil {
		t.Fatal("invalid IPv6 URI")
	}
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
		err := openDesktop(tc.ctx, Device{Address: "pc.local", RDP: tc.rdp}, func(_ context.Context, address string) bool {
			asked = address == "pc.local"
			return tc.answers
		}, func(string) error { opened = true; return tc.open })
		if err != tc.want || asked != tc.asked || opened != tc.answers {
			t.Errorf("%+v: %v", tc, err)
		}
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
