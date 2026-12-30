// Render the two download pages and the agent guide for one published alpha.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const repo = "https://github.com/skt-t1-byungi/winrei"

var alpha = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)-alpha\.[1-9][0-9]*$`)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: release vX.Y.Z-alpha.N NEW_SITE_DIR")
		os.Exit(2)
	}
	if err := render("site", os.Args[2], os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func render(src, dst, version string) error {
	if !alpha.MatchString(version) {
		return fmt.Errorf("expected vX.Y.Z-alpha.N")
	}
	if err := os.Mkdir(dst, 0755); err != nil {
		return err
	}
	// Explicit allowlist. Keep source tools, private files and symlinks out of Pages.
	for _, pattern := range []string{"page.js", "style.css", "img/*.webp", "img/*.png", "img/*.svg", "fonts/*.woff2", "fonts/OFL.txt"} {
		files, err := filepath.Glob(filepath.Join(src, pattern))
		if err != nil || len(files) == 0 {
			return fmt.Errorf("missing %s", pattern)
		}
		for _, p := range files {
			if st, err := os.Lstat(p); err != nil || !st.Mode().IsRegular() {
				return fmt.Errorf("invalid site asset %s", p)
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			name, err := filepath.Rel(src, p)
			if err != nil {
				return err
			}
			if err := write(dst, name, data); err != nil {
				return err
			}
		}
	}
	base := repo + "/releases/download/" + version + "/"
	for _, name := range []string{"index.html", "ko/index.html", "install.md"} {
		raw, err := os.ReadFile(filepath.Join(src, name))
		if err != nil {
			return err
		}
		text := string(raw)
		before, rest, ok := strings.Cut(text, "<!-- distribution -->")
		_, after, end := strings.Cut(rest, "<!-- /distribution -->")
		if !ok || !end || strings.Contains(after, "<!-- distribution -->") {
			return fmt.Errorf("check distribution markers in %s", name)
		}
		if name == "install.md" {
			text = before + fmt.Sprintf(`Use the **%s** release for both computers.

- [Mac DMG](%sWinRei.dmg) · Developer ID signed and notarized
- [Windows setup](%sWinRei-Setup.exe) · **unsigned**. Windows may warn or block it.
- [Checksums](%sSHA256SUMS) · [Notices and Windows instructions](%sNOTICES.txt)

Check each file against SHA256SUMS before opening it. Stop on a mismatch or
if the OS blocks installation. A matching hash cannot identify the publisher.
Leave Windows setup to the user. Ask before replacing any existing app.
`, version, base, base, base, base) + after
			text = strings.ReplaceAll(text, "the locally built DMG", "the downloaded DMG")
		} else {
			labels := []string{"Download for Mac", "Download for Windows", "The Windows installer is unsigned. Windows may warn or block it.", "Notices"}
			if name == "ko/index.html" {
				labels = []string{"Mac 다운로드", "Windows 다운로드", "Windows 설치 파일은 서명되지 않아 경고가 표시되거나 실행이 차단될 수 있습니다.", "라이선스 및 안내"}
			}
			text = before + fmt.Sprintf(`<p>%s · <a href="%sSHA256SUMS">SHA-256</a> · <a href="%sNOTICES.txt">%s</a><br>%s</p>`, version, base, base, labels[3], labels[2]) + after
			for i, anchor := range []string{"mac-app-cli-and-skill", "windows-host"} {
				link := regexp.MustCompile(regexp.QuoteMeta(repo+"/blob/main/CONTRIBUTING.md#"+anchor) + `">[^<]+</a>`)
				if len(link.FindAllStringIndex(text, -1)) != 2 {
					return fmt.Errorf("expected two %s links in %s", anchor, name)
				}
				file := []string{"WinRei.dmg", "WinRei-Setup.exe"}[i]
				text = link.ReplaceAllLiteralString(text, base+file+`">`+labels[i]+"</a>")
			}
		}
		text = strings.ReplaceAll(text, repo+"/blob/main/", repo+"/blob/"+version+"/")
		if err := write(dst, name, []byte(text)); err != nil {
			return err
		}
	}
	return nil
}

func write(dst, name string, data []byte) error {
	p := filepath.Join(dst, name)
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		return err
	}
	return os.WriteFile(p, data, 0644)
}
