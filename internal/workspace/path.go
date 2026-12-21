package workspace

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/skt-t1-byungi/winrei/internal/projectpath"

	"golang.org/x/text/unicode/norm"
)

// ID scopes ownership and sensitive-input permissions to the approved Mac,
// target and exact checkout. Never widen a subdirectory to the repository.
func ID(opts Options) (string, error) {
	root, err := project(opts.Root)
	if err != nil {
		return "", err
	}
	return identity(root, opts.MacID, opts.DeviceID)
}

func identity(root, mac, device string) (string, error) {
	if mac == "" || device == "" {
		return "", errors.New("workspace requires paired Mac and device identities")
	}
	info, err := os.Stat(root)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%q %q %q %q", root, checkout(info), mac, device))), nil
}

func project(name string) (string, error) {
	if name == "" {
		return "", errors.New("select a project directory")
	}
	abs, err := filepath.Abs(name)
	if err != nil {
		return "", err
	}
	root, err := projectpath.Resolve(abs)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(root)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", errors.New("project root must be a directory")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	// os.SameFile covers case-insensitive volumes and symlink aliases.
	for p := home; ; p = filepath.Dir(p) {
		if fi, e := os.Stat(p); e == nil && os.SameFile(fi, info) {
			return "", errors.New("select a project below the home directory or another dedicated folder")
		}
		if p == filepath.Dir(p) {
			break
		}
	}
	if strings.Contains("/"+strings.ToLower(filepath.ToSlash(root))+"/", "/.config/gcloud/") {
		return "", errors.New("cannot select a credential directory as the source")
	}
	for _, part := range strings.Split(filepath.ToSlash(root), "/") {
		if privateDir(strings.ToLower(part)) {
			return "", errors.New("cannot select metadata or a credential directory as the source")
		}
	}
	return root, nil
}

// Check every prefix, including directory-only collisions such as UI/a vs ui/b.
// Reject ambiguous names even when the local volume distinguishes them.
type names map[string]string

func (n names) add(name string) error {
	if !fs.ValidPath(name) || name == "." || !utf8.ValidString(name) {
		return fmt.Errorf("invalid relative source path %q", name)
	}
	for p := name; p != "."; p = path.Dir(p) {
		key := strings.ToUpper(norm.NFC.String(p))
		if prev, ok := n[key]; ok {
			if prev != p {
				return fmt.Errorf("Windows name collision between %q and %q", prev, p)
			}
			break
		}
		part := path.Base(p)
		base, _, _ := strings.Cut(strings.ToUpper(part), ".")
		base = strings.TrimRight(base, " ")
		reserved := base == "NUL" || base == "AUX" || base == "PRN" || base == "CON" || base == "CONIN$" || base == "CONOUT$"
		if strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT") {
			reserved = utf8.RuneCountInString(base) == 4 && strings.Contains("123456789¹²³", base[3:])
		}
		if reserved || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") || strings.ContainsAny(part, `<>:"\|?*`) || strings.IndexFunc(part, func(r rune) bool { return r < 32 }) >= 0 || len(utf16.Encode([]rune(part))) > 255 {
			return fmt.Errorf("path %q cannot be represented on Windows", name)
		}
		n[key] = p
	}
	return nil
}

// CheckFilePaths applies the source name rules to a complete wire manifest.
// Reject duplicate entries and paths that are simultaneously files and parents.
func CheckFilePaths(files []File) error {
	seen, leaves := names{}, map[string]bool{}
	for _, f := range files {
		if leaves[f.Path] {
			return errors.New("duplicate file")
		}
		if err := seen.add(f.Path); err != nil {
			return err
		}
		leaves[f.Path] = true
	}
	for name := range leaves {
		for p := path.Dir(name); p != "."; p = path.Dir(p) {
			if leaves[p] {
				return errors.New("file is also a directory")
			}
		}
	}
	return nil
}
