package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
)

// A symbol the font lacks is drawn as an empty box.
func TestFontHasEverySymbol(t *testing.T) {
	f, err := sfnt.Parse(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	var b sfnt.Buffer
	files, _ := filepath.Glob("*.go")
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") || name == "glyphs.go" { // glyphs.go draws with the weather font
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, text := range regexp.MustCompile(`"[^"\n]*"`).FindAllString(string(src), -1) {
			for _, r := range text {
				if i, _ := f.GlyphIndex(&b, r); r > 127 && i == 0 {
					t.Errorf("%s: no glyph for %q in %s", name, r, text)
				}
			}
		}
	}
}
