package diff_test

import (
	"math"
	"slices"
	"testing"

	"samouly.fun/crayon"
	"samouly.fun/crayon/diff"
)

func TestHunkIndexWindowOverflow(t *testing.T) {
	tests := []struct {
		name      string
		lines     []string
		hunk      diff.LineRange
		window    int
		line      int
		tokenized int
	}{
		{
			name:      "nonzero hunk start",
			lines:     []string{"package p", "var X = 1"},
			hunk:      diff.LineRange{Start: 1, End: 2},
			window:    math.MaxInt,
			line:      2,
			tokenized: 1,
		},
		{
			name:      "large window offset",
			lines:     []string{"package p", "", "", "", "", "var X = 1"},
			hunk:      diff.LineRange{Start: 5, End: 6},
			window:    math.MaxInt - 4,
			line:      6,
			tokenized: 1,
		},
		{
			name:      "normal window",
			lines:     []string{"package p", "var X = 1"},
			hunk:      diff.LineRange{Start: 0, End: 2},
			window:    math.MaxInt,
			line:      2,
			tokenized: 2,
		},
	}

	lang := crayon.Lookup("go")
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := diff.NewHunkIndex(lang, tt.lines, []diff.LineRange{tt.hunk}, tt.window)
			defer h.Close()

			want := fullScanTokens(tt.lines, lang)[tt.line-1]
			got := spansOf(h.Line(tt.line), tt.lines[tt.line-1])
			if !slices.Equal(got, want) {
				t.Fatalf("Line(%d) tokens = %v, want full scan %v", tt.line, got, want)
			}
			if got := h.TokenizedLines(); got != tt.tokenized {
				t.Fatalf("TokenizedLines() = %d, want %d", got, tt.tokenized)
			}
		})
	}
}
