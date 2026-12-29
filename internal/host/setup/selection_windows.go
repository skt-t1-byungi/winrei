package setup

import (
	"crypto/sha256"
	"encoding/json/v2"
	"errors"
	"regexp"

	"github.com/skt-t1-byungi/winrei/internal/platform/windows/service"
	"golang.org/x/sys/windows"
)

// Selection is the choice approved once during machine setup. Only setup
// writes it. Choosing again means removing the installation first, which
// also removes its grants.
type Selection struct {
	Account string // SID of the signed-in account
	Name    string // label from setup, kept for its record but no longer announced
	Network Network
}

const selectionFile = "selection.dat"

// Stricter than discovery and enrollment require, so neither can reject a
// name later.
var publicName = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9 -]{0,61}[A-Za-z0-9])?$`)

// PublicName is what this PC calls itself before a Mac is approved. Windows
// shows the computer name on a private network, so other devices there can
// see it anyway. Everywhere else, and for a computer name that does not fit,
// only the random device ID tells two PCs apart.
func (n Network) PublicName(computer, device string) string {
	if n.Category == nlmPrivate && publicName.MatchString(computer) {
		return computer
	}
	return "Windows PC " + device[:min(len(device), 4)]
}

func (s Selection) sid() (*windows.SID, error) {
	sid, err := windows.StringToSid(s.Account)
	if err != nil || sid.String() != s.Account || !publicName.MatchString(s.Name) || !s.Network.valid() {
		return nil, ErrConflict
	}
	return sid, nil
}

func (s Selection) encode() ([]byte, error) {
	if _, err := s.sid(); err != nil {
		return nil, err
	}
	return json.Marshal(s)
}

// Machine is the approved installation as the service reads it.
type Machine struct {
	Selection
	SID    *windows.SID
	Digest [sha256.Size]byte
}

// LoadMachine never falls back to a default account, network or image.
func LoadMachine() (Machine, error) {
	root, err := machineRoot()
	if err != nil {
		return Machine{}, err
	}
	return loadMachine(root)
}

func loadMachine(root string) (m Machine, err error) {
	digest, err := readRecord(root, stageReceipt)
	if err != nil || len(digest) != len(m.Digest) {
		return Machine{}, service.At(service.StepReceipt, errors.Join(service.ErrPreserved, err))
	}
	b, err := readRecord(root, selectionFile)
	if err != nil || json.Unmarshal(b, &m.Selection, json.RejectUnknownMembers(true)) != nil {
		return Machine{}, service.At(service.StepSelection, errors.Join(service.ErrPreserved, err))
	}
	if m.SID, err = m.sid(); err != nil {
		return Machine{}, service.At(service.StepSelection, service.ErrPreserved)
	}
	m.Digest = [sha256.Size]byte(digest)
	return m, nil
}
