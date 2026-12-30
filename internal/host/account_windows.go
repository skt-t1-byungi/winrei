package host

import (
	"errors"
	"strings"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"golang.org/x/sys/windows"
)

// account names the account of this process the way Remote Desktop asks for
// it. Windows keeps the address of a Microsoft account as a group of the token.
// It doesn't name an account of a domain or an organization, because nobody
// has tested how to sign in with one.
func account() (*v1.Account, error) {
	token := windows.GetCurrentProcessToken()
	groups, err := token.GetTokenGroups()
	if err != nil {
		return nil, err
	}
	var a v1.Account
	microsoft := windows.SidIdentifierAuthority{Value: [6]byte{5: 11}} // S-1-11
	for _, g := range groups.AllGroups() {
		if g.Sid.IdentifierAuthority() == microsoft {
			a.Microsoft = true
			a.Name, _, _, err = g.Sid.LookupAccount("")
			break
		}
	}
	if !a.Microsoft {
		user, err := token.GetTokenUser()
		if err != nil {
			return nil, err
		}
		pc, err := windows.ComputerName()
		if err != nil {
			return nil, err
		}
		name, domain, _, err := user.User.Sid.LookupAccount("")
		if err != nil || !strings.EqualFold(domain, pc) {
			return nil, errors.Join(err, errors.New("not an account of this PC"))
		}
		a.Name = name
	}
	if err == nil && !v1.ValidName(a.Name) {
		err = errors.New("account name cannot be shown")
	}
	return &a, err
}
