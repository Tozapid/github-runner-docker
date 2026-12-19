package i18n

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestPick(t *testing.T) {
	for want, prefs := range map[string][]string{
		"en": {"en-US", "ru-BG"},
		"ru": {"ja-JP", "ru_RU", "en"},
		"de": {"de"},
	} {
		if got := pick(prefs); got != want {
			t.Errorf("%v: got %s", prefs, got)
		}
	}
	if pick(nil) != "en" || pick([]string{"ja", "../x"}) != "en" {
		t.Error("no fallback to English")
	}
}

// used returns all texts that are passed to T, F and Errorf in the module.
func used(t *testing.T) map[string]bool {
	keys := map[string]bool{}
	err := filepath.WalkDir("..", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), p, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			c, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			s, ok := c.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if x, ok := s.X.(*ast.Ident); !ok || x.Name != "i18n" || len(c.Args) == 0 {
				return true
			}
			l, ok := c.Args[0].(*ast.BasicLit)
			if !ok {
				t.Errorf("%s: i18n.%s needs a literal", p, s.Sel.Name)
				return true
			}
			k, _ := strconv.Unquote(l.Value)
			keys[k] = true
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

func TestTranslationsAreComplete(t *testing.T) {
	keys := used(t)
	if len(keys) < 100 {
		t.Fatal("texts are not found:", len(keys))
	}
	verbs := regexp.MustCompile(`%[a-z]`)
	entries, _ := files.ReadDir("lang")
	if len(entries) == 0 {
		t.Fatal("no languages")
	}
	for _, e := range entries {
		table := load(strings.TrimSuffix(e.Name(), ".json"))
		for k := range keys {
			v, ok := table[k]
			if !ok {
				t.Errorf("%s: no translation of %q", e.Name(), k)
			} else if !slices.Equal(verbs.FindAllString(k, -1), verbs.FindAllString(v, -1)) {
				t.Errorf("%s: other arguments in %q", e.Name(), v)
			}
		}
		for k := range table {
			if !keys[k] {
				t.Errorf("%s: unused text %q", e.Name(), k)
			}
		}
	}
}
