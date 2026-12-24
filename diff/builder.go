package diff

import (
	"samouly.fun/crayon"
	"samouly.fun/crayon/internal/slab"
)

// A Builder constructs an [Index] for two-sided diffs, one source line at a
// time. It maintains independent scanner state for the old and new sides so
// multi-line comments, strings, heredocs, and embedded regions remain accurate
// across edits while shared context lines reuse a single scan.
//
// All methods are safe to call on a nil *Builder. A Builder is not safe for
// concurrent use by multiple goroutines and must not be reused after
// [Builder.Build] is called.
type Builder struct {
	lang   *crayon.Language
	idx    *Index
	old    *crayon.Scanner
	new    *crayon.Scanner
	synced bool
	buf    []crayon.Span
	bufArr [32]crayon.Span
}

// NewBuilder returns a new [Builder] for lang, or nil if lang is nil.
func NewBuilder(lang *crayon.Language) *Builder {
	return NewBuilderCap(lang, 0)
}

// NewBuilderCap returns a new [Builder] pre-sized for roughly lines source
// lines, or nil if lang is nil.
func NewBuilderCap(lang *crayon.Language, lines int) *Builder {
	if lang == nil {
		return nil
	}
	idx := &Index{lang: lang}
	idx.store.Init(lines)
	b := &Builder{
		lang:   lang,
		idx:    idx,
		old:    crayon.NewScanner(lang),
		new:    crayon.NewScanner(lang),
		synced: true,
	}
	b.buf = b.bufArr[:0]
	return b
}

// unsync clones the old scanner checkpoint into the new scanner before the two
// sides advance independently.
func (b *Builder) unsync() {
	if !b.synced {
		return
	}
	b.new.SetCursor(b.old.Cursor())
	b.synced = false
}

// SetMaxLineBytes caps the maximum byte length of a line for which tokens are
// emitted. Lines longer than n bytes still advance scanner state accurately
// while emitting zero tokens. A non-positive n disables the limit.
func (b *Builder) SetMaxLineBytes(n int) {
	if b == nil {
		return
	}
	b.old.SetMaxLineBytes(n)
	b.new.SetMaxLineBytes(n)
}

// Cursors returns immutable [crayon.Cursor] checkpoints for the old and new
// sides at the current line boundary.
func (b *Builder) Cursors() (old, new crayon.Cursor) {
	if b == nil {
		return crayon.Cursor{}, crayon.Cursor{}
	}
	if b.synced {
		c := b.old.Cursor()
		return c, c
	}
	return b.old.Cursor(), b.new.Cursor()
}

// SetCursors restores both sides' scanner state from checkpoints previously
// returned by [Builder.Cursors], or to start-of-file state with zero cursors.
// If a cursor belongs to a different [crayon.Language] than b, that side's
// state is reset and marked degraded.
func (b *Builder) SetCursors(old, new crayon.Cursor) {
	if b == nil {
		return
	}
	b.old.SetCursor(old)
	b.new.SetCursor(new)
	b.synced = b.old.EqualState(b.new)
}

// SeedMidFile seeds mid-file scanner assumptions when starting a build after
// line 1: marks leading frontmatter fences seen on any side starting past line
// 1, and enters PHP mode when line 1 of a PHP page leaves a PHP open tag
// ("<?php" or "<?=") unclosed.
func (b *Builder) SeedMidFile(oldFirst, newFirst string, oldStartLine, newStartLine int) {
	if b == nil {
		return
	}
	if b.synced && oldFirst == newFirst && oldStartLine == newStartLine {
		b.old.SeedMidFile(oldFirst, oldStartLine)
		return
	}
	b.unsync()
	b.old.SeedMidFile(oldFirst, oldStartLine)
	b.new.SeedMidFile(newFirst, newStartLine)
}

// Old tokenizes one old-side line of src (without diff sign prefix) at the
// 1-based line number.
func (b *Builder) Old(src string, line int) {
	if b == nil || b.idx == nil {
		return
	}
	b.unsync()
	b.buf = b.old.ScanLine(b.buf[:0], src)
	if line <= 0 || line > slab.MaxLine {
		return
	}
	b.idx.diverge()
	b.idx.old.Set(line, b.emit(src))
}

// New tokenizes one new-side line of src (without diff sign prefix) at the
// 1-based line number.
func (b *Builder) New(src string, line int) {
	if b == nil || b.idx == nil {
		return
	}
	b.unsync()
	b.buf = b.new.ScanLine(b.buf[:0], src)
	if line <= 0 || line > slab.MaxLine {
		return
	}
	b.idx.diverge()
	b.idx.new.Set(line, b.emit(src))
}

