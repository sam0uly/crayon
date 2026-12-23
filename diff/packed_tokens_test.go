package diff_test

import (
	"slices"
	"strings"
	"testing"

	"samouly.fun/crayon"
	"samouly.fun/crayon/diff"
)

func TestBuilderUTF8PackBoundaries(t *testing.T) {
	tests := []struct {
		name   string
		method string
		src    string
		want   []crayon.Span
	}{
		{
			name: "Old Euro split", method: "Old",
			src:  "//" + strings.Repeat("a", 8189) + "€tail",
			want: []crayon.Span{{Start: 0, End: 8191, Class: crayon.Comment}, {Start: 8191, End: 8198, Class: crayon.Comment}},
		},
		{
			name: "New Euro clamp", method: "New",
			src:  "//" + strings.Repeat("a", 16379) + "€x",
			want: []crayon.Span{{Start: 0, End: 8192, Class: crayon.Comment}, {Start: 8192, End: 16381, Class: crayon.Comment}},
		},
		{
			name: "Context three chunks", method: "Context",
			src:  "//" + strings.Repeat("a", 8187) + "😀" + strings.Repeat("b", 8185) + "😀cd",
			want: []crayon.Span{{Start: 0, End: 8189, Class: crayon.Comment}, {Start: 8189, End: 16378, Class: crayon.Comment}, {Start: 16378, End: 16383, Class: crayon.Comment}},
		},
		{
			name: "ASCII control", method: "Old",
			src:  "//" + strings.Repeat("a", 8192),
			want: []crayon.Span{{Start: 0, End: 8192, Class: crayon.Comment}, {Start: 8192, End: 8194, Class: crayon.Comment}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := diff.NewBuilder(crayon.Lookup("go"))
			switch tc.method {
			case "Old":
				b.Old(tc.src, 1)
			case "New":
				b.New(tc.src, 1)
			case "Context":
				b.Context(tc.src, 1, 1)
			}
			idx := b.Build()
			tokens := idx.Old(1)
			if tc.method == "New" {
				tokens = idx.New(1)
			}
			got := make([]crayon.Span, len(tokens))
			for i, token := range tokens {
				got[i] = token.Span()
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("tokens = %v, want %v", got, tc.want)
			}
		})
	}
}
