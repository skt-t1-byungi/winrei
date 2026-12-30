// Package setup installs user-selected components from a WinRei app bundle.
package setup

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/skt-t1-byungi/winrei/internal/localfs"
)

// Update indicates a different payload in the running app bundle. It
// makes no claim about remote releases or the ordering of versions.
const (
	Installed = "installed"
	Missing   = "missing"
	Repair    = "repair"
	Update    = "update"
	Blocked   = "blocked"
)

type Status struct {
	CLIState, CodexState, ClaudeState string
	CLI, Codex, Claude, OnPath        bool
	CodexDetected, ClaudeDetected     bool
}

type layout struct{ home, resources string }

func paths() (layout, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return layout{}, err
	}
	home = filepath.Clean(home)
	if !filepath.IsAbs(home) || filepath.Dir(home) == home {
		return layout{}, errors.New("invalid home directory")
	}
	exe, err := os.Executable()
	if err != nil {
		return layout{}, err
	}
	return layout{home, bundleResources(exe)}, nil
}

// Only the app and its bundled CLI have installation payloads. Resolve links
// first so an alias to the standalone CLI cannot supply its own Resources.
func bundleResources(exe string) string {
	exe, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return ""
	}
	contents := filepath.Dir(filepath.Dir(exe))
	if filepath.Base(contents) != "Contents" || filepath.Ext(filepath.Dir(contents)) != ".app" {
		return ""
	}
	resources := filepath.Join(contents, "Resources")
	gui := filepath.Join(contents, "MacOS", "WinRei")
	if exe == gui {
		return resources
	}
	if exe == filepath.Join(resources, "winrei") {
		if info, err := os.Lstat(gui); err == nil && info.Mode().IsRegular() {
			return resources
		}
	}
	return ""
}

func Inspect() (Status, error) {
	l, err := paths()
	if err != nil {
		return Status{}, err
	}
	return l.inspect(), nil
}

// Install never alters shell profiles or replaces another tool's files.
func Install(cli, codex, claude bool) (Status, error) {
	l, err := paths()
	if err != nil {
		return Status{}, err
	}
	err = l.install(cli, codex, claude)
	return l.inspect(), err
}

func (l layout) base() string {
	return filepath.Join(l.home, "Library", "Application Support", "WinRei", "installed")
}
func (l layout) cli() string             { return filepath.Join(l.home, ".local", "bin", "winrei") }
func (l layout) skill(dir string) string { return filepath.Join(l.home, dir, "skills", "winrei") }

func componentPath(name string) string {
	if name == "skill" {
		return "skill/SKILL.md"
	}
	return name
}

// Inspect every parent below the user's home, including the discovery
// folders. Never install through a link redirecting writes elsewhere.
func (l layout) safeDir(path string) bool {
	rel, err := filepath.Rel(l.home, path)
	if err != nil || !filepath.IsLocal(rel) {
		return false
	}
	dir := l.home
	for part := range strings.SplitSeq(rel, string(os.PathSeparator)) {
		dir = filepath.Join(dir, part)
		info, err := os.Lstat(dir)
		if errors.Is(err, os.ErrNotExist) {
			return true
		}
		if err != nil || !info.IsDir() {
			return false
		}
	}
	return true
}

func digest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func (l layout) state(link, name string) string {
	if !l.safeDir(filepath.Dir(link)) || !l.safeDir(l.base()) {
		return Blocked
	}
	target, err := os.Readlink(link)
	if errors.Is(err, os.ErrNotExist) {
		return Missing
	}
	if err != nil {
		return Blocked
	}
	version := filepath.Base(filepath.Dir(target))
	if len(version) != 64 || strings.Trim(version, "abcdef0123456789") != "" ||
		target != filepath.Join(l.base(), version, name) {
		return Blocked
	}
	path := filepath.Join(l.base(), version, componentPath(name))
	if !l.safeDir(filepath.Dir(path)) {
		return Blocked
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return Repair
	}
	if err != nil || !info.Mode().IsRegular() {
		return Blocked
	}
	got, err := digest(path)
	if err != nil || got != version {
		return Blocked
	}
	if name == "winrei" && info.Mode()&0100 == 0 {
		if !localfs.SingleLink(info) {
			return Blocked
		}
		return Repair
	}
	if l.resources != "" {
		if bundled, err := digest(filepath.Join(l.resources, componentPath(name))); err == nil && bundled != version {
			return Update
		}
	}
	return Installed
}

func (l layout) inspect() Status {
	detected := func(name string) bool {
		_, err := exec.LookPath(name)
		fi, e := os.Stat(filepath.Join(l.home, "."+name))
		return err == nil || (e == nil && fi.IsDir())
	}
	active := func(state string) bool { return state == Installed || state == Update }
	st := Status{
		CLIState:      l.state(l.cli(), "winrei"),
		CodexState:    l.state(l.skill(".agents"), "skill"),
		ClaudeState:   l.state(l.skill(".claude"), "skill"),
		CodexDetected: detected("codex"), ClaudeDetected: detected("claude"),
	}
	if path, e := exec.LookPath("winrei"); e == nil {
		ours, err := os.Stat(l.cli())
		found, lookup := os.Stat(path)
		st.OnPath = active(st.CLIState) && err == nil && lookup == nil && os.SameFile(ours, found)
		if path != l.cli() && !st.OnPath {
			st.CLIState = Blocked
		}
	}
	st.CLI, st.Codex, st.Claude = active(st.CLIState), active(st.CodexState), active(st.ClaudeState)
	return st
}

type item struct{ link, name, state string }

