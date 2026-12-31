// Render the website, its documentation and the agent guide for one published alpha.
package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const repo = "https://github.com/skt-t1-byungi/winrei"

var alpha = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)-alpha\.([1-9][0-9]*)$`)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: release vX.Y.Z-alpha.N NEW_SITE_DIR")
		os.Exit(2)
	}
	if err := render(os.DirFS("."), os.Args[2], os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func checkVersion(version string) error {
	parts := alpha.FindStringSubmatch(version)
	if parts == nil {
		return fmt.Errorf("expected vX.Y.Z-alpha.N")
	}
	// Reject versions that cannot fit Windows file properties before
	// the release workflow starts either native build.
	for _, part := range parts[1:] {
		if _, err := strconv.ParseUint(part, 10, 16); err != nil {
			return fmt.Errorf("Windows file version components cannot exceed 65535")
		}
	}
	return nil
}

func render(root fs.FS, dst, version string) error {
	if err := checkVersion(version); err != nil {
		return err
	}
	// WalkDir follows its root. Reject a linked site before walking its entries.
	info, err := fs.Lstat(root, "site")
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("invalid site file site")
	}
	src, err := fs.Sub(root, "site")
	if err != nil {
		return err
	}
	if err := fs.WalkDir(src, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && !d.Type().IsRegular() {
			err = fmt.Errorf("invalid site file %s", p)
		}
		return err
	}); err != nil {
		return err
	}
	if err := os.Mkdir(dst, 0755); err != nil {
		return err
	}
	// Explicit allowlist. Keep source tools and private files out of Pages.
	for _, pattern := range []string{"page.js", "*.css", "img/*.webp", "img/*.png", "img/*.svg", "img/docs/*/*.webp", "fonts/*.woff2", "fonts/OFL.txt"} {
		files, err := fs.Glob(src, pattern)
		if err != nil || len(files) == 0 {
			return fmt.Errorf("missing %s", pattern)
		}
		for _, name := range files {
			data, err := fs.ReadFile(src, name)
			if err != nil {
				return err
			}
			if err := write(dst, name, data); err != nil {
				return err
			}
		}
	}
	if err := (&site{src: src, dst: dst, version: version}).pages(); err != nil {
		return err
	}
	return guide(src, dst, version)
}

// guide fills in what the agents that set WinRei up may download.
func guide(src fs.FS, dst, version string) error {
	const name = "install.md"
	raw, err := fs.ReadFile(src, name)
	if err != nil {
		return err
	}
	before, rest, ok := strings.Cut(string(raw), "<!-- distribution -->")
	_, after, end := strings.Cut(rest, "<!-- /distribution -->")
	if !ok || !end || strings.Contains(after, "<!-- distribution -->") {
		return fmt.Errorf("check distribution markers in %s", name)
	}
	base := repo + "/releases/download/" + version + "/"
	text := before + fmt.Sprintf(`Use the **%s** release for both computers.

- [Mac DMG](%sWinRei.dmg) · Developer ID signed and notarized
- [Windows setup](%sWinRei-Setup.exe) · **unsigned**. Windows may warn or block it.
- [Checksums](%sSHA256SUMS) · [Notices and Windows instructions](%sNOTICES.txt)

Check each file against SHA256SUMS before opening it. Stop on a mismatch or
if the OS blocks installation. A matching hash cannot identify the publisher.
Leave Windows setup to the user. Ask before replacing any existing app.
`, version, base, base, base, base) + after
	text = strings.ReplaceAll(text, "the locally built DMG", "the downloaded DMG")
	text = strings.ReplaceAll(text, repo+"/blob/main/", repo+"/blob/"+version+"/")
	return write(dst, name, []byte(text))
}

func write(dst, name string, data []byte) error {
	p := filepath.Join(dst, name)
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		return err
	}
	return os.WriteFile(p, data, 0644)
}
