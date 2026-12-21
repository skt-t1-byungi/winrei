package locale

import (
	"reflect"
	"strings"
	"testing"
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
			if strings.TrimSpace(v.Field(i).String()) == "" {
				t.Errorf("%s: missing %s", tag, v.Type().Field(i).Name)
			}
		}
	}
	if !Valid("") || Valid("unknown") || For("unknown") != &english || For("KO_kr") != &korean {
		t.Fatal("Windows default or fallback")
	}
}

func TestAdditionalLanguage(t *testing.T) {
	previous := catalog
	defer func() { catalog = previous }()
	extra := english
	extra.Tag, extra.Name = "fr", "Français"
	catalog = append(catalog, &extra)
	if !Valid("fr") || For("fr-CA").Name != extra.Name || Tags()[len(previous)] != "fr" {
		t.Fatal("language registration")
	}
}
