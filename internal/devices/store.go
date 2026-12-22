// Package devices owns Mac-local target selection and enrollment. A cached
// device is for display and routing only. It never authorizes an operation.
package devices

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/skt-t1-byungi/winrei/internal/projectpath"
	"github.com/skt-t1-byungi/winrei/internal/transport/sshwire"
)

var (
	ErrNoDevices = errors.New("no paired PC; pair a Windows Host in WinRei")
	ErrNotFound  = errors.New("selected PC is missing; check the mapping or explicitly choose another paired PC")
	ErrAmbiguous = errors.New("multiple paired PCs; choose a device by ID")
	ErrPending   = errors.New("revocation pending; reconnect to the PC and retry removal")
	errSettings  = errors.New("invalid local WinRei settings; check the settings directory and permissions")
)

type Device struct {
	Enrollment string `json:"-"` // local lifetime of the pairing, omitted from CLI output
	ID         string `json:"id"`
	Alias      string `json:"alias"`
	Address    string `json:"address"`
	OS         string `json:"os"`
	Arch       string `json:"arch"`
	State      string `json:"state"`
	Desktop    string `json:"desktop"`
	RDP        string `json:"rdp"`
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
	introduce        func(context.Context, sshwire.Config)
}

type pairing struct {
	Scope string
	Device
	HostKey       string
	Credential    string
	KeychainID    string `json:",omitempty"`
	RemoteRevoked bool   `json:",omitempty"`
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
		s.introduce = sendName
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
	return (!p.RemoteRevoked || p.State == "revocation-pending") && label(p.ID) && label(p.Alias) && validAddress(p.Address) && label(p.OS) && label(p.Arch) && label(p.HostKey) && label(p.Credential)
}

// Serialize writers across CLI and menu bar processes. No Host call holds
// this lock. Readers see a complete snapshot via atomic rename.
func (s *Store) update(change func(*settings) error) error {
	lock, err := lockSettings(filepath.Join(s.dir, "devices.lock"))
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

func (s *Store) List() ([]Device, error) {
	cfg, err := s.read()
	if err != nil {
		return nil, err
	}
	list := make([]Device, 0, len(cfg.Paired))
	for _, p := range cfg.Paired {
		list = append(list, p.Device)
	}
	return list, nil
}

func (s *Store) Default() (string, error) {
	cfg, err := s.read()
	return cfg.Default, err
}

func (c *settings) find(id string) (*pairing, error) {
	for i := range c.Paired {
		if c.Paired[i].ID == id {
			return &c.Paired[i], nil
		}
	}
	return nil, ErrNotFound
}

func (c *settings) choose(id string, alias bool) (Device, error) {
	p, _ := c.find(id)
	if alias {
		for i := range c.Paired {
			if c.Paired[i].Alias == id && c.Paired[i].ID != id {
				if p != nil {
					return Device{}, ErrAmbiguous
				}
				p = &c.Paired[i]
			}
		}
	}
	if p == nil {
		return Device{}, ErrNotFound
	}
	if p.State == "revocation-pending" {
		return p.Device, ErrPending
	}
	return p.Device, nil
}

func projectRoot(path string) (string, error) {
	if path == "" || !utf8.ValidString(path) {
		return "", errors.New("specify a project directory")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	root, err := projectpath.Resolve(abs)
	if err != nil {
		return "", err
	}
	fi, err := os.Stat(root)
	if err != nil || !fi.IsDir() {
		return "", errors.New("project directory unavailable")
	}
	return root, nil
}

// Resolve deliberately retains stale mappings and offline targets. Explicit
// selection accepts a stable ID or a unique alias. Stored choices use IDs only.
func (s *Store) Resolve(explicit, project string) (Device, error) {
	cfg, err := s.read()
	if err != nil {
		return Device{}, err
	}
	if explicit != "" {
		return cfg.choose(explicit, true)
	}
	if project != "" {
		root, err := projectRoot(project)
		if err != nil {
			return Device{}, err
		}
		if id, ok := cfg.Projects[root]; ok {
			return cfg.choose(id, false)
		}
	}
	if cfg.Default != "" {
		return cfg.choose(cfg.Default, false)
	}
	if len(cfg.Paired) == 0 {
		return Device{}, ErrNoDevices
	}
	var sole Device
	for _, p := range cfg.Paired {
		if p.State == "revocation-pending" {
			continue
		}
		if sole.ID != "" {
			return Device{}, ErrAmbiguous
		}
		sole = p.Device
	}
	if sole.ID == "" {
		return Device{}, ErrPending
	}
	return sole, nil
}

// SetDefault and Map require an approved ID. An empty ID clears that choice.
func (s *Store) SetDefault(id string) error {
	return s.update(func(c *settings) error {
		if id != "" {
			if _, err := c.choose(id, false); err != nil {
				return err
			}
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
		if _, err := c.choose(id, false); err != nil {
			return err
		}
		if c.Projects == nil {
			c.Projects = make(map[string]string)
		}
		c.Projects[root] = id
		return nil
	})
}