func (l layout) selection(st Status, cli, codex, claude bool) ([]item, error) {
	var selected []item
	if cli {
		selected = append(selected, item{l.cli(), "winrei", st.CLIState})
	}
	if codex {
		selected = append(selected, item{l.skill(".agents"), "skill", st.CodexState})
	}
	if claude {
		selected = append(selected, item{l.skill(".claude"), "skill", st.ClaudeState})
	}
	for _, x := range selected {
		if x.state == Blocked {
			return nil, fmt.Errorf("existing %s entry or conflicting tool preserved: %s", x.name, x.link)
		}
	}
	return selected, nil
}

// Uninstall detaches the selected, managed links. Keep cached versions,
// shared skill files and device data intact.
func Uninstall(cli, codex, claude bool) (Status, error) {
	l, err := paths()
	if err != nil {
		return Status{}, err
	}
	if !cli && !codex && !claude {
		return l.inspect(), errors.New("select at least one tool to unlink")
	}
	// A different executable earlier on PATH blocks installation, but
	// cannot take ownership of the managed link at its exact location.
	st := l.inspect()
	if cli {
		st.CLIState = l.state(l.cli(), "winrei")
	}
	selected, err := l.selection(st, cli, codex, claude)
	if err != nil {
		return l.inspect(), err
	}
	for _, x := range selected {
		if x.state != Missing {
			if err := l.unlink(x); err != nil {
				return l.inspect(), err
			}
		}
	}
	return l.inspect(), nil
}

func (l layout) unlink(x item) error {
	if !l.safeDir(filepath.Dir(x.link)) {
		return errors.New("unsafe installation directory")
	}
	target, err := os.Readlink(x.link)
	if err != nil || l.state(x.link, x.name) == Blocked {
		return errors.New("setup destination changed")
	}
	// Move before deletion so a file swapped in after inspection survives.
	dir, err := os.MkdirTemp(filepath.Dir(x.link), ".winrei-")
	if err != nil {
		return err
	}
	defer os.Remove(dir) // Only if empty.
	moved := filepath.Join(dir, "link")
	if err := os.Rename(x.link, moved); err != nil {
		return err
	}
	if got, err := os.Readlink(moved); err != nil || got != target || l.state(moved, x.name) == Blocked {
		if err := os.Link(moved, x.link); err != nil {
			return fmt.Errorf("entry changed and was preserved at %s: %w", moved, err)
		}
		if err := os.Remove(moved); err != nil {
			return err
		}
		return errors.New("setup destination changed")
	}
	return os.Remove(moved)
}

func (l layout) install(cli, codex, claude bool) error {
	if l.resources == "" {
		return errors.New("use Install tools in WinRei or run link with WinRei.app/Contents/Resources/winrei")
	}
	selected, err := l.selection(l.inspect(), cli, codex, claude)
	if err != nil {
		return err
	}
	// Stage every selected payload before switching any links. A missing or
	// unreadable second component must not activate a partial bundle upgrade.
	destinations := make(map[string]string)
	for _, x := range selected {
		if destinations[x.name] != "" {
			continue
		}
		source := componentPath(x.name)
		data, err := os.ReadFile(filepath.Join(l.resources, source))
		if err != nil || len(data) == 0 {
			return errors.New("missing bundled component; run setup from the installed WinRei app")
		}
		version := fmt.Sprintf("%x", sha256.Sum256(data))
		dir := filepath.Join(l.base(), version)
		out := filepath.Join(dir, source)
		if !l.safeDir(filepath.Dir(out)) || !l.safeDir(filepath.Dir(x.link)) {
			return errors.New("unsafe installation directory")
		}
		if err = os.MkdirAll(filepath.Dir(out), 0700); err != nil {
			return err
		}
		if err = publish(out, data, x.name == "winrei"); err != nil {
			return err
		}
		destinations[x.name] = filepath.Join(dir, x.name)
	}
	for _, x := range selected {
		if !l.safeDir(filepath.Dir(x.link)) {
			return errors.New("unsafe installation directory")
		}
		if err = os.MkdirAll(filepath.Dir(x.link), 0700); err != nil {
			return err
		}
		dest := destinations[x.name]
		if err = os.Symlink(dest, x.link); errors.Is(err, os.ErrExist) {
			old, e := os.Readlink(x.link)
			if e != nil {
				return errors.New("existing setup entry preserved")
			}
			if old == dest {
				continue
			}
			if x.state == Missing || l.state(x.link, x.name) == Blocked {
				return errors.New("setup destination changed")
			}
			tmp, err := os.MkdirTemp(filepath.Dir(x.link), ".winrei-")
			if err != nil {
				return err
			}
			defer os.RemoveAll(tmp)
			next := filepath.Join(tmp, "link")
			if err = os.Symlink(dest, next); err != nil {
				return err
			}
			if now, e := os.Readlink(x.link); e != nil || now != old {
				return errors.New("setup destination changed")
			}
			if err = os.Rename(next, x.link); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
	}
	return nil
}

func publish(path string, data []byte, executable bool) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".component-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil && executable {
		err = f.Chmod(0700)
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Link(f.Name(), path); !errors.Is(err, os.ErrExist) {
		return err
	}
	// Keep an identical copy from an earlier installation.
	modified := errors.New("installed component was modified; kept existing file")
	existing, err := os.Lstat(path)
	if err != nil || !existing.Mode().IsRegular() {
		return modified
	}
	if b, err := os.ReadFile(path); err != nil || !bytes.Equal(b, data) {
		return modified
	}
	if !executable || existing.Mode().Perm() == 0700 {
		return nil
	}
	owned, err := os.Open(path)
	if err != nil {
		return err
	}
	defer owned.Close()
	if now, err := owned.Stat(); err != nil || !os.SameFile(existing, now) || !localfs.SingleLink(now) {
		return errors.New("cannot verify exclusive ownership for permission repair")
	}
	return owned.Chmod(0700)
}
