// Package devices owns Mac-local target selection and enrollment. A cached
// device is for display and routing only. It never authorizes an operation.
package devices

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"github.com/skt-t1-byungi/winrei/internal/localfs"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
)

var (
	ErrNoDevices = errors.New("no paired PC; pair a Windows Host in WinRei")
	ErrNotFound  = errors.New("selected PC is missing; check the mapping or explicitly choose another paired PC")
	ErrAmbiguous = errors.New("several paired PCs have this name; choose one by ID")
	ErrNoDefault = errors.New("several PCs are connected and none is the default")
	ErrPending   = errors.New("unpaired on this Mac; the PC has not confirmed the removal yet")
	ErrName      = errors.New("use a name of up to 64 visible characters on one line")
	errSettings  = errors.New("invalid local WinRei settings; check the settings directory and permissions")
)

type Device struct {
	Enrollment string `json:"-"` // local lifetime of the pairing, omitted from CLI output
	ID         string `json:"id"`
	Alias      string `json:"alias"`            // shown everywhere: the name chosen here, else the PC's own
	PCName     string `json:"pcName,omitempty"` // what the PC calls itself, if known
	Address    string `json:"address"`
	OS         string `json:"os"`
	Arch       string `json:"arch"`
	State      string `json:"state"`
	Desktop    string `json:"desktop"`
	RDP        string `json:"rdp"` // ready only after this Mac reached it
	// Account signs in to Remote Desktop. It can be a private address, so it
	// stays out of CLI output. Empty with an older Host.
	Account v1.Account `json:"-"`
	// Checked is when State was last observed. Zero in older settings.
	Checked time.Time `json:"checked,omitzero"`
}

// Store keeps private keys and pairing codes out of settings. Credential is
// an opaque local key reference, never an SSH identity file or account login.
type Store struct {
	dir              string
	host             backend
	credential       func(string) ([]byte, error)
	addCredential    func(string, []byte) error
	removeCredential func(string, []byte) error
	keychainID       func(string) (string, error)
	exchange         exchangeFunc
	names            func(ctx context.Context, cfg sshwire.Config, introduce bool) (pc string, login *v1.Account)
	nearby           func(context.Context) ([]Candidate, error)
	answers          func(ctx context.Context, address string) bool // Remote Desktop
}

// A pairing keeps the name announced at pairing in Alias, as older versions
// do. It helps to find the PC again, so the user's own name stays apart.
type pairing struct {
	Scope string
	Name  string     `json:",omitempty"` // chosen by the user on this Mac
	Login v1.Account `json:",omitzero"`
	Device
	HostKey       string
	Credential    string
	KeychainID    string `json:",omitempty"`
	RemoteRevoked bool   `json:",omitempty"`
}

// shown is the PC under the name that people see.
func (p pairing) shown() Device {
	d := p.Device
	d.Alias = cmp.Or(p.Name, p.PCName, p.Alias)
	d.Account = p.Login
	return d
}

type settings struct {
	MacID    string
	Default  string
	Projects map[string]string
	Paired   []pairing
}

// Open takes a private settings directory outside the project. Pass "" for
// the current user's WinRei directory. Never infer dir from repository data.
func Open(dir string) (*Store, error) {
	system := dir == ""
	if system {
		root, err := os.UserConfigDir()
		if err != nil {
			return nil, err
		}
		dir = filepath.Join(root, "WinRei")
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0022 != 0 {
		return nil, errSettings
	}
	s := &Store{dir: dir}
	if system {
		s.credential = keychainCredential
		s.addCredential = addKeychainCredential
		s.removeCredential = deleteKeychainCredential
		s.keychainID = keychainIdentity
		s.exchange = exchangePC
		s.names = exchangeNames
		s.nearby = Browse
		s.answers = answersRDP
	}
	return s, nil
}

func (s *Store) read() (settings, error) {
	path := filepath.Join(s.dir, "devices.json")
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return settings{}, nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return settings{}, errSettings
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return settings{}, err
	}
	var cfg settings
	if json.Unmarshal(data, &cfg) != nil || !label(cfg.MacID) {
		return settings{}, errSettings
	}
	ids, keys, hosts := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for i := range cfg.Paired {
		p := &cfg.Paired[i]
		p.Enrollment = p.Scope
		if !label(p.Scope) || !p.valid() || ids[p.ID] || keys[p.Credential] || hosts[p.HostKey] {
			return settings{}, errSettings
		}
		ids[p.ID] = true
		keys[p.Credential] = true
		hosts[p.HostKey] = true
	}
	return cfg, nil
}

func label(v string) bool {
	return v != "" && utf8.ValidString(v) && strings.TrimSpace(v) == v && strings.IndexFunc(v, func(r rune) bool {
		return unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
	}) < 0
}

func (p pairing) valid() bool {
	return (!p.RemoteRevoked || p.pending()) && label(p.ID) && label(p.shown().Alias) && label(p.Alias) && validAddress(p.Address) && label(p.OS) && label(p.Arch) && label(p.HostKey) && label(p.Credential)
}

