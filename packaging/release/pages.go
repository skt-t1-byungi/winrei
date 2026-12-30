package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/image/webp"
)

// The website is written in these languages. English is at its root.
var languages = []string{"en", "ko", "ja", "zh-Hans", "zh-Hant"}

// docs are the pages of the documentation in reading order. The first one is
// at docs/ itself.
var docs = []string{"install", "use", "commands", "manage", "troubleshooting", "security"}

func home(lang string) string {
	if lang == languages[0] {
		return ""
	}
	return strings.ToLower(lang) + "/"
}

func docPath(lang, page string) string {
	if page == docs[0] {
		return home(lang) + "docs/"
	}
	return home(lang) + "docs/" + page + "/"
}

type link struct {
	Tag, ID, Path string
	Name, Title   template.HTML
	Here          bool
}

var (
	heading = regexp.MustCompile(`(?s)<h1>(.+?)</h1>\s*<p class="intro">(.+?)</p>`)
	section = regexp.MustCompile(`<h2 id="([^"]+)">(.+?)</h2>`)
)

// site renders its templates for one version. The words are ours and may hold
// markup.
type site struct {
	src, dst, version string
	words             map[string]map[string]template.HTML
}

func (s *site) pages() error {
	s.words = map[string]map[string]template.HTML{}
	for _, lang := range languages {
		raw, err := os.ReadFile(filepath.Join(s.src, "words", lang+".json"))
		if err != nil {
			return err
		}
		var words map[string]template.HTML
		if err := json.Unmarshal(raw, &words); err != nil {
			return fmt.Errorf("%s: %w", lang, err)
		}
		s.words[lang] = words
		for _, key := range slices.AppendSeq(slices.Clone(docs), maps.Keys(s.words[languages[0]])) {
			if words[key] == "" {
				return fmt.Errorf("no word %q in %s", key, lang)
			}
		}
	}
	for _, lang := range languages {
		at := home(lang)
		data := map[string]any{"Path": at, "Languages": s.versions(lang, home)}
		if err := s.page(lang, at, "landing.html", data); err != nil {
			return err
		}
		for i := range docs {
			if err := s.doc(lang, i); err != nil {
				return err
			}
		}
	}
	return nil
}

// versions are the same page in all languages.
func (s *site) versions(here string, at func(lang string) string) (list []link) {
	for _, lang := range languages {
		list = append(list, link{Tag: lang, Path: at(lang), Name: s.words[lang]["name"], Here: lang == here})
	}
	return
}

// doc puts a text of docs/ in the frame that all of them share. It starts
// with its title and a sentence that introduces it.
func (s *site) doc(lang string, i int) error {
	at := docPath(lang, docs[i])
	body, err := s.execute(lang, at, filepath.Join("docs", lang, docs[i]+".html"), nil)
	if err != nil {
		return err
	}
	body = bytes.ReplaceAll(body, []byte("<pre>"), []byte(`<pre tabindex="0">`)) // Safari can't scroll them by keyboard otherwise
	top, end := heading.FindSubmatch(body), heading.FindIndex(body)
	if top == nil {
		return fmt.Errorf("%s: missing title or introduction", at)
	}
	var pages, sections []link
	for _, p := range docs {
		pages = append(pages, link{Path: docPath(lang, p), Name: s.words[lang][p], Here: p == docs[i]})
	}
	for _, m := range section.FindAllSubmatch(body, -1) {
		sections = append(sections, link{ID: string(m[1]), Title: template.HTML(m[2])})
	}
	data := map[string]any{"Path": at, "Title": template.HTML(top[1]), "Intro": template.HTML(top[2]),
		"Languages": s.versions(lang, func(l string) string { return docPath(l, docs[i]) }),
		"Pages":     pages, "Sections": sections, "Top": template.HTML(body[:end[1]]), "Body": template.HTML(body[end[1]:])}
	if i > 0 {
		data["Previous"] = pages[i-1]
	}
	if i+1 < len(docs) {
		data["Next"] = pages[i+1]
	}
	return s.page(lang, at, "docs.html", data)
}

func (s *site) page(lang, at, name string, data any) error {
	out, err := s.execute(lang, at, name, data)
	if err != nil {
		return err
	}
	return write(s.dst, at+"index.html", out)
}

// execute runs a template for the page at this path. landing.html defines the
// parts that both frames use.
func (s *site) execute(lang, at, name string, data any) ([]byte, error) {
	root := cmp.Or(strings.Repeat("../", strings.Count(at, "/")), "./")
	source := repo + "/blob/" + s.version + "/"
	t, err := template.New("").Funcs(template.FuncMap{
		"lang":    func() string { return lang },
		"code":    func() string { return strings.ToLower(lang) },
		"root":    func() string { return root },
		"home":    func() string { return root + home(lang) },
		"page":    func(p string) string { return root + docPath(lang, p) },
		"repo":    func(p string) string { return source + p },
		"file":    func(f string) string { return repo + "/releases/download/" + s.version + "/" + f },
		"version": func() string { return s.version },
		"word": func(key string) (template.HTML, error) {
			if text := s.words[lang][key]; text != "" {
				return text, nil
			}
			return "", fmt.Errorf("no word %q in %s", key, lang)
		},
		// shot shows a window of the apps in the language of the page.
		"shot": func(name, alt string) (template.HTML, error) {
			img := path.Join("img/docs", strings.ToLower(lang), name+".webp")
			f, err := os.Open(filepath.Join(s.dst, img))
			if err != nil {
				return "", err
			}
			defer f.Close()
			size, err := webp.DecodeConfig(f)
			return template.HTML(fmt.Sprintf(`<a class="shot" href="%[1]s%[2]s"><img src="%[1]s%[2]s" width="%d" height="%d" loading="lazy" alt="%s"></a>`,
				root, img, size.Width/2, size.Height/2, html.EscapeString(alt))), err
		},
	}).ParseFiles(filepath.Join(s.src, "landing.html"), filepath.Join(s.src, name))
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := t.ExecuteTemplate(&out, filepath.Base(name), data); err != nil {
		return nil, fmt.Errorf("%s in %s: %w", name, lang, err)
	}
	return out.Bytes(), nil
}
