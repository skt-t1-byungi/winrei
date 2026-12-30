package main

import (
	"cmp"
	"encoding/json"
	"html"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestAlpha(t *testing.T) {
	for _, s := range []string{"v0.1.0", "v0.1.0-alpha.0", "v0.1.0-alpha.01", "v0.1.0-alpha.1\n", "v0.1.0-alpha.1/../", "v0.1.0-alpha.1;exit"} {
		if alpha.MatchString(s) {
			t.Errorf("accepted %q", s)
		}
	}
}

func TestPages(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "public")
	const tag = "v0.1.0-alpha.2"
	if err := render("../../site", dst, tag); err != nil {
		t.Fatal(err)
	}
	unsigned := map[string]string{"en": "unsigned", "ko": "서명", "ja": "署名", "zh-Hans": "签名", "zh-Hant": "簽署"}
	pages := map[string]string{}
	for _, lang := range languages {
		pages[home(lang)] = ""
		for _, page := range docs {
			pages[docPath(lang, page)] = ""
		}
	}
	for at := range pages {
		raw, err := os.ReadFile(filepath.Join(dst, at, "index.html"))
		if err != nil {
			t.Fatal(err)
		}
		pages[at] = string(raw)
	}
	guide, err := os.ReadFile(filepath.Join(dst, "install.md"))
	if err != nil {
		t.Fatal(err)
	}
	texts := map[string]string{"install.md": string(guide)}
	for _, lang := range languages {
		texts[home(lang)] = pages[home(lang)]
		if !strings.Contains(pages[home(lang)], unsigned[lang]) || !strings.Contains(pages[docPath(lang, "install")], unsigned[lang]) {
			t.Errorf("missing unsigned warning in %s", lang)
		}
	}
	for name, text := range texts {
		for _, file := range []string{"WinRei.dmg", "WinRei-Setup.exe", "NOTICES.txt", "SHA256SUMS"} {
			if !strings.Contains(text, repo+"/releases/download/"+tag+"/"+file) {
				t.Errorf("%s missing %s", name, file)
			}
		}
	}
	link := regexp.MustCompile(`(?:href|src)="([^"]*)"`)
	for at, text := range pages {
		for _, bad := range []string{"No download", "source code only", "소스 코드로만", "/blob/main/", "<!-- distribution", "locally built", "ZgotmplZ", "<no value>"} {
			if strings.Contains(text, bad) {
				t.Errorf("stale %s in %s", bad, at)
			}
		}
		for _, m := range link.FindAllStringSubmatch(text, -1) {
			target, id, _ := strings.Cut(html.UnescapeString(m[1]), "#")
			if strings.Contains(target, ":") {
				if strings.HasPrefix(target, repo+"/blob/") && strings.Contains(target, "/docs/") {
					t.Errorf("%s doesn’t use the documentation of the site: %s", at, target)
				}
				continue
			}
			to := path.Join("/", at, target)
			if target == "" || strings.HasSuffix(target, "/") {
				to = strings.TrimPrefix(strings.TrimSuffix(to, "/")+"/", "/")
				if other, ok := pages[to]; !ok || id != "" && !strings.Contains(other, `id="`+id+`"`) {
					t.Errorf("%s links to %s", at, m[1])
				}
			} else if _, err := os.Stat(filepath.Join(dst, to)); err != nil {
				t.Errorf("%s: %v", at, err)
			}
		}
	}
	// The title fonts hold what the titles use and nothing else.
	var held map[string]string
	if raw, err := os.ReadFile("../../site/fonts/characters.json"); err != nil {
		t.Fatal(err)
	} else if err := json.Unmarshal(raw, &held); err != nil {
		t.Fatal(err)
	}
	title := regexp.MustCompile(`(?s)<h[1-3][ >].*?</h[1-3]>|data-display>[^<]*`)
	markup := regexp.MustCompile(`(?s)<.*?>|.*>`)
	for _, lang := range languages {
		font := held[cmp.Or(map[string]string{"en": "ko"}[lang], lang)]
		used := strings.Join(title.FindAllString(pages[home(lang)], -1), "")
		for _, page := range docs {
			top, _, _ := strings.Cut(pages[docPath(lang, page)], "</h1>")
			used += top[strings.LastIndex(top, "<h1>"):]
		}
		for _, c := range markup.ReplaceAllString(used, "") {
			if c > 0x2E80 && !strings.ContainsRune(font, c) {
				t.Errorf("no %c in the title font of %s", c, lang)
			}
		}
	}
	// A guide says the same in every language, with the same code.
	shape := regexp.MustCompile(`</?[a-z][^>]*>|\{\{.*?\}\}`)
	loose := regexp.MustCompile(`"[^"]*"\}\}|</?(b|br|a|strong|code)[ >].*`)
	code := regexp.MustCompile(`(?s)<code>.*?</code>`)
	comment := regexp.MustCompile(`<i>.*?</i>`)
	button := regexp.MustCompile(`<b>(.*?)</b>`)
	var apps strings.Builder // their source, which holds every button
	for _, pattern := range []string{"../../internal/macui/*.go", "../../internal/macui/words.json", "../../internal/host/locale/catalog_windows.go"} {
		files, _ := filepath.Glob(pattern)
		for _, file := range files {
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			apps.Write(raw)
		}
	}
	for _, page := range docs {
		var tags, codes string
		for _, lang := range languages {
			raw, err := os.ReadFile(filepath.Join("../../site/docs", lang, page+".html"))
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range button.FindAllStringSubmatch(string(raw), -1) {
				if name := strings.TrimSuffix(m[1], "…"); !strings.Contains(apps.String(), `"`+name) {
					t.Errorf("%s in %s names a button that no app has: %s", page, lang, name)
				}
			}
			var blocks []string
			for _, tag := range shape.FindAllString(string(raw), -1) {
				if tag = loose.ReplaceAllString(tag, ""); tag != "" {
					blocks = append(blocks, tag)
				}
			}
			found := code.FindAllString(comment.ReplaceAllString(string(raw), ""), -1)
			slices.Sort(found)
			if lang == languages[0] {
				tags, codes = strings.Join(blocks, "\n"), strings.Join(found, "\n")
			} else if tags != strings.Join(blocks, "\n") || codes != strings.Join(found, "\n") {
				t.Errorf("%s has other blocks or code in %s", page, lang)
			}
		}
	}
	for _, file := range []string{"README.md", "fonts/build.py", "fonts/characters.json", "landing.html", "docs.html", "words", ".git"} {
		if _, err := os.Stat(filepath.Join(dst, file)); !os.IsNotExist(err) {
			t.Errorf("unexpected %s", file)
		}
	}
}
