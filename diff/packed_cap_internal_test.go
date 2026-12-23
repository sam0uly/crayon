package diff

import (
	"strings"
	"testing"

	"samouly.fun/crayon"
	"samouly.fun/crayon/internal/slab"
)

func TestBuilderEmitReservationCap(t *testing.T) {
	overlapping := make([]crayon.Span, 0xffff+1)
	for i := range overlapping {
		overlapping[i] = crayon.Span{Start: 0, End: 1, Class: crayon.Plain}
	}
	tests := []struct {
		name  string
		spans []crayon.Span
		want  int
	}{
		{name: "reservation cap", spans: overlapping, want: 0xffff},
		{name: "MinChunk boundary control", want: 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.spans == nil {
				for _, n := range []int{slab.MinChunk, slab.MinChunk + 1} {
					b := NewBuilder(crayon.Lookup("go"))
					b.buf = []crayon.Span{{Start: 0, End: int32(n), Class: crayon.Comment}}
					src := strings.Repeat("a", n)
					if got := int(b.emit(src) & 0xffff); got != tc.want {
						t.Errorf("builder chunks for %d bytes = %d, want %d", n, got, tc.want)
					}
					if got := len(packSpansTokens(src, b.buf)); got != tc.want {
						t.Errorf("window chunks for %d bytes = %d, want %d", n, got, tc.want)
					}
				}
				return
			}
			b := NewBuilder(crayon.Lookup("go"))
			b.buf = tc.spans
			if got := int(b.emit("") & 0xffff); got != tc.want {
				t.Fatalf("chunks = %d, want %d", got, tc.want)
			}
		})
	}
}