// Serialize writers across CLI and menu bar processes. No Host call holds
// this lock. Readers see a complete snapshot via atomic rename.
func (s *Store) update(change func(*settings) error) error {
	lock, err := localfs.LockFile(filepath.Join(s.dir, "devices.lock"))
	if err != nil {
		return err
	}
	defer lock.Close()
	cfg, err := s.read()
	if err != nil {
		return err
	}
	if cfg.MacID == "" {
		cfg.MacID = rand.Text()
	}
	if err = change(&cfg); err != nil {
		return err
	}
	f, err := os.CreateTemp(s.dir, ".devices-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(cfg)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(s.dir, "devices.json"))
}

// MacID is a local workspace namespace, not proof of identity.
func (s *Store) MacID() (string, error) {
	cfg, err := s.read()
	if err != nil || cfg.MacID != "" {
		return cfg.MacID, err
	}
	var id string
	err = s.update(func(c *settings) error { id = c.MacID; return nil })
	return id, err
}

// pending marks a PC that this Mac no longer uses. Only its key and address
// remain, until Tidy has confirmed the removal on Windows.
func (p pairing) pending() bool { return p.State == "revocation-pending" }

// List leaves out unpaired PCs, whether or not Windows has confirmed it.
func (s *Store) List() ([]Device, error) {
	cfg, err := s.read()
	if err != nil {
		return nil, err
	}
	return cfg.list(), nil
}

func (c *settings) list() []Device {
	list := make([]Device, 0, len(c.Paired))
	for _, p := range c.Paired {
		if !p.pending() {
			list = append(list, p.shown())
		}
	}
	return list
}

// Default is empty if none was chosen or the chosen PC was unpaired.
func (s *Store) Default() (string, error) {
	cfg, err := s.read()
	if err != nil || cfg.active(cfg.Default) == nil {
		return "", err
	}
	return cfg.Default, nil
}

func (c *settings) active(id string) *pairing {
	if p, err := c.find(id); err == nil && !p.pending() {
		return p
	}
	return nil
}

func (c *settings) find(id string) (*pairing, error) {
	for i := range c.Paired {
		if c.Paired[i].ID == id {
			return &c.Paired[i], nil
		}
	}
	return nil, ErrNotFound
}

func projectRoot(path string) (string, error) {
	if path == "" || !utf8.ValidString(path) {
		return "", errors.New("specify a project directory")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	root, err := localfs.Resolve(abs)
	if err != nil {
		return "", err
	}
	fi, err := os.Stat(root)
	if err != nil || !fi.IsDir() {
		return "", errors.New("project directory unavailable")
	}
	return root, nil
}

// Resolve picks the PC for one command and never a different one instead.
// Explicit selection accepts a stable ID or a unique name. Stored choices use
// IDs only, and offline targets and mappings to an unpaired PC stay in force.
func (s *Store) Resolve(explicit, project string) (Device, error) {
	cfg, err := s.read()
	if err != nil {
		return Device{}, err
	}
	list := cfg.list()
	if len(list) == 0 {
		return Device{}, ErrNoDevices
	}
	if explicit != "" {
		var found []Device
		for _, d := range list {
			if d.ID == explicit || strings.EqualFold(d.Alias, explicit) {
				found = append(found, d)
			}
		}
		switch len(found) {
		case 0:
			return Device{}, Choice{ErrNotFound, list}
		case 1:
			return found[0], nil
		}
		return Device{}, Choice{ErrAmbiguous, found}
	}
	if project != "" {
		root, err := projectRoot(project)
		if err != nil {
			return Device{}, err
		}
		if id, ok := cfg.Projects[root]; ok {
			if p := cfg.active(id); p != nil {
				return p.shown(), nil
			}
			return Device{}, Choice{ErrNotFound, list}
		}
	}
	if p := cfg.active(cfg.Default); p != nil {
		return p.shown(), nil
	}
	if len(list) > 1 {
		return Device{}, Choice{ErrNoDefault, list}
	}
	return list[0], nil
}

// SetDefault and Map require an approved ID. An empty ID clears that choice.
func (s *Store) SetDefault(id string) error {
	return s.update(func(c *settings) error {
		if id != "" && c.active(id) == nil {
			return ErrNotFound
		}
		c.Default = id
		return nil
	})
}

func (s *Store) Map(project, id string) error {
	root, err := projectRoot(project)
	if err != nil {
		return err
	}
	return s.update(func(c *settings) error {
		if id == "" {
			delete(c.Projects, root)
			return nil
		}
		if c.active(id) == nil {
			return ErrNotFound
		}
		if c.Projects == nil {
			c.Projects = make(map[string]string)
		}
		c.Projects[root] = id
		return nil
	})
}

// Rename sets the name that this Mac shows for a PC. An empty name goes back
// to what the PC calls itself. Neither changes how the PC is found again.
func (s *Store) Rename(id, name string) error {
	name = strings.TrimSpace(name)
	if name != "" && !v1.ValidName(name) {
		return ErrName
	}
	return s.update(func(c *settings) error {
		p := c.active(id)
		if p == nil {
			return ErrNotFound
		}
		if name == cmp.Or(p.PCName, p.Alias) {
			name = "" // so that a later rename on the PC still arrives
		}
		p.Name = name
		return nil
	})
}

// Choice says why a command has no PC and lists the ones to choose from.
// Reason is ErrAmbiguous for two PCs with the requested name, ErrNoDefault or
// ErrNotFound, also for a project whose own PC was disconnected.
type Choice struct {
	Reason error
	PCs    []Device
}

func (c Choice) Error() string { return c.Reason.Error() }
func (c Choice) Unwrap() error { return c.Reason }
