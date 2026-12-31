package workspace

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

type config struct {
	Exclude      []string `yaml:"exclude"`
	Architecture string   `yaml:"architecture"`
}

func readConfig(root *os.Root, extra []string) (config, error) {
	var c config
	f, err := openRegular(root, "winrei.yaml")
	if err == nil {
		defer f.Close()
		const limit = 64 << 10
		b, err := io.ReadAll(io.LimitReader(f, limit+1))
		if err != nil {
			return c, err
		}
		d := yaml.NewDecoder(bytes.NewReader(b))
		d.KnownFields(true)
		// Decoder errors can contain arbitrary credential values. Never relay them.
		if len(b) > limit || d.Decode(&c) != nil || d.Decode(new(config)) != io.EOF {
			return c, errors.New("invalid winrei.yaml: expected one document with only exclude and architecture")
		}
		switch c.Architecture {
		case "", "x64", "arm64":
		default:
			return c, errors.New("unsupported winrei.yaml architecture (x64 or arm64 required)")
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return c, err
	}
	c.Exclude = append(c.Exclude, extra...)
	for i, s := range c.Exclude {
		s = strings.TrimSuffix(s, "/")
		if _, err := path.Match(s, ""); err != nil || !fs.ValidPath(s) || s == "." || strings.Contains(s, `\`) {
			return c, errors.New("invalid project-relative exclusion pattern")
		}
		c.Exclude[i] = s
	}
	return c, nil
}

// The reasons for leaving out a file that the user may expect on the PC.
const (
	sensitive          = "sensitive input"
	authentication     = "authentication material"
	gitIgnored         = "Git ignored"
	generatedOutput    = "platform dependencies or generated output"
	explicitlyExcluded = "explicit exclusion"
	platformMetadata   = "platform metadata"
)

// tempPrefix starts the name of a file that only exists while WinRei replaces
// another one, or after it was interrupted.
const tempPrefix = ".winrei-"

func privateDir(base string) bool {
	switch base {
	case ".git", ".hg", ".svn", ".ssh", ".gnupg", ".aws", ".azure", ".kube", ".docker":
		return true
	}
	return false
}

func (c config) exclude(name string, dir bool, permitted bool) string {
	base := strings.ToLower(path.Base(name))
	if privateDir(base) || strings.HasSuffix("/"+strings.ToLower(name), "/.config/gcloud") {
		return "metadata or credentials"
	}
	for _, s := range c.Exclude {
		if matched, _ := path.Match(s, name); matched {
			return explicitlyExcluded
		}
	}
	if dir {
		switch base {
		case "node_modules", ".venv", "__pycache__", ".pytest_cache", ".next", ".gradle", ".cache", ".vs", ".turbo", ".parcel-cache", ".swiftpm", ".build", "deriveddata", ".dsym":
			return generatedOutput
		}
		return ""
	}
	if strings.HasPrefix(base, tempPrefix) {
		return "temporary file"
	}
	switch base {
	case ".ds_store", "thumbs.db":
		return platformMetadata
	case ".netrc", ".git-credentials", ".npmrc", ".pypirc", "credentials.json", "id_rsa", "id_dsa", "id_ecdsa", "id_ed25519":
		return authentication
	}
	switch path.Ext(base) {
	case ".key", ".pfx", ".pem", ".p12", ".kdbx", ".jks", ".keystore", ".ppk":
		return authentication
	}
	if !permitted && (strings.HasPrefix(base, ".env") || strings.HasSuffix(base, ".env") || strings.HasPrefix(base, "secret.") || strings.HasPrefix(base, "secrets.") || base == "local.properties" || base == ".secrets") {
		return sensitive
	}
	return ""
}

// Also inspect tracked files with ordinary names. This is a conservative
// heuristic, not proof that a file contains no credentials. Retain a bounded
// overlap for signatures straddling read boundaries.
var keyHeader = regexp.MustCompile(`-----BEGIN (?:[A-Z0-9 ]{1,48} )?PRIVATE KEY-----`)
var secretAssignment = regexp.MustCompile(`(?i)\b(?:[a-z0-9_]*_)?(?:api[_-]?key|access[_-]?key|private[_-]?key|token|secret|password|passwd)["']?[ \t]{0,32}[:=][ \t\r\n]{0,64}["']?[^\s"'=]`)

var credentialURL = regexp.MustCompile(`(?i)(?:[a-z][a-z0-9+.-]{0,20}://[^/\s:@"']{1,80}:[^/\s@"']{1,100}@|authorization[ "'\t]{0,8}[:=][ "'\t]{0,8}(?:basic|bearer)\s+\S)`)

type detector struct {
	tail, folded       []byte
	sensitive, private bool
}

func (d *detector) Write(b []byte) (int, error) {
	data := append(d.tail, b...)
	d.private = d.private || keyHeader.Match(data)
	// Every accepted assignment and URL contains a literal separator.
	// Include the overlap so a split match cannot bypass the check.
	if !d.sensitive && (bytes.IndexByte(data, ':') >= 0 || bytes.IndexByte(data, '=') >= 0) {
		d.sensitive = d.likelySecret(data) && (secretAssignment.Match(data) || credentialURL.Match(data))
	}
	// URL limits count runes, so the 180 user/password characters alone
	// can take 720 bytes. Keep an entire possible match. Only authorization
	// allows arbitrary trailing whitespace. Keep 65 bytes of that run so it
	// cannot turn into a match for a different, bounded (<=64) separator.
	const overlap = 1024
	if len(data) > overlap {
		end := len(bytes.TrimRight(data, " \t\r\n\f"))
		data = data[:min(len(data), end+65)]
	}
	d.tail = append(data[:0], data[max(0, len(data)-overlap):]...)
	return len(b), nil
}

// Skip the two case-insensitive expressions on ordinary source code. Every
// match contains one of these fragments. Non-ASCII case folding (e.g. ſ or
// K) stays with regexp, including when a rune spans two reads.
func (d *detector) likelySecret(data []byte) bool {
	d.folded = append(d.folded[:0], data...)
	for i, b := range d.folded {
		if b >= 'A' && b <= 'Z' {
			d.folded[i] += 'a' - 'A'
		} else if b >= 0x80 {
			return true
		}
	}

	for _, part := range []string{"key", "token", "secret", "pass", "://", "authorization"} {
		if bytes.Contains(d.folded, []byte(part)) {
			return true
		}
	}
	return false
}
