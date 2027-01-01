package workspace

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

var errAllowance = errors.New("unsafe local workspace allowance settings")

// Store only empty markers. Binding the filename to the scope as well as the
// exact relative path prevents copying an allowance into a different scope.
func marker(id, name string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(id+"\x00"+name)))
}

// Reading and revoking never create settings. Refuse to store allowances in
// the selected project or through a link planted in the application settings.
func allowanceDir(opts Options, id string, create bool) (*os.Root, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(base) {
		return nil, errAllowance
	}
	source, err := os.Stat(opts.Root)
	if err != nil {
		return nil, err
	}
	for p := filepath.Join(base, "WinRei", "allowances", id); ; p = filepath.Dir(p) {
		info, err := os.Stat(p)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		if err == nil && os.SameFile(info, source) {
			return nil, errAllowance
		}
		if filepath.Dir(p) == p {
			break
		}
	}
	if create {
		if err := os.MkdirAll(base, 0700); err != nil {
			return nil, err
		}
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	for _, part := range []string{"WinRei", "allowances", id} {
		if create {
			if err := root.Mkdir(part, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
				root.Close()
				return nil, err
			}
		}
		before, err := root.Lstat(part)
		if err != nil {
			root.Close()
			return nil, err
		}
		mask := fs.FileMode(0077)
		if part == "WinRei" {
			mask = 0022
		}
		if !before.IsDir() || before.Mode().Perm()&mask != 0 {
			root.Close()
			return nil, errAllowance
		}
		next, err := root.OpenRoot(part)
		root.Close()
		if err != nil {
			return nil, err
		}
		after, err := next.Stat(".")
		if err != nil || !os.SameFile(before, after) {
			next.Close()
			return nil, errAllowance
		}
		root = next
	}
	return root, nil
}

func validMarker(dir *os.Root, key string) (bool, error) {
	info, err := dir.Lstat(key)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() != 0 {
		return false, errAllowance
	}
	return true, nil
}

// eligibleAllowances uses the same project, Git, and path policy as transfer.
// A filename exclusion such as .env can hide a key or symlink, so check its
// regular-file identity and content before permitting a sensitive exception.
func eligibleAllowances(ctx context.Context, opts Options, id string, selected func(string) (bool, error)) ([]Grant, error) {
	opts.Grants = nil
	m, err := Preview(ctx, opts)
	if err != nil {
		return nil, err
	}
	if m.WorkspaceID != id {
		return nil, errors.New("workspace changed while checking allowances")
	}
	var grants []Grant
	for _, e := range m.Excluded {
		if e.Reason != "sensitive input" || strings.ContainsAny(e.Path, "*?[]") || (names{}).add(e.Path) != nil {
			continue
		}
		ok, err := selected(e.Path)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		grants = append(grants, Grant{id, e.Path})
	}
	if len(grants) == 0 {
		return nil, nil
	}
	// A sensitive name may have masked another exclusion (e.g. Git ignore).
	// Validate with the proposed grants and all the other policies still active.
	opts.Grants = grants
	checked, err := Preview(ctx, opts)
	if err != nil {
		return nil, err
	}
	if checked.WorkspaceID != id {
		return nil, errors.New("workspace changed while checking allowances")
	}
	files := Index(checked.Files)
	grants = slices.DeleteFunc(grants, func(g Grant) bool { _, ok := files[g.Path]; return !ok })
	return grants, nil
}

// Remember permits or forgets one sensitive path. Supply a pairing-specific
// MacID so that enrollment replacement also invalidates previous permissions.
// Revocation works even if the file disappeared or project policy changed.
func Remember(ctx context.Context, opts Options, name string, allow bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	id, err := ID(opts)
	if err != nil {
		return err
	}
	if strings.ContainsAny(name, "*?[]") || (names{}).add(name) != nil {
		return errors.New("choose one exact relative file path")
	}
	if allow {
		grants, err := eligibleAllowances(ctx, opts, id, func(s string) (bool, error) { return s == name, nil })
		if err != nil {
			return err
		}
		if len(grants) != 1 {
			return errors.New("choose a sensitive file eligible for a workspace exception")
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	dir, err := allowanceDir(opts, id, allow)
	if !allow && errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer dir.Close()
	key := marker(id, name)
	if !allow {
		ok, err := validMarker(dir, key)
		if err != nil {
			return err
		}
		if ok {
			return dir.Remove(key)
		}
		// A misspelled path must never imply a different grant was removed.
		entries, err := fs.ReadDir(dir.FS(), ".")
		if err == nil && len(entries) > 0 {
			return errors.New("no matching allowance; check the exact path and capitalization")
		}
		return err
	}
	f, err := dir.OpenFile(key, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, fs.ErrExist) {
		ok, err := validMarker(dir, key)
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("workspace allowance concurrently removed")
		}
		return nil
	}
	if err != nil {
		return err
	}
	return f.Close()
}

// Remembered returns only active exceptions for this pairing and checkout.
// The caller can append one-shot grants separately without persisting them.
func Remembered(ctx context.Context, opts Options) ([]Grant, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	id, err := ID(opts)
	if err != nil {
		return nil, err
	}
	dir, err := allowanceDir(opts, id, false)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	entries, err := fs.ReadDir(dir.FS(), ".")
	if err != nil || len(entries) == 0 {
		return nil, err
	}
	return eligibleAllowances(ctx, opts, id, func(name string) (bool, error) { return validMarker(dir, marker(id, name)) })
}

// CheckGrants checks the small marker set again without rescanning the tree.
// Waiting for a lease must not keep a forgotten exception alive.
func CheckGrants(opts Options, id string, grants []Grant) error {
	if len(grants) == 0 {
		return nil
	}
	dir, e := allowanceDir(opts, id, false)
	if e != nil {
		return e
	}
	defer dir.Close()
	for _, g := range grants {
		ok, e := validMarker(dir, marker(id, g.Path))
		if e != nil {
			return e
		}
		if !ok || g.WorkspaceID != id {
			return errors.New("input permission changed during transfer")
		}
	}
	return nil
}

// Pin the stored permissions, including dormant markers for deleted files.
// The currently applicable grants vary as ordinary edits change sensitivity.
func permissionMarkers(opts Options, id string) ([]string, error) {
	if id == "" {
		return nil, nil
	}
	dir, err := allowanceDir(opts, id, false)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	entries, err := fs.ReadDir(dir.FS(), ".")
	if err != nil {
		return nil, err
	}
	var markers []string
	for _, entry := range entries {
		ok, err := validMarker(dir, entry.Name())
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrSelectionChanged
		}
		markers = append(markers, entry.Name())
	}
	return markers, nil
}
