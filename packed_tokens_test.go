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

func TestIndexTokenMaxEdgeBehavior(t *testing.T) {
	atCeiling := Span{Start: slab.TokenMax, End: slab.TokenMax + 1, Class: Keyword}
	tests := []struct {
		name  string
		src   string
		spans []Span
		want  []Span
	}{
		{
			name:  "rune straddling 16383",
			src:   strings.Repeat("a", 16381) + "€x",
			spans: []Span{{Start: 16380, End: 16385, Class: Comment}},
			want:  []Span{{Start: 16380, End: 16381, Class: Comment}},
		},
		{
			name: "characterization control: ASCII exact-end and start-drop",
			src:  strings.Repeat("a", slab.TokenMax+1),
			spans: []Span{
				{Start: 16382, End: 16383, Class: Keyword},
				atCeiling,
			},
			want: []Span{{Start: 16382, End: 16383, Class: Keyword}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var store slab.Store[Token]
			var side slab.Side
			side.Set(1, emitSpans(&store, tc.src, tc.spans))
			tokens := store.Lookup(&side, 1)
			got := make([]Span, len(tokens))
			for i, token := range tokens {
				got[i] = token.Span()
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("tokens = %v, want %v", got, tc.want)
			}
		})
	}
	if _, ok := atCeiling.Pack(); !ok {
		t.Fatal("Span.Pack must still accept a span starting at 16383")
	}
}

func TestEmitSpansReservationCap(t *testing.T) {
	overlapping := make([]Span, 0xffff+1)
	for i := range overlapping {
		overlapping[i] = Span{Start: 0, End: 1, Class: Plain}
	}
	tests := []struct {
		name  string
		spans []Span
		want  int
	}{
		{name: "reservation cap", spans: overlapping, want: 0xffff},
		{name: "MinChunk boundary control", want: 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.spans == nil {
				for _, n := range []int{slab.MinChunk, slab.MinChunk + 1} {
					var store slab.Store[Token]
					entry := emitSpans(&store, strings.Repeat("a", n), []Span{{Start: 0, End: int32(n), Class: Comment}})
					if got := int(entry & 0xffff); got != tc.want {
						t.Errorf("chunks for %d bytes = %d, want %d", n, got, tc.want)
					}
				}
				return
			}
			var store slab.Store[Token]
			entry := emitSpans(&store, "", tc.spans)
			if got := int(entry & 0xffff); got != tc.want {
				t.Fatalf("chunks = %d, want %d", got, tc.want)
			}
		})
	}
}
