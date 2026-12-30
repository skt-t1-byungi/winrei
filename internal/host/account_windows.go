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
	name, user, machine, address, err := identity()
	if err != nil {
		return nil, ErrLookup // the Mac keeps what it knows
	}
	return login(name, user, machine, address)
}

func identity() (name, user, machine, address string, err error) {
	token := windows.GetCurrentProcessToken()
	who, err := token.GetTokenUser()
	if err != nil {
		return
	}
	if name, _, _, err = who.User.Sid.LookupAccount(""); err != nil {
		return
	}
	pc, err := windows.ComputerName()
	if err != nil {
		return
	}
	sid, _, _, err := windows.LookupSID("", pc)
	if err != nil {
		return
	}
	groups, err := token.GetTokenGroups()
	if err != nil {
		return
	}
	microsoft := windows.SidIdentifierAuthority{Value: [6]byte{5: 11}} // S-1-11
	for _, g := range groups.AllGroups() {
		if g.Sid.IdentifierAuthority() == microsoft {
			address, _, _, err = g.Sid.LookupAccount("")
			break
		}
	}
	return name, who.User.Sid.String(), sid.String(), address, err
}

// login wants a user of this PC in every case, told by the SID because a domain
// may be called like the PC. The address only takes the place of the name.
func login(name, user, machine, address string) (*v1.Account, error) {
	a := v1.Account{Name: name}
	if address != "" {
		a = v1.Account{Name: address, Microsoft: true}
	}
	if !strings.HasPrefix(user, machine+"-") || !v1.ValidName(a.Name) {
		return nil, errors.New("no account of this PC that can be shown")
	}
	return &a, nil
}
