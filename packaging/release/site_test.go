package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"html"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func read(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestAlpha(t *testing.T) {
	if err := checkVersion("v65535.65535.65535-alpha.65535"); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{
		"v0.1.0", "v0.1.0-alpha.0", "v0.1.0-alpha.01", "v0.1.0-alpha.1\n", "v0.1.0-alpha.1/../", "v0.1.0-alpha.1;exit",
		"v65536.1.0-alpha.1", "v0.65536.0-alpha.1", "v0.1.65536-alpha.1", "v0.1.0-alpha.65536",
	} {
		if checkVersion(s) == nil {
			t.Errorf("accepted %q", s)
		}
	}
}

func TestPages(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "public")
	const tag = "v0.1.0-alpha.2"
	if err := render(os.DirFS("../.."), dst, tag); err != nil {
		t.Fatal(err)
	}
	unsigned := map[string]*regexp.Regexp{
		"en": regexp.MustCompile(`isn’t signed yet`), "ko": regexp.MustCompile(`아직 서명이 없는`),
		"ja": regexp.MustCompile(`まだ署名のない`), "zh-Hans": regexp.MustCompile(`还没有签名`), "zh-Hant": regexp.MustCompile(`還沒有簽署`),
	}
	pages := map[string]string{}
	names := map[string]string{}
	texts := map[string]string{"install.md": string(read(t, filepath.Join(dst, "install.md")))}
	for _, lang := range languages {
		var words map[string]string
		if err := json.Unmarshal(read(t, "../../site/words/"+lang+".json"), &words); err != nil {
			t.Fatal(err)
		}
		names[lang] = words["name"]
		pages[home(lang)] = string(read(t, filepath.Join(dst, home(lang), "index.html")))
		for _, page := range docs {
			at := docPath(lang, page)
			pages[at] = string(read(t, filepath.Join(dst, at, "index.html")))
		}
		texts[home(lang)] = pages[home(lang)]
		if !unsigned[lang].MatchString(pages[docPath(lang, "install")]) {
			t.Errorf("the installation guide in %s doesn’t say that the setup file is unsigned", lang)
		}
	}
	files := []string{"WinRei.dmg", "WinRei-Setup.exe", "NOTICES.txt", "SHA256SUMS"}
	for name, text := range texts {
		for _, file := range files {
			if !strings.Contains(text, repo+"/releases/download/"+tag+"/"+file) {
				t.Errorf("%s missing %s", name, file)
			}
		}
	}
	if !strings.Contains(texts["install.md"], "not signed yet") {
		t.Error("install.md doesn’t say that the setup file is unsigned")
	}
	maps.Copy(texts, pages)
	for name, text := range texts {
		for _, bad := range []string{"No download", "source code only", "소스 코드로만", "/blob/main/", "{{", "ZgotmplZ", "<no value>"} {
			if strings.Contains(text, bad) {
				t.Errorf("stale %s in %s", bad, name)
			}
		}
	}
	// Only the address without a language chooses one, and every menu keeps the choice.
	for name, text := range pages {
		if strings.Contains(text, "navigator.languages") != (name == "") {
			t.Errorf("wrong language choice in %q", name)
		}
		if !strings.Contains(text, "localStorage.lang = event.target.lang") {
			t.Errorf("the menu of %q forgets the choice", name)
		}
	}
	// Every page names its language, itself and the same page in the others.
	for _, lang := range languages {
		check := func(at string, in func(lang string) string, more ...string) {
			root := cmp.Or(strings.Repeat("../", strings.Count(at, "/")), "./")
			want := []string{`<html lang="` + lang + `"`, `rel="canonical" href="https://winrei.byungi.dev/` + at + `"`,
				`og:image" content="https://winrei.byungi.dev/img/share-` + lang + `.png"`}
			if _, err := os.Stat("../../site/img/share-" + lang + ".png"); err != nil {
				t.Error(err)
			}
			for _, link := range more {
				want = append(want, strings.Replace(link, `href="`, `href="`+root, 1))
			}
			for _, other := range languages {
				here := ""
				if other == lang {
					here = ` aria-current="true"`
				}
				want = append(want, `hreflang="`+other+`" href="https://winrei.byungi.dev/`+in(other)+`"`,
					fmt.Sprintf(`<a href="%s%s" lang="%[3]s" hreflang="%[3]s"%s>%s</a>`, root, in(other), other, here, names[other]))
			}
			if lang != "en" && in("en") != "" && strings.Contains(pages[at], `href="`+root+`"`) {
				t.Errorf("%s links to the English home page", at)
			}
			for _, text := range want {
				if !strings.Contains(pages[at], text) {
					t.Errorf("no %s in %s", text, at)
				}
			}
		}
		check(home(lang), home)
		for i, page := range docs {
			links := []string{`class="logo" href="` + home(lang) + `"`, `<li><a href="` + docPath(lang, page) + `" aria-current="page">`}
			if i > 0 {
				links = append(links, `rel="prev" href="`+docPath(lang, docs[i-1])+`"`)
			}
			if i < len(docs)-1 {
				links = append(links, `rel="next" href="`+docPath(lang, docs[i+1])+`"`)
			}
			check(docPath(lang, page), func(lang string) string { return docPath(lang, page) }, links...)
		}
	}
	link := regexp.MustCompile(`(?:href|src|srcset)="([^"]*)"`)
	for _, name := range []string{"style.css", "docs.css"} {
		raw := read(t, filepath.Join(dst, name))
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
				if file, ok := strings.CutPrefix(target, repo+"/releases/download/"); ok && !slices.Contains(files, strings.TrimPrefix(file, tag+"/")) {
					t.Errorf("%s has a download that isn’t in the release: %s", at, target)
				}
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
	if err := json.Unmarshal(read(t, "../../site/fonts/characters.json"), &held); err != nil {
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
	labels := appLabels(t)
	for _, page := range docs {
		var tags, codes string
		var english [][]string // the buttons of each block
		for _, lang := range languages {
			raw := read(t, filepath.Join("../../site/docs", lang, page+".html"))
			var blocks []string
			for _, tag := range shape.FindAllString(string(raw), -1) {
				if tag = loose.ReplaceAllString(tag, ""); tag != "" {
					blocks = append(blocks, tag)
				}
			}
			// A sentence may name its commands in another order.
			var found []string
			for i, text := range block.Split(comment.ReplaceAllString(string(raw), ""), -1) {
				var buttons []string
				for _, m := range button.FindAllStringSubmatch(text, -1) {
					buttons = append(buttons, m[1])
				}
				if lang == languages[0] {
					english = append(english, buttons)
				}
				if i < len(english) {
					left := slices.Clone(english[i])
					for _, name := range buttons {
						same := func(other string) bool {
							return strings.HasSuffix(name, "…") == strings.HasSuffix(other, "…") && slices.ContainsFunc(labels[lang][strings.TrimSuffix(name, "…")], func(id string) bool {
								return slices.Contains(labels["en"][strings.TrimSuffix(other, "…")], id)
							})
						}
						if at := slices.IndexFunc(left, same); at >= 0 {
							left = slices.Delete(left, at, at+1)
						} else {
							t.Errorf("%s in %s names another button than in English, or none of the apps: %s", page, lang, name)
						}
					}
					if len(left) > 0 {
						t.Errorf("%s in %s lacks the buttons %q", page, lang, left)
					}
				}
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

// appLabels finds, by language and text, where the apps have a text. Every
// language has the same text at the same place.
func appLabels(t *testing.T) map[string]map[string][]string {
	list := map[string]map[string][]string{}
	add := func(lang, text, place string) {
		if list[lang] == nil {
			list[lang] = map[string][]string{}
		}
		text = strings.TrimSuffix(text, "…")
		list[lang][text] = append(list[lang][text], place)
	}
	host := string(read(t, "../../internal/host/locale/catalog_windows.go"))
	field := regexp.MustCompile(`(\w+):\s+"((?:[^"\\]|\\.)*)"`)
	for _, lang := range languages {
		_, text, _ := strings.Cut(host, `Tag: "`+lang+`"`)
		text, _, _ = strings.Cut(text, "\n}\n")
		for _, m := range field.FindAllStringSubmatch(text, -1) {
			add(lang, m[2], "host "+m[1])
		}
	}
	pair := regexp.MustCompile(`\bt\("((?:[^"\\]|\\.)*)", "((?:[^"\\]|\\.)*)"\)`) // t("Korean", "English")
	files, _ := filepath.Glob("../../internal/macui/*.go")
	for _, file := range files {
		if !strings.HasSuffix(file, "_test.go") {
			for _, m := range pair.FindAllStringSubmatch(string(read(t, file)), -1) {
				add("ko", m[1], m[2])
				add("en", m[2], m[2])
			}
		}
	}
	var words map[string]map[string]string
	if err := json.Unmarshal(read(t, "../../internal/macui/words.json"), &words); err != nil {
		t.Fatal(err)
	}
	for english, texts := range words {
		for lang, text := range texts {
			add(lang, text, english)
		}
	}
	return list
}

// Neither a file, a directory on the way nor a template may be a symlink.
func TestSymlinks(t *testing.T) {
	for _, link := range []string{"site", "site/img/docs", "site/img/private.webp", "site/docs.html", "site/docs/ja/use.html", "site/words/ja.json"} {
		src := fstest.MapFS{link: {Mode: fs.ModeSymlink, Data: []byte("private")}}
		err := render(src, filepath.Join(t.TempDir(), "public"), "v0.1.0-alpha.2")
		if err == nil || !strings.Contains(err.Error(), "invalid site file") {
			t.Errorf("expected rejection of %s, got %v", link, err)
		}
	}
}
