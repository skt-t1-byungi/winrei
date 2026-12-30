package locale

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/image/font/sfnt"
)

func TestCatalog(t *testing.T) {
	seen := map[string]bool{}
	for _, tag := range Tags() {
		m := For(tag)
		if tag == "" || seen[tag] || !Valid(tag) || m.Tag != tag {
			t.Fatal("invalid or duplicate tag", tag)
		}
		seen[tag] = true
		v := reflect.ValueOf(*m)
		for i := 0; i < v.NumField(); i++ {
			text := v.Field(i).String()
			if strings.TrimSpace(text) == "" {
				t.Errorf("%s: missing %s", tag, v.Type().Field(i).Name)
			}
			for _, verb := range []string{"%s", "%d"} {
				if strings.Count(text, verb) != strings.Count(reflect.ValueOf(english).Field(i).String(), verb) {
					t.Errorf("%s: %s in %s", tag, verb, v.Type().Field(i).Name)
				}
			}
		}
	}
	if !Valid("") || Valid("unknown") || For("unknown") != &english || For("KO_kr") != &korean {
		t.Fatal("Windows default or fallback")
	}
	for tag, want := range map[string]*Text{"ja-JP": &japanese, "zh-CN": &simplified, "zh-SG": &simplified, "zh-TW": &traditional, "zh-HK": &traditional, "zh-MO": &traditional} {
		if For(tag) != want {
			t.Error(tag, For(tag).Tag)
		}
	}
	if For("fr-FR", "ja-JP") != &japanese {
		t.Error("ignored the second language of Windows")
	}
}

// A title may hold any of the texts.
func TestTitleFont(t *testing.T) {
	for _, m := range []*Text{&japanese, &simplified, &traditional} {
		data, err := os.ReadFile("../../design/assets/display-" + m.Tag + ".ttf")
		if err != nil {
			t.Fatal(err)
		}
		face, err := sfnt.Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		v := reflect.ValueOf(*m)
		for i := 0; i < v.NumField(); i++ {
			for _, r := range v.Field(i).String() {
				if glyph, err := face.GlyphIndex(nil, r); err != nil || glyph == 0 && r > '~' {
					t.Errorf("run site/fonts/build.py: no %q for %s", r, m.Tag)
				}
			}
		}
	}
}

func TestAdditionalLanguage(t *testing.T) {
	previous := catalog
	defer func() { catalog = previous }()
	extra := english
	extra.Tag, extra.Quit = "fr", "Quitter"
	catalog = append(catalog, &extra)
	if !Valid("fr") || For("fr-CA").Quit != extra.Quit || Tags()[len(previous)] != "fr" {
		t.Fatal("language registration")
	}
}
