package appui

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var goLiteral = regexp.MustCompile(`"(?:[^"\\\n]|\\.)*"`)

// The words the glossary avoids are in no text of the app (string
// literals of internal/appui and app, tests excluded) nor of the Panduan
// guides.
func TestGlossary(t *testing.T) {
	var files []string
	for _, pattern := range []string{"*.go", "../../app/*.go", "../guides/content/*.md"} {
		m, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, m...)
	}
	if len(files) < 50 {
		t.Fatalf("only %d files", len(files))
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || strings.HasSuffix(f, "glossary.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		texts := []string{string(b)}
		if strings.HasSuffix(f, ".go") {
			texts = goLiteral.FindAllString(string(b), -1)
		}
		for _, text := range texts {
			for _, term := range glossary {
				for _, avoid := range term.avoid {
					// Search synonyms keep old words people may type.
					if strings.Contains(text, avoid) && !(filepath.Base(f) == "quicknav.go" && text == `"`+avoid+`"`) {
						t.Errorf("%s: %q; the glossary says %q for %s", f, avoid, term.use, term.concept)
					}
				}
			}
		}
	}
}
