// Package workspace selects and verifies the Mac working tree. All source
// paths are slash-separated and relative to an explicitly chosen directory.
package workspace

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"

	"golang.org/x/text/unicode/norm"
)

// Options is supplied by the trusted client. Only exclusions and desired
// architecture can come from project configuration. A grant may be transient
// or saved by the caller in local user settings.
type Options struct {
	Root, MacID, DeviceID string
	Exclude               []string
	Grants                []Grant
	UseMac                []Conflict
}

type Grant struct{ WorkspaceID, Path string }
type Exclusion struct{ Path, Reason string }
type File struct {
	Path, SHA256 string
	Size         int64
}
type Manifest struct {
	WorkspaceID, InputID, Architecture string
	Files                              []File
	Excluded                           []Exclusion
}

// Preview has no peer or state-store side effects. Omitting both identities
// requests an unprivileged preview, for which no exceptions are valid.
func Preview(ctx context.Context, opts Options) (Manifest, error) {
	source, err := project(opts.Root)
	if err != nil {
		return Manifest{}, err
	}
	root, err := os.OpenRoot(source)
	if err != nil {
		return Manifest{}, err
	}
	defer root.Close()
	return scan(ctx, root, opts)
}

func scan(ctx context.Context, root *os.Root, opts Options) (Manifest, error) {
	var m Manifest
	opened, err := root.Stat(".")
	if err != nil {
		return Manifest{}, err
	}
	current, err := os.Stat(root.Name())
	if err != nil || !os.SameFile(opened, current) {
		return Manifest{}, errors.New("project directory changed before scan")
	}
	if opts.MacID != "" || opts.DeviceID != "" {
		m.WorkspaceID, err = identity(root.Name(), opts.MacID, opts.DeviceID)
		if err != nil {
			return Manifest{}, err
		}
	}
	cfg, err := readConfig(root, opts.Exclude)
	if err != nil {
		return Manifest{}, err
	}
	m.Architecture = cfg.Architecture
	git, err := gitFiles(ctx, root.Name())
	if err != nil {
		return Manifest{}, err
	}
	seen := names{}
	err = fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if name == "." {
			return nil
		}
		if path.Base(name) == ".git" && name != ".git" {
			return fmt.Errorf("exclude the nested repository %q or select it as a separate project", path.Dir(name))
		}
		permitted := m.WorkspaceID != "" && slices.Contains(opts.Grants, Grant{m.WorkspaceID, name})
		reason := cfg.exclude(name, d.IsDir(), permitted)
		if reason == "" && git != nil && !git[norm.NFC.String(name)] {
			reason = "Git ignored"
		}
		if reason == "" {
			if err := seen.add(name); err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			if !d.Type().IsRegular() {
				return fmt.Errorf("exclude unsupported link or special file %q before transfer", name)
			}
			var check detector
			file, err := fingerprint(ctx, root, name, &check)
			if err != nil {
				return err
			}
			switch {
			case check.private:
				reason = "authentication material"
			case check.sensitive && !permitted:
				reason = "sensitive input"
			default:
				m.Files = append(m.Files, file)
				return nil
			}
		}
		m.Excluded = append(m.Excluded, Exclusion{name, reason})
		if d.IsDir() {
			return fs.SkipDir
		}
		return nil
	})
	if err != nil {
		return Manifest{}, err
	}
	m.InputID = InputID(m.Files)
	return m, nil
}

// InputID identifies ordered manifest contents independently of mtimes.
func InputID(files []File) string {
	h := sha256.New()
	for _, file := range files {
		fmt.Fprintf(h, "%q %d %s\n", file.Path, file.Size, file.SHA256)
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func openRegular(root *os.Root, name string) (*os.File, error) {
	before, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular source file %q", name)
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	after, err := f.Stat()
	if err != nil || !os.SameFile(before, after) {
		f.Close()
		return nil, errors.New("source changed while opening file")
	}
	return f, nil
}

type cancellable struct {
	ctx context.Context
	io.Reader
}

func (r cancellable) Read(b []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(b)
}

func fingerprint(ctx context.Context, root *os.Root, name string, copyTo io.Writer) (File, error) {
	src, err := openRegular(root, name)
	if err != nil {
		return File{}, err
	}
	defer src.Close()
	h := sha256.New()
	size, err := io.Copy(io.MultiWriter(h, copyTo), cancellable{ctx, src})
	if err != nil {
		return File{}, err
	}
	return File{name, fmt.Sprintf("%x", h.Sum(nil)), size}, nil
}
