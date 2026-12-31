package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"

	"github.com/skt-t1-byungi/winrei/internal/host/access"
	"github.com/skt-t1-byungi/winrei/internal/host/hostui"
	"github.com/skt-t1-byungi/winrei/internal/host/prereq"
	"github.com/skt-t1-byungi/winrei/internal/host/setup"
	"github.com/skt-t1-byungi/winrei/internal/platform/windows/desktop"
)

type controls struct {
	mu     sync.Mutex
	setup  setup.Setup
	exe    string
	hidden bool
}

func backend(args []string) (hostui.Backend, error) {
	if len(args) == 1 && args[0] == "--pair-check" {
		return nil, checkPair(os.Stdout)
	}
	if len(args) == 1 && args[0] == "--self-check" {
		if selfCheck(os.Stdout) != nil {
			return nil, errors.New("local-check-failed")
		}
		return nil, nil
	}
	s, err := setup.Current()
	if err != nil {
		return nil, errors.New("profile-unavailable")
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, errors.New("executable-unavailable")
	}
	c := &controls{setup: s, exe: exe}
	if len(args) == 0 {
		if s.IsInstalledCopy(exe) {
			return c, nil
		}
		return nil, launchInstaller(s)
	}
	if len(args) != 1 {
		return nil, errors.New("invalid-options")
	}
	switch args[0] {
	case "--preview":
		return c, nil
	case hostui.TrayOnly:
		if !s.IsInstalledCopy(exe) {
			return nil, errors.New("not-installed")
		}
		c.hidden = true
		return c, nil
	case "--inspect":
		state, err := c.Snapshot()
		if err != nil {
			return nil, errors.New("status-unavailable")
		}
		// No names or identities in diagnostics.
		return nil, json.NewEncoder(os.Stdout).Encode(struct {
			Installed, Repairable, Paused bool
			Desktop                       string
			Diagnostics                   prereq.Report
		}{state.Installed, state.Repairable, state.Paused, desktop.Status(), prereq.Inspect()})
	case "--install":
		err = c.Install()
		if err == nil {
			cmd := exec.Command(s.Executable(), hostui.TrayOnly)
			if err = cmd.Start(); err == nil {
				err = cmd.Process.Release()
			}
		}
	case "--uninstall":
		if s.IsInstalledCopy(exe) {
			return nil, errors.New("use-external-installer")
		}
		err = s.Uninstall()
	case "--help":
		fmt.Println(`WinRei Host
  Open the external EXE to review installation or update for this PC.
  Machine: --machine-plan | --machine-install | --machine-update | --machine-remove
  Diagnostics: --inspect | --pair-check | --self-check
  Per-user settings preview only: --preview | --install | --uninstall
Remove WinRei Host from Installed apps in Windows Settings or use --machine-remove.
The per-user preview cannot connect to a Mac.`)
	default:
		return nil, errors.New("invalid-options")
	}
	if err != nil {
		return nil, errors.New("setup-failed: check file ownership, permissions and running instances")
	}
	return nil, nil
}

func (c *controls) Repair() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.setup.Repair(c.exe)
}

func (c *controls) Install() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.setup.Install(c.exe, "")
}

func (c *controls) SetPaused(paused bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if ok, _, e := c.setup.Status(); e != nil || !ok {
		if _, repair := c.setup.Repairable(c.exe); !paused || !repair {
			return setup.ErrConflict
		}
	}
	return c.setup.Policy().Pause(paused)
}

func (c *controls) Revoke(mac hostui.Mac) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if ok, _, e := c.setup.Status(); e != nil || !ok {
		return setup.ErrConflict
	}
	if mac.ID != mac.Enrollment.Mac {
		return access.ErrDenied
	}
	return c.setup.Policy().RevokeEnrollment(mac.Enrollment)
}

func (c *controls) Snapshot() (hostui.State, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	// The window follows the language of Windows, not one stored earlier.
	ok, _, err := c.setup.Status()
	if err != nil {
		if _, repair := c.setup.Repairable(c.exe); repair {
			return hostui.State{Repairable: true}, nil
		}
		return hostui.State{}, err
	}
	computer, _ := os.Hostname()
	d := hostui.State{Installed: ok, StartHidden: c.hidden, Name: computer}
	if !ok {
		return d, nil
	}
	state, err := c.setup.Policy().Snapshot()
	if err != nil {
		return hostui.State{}, err
	}
	return withGrants(d, state), nil
}

// administrator counts an account that can't be classified as well.
func administrator(r prereq.Report) bool { return r.Identity != "standard" }

// withGrants puts the newest grant first. A Mac that paired again has the same
// names as its older entry, and the date shows which one to remove. A grant
// without a date is older than any with one.
func withGrants(d hostui.State, state access.State) hostui.State {
	d.Paused = state.Paused
	for id, g := range state.Macs {
		d.Macs = append(d.Macs, hostui.Mac{ID: id, Name: g.Name, Label: g.Label, Alias: g.Alias, Made: g.Made, Waiting: g.Waiting, Enrollment: access.Principal{Device: state.Device, Mac: id, Fingerprint: g.Fingerprint, Generation: g.Generation}})
	}
	slices.SortFunc(d.Macs, func(a, b hostui.Mac) int {
		return cmp.Or(b.Made.Compare(a.Made), strings.Compare(a.ID, b.ID))
	})
	for _, n := range slices.Backward(state.Notices) {
		notice := hostui.Notice{Used: n.Used, Mac: hostui.Mac{ID: n.Mac.Mac, Name: n.Name, Made: n.Made, Enrollment: n.Mac}}
		// Only this exact grant, never a later one of the same Mac.
		if i := slices.IndexFunc(d.Macs, func(m hostui.Mac) bool { return m.Enrollment == n.Mac }); i >= 0 {
			notice.Mac, notice.Live = d.Macs[i], true
		}
		d.Notices = append(d.Notices, notice)
	}
	return d
}
