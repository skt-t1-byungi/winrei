package access

import (
	"net"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/transport/enroll"
)

// Both shared roles over loopback TCP with a synthetic service identity.
// The Mac application, a real network and a service process are not covered.
func TestSharedExchange(t *testing.T) {
	l, c := consentFixture(t)
	c.newCode = randomCode
	if _, err := l.Exchange("Test PC"); err != ErrDenied {
		t.Fatal("exchange without an approved account", err)
	}
	user, err := l.Policy.BindAccount(testOwner(t))
	if err != nil {
		t.Fatal(err)
	}
	host, err := l.Exchange("Test PC")
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	stopped := make(chan error, 1)
	go func() { stopped <- c.Accept(t.Context(), ln, host, enroll.Complete) }()
	defer func() { ln.Close(); <-stopped }()
	key := testMacKey(t)
	mac := enroll.Mac{MacID: "synthetic", Name: "Mac AB23", ClientKey: key.Marshal()}
	var check string
	dial := func(code string) (enroll.PC, net.Conn, error) {
		conn, err := net.Dial("tcp4", ln.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		pc, value, err := enroll.Client(t.Context(), conn, code, mac)
		check = value
		return pc, conn, err
	}
	if _, _, err := dial("000000"); err == nil {
		t.Fatal("answered without a prompt")
	}
	v, err := c.Start()
	if err != nil {
		t.Fatal(err)
	}
	wrong := "000000"
	if v.Code == wrong {
		wrong = "000001"
	}
	if _, _, err := dial(wrong); err == nil {
		t.Fatal("wrong code accepted")
	}
	pc, conn, err := dial(v.Code)
	if err != nil {
		t.Fatal(err)
	}
	if pc.Name != "Test PC" || pc.User != user || string(pc.HostKey) != string(l.HostKey.PublicKey().Marshal()) {
		t.Fatal("advertised identity")
	}
	var pending PairView
	for until := time.Now().Add(3 * time.Second); pending.Name == "" && time.Now().Before(until); time.Sleep(time.Millisecond) {
		pending = c.View()
	}
	if pending.Name != mac.Name || check == "" || pending.Check != check || pending.Code != "" {
		t.Fatal("local prompt")
	}
	if _, err := l.Policy.SSHPrincipal(key); err == nil {
		t.Fatal("granted before approval")
	}
	if _, err := c.Decide(pending.Ticket, true); err != nil {
		t.Fatal(err)
	}
	if err := enroll.Wait(t.Context(), conn); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Policy.SSHPrincipal(key); err != nil {
		t.Fatal(err)
	}
	if _, _, err := dial(v.Code); err == nil {
		t.Fatal("code reused")
	}
}
