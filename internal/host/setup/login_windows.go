package setup

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Use the machine Run key so an administrator approving setup for a
// different user never writes through a user-controlled registry path.
// The launcher checks the interactive account before contacting the
// service. The service independently checks the account and image.
const (
	loginValue   = "WinReiHost"
	loginReceipt = "sign-in.dat"
)

var (
	ErrLogin         = errors.New("the installed service is running but automatic startup is incomplete")
	ErrLoginConflict = errors.New("conflicting WinReiHost startup entry")
)

type loginEntry struct {
	root registry.Key
	path string
}

func loginCommand(image, account string) string {
	return `"` + image + `" --sign-in ` + account
}

// An identical value without our protected receipt is still someone
// else's. Never claim it on install or remove it during rollback.
func recordedLogin(image string) (string, error) {
	dir, _ := machinePaths(image)
	if _, err := os.Lstat(filepath.Join(dir, loginReceipt)); errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	b, err := readRecord(dir, loginReceipt)
	sid, e := windows.StringToSid(string(b))
	if err != nil || e != nil || sid.String() != string(b) {
		return "", service.ErrPreserved
	}
	return loginCommand(image, string(b)), nil
}

func (l loginEntry) check(image, account string) error {
	key, err := registry.OpenKey(l.root, l.path, registry.QUERY_VALUE)
	if err != nil {
		return at(service.StepStartup, err)
	}
	defer key.Close()
	_, err = checkLogin(key, image, account)
	return err
}

func checkLogin(key registry.Key, image, account string) (bool, error) {
	recorded, err := recordedLogin(image)
	if err != nil {
		return false, at(service.StepRecords, err)
	}
	command := loginCommand(image, account)
	exists, err := registration(key, loginValue, command)
	if err != nil || (exists || recorded != "") && recorded != command {
		return false, service.At(service.StepStartup, errors.Join(ErrLoginConflict, service.ErrPreserved, err))
	}
	return recorded != "", nil
}

func (in installer) enableLogin(image service.Installation, account string) (err error) {
	defer func() { err = at(service.StepStartup, err) }()
	key, err := registry.OpenKey(in.login.root, in.login.path, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	owned, err := checkLogin(key, image.Path, account)
	if err != nil {
		return err
	}
	if !owned {
		dir, _ := machinePaths(image.Path)
		if err := writeRecord(dir, loginReceipt, []byte(account), "O:"+in.owner+"D:P(A;;FA;;;SY)(A;;FA;;;"+in.owner+")"); err != nil {
			return err
		}
	}
	command := loginCommand(image.Path, account)
	exists, err := registration(key, loginValue, command)
	if err != nil {
		return err
	}
	if !exists {
		if err := key.SetStringValue(loginValue, command); err != nil {
			return err
		}
		if ok, err := registration(key, loginValue, command); err != nil || !ok {
			return errors.Join(ErrChanged, err)
		}
	}
	return in.control(image).Automatic()
}

func (l loginEntry) checkRemoval(image string) error { return l.removeIfOwned(image, false) }
func (l loginEntry) remove(image string) error       { return l.removeIfOwned(image, true) }

func (l loginEntry) removeIfOwned(image string, remove bool) (err error) {
	defer func() { err = at(service.StepStartup, err) }()
	command, err := recordedLogin(image)
	if err != nil || command == "" {
		return err
	}
	key, err := registry.OpenKey(l.root, l.path, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	exists, err := registration(key, loginValue, command)
	if err != nil {
		return errors.Join(ErrLoginConflict, service.ErrPreserved, err)
	}
	if !exists || !remove {
		return nil
	}
	return key.DeleteValue(loginValue)
}
