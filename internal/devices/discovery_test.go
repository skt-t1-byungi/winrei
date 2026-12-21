package devices

import "testing"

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
	d.State, d.RDP = "ready", "unknown"
	if _, err := desktopURI(d); err != ErrRDP {
		t.Fatal("command check enabled RDP")
	}
}
