package access

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"unsafe"

	"golang.org/x/crypto/ssh"
	"golang.org/x/sys/windows"
)

// This synthetic owner stands in only for checking the ledger machinery.
// Public entry points always require the service's actual session-zero SID.
func testOwner(t *testing.T) *windows.SID {
	t.Helper()
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	return u.User.Sid
}

func testLedger(t *testing.T, owner *windows.SID) string {
	t.Helper()
	sid := owner.String()
	sd, err := windows.SecurityDescriptorFromString("O:" + sid + "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;" + sid + ")")
	if err != nil {
		t.Fatal(err)
	}
	a := windows.SecurityAttributes{SecurityDescriptor: sd}
	a.Length = uint32(unsafe.Sizeof(a))
	dir := filepath.Join(t.TempDir(), "ledger")
	path, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err = windows.CreateDirectory(path, &a); err != nil {
		t.Fatal(err)
	}
	if err = (Policy{Dir: dir}).Initialize(); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestServiceLedger(t *testing.T) {
	sid := testOwner(t)
	dir := testLedger(t, sid)
	path := filepath.Join(dir, keyFile)
	if _, err := OpenServiceLedger(dir); !errors.Is(err, ErrDenied) {
		t.Fatal("interactive profile admitted")
	}
	if _, err := serviceLedger(dir, sid, false); !errors.Is(err, ErrDenied) {
		t.Fatal("missing key accepted")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("implicitly created key")
	}
	if _, err := serviceLedger(dir, sid, true); err != nil {
		t.Fatal("initial creation", err)
	}
	load := func() []byte {
		t.Helper()
		l, err := serviceLedger(dir, sid, false)
		if err != nil {
			t.Fatal("open", err)
		}
		if l.HostKey.PublicKey().Type() != ssh.KeyAlgoED25519 {
			t.Fatal("wrong key type")
		}
		pub := l.HostKey.PublicKey().Marshal()
		if err = l.Close(); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(l.secret, make([]byte, len(l.secret))) {
			t.Fatal("key retained")
		}
		return pub
	}
	pub := load()
	if _, err := serviceLedger(dir, sid, true); !errors.Is(err, ErrDenied) || !bytes.Equal(pub, load()) {
		t.Fatal("identity rotated")
	}
	cipher, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	other := testLedger(t, sid)
	if err = os.WriteFile(filepath.Join(other, keyFile), cipher, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := serviceLedger(other, sid, false); !errors.Is(err, ErrDenied) {
		t.Fatal("copied key accepted")
	}
	if err = os.WriteFile(path, []byte("unreadable"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := serviceLedger(dir, sid, false); !errors.Is(err, ErrDenied) {
		t.Fatal("accepted unreadable key")
	}
	if _, err := serviceLedger(dir, sid, true); !errors.Is(err, ErrDenied) {
		t.Fatal("replaced unreadable key")
	}
}

func TestRejectServiceACL(t *testing.T) {
	sid := testOwner(t)
	dir := t.TempDir()
	if err := (Policy{Dir: dir}).Initialize(); err != nil {
		t.Fatal(err)
	}
	if _, err := serviceLedger(dir, sid, true); !errors.Is(err, ErrDenied) {
		t.Fatal("unrestricted store")
	}
	user := "(A;OICI;FA;;;" + sid.String() + ")"
	system := "(A;OICI;FA;;;SY)"
	for _, bad := range []string{
		"O:BAD:P" + system + user,
		"O:SYD:" + system + user,
		"O:SYD:P" + system + user + "(A;OICI;FR;;;WD)",
		"O:SYD:P" + system + "(A;;FA;;;" + sid.String() + ")",
		"O:SYD:P" + system + "(A;OICI;FR;;;" + sid.String() + ")",
		"O:SYD:P" + system,
	} {
		sd, err := windows.SecurityDescriptorFromString(bad)
		if err != nil || restricted(sd, sid, true) {
			t.Fatal("invalid ACL case", err)
		}
	}
}

func TestServiceRejectsUntrustedLeaf(t *testing.T) {
	sid := testOwner(t)
	for _, name := range []string{keyFile, "access.dat", "access.lock", "records.lock"} {
		t.Run(name, func(t *testing.T) {
			dir := testLedger(t, sid)
			if _, err := serviceLedger(dir, sid, true); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, name)
			if err := os.Link(path, filepath.Join(dir, "alias")); err != nil {
				t.Fatal(err)
			}
			if _, err := serviceLedger(dir, sid, false); !errors.Is(err, ErrDenied) {
				t.Fatal("hardlink accepted")
			}
			if err := os.Remove(filepath.Join(dir, "alias")); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path+":private", []byte("retain"), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := serviceLedger(dir, sid, false); !errors.Is(err, ErrDenied) {
				t.Fatal("stream accepted")
			}
			if data, err := os.ReadFile(path + ":private"); err != nil || string(data) != "retain" {
				t.Fatal("stream damaged")
			}
		})
	}
}
