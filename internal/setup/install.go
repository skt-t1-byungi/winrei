// Package setup installs user-selected components from a WinRei app bundle.
package setup

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type Status struct {
	CLI, Codex, Claude, OnPath    bool
	CodexDetected, ClaudeDetected bool
}

type layout struct{ home, resources string }

func paths() (layout, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return layout{}, err
	}
	exe, err := os.Executable()
	if err != nil {
		return layout{}, err
	}
	return layout{home, filepath.Join(filepath.Dir(exe), "..", "Resources")}, nil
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

func (l layout) owns(link, component string) bool {
	target, err := os.Readlink(link)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(l.base(), target)
	if err != nil || !filepath.IsLocal(rel) {
		return false
	}
	version, name := filepath.Split(rel)
	return name == component && len(version) == 65 && strings.Trim(version[:64], "abcdef0123456789") == ""
}

func (l layout) inspect() Status {
	linked := func(path, file string) bool {
		if !l.owns(path, "skill") {
			return false
		}
		info, e := os.Stat(filepath.Join(path, file))
		return e == nil && info.Mode().IsRegular()
	}
	detected := func(name string) bool {
		_, err := exec.LookPath(name)
		fi, e := os.Stat(filepath.Join(l.home, "."+name))
		return err == nil || (e == nil && fi.IsDir())
	}
	path, _ := exec.LookPath("winrei")
	ours, err := os.Stat(l.cli())
	found, lookup := os.Stat(path)
	cli := err == nil && ours.Mode().IsRegular() && ours.Mode()&0111 != 0 && l.owns(l.cli(), "winrei")
	return Status{CLI: cli, OnPath: cli && lookup == nil && os.SameFile(ours, found), Codex: linked(l.skill(".agents"), "SKILL.md"), Claude: linked(l.skill(".claude"), "SKILL.md"), CodexDetected: detected("codex"), ClaudeDetected: detected("claude")}
}

func (l layout) install(cli, codex, claude bool) error {
	type item struct{ link, name string }
	var selected []item
	if cli {
		selected = append(selected, item{l.cli(), "winrei"})
	}
	if codex {
		selected = append(selected, item{l.skill(".agents"), "skill"})
	}
	if claude {
		selected = append(selected, item{l.skill(".claude"), "skill"})
	}
	for _, x := range selected {
		if _, err := os.Lstat(x.link); !errors.Is(err, os.ErrNotExist) && !l.owns(x.link, x.name) {
			return fmt.Errorf("existing %s entry preserved: %s", x.name, x.link)
		}
	}
	if cli {
		if existing, e := exec.LookPath("winrei"); e == nil && existing != l.cli() && !l.inspect().OnPath {
			return errors.New("another winrei command already resolves on PATH")
		}
	}
	for _, x := range selected {
		source := x.name
		if source == "skill" {
			source = "skill/SKILL.md"
		}
		data, err := os.ReadFile(filepath.Join(l.resources, source))
		if err != nil || len(data) == 0 {
			return errors.New("missing bundled component; run setup from the installed WinRei app")
		}
		dir := filepath.Join(l.base(), fmt.Sprintf("%x", sha256.Sum256(data)))
		out := filepath.Join(dir, source)
		if err = os.MkdirAll(filepath.Dir(out), 0700); err != nil {
			return err
		}
		if err = publish(out, data, x.name == "winrei"); err != nil {
			return err
		}
		if err = os.MkdirAll(filepath.Dir(x.link), 0700); err != nil {
			return err
		}
		dest := filepath.Join(dir, x.name)
		if l.owns(x.link, x.name) {
			if old, _ := os.Readlink(x.link); old == dest {
				continue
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
			if !l.owns(x.link, x.name) {
				return errors.New("setup destination changed")
			}
			if err = os.Rename(next, x.link); err != nil {
				return err
			}
		} else if err = os.Symlink(dest, x.link); err != nil {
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
	if err = os.Link(f.Name(), path); errors.Is(err, os.ErrExist) {
		fi, e := os.Lstat(path)
		if e == nil && fi.Mode().IsRegular() {
			if b, e := os.ReadFile(path); e == nil && bytes.Equal(b, data) {
				if executable && fi.Mode().Perm() != 0700 {
					owned, e := os.Open(path)
					if e != nil {
						return e
					}
					defer owned.Close()
					if now, e := owned.Stat(); e != nil || !os.SameFile(fi, now) {
						return errors.New("installation changed during repair")
					}
					return owned.Chmod(0700)
				}
				return nil
			}
		}
		return errors.New("installed component was modified; kept existing file")
	}
	return err
}
