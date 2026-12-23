package crayon

import (
	"slices"
	"strings"
	"testing"

	"samouly.fun/crayon/internal/slab"
)

func TestIndexDocumentUTF8PackBoundaries(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want []Span
	}{
		{
			name: "Euro split at 8192",
			src:  "//" + strings.Repeat("a", 8189) + "€tail",
			want: []Span{{Start: 0, End: 8191, Class: Comment}, {Start: 8191, End: 8198, Class: Comment}},
		},
		{
			name: "Euro clamp at 16383",
			src:  "//" + strings.Repeat("a", 16379) + "€x",
			want: []Span{{Start: 0, End: 8192, Class: Comment}, {Start: 8192, End: 16381, Class: Comment}},
		},
		{
			name: "four-byte rune requires three chunks",
			src:  "//" + strings.Repeat("a", 8187) + "😀" + strings.Repeat("b", 8185) + "😀cd",
			want: []Span{{Start: 0, End: 8189, Class: Comment}, {Start: 8189, End: 16378, Class: Comment}, {Start: 16378, End: 16383, Class: Comment}},
		},
		{
			name: "ASCII control",
			src:  "//" + strings.Repeat("a", slab.TokenMaxLen),
			want: []Span{{Start: 0, End: 8192, Class: Comment}, {Start: 8192, End: 8194, Class: Comment}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tokens := IndexDocument(goLang, tc.src).Line(1)
			got := make([]Span, len(tokens))
			for i, token := range tokens {
				got[i] = token.Span()
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("tokens = %v, want %v", got, tc.want)
			}
		})
	}
}