// Context tokenizes one unchanged line belonging to both sides, sharing a
// single scan and storage entry whenever both sides agree.
func (b *Builder) Context(src string, oldLine, newLine int) {
	if b == nil || b.idx == nil {
		return
	}
	if !b.synced && b.old.EqualState(b.new) {
		b.synced = true
	}
	if b.synced {
		b.buf = b.old.ScanLine(b.buf[:0], src)
		oldValid := oldLine > 0 && oldLine <= slab.MaxLine
		newValid := newLine > 0 && newLine <= slab.MaxLine
		if !oldValid && !newValid {
			return
		}
		entry := b.emit(src)
		if !b.idx.diverged && oldValid && newValid && oldLine == newLine {
			b.idx.old.Set(oldLine, entry)
			return
		}
		b.idx.diverge()
		if oldValid {
			b.idx.old.Set(oldLine, entry)
		}
		if newValid {
			b.idx.new.Set(newLine, entry)
		}
		return
	}
	oldValid := oldLine > 0 && oldLine <= slab.MaxLine
	newValid := newLine > 0 && newLine <= slab.MaxLine
	if !oldValid && !newValid {
		b.buf = b.old.ScanLine(b.buf[:0], src)
		b.buf = b.new.ScanLine(b.buf[:0], src)
		return
	}
	b.idx.diverge()
	b.buf = b.old.ScanLine(b.buf[:0], src)
	if oldValid {
		b.idx.old.Set(oldLine, b.emit(src))
	}
	b.buf = b.new.ScanLine(b.buf[:0], src)
	if newValid {
		b.idx.new.Set(newLine, b.emit(src))
	}
}

// Reset clears both sides' scanner state, open embedded regions, and open
// heredocs. Call it across an unknown hunk gap so an unclosed comment, string,
// or heredoc in an earlier hunk cannot bleed into a later one.
func (b *Builder) Reset() {
	if b == nil {
		return
	}
	b.old.Reset()
	b.new.Reset()
	b.synced = true
}

// ResetOld clears only the old side's scanner state, embed stack, and heredoc
// queue so a single-side line gap cannot wipe active state on the new side.
func (b *Builder) ResetOld() {
	if b == nil {
		return
	}
	b.unsync()
	b.old.Reset()
}

// ResetNew clears only the new side's scanner state, embed stack, and heredoc
// queue so a single-side line gap cannot wipe active state on the old side.
func (b *Builder) ResetNew() {
	if b == nil {
		return
	}
	b.synced = false
	b.new.Reset()
}

// SkipOld advances the old side's scanner state across src without emitting or
// storing tokens, letting paged diffs bridge gaps between hunks accurately.
func (b *Builder) SkipOld(src string) {
	if b == nil {
		return
	}
	b.unsync()
	b.old.SkipLine(src)
}

// SkipNew advances the new side's scanner state across src without emitting or
// storing tokens.
func (b *Builder) SkipNew(src string) {
	if b == nil {
		return
	}
	b.unsync()
	b.new.SkipLine(src)
}

// SkipContext advances both sides across an unchanged skipped line without
// emitting or storing tokens, sharing one scan whenever both sides are in the
// same state.
func (b *Builder) SkipContext(src string) {
	if b == nil {
		return
	}
	if !b.synced && b.old.EqualState(b.new) {
		b.synced = true
	}
	if b.synced {
		b.old.SkipLine(src)
		return
	}
	b.old.SkipLine(src)
	b.new.SkipLine(src)
}

func (b *Builder) emit(src string) uint64 {
	if len(b.buf) == 0 {
		return 0
	}
	need := len(b.buf)
	if b.buf[len(b.buf)-1].End-b.buf[0].Start > slab.TokenMaxLen {
		need = 0
		for _, s := range b.buf {
			start, end := int(s.Start), int(s.End)
			if start >= 0 && start < slab.TokenMax && end > start && end < slab.TokenMax && end-start <= slab.MinChunk {
				need++
				continue
			}
			start, end, ok := slab.ClipSpan(src, start, end)
			if !ok {
				continue
			}
			need += slab.MaxChunks(end - start)
		}
		if need == 0 {
			return 0
		}
	}
	need = min(need, 0xffff)
	slabIdx, off, dst := b.idx.store.Reserve(need)
	_ = dst[need-1]
	cnt := 0
	for _, s := range b.buf {
		start, end := int(s.Start), int(s.End)
		if start >= 0 && start < slab.TokenMax && end > start && end < slab.TokenMax && end-start <= slab.MinChunk {
			dst[cnt] = crayon.Token(uint32(start)<<(slab.TokenLenBits+slab.TokenClassBits) |
				uint32(end-start-1)<<slab.TokenClassBits |
				uint32(s.Class)&slab.TokenClassMask)
			cnt++
			if cnt == need {
				break
			}
			continue
		}
		start, end, ok := slab.ClipSpan(src, start, end)
		if !ok {
			continue
		}
		for pos := start; pos < end && cnt < need; {
			next := slab.ChunkEnd(src, pos, end)
			dst[cnt] = crayon.Token(slab.PackWord(pos, next-pos, uint8(s.Class)))
			cnt++
			pos = next
		}
		if cnt == need {
			break
		}
	}
	return b.idx.store.Commit(slabIdx, off, cnt)
}

// Bytes returns the resident heap memory currently held by the index under
// construction, in bytes.
func (b *Builder) Bytes() int {
	if b == nil || b.idx == nil {
		return 0
	}
	return b.idx.Bytes()
}

// Build finalizes the build and returns the resulting [Index].
// After Build returns, b should not be used again.
func (b *Builder) Build() *Index {
	if b == nil {
		return nil
	}
	b.buf = nil
	return b.idx
}
