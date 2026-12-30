// Package ledgertest builds isolated Windows fixtures. Production binaries
// must never use a test owner in place of the service SID.
package ledgertest

import (
	"path/filepath"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Dir creates a protected ledger with the same owner as newly created files.
// On elevated CI runners the default owner can be Administrators, even when
// the process user is an individual account. The account being paired is
// still the individual user.
func Dir(t *testing.T) (string, *windows.SID) {
	t.Helper()
	parent := t.TempDir()
	info, err := windows.GetNamedSecurityInfo(parent, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	owner, _, err := info.Owner()
	if err != nil || owner == nil {
		t.Fatal("missing test directory owner", err)
	}
	token := windows.GetCurrentProcessToken()
	user, err := token.GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	if !owner.Equals(user.User.Sid) {
		if !token.IsElevated() || !owner.IsWellKnown(windows.WinBuiltinAdministratorsSid) {
			t.Fatal("unexpected test directory owner")
		}
		t.Log("using the elevated token's default owner for the synthetic ledger")
	}
	sid := owner.String()
	sd, err := windows.SecurityDescriptorFromString("O:" + sid + "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;" + sid + ")")
	if err != nil {
		t.Fatal(err)
	}
	a := windows.SecurityAttributes{SecurityDescriptor: sd}
	a.Length = uint32(unsafe.Sizeof(a))
	dir := filepath.Join(parent, "ledger")
	if err := windows.CreateDirectory(windows.StringToUTF16Ptr(dir), &a); err != nil {
		t.Fatal(err)
	}
	return dir, owner
}
