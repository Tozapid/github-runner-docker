// Package i18n translates the interface. The language is that of the system
// and cannot be chosen: the first preferred one that has a translation, or
// English. Texts in the code are English and serve as keys.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/jeandeaual/go-locale"
)

//go:embed lang/*.json
var files embed.FS

var (
	once  sync.Once
	table map[string]string // nil for English
)

// T translates a text without arguments.
func T(text string) string {
	once.Do(func() {
		prefs, _ := locale.GetLocales() // English if unknown
		table = load(pick(prefs))
	})
	if t, ok := table[text]; ok {
		return t
	}
	return text
}

// F translates a format and fills it in.
func F(format string, args ...any) string { return fmt.Sprintf(T(format), args...) }

// Errorf is fmt.Errorf with a translated format.
func Errorf(format string, args ...any) error { return fmt.Errorf(T(format), args...) }

// Use selects a language regardless of the system. For tests only.
func Use(language string) {
	once.Do(func() {})
	table = load(language)
}

func pick(prefs []string) string {
	for _, p := range prefs {
		l, _, _ := strings.Cut(strings.ReplaceAll(strings.ToLower(p), "_", "-"), "-")
		if l == "en" {
			return l
		}
		if _, err := files.Open("lang/" + l + ".json"); err == nil {
			return l
		}
	}
	return "en"
}

func load(language string) map[string]string {
	b, err := files.ReadFile("lang/" + language + ".json")
	if err != nil {
		return nil
	}
	var t map[string]string
	if err := json.Unmarshal(b, &t); err != nil {
		panic(language + ": " + err.Error()) // embedded, checked by tests
	}
	return t
}
