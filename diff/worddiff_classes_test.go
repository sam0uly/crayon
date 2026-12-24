package diff_test

import (
	"testing"

	"samouly.fun/crayon"
	"samouly.fun/crayon/diff"
)

func TestDiffLineTokensScannerClassRegions(t *testing.T) {
	tests := []struct {
		name         string
		oldLine      string
		newLine      string
		wantOldParts []string
		wantNewParts []string
	}{
		{name: "comment to keyword", oldLine: "// return", newLine: "return", wantOldParts: []string{"// return"}, wantNewParts: []string{"return"}},
		{name: "keyword to comment", oldLine: "return", newLine: "// return", wantOldParts: []string{"return"}, wantNewParts: []string{"// return"}},
		{name: "string to identifier", oldLine: `x = "foo"`, newLine: "x = foo", wantOldParts: []string{`"foo"`}, wantNewParts: []string{"foo"}},
		{name: "string to keyword", oldLine: `"return"`, newLine: "return", wantOldParts: []string{`"return"`}, wantNewParts: []string{"return"}},
		{name: "call to identifier", oldLine: "foo()", newLine: "foo", wantOldParts: []string{"foo()"}, wantNewParts: []string{"foo"}},
		{name: "declaration roles", oldLine: "type T int", newLine: "var T int", wantOldParts: []string{"type", "T"}, wantNewParts: []string{"var", "T"}},
		{name: "string words", oldLine: `const s = "hello world"`, newLine: `const s = "hello go"`, wantOldParts: []string{"world"}, wantNewParts: []string{"go"}},
		{name: "line comment words", oldLine: "// hello world", newLine: "// hello go", wantOldParts: []string{"world"}, wantNewParts: []string{"go"}},
		{name: "comment styles", oldLine: "// hello world", newLine: "/* hello go */", wantOldParts: []string{"/", "world"}, wantNewParts: []string{"*", "go */"}},
	}

	lang := crayon.Lookup("go")
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := diff.DiffLineTokens(lang, tt.oldLine, tt.newLine)
			assertChanges(t, tt.oldLine, tt.newLine, got, tt.wantOldParts, tt.wantNewParts)
		})
	}
}
