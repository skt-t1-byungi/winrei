package macui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/image/font/sfnt"
)

// Every text exists in every language, takes the same values and can be drawn
// as a title. Texts that nothing says any more are gone.
func TestWords(t *testing.T) {
	used, at := map[string]bool{}, token.NewFileSet()
	files, _ := filepath.Glob("*.go")
	for _, name := range files {
		file, err := parser.ParseFile(at, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			called := ""
			switch f := call.Fun.(type) {
			case *ast.Ident:
				called = f.Name
			case *ast.SelectorExpr:
				called = f.Sel.Name
			}
			if called == "t" && len(call.Args) == 2 || called == "count" {
				last := call.Args[len(call.Args)-1]
				if name, ok := last.(*ast.Ident); ok && name.Name == "more" {
					return true // count passes its own text on
				}
				text, ok := last.(*ast.BasicLit)
				if !ok {
					t.Errorf("%s: a text that this test can’t find", at.Position(call.Pos()))
					return true
				}
				english, _ := strconv.Unquote(text.Value)
				used[english] = used[english] || !strings.HasSuffix(name, "_test.go")
			}
			return true
		})
	}
	verbs := regexp.MustCompile(`%[a-zA-Z]`)
	for _, lang := range languages[2:] {
		data, err := os.ReadFile("../design/assets/display-" + lang + ".ttf")
		if err != nil {
			t.Fatal(err)
		}
		face, err := sfnt.Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		for english := range used {
			text, ok := words()[english][lang]
			if !ok || strings.TrimSpace(text) == "" && strings.TrimSpace(english) != "" || !slices.Equal(verbs.FindAllString(text, -1), verbs.FindAllString(english, -1)) {
				t.Errorf("%s of %q: %q", lang, english, text)
			}
			for _, r := range text {
				if glyph, err := face.GlyphIndex(nil, r); err != nil || glyph == 0 && r > '~' {
					t.Errorf("run site/fonts/build.py: no %q for %s", r, lang)
				}
			}
		}
	}
	for english := range words() {
		if !used[english] {
			t.Errorf("unused %q", english)
		}
	}
}
