package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"html"
	"maps"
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
	unsigned := map[string]*regexp.Regexp{
		"en": regexp.MustCompile(`is unsigned|isn’t signed|\*\*unsigned\*\*`), "ko": regexp.MustCompile(`서명되지 않아|서명이 없습니다`),
		"ja": regexp.MustCompile(`署名がありません`), "zh-Hans": regexp.MustCompile(`没有签名`), "zh-Hant": regexp.MustCompile(`未經簽署`),
	}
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
		if !unsigned[lang].MatchString(pages[home(lang)]) || !unsigned[lang].MatchString(pages[docPath(lang, "install")]) {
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
	if !unsigned["en"].MatchString(texts["install.md"]) {
		t.Error("missing unsigned warning in install.md")
	}
	maps.Copy(texts, pages)
	for name, text := range texts {
		for _, bad := range []string{"No download", "source code only", "소스 코드로만", "/blob/main/", "<!-- distribution", "locally built", "ZgotmplZ", "<no value>"} {
			if strings.Contains(text, bad) {
				t.Errorf("stale %s in %s", bad, name)
			}
		}
	}
	// Every page names its language, itself and the same page in the others.
	for _, lang := range languages {
		check := func(at string, in func(lang string) string) {
			root := cmp.Or(strings.Repeat("../", strings.Count(at, "/")), "./")
			want := []string{`<html lang="` + lang + `"`, `rel="canonical" href="https://winrei.byungi.dev/` + at + `"`}
			for _, other := range languages {
				here := ""
				if other == lang {
					here = ` aria-current="true"`
				}
				want = append(want, `hreflang="`+other+`" href="https://winrei.byungi.dev/`+in(other)+`"`,
					fmt.Sprintf(`<a href="%s%s" lang="%[3]s" hreflang="%[3]s"%s>%s</a>`, root, in(other), other, here, word(t, other, "name")))
			}
			for _, text := range want {
				if !strings.Contains(pages[at], text) {
					t.Errorf("no %s in %s", text, at)
				}
			}
		}
		check(home(lang), home)
		for _, page := range docs {
			check(docPath(lang, page), func(lang string) string { return docPath(lang, page) })
		}
	}
	link := regexp.MustCompile(`(?:href|src|srcset)="([^"]*)"`)
	for _, name := range []string{"style.css", "docs.css"} {
		raw, err := os.ReadFile(filepath.Join(dst, name))
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range regexp.MustCompile(`url\(([^"')]+)\)`).FindAllStringSubmatch(string(raw), -1) {
			if _, err := os.Stat(filepath.Join(dst, m[1])); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
	}
	for at, text := range pages {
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
	markup := regexp.MustCompile(`(?s)<.*?>|^data-display>`)
	titles := map[string]string{}
	for _, lang := range languages {
		var used string
		for _, text := range title.FindAllString(pages[home(lang)], -1) {
			used += markup.ReplaceAllString(text, "")
		}
		for _, page := range docs {
			top, _, _ := strings.Cut(pages[docPath(lang, page)], "</h1>")
			used += top[strings.LastIndex(top, "<h1>")+len("<h1>"):]
		}
		titles[cmp.Or(map[string]string{"en": "ko"}[lang], lang)] += used
	}
	for lang, used := range titles {
		for _, c := range used + held[lang] {
			if c > 0x2E80 && strings.ContainsRune(used, c) != strings.ContainsRune(held[lang], c) {
				t.Errorf("run site/fonts/build.py: %c in the titles or the font of %s only", c, lang)
			}
		}
	}
	// A guide says the same in every language, with the same code.
	shape := regexp.MustCompile(`</?[a-z][^>]*>|\{\{.*?\}\}`)
	loose := regexp.MustCompile(`"[^"]*"\}\}|</?(b|br|a|strong|code)[ >].*`)
	target := regexp.MustCompile(`href="(?:\{\{.*?\}\}|[^"{])*"`)
	code := regexp.MustCompile(`(?s)<code>.*?</code>`)
	comment := regexp.MustCompile(`<i>.*?</i>`)
	button := regexp.MustCompile(`<b>(.*?)</b>`)
	block := regexp.MustCompile(`<(?:p|li|tr|pre|summary)[ >]`)
	buttons := appWords(t)
	for _, page := range docs {
		var tags, codes string
		for _, lang := range languages {
			raw, err := os.ReadFile(filepath.Join("../../site/docs", lang, page+".html"))
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range button.FindAllStringSubmatch(string(raw), -1) {
				if name := m[1]; !strings.Contains(buttons[lang], `"`+name+`"`) && !strings.Contains(buttons[lang], `"`+name+`…"`) {
					t.Errorf("%s in %s names a button that the apps don’t have: %s", page, lang, name)
				}
			}
			var blocks []string
			for _, tag := range shape.FindAllString(string(raw), -1) {
				if tag = loose.ReplaceAllString(tag, ""); tag != "" {
					blocks = append(blocks, tag)
				}
			}
			// A sentence may name its commands in another order.
			var found []string
			for _, text := range block.Split(comment.ReplaceAllString(string(raw), ""), -1) {
				codes := append(code.FindAllString(text, -1), target.FindAllString(text, -1)...)
				slices.Sort(codes)
				found = append(found, strings.Join(codes, " "))
			}
			if lang == languages[0] {
				tags, codes = strings.Join(blocks, "\n"), strings.Join(found, "\n")
			} else if tags != strings.Join(blocks, "\n") || codes != strings.Join(found, "\n") {
				t.Errorf("%s has other blocks, code or links in %s", page, lang)
			}
		}
	}
	for _, file := range []string{"README.md", "fonts/build.py", "fonts/characters.json", "landing.html", "docs.html", "words", ".git"} {
		if _, err := os.Stat(filepath.Join(dst, file)); !os.IsNotExist(err) {
			t.Errorf("unexpected %s", file)
		}
	}
}

// appWords has the texts of both apps by language, each in quotes.
func appWords(t *testing.T) map[string]string {
	read := func(name string) string {
		raw, err := os.ReadFile(filepath.Join("../../internal", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	list := map[string]string{}
	host := read("host/locale/catalog_windows.go")
	for _, lang := range languages {
		_, text, _ := strings.Cut(host, `Tag: "`+lang+`"`)
		list[lang], _, _ = strings.Cut(text, "\n}\n")
	}
	pair := regexp.MustCompile(`\bt\(("(?:[^"\\]|\\.)*"), ("(?:[^"\\]|\\.)*")\)`) // t("Korean", "English")
	files, _ := filepath.Glob("../../internal/macui/*.go")
	for _, file := range files {
		if !strings.HasSuffix(file, "_test.go") {
			for _, m := range pair.FindAllStringSubmatch(read("macui/"+filepath.Base(file)), -1) {
				list["ko"] += m[1]
				list["en"] += m[2]
			}
		}
	}
	var words map[string]map[string]string
	if err := json.Unmarshal([]byte(read("macui/words.json")), &words); err != nil {
		t.Fatal(err)
	}
	for _, texts := range words {
		for lang, text := range texts {
			list[lang] += `"` + text + `"`
		}
	}
	return list
}

// Neither a file, a directory on the way nor a template may be a symlink.
func TestSymlinks(t *testing.T) {
	src := filepath.Join(t.TempDir(), "site")
	if err := os.CopyFS(src, os.DirFS("../../site")); err != nil {
		t.Fatal(err)
	}
	if err := render(src, filepath.Join(t.TempDir(), "public"), "v0.1.0-alpha.2"); err != nil {
		t.Fatal(err)
	}
	for link, to := range map[string]string{"img/docs/private": "ja", "img/private.webp": "docs/ja/pc-code.webp", "docs.html": "landing.html", "docs/ja/use.html": "manage.html", "words/ja.json": "ko.json"} {
		link := filepath.Join(src, link)
		old, _ := os.ReadFile(link)
		os.Remove(link)
		if err := os.Symlink(to, link); err != nil {
			t.Fatal(err)
		}
		if err := render(src, filepath.Join(t.TempDir(), "public"), "v0.1.0-alpha.2"); err == nil || !strings.Contains(err.Error(), "invalid site file") {
			t.Errorf("published %s: %v", link, err)
		}
		os.Remove(link)
		if old != nil {
			if err := os.WriteFile(link, old, 0644); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func word(t *testing.T, lang, key string) string {
	raw, err := os.ReadFile("../../site/words/" + lang + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var words map[string]string
	if err := json.Unmarshal(raw, &words); err != nil {
		t.Fatal(err)
	}
	return words[key]
}
