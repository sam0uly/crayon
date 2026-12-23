package slab

import (
	"strings"
	"testing"
)

func TestChunkEndUTF8AndMalformedProgress(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want int
	}{
		{name: "Euro", src: strings.Repeat("a", 8191) + "€tail", want: 8191},
		{name: "four-byte rune", src: strings.Repeat("a", 8189) + "😀tail", want: 8189},
		{name: "malformed bytes", src: strings.Repeat("\x80", TokenMaxLen+1), want: TokenMaxLen},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ChunkEnd(tc.src, 0, len(tc.src)); got != tc.want {
				t.Fatalf("ChunkEnd() = %d, want %d", got, tc.want)
			}
		})
	}

	src := strings.Repeat("\x80", 2*TokenMaxLen+1)
	for pos, chunks := 0, 0; pos < len(src); chunks++ {
		if chunks == 3 {
			t.Fatal("malformed input did not finish in three chunks")
		}
		next := ChunkEnd(src, pos, len(src))
		if next <= pos {
			t.Fatalf("ChunkEnd() stalled at %d", pos)
		}
		pos = next
	}
}

func TestMaxChunksAllowsRuneBackoff(t *testing.T) {
	if got, want := MaxChunks(TokenMax), 3; got != want {
		t.Fatalf("MaxChunks(%d) = %d, want %d", TokenMax, got, want)
	}
}

func TestClipSpanTokenMax(t *testing.T) {
	src := strings.Repeat("a", 16381) + "€x"
	start, end, ok := ClipSpan(src, 16380, len(src))
	if !ok || start != 16380 || end != 16381 {
		t.Fatalf("ClipSpan() = (%d, %d, %t), want (16380, 16381, true)", start, end, ok)
	}
	if _, _, ok := ClipSpan(src, TokenMax, TokenMax+1); ok {
		t.Fatal("ClipSpan accepted a start at TokenMax")
	}
}
