package slab

import "unicode/utf8"

// AlignRuneBoundary moves off back to the start of a valid UTF-8 rune that
// straddles it. Malformed bytes leave off unchanged so callers always progress.
func AlignRuneBoundary(src string, off int) int {
	if off <= 0 || off >= len(src) || utf8.RuneStart(src[off]) {
		return off
	}
	for i := max(0, off-(utf8.UTFMax-1)); i < off; i++ {
		if !utf8.RuneStart(src[i]) {
			continue
		}
		if _, size := utf8.DecodeRuneInString(src[i:]); size > 1 && off < i+size {
			return i
		}
	}
	return off
}

// ClipSpan applies the packed byte-prefix ceiling and aligns an end at that
// ceiling to a UTF-8 rune boundary. Starts at or past TokenMax are rejected.
func ClipSpan(src string, start, end int) (int, int, bool) {
	if start < 0 || start >= TokenMax || end <= start {
		return 0, 0, false
	}
	end = min(end, TokenMax)
	if end == TokenMax {
		end = AlignRuneBoundary(src, end)
	}
	if end <= start {
		return 0, 0, false
	}
	return start, end, true
}

// ChunkEnd returns the next packed chunk boundary for src[start:end], backing
// up to a rune boundary when the TokenMaxLen limit splits a valid rune.
func ChunkEnd(src string, start, end int) int {
	next := min(end, start+TokenMaxLen)
	if next < end {
		next = AlignRuneBoundary(src, next)
	}
	return next
}

const MinChunk = TokenMaxLen - (utf8.UTFMax - 1)

// MaxChunks returns an upper bound on the chunks needed for n bytes after
// rune alignment backs a chunk up by at most utf8.UTFMax-1 bytes.
func MaxChunks(n int) int {
	if n <= 0 {
		return 0
	}
	return (n + MinChunk - 1) / MinChunk
}

// PackWord encodes one packed token word from its byte range and class.
func PackWord(start, n int, class uint8) uint32 {
	return uint32(start)<<(TokenLenBits+TokenClassBits) |
		uint32(n-1)<<TokenClassBits |
		uint32(class)&TokenClassMask
}
