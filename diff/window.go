package diff

import (
	"sort"
	"sync"

	"samouly.fun/crayon"
	"samouly.fun/crayon/internal/slab"
)

const (
	defaultWindowLines     = 64
	defaultMaxWindows      = 4
	maxCheckpointEntries   = 64
	checkpointLinearMaxLen = 8
)

type checkpointEntry struct {
	key    int
	cursor *crayon.Cursor
}

// checkpointTable is a bounded, sorted set of 0-based line boundaries and
// scanner cursors. entries mirrors ordered for compatibility with the original
// internal tests; all lookups and eviction decisions use ordered.
type checkpointTable struct {
	entries map[int]*crayon.Cursor
	ordered []checkpointEntry
}

func (t *checkpointTable) init() {
	clear(t.entries)
	clear(t.ordered)
	t.entries = nil
	t.ordered = t.ordered[:0]
}

func (t *checkpointTable) get(key int) (crayon.Cursor, bool) {
	if len(t.ordered) <= checkpointLinearMaxLen {
		for _, entry := range t.ordered {
			if entry.key == key {
				return *entry.cursor, true
			}
			if entry.key > key {
				break
			}
		}
		return crayon.Cursor{}, false
	}
	i := sort.Search(len(t.ordered), func(i int) bool { return t.ordered[i].key >= key })
	if i == len(t.ordered) || t.ordered[i].key != key {
		return crayon.Cursor{}, false
	}
	return *t.ordered[i].cursor, true
}

func (t *checkpointTable) set(key int, c crayon.Cursor) {
	if t.entries == nil {
		t.entries = make(map[int]*crayon.Cursor)
	}
	i := 0
	if len(t.ordered) <= checkpointLinearMaxLen {
		for i < len(t.ordered) && t.ordered[i].key < key {
			i++
		}
	} else {
		i = sort.Search(len(t.ordered), func(i int) bool { return t.ordered[i].key >= key })
	}
	shared := new(crayon.Cursor)
	*shared = c
	if i < len(t.ordered) && t.ordered[i].key == key {
		t.ordered[i].cursor = shared
		t.entries[key] = shared
		return
	}

	t.ordered = append(t.ordered, checkpointEntry{})
	copy(t.ordered[i+1:], t.ordered[i:])
	t.ordered[i] = checkpointEntry{key: key, cursor: shared}
	t.entries[key] = shared
	if len(t.ordered) <= maxCheckpointEntries {
		return
	}

	// Protect both ends and the new entry. Evict the interior entry whose
	// removal leaves the smallest gap between its remaining neighbors.
	evict := -1
	bestGap := 0
	for j := 1; j+1 < len(t.ordered); j++ {
		if t.ordered[j].key == key {
			continue
		}
		gap := t.ordered[j+1].key - t.ordered[j-1].key
		if evict < 0 || gap < bestGap {
			evict, bestGap = j, gap
		}
	}
	if evict >= 0 {
		delete(t.entries, t.ordered[evict].key)
		copy(t.ordered[evict:], t.ordered[evict+1:])
		t.ordered[len(t.ordered)-1] = checkpointEntry{}
		t.ordered = t.ordered[:len(t.ordered)-1]
	}
}

func (t *checkpointTable) nearest(key int) (crayon.Cursor, int, bool) {
	if len(t.ordered) <= checkpointLinearMaxLen {
		for i := len(t.ordered) - 1; i >= 0; i-- {
			if t.ordered[i].key <= key {
				return *t.ordered[i].cursor, t.ordered[i].key, true
			}
		}
		return crayon.Cursor{}, 0, false
	}
	i := sort.Search(len(t.ordered), func(i int) bool { return t.ordered[i].key > key }) - 1
	if i < 0 {
		return crayon.Cursor{}, 0, false
	}
	return *t.ordered[i].cursor, t.ordered[i].key, true
}

func (t *checkpointTable) clear() {
	clear(t.entries)
	clear(t.ordered)
	t.ordered = t.ordered[:0]
}

// tokenCache is a tiny LRU cache of tokenized line windows.
type tokenCache struct {
	entries map[int][][]crayon.Token
	order   []int
	max     int
}

func (c *tokenCache) init(maxEntries int) {
	if maxEntries <= 0 {
		maxEntries = defaultMaxWindows
	}
	c.max = maxEntries
	c.entries = make(map[int][][]crayon.Token)
	c.order = c.order[:0]
}

func (c *tokenCache) get(key int) ([][]crayon.Token, bool) {
	v, ok := c.entries[key]
	if !ok {
		return nil, false
	}
	for i, k := range c.order {
		if k == key {
			copy(c.order[i:], c.order[i+1:])
			c.order[len(c.order)-1] = key
			break
		}
	}
	return v, true
}

func (c *tokenCache) put(key int, v [][]crayon.Token) {
	if c.entries == nil {
		c.init(defaultMaxWindows)
	}
	if _, ok := c.entries[key]; !ok {
		c.order = append(c.order, key)
	}
	c.entries[key] = v
	c.evict()
}

func (c *tokenCache) evict() {
	for len(c.entries) > c.max && len(c.order) > 0 {
		key := c.order[0]
		c.order = c.order[1:]
		delete(c.entries, key)
	}
}

func (c *tokenCache) setMax(maxEntries int) {
	if maxEntries <= 0 {
		maxEntries = defaultMaxWindows
	}
	c.max = maxEntries
	c.evict()
}

func (c *tokenCache) clear() {
	clear(c.entries)
	c.order = c.order[:0]
}

// packSpansTokens encodes scanner spans as packed [crayon.Token] values using
// the same limits as [Builder].
func packSpansTokens(src string, spans []crayon.Span) []crayon.Token {
	if len(spans) == 0 {
		return nil
	}
	need := len(spans)
	if spans[len(spans)-1].End-spans[0].Start > slab.TokenMaxLen {
		need = 0
		for _, s := range spans {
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
	}
	out := make([]crayon.Token, 0, need)
	for _, s := range spans {
		start, end := int(s.Start), int(s.End)
		if start >= 0 && start < slab.TokenMax && end > start && end < slab.TokenMax && end-start <= slab.MinChunk {
			out = append(out, crayon.Token(uint32(start)<<(slab.TokenLenBits+slab.TokenClassBits)|
				uint32(end-start-1)<<slab.TokenClassBits|
				uint32(s.Class)&slab.TokenClassMask))
			continue
		}
		start, end, ok := slab.ClipSpan(src, start, end)
		if !ok {
			continue
		}
		for pos := start; pos < end; {
			next := slab.ChunkEnd(src, pos, end)
			out = append(out, crayon.Token(slab.PackWord(pos, next-pos, uint8(s.Class))))
			pos = next
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// scannerAt restores the nearest checkpoint at or before target, skipping
// lines without emitting tokens, and stores a checkpoint at target when needed.
func scannerAt(lang *crayon.Language, lines []string, table *checkpointTable, target int, minStride ...int) *crayon.Scanner {
	if cp, ok := table.get(target); ok {
		sc := crayon.NewScanner(lang)
		sc.SetCursor(cp)
		return sc
	}
	cp, pos, ok := table.nearest(target)
	sc := crayon.NewScanner(lang)
	if ok {
		sc.SetCursor(cp)
	}
	strideFloor := 1
	if len(minStride) > 0 {
		strideFloor = max(1, minStride[0])
	}
	stride := max(strideFloor, len(lines)/maxCheckpointEntries)
	for i := pos; i < target && i < len(lines); i++ {
		sc.SkipLine(lines[i])
		next := i + 1
		if next < target && next%stride == 0 {
			table.set(next, sc.Cursor())
		}
	}
	if target > 0 && target < len(lines) {
		table.set(target, sc.Cursor())
	}
	return sc
}

// WindowIndex lazily tokenizes windows of lines from one side of a source
// file. Only windows touched by [WindowIndex.Line] are tokenized; skipped
// lines advance scanner state without emitting tokens, and cursor checkpoints
// at window boundaries let later windows resume without re-scanning from the
// start. Tokenized windows are kept in a bounded LRU cache.
//
// Lines are 1-based to match [Index]. Returned token slices alias cached
// storage and may be evicted by later calls; callers must not modify them.
// A WindowIndex is safe for concurrent use. All methods are safe to call on a
// nil *WindowIndex.
type WindowIndex struct {
	mu          sync.Mutex
	lang        *crayon.Language
	lines       []string
	window      int
	checkpoints checkpointTable
	cache       tokenCache
	tokenized   int
	closed      bool
}

// NewWindowIndex returns a lazy window index for lines and lang, or nil if
// lang is nil. windowLines defaults to 64 when non-positive.
func NewWindowIndex(lang *crayon.Language, lines []string, windowLines int) *WindowIndex {
	if lang == nil {
		return nil
	}
	if windowLines <= 0 {
		windowLines = defaultWindowLines
	}
	w := &WindowIndex{lang: lang, lines: lines, window: windowLines}
	w.checkpoints.init()
	w.cache.init(defaultMaxWindows)
	return w
}

// Line returns the packed tokens for the 1-based line, or nil when line is
// out of range, the index is closed, or the receiver is nil.
func (w *WindowIndex) Line(line int) []crayon.Token {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed || w.lang == nil || line < 1 || line > len(w.lines) {
		return nil
	}
	idx := line - 1
	start := (idx / w.window) * w.window
	toks, ok := w.cache.get(start)
	if !ok {
		toks = w.buildWindow(start)
		w.cache.put(start, toks)
	}
	off := idx - start
	if off < 0 || off >= len(toks) {
		return nil
	}
	return toks[off]
}

func (w *WindowIndex) buildWindow(start int) [][]crayon.Token {
	sc := scannerAt(w.lang, w.lines, &w.checkpoints, start, w.window)
	end := min(start+w.window, len(w.lines))
	out := make([][]crayon.Token, end-start)
	var buf []crayon.Span
	for i := start; i < end; i++ {
		buf = sc.ScanLine(buf[:0], w.lines[i])
		out[i-start] = packSpansTokens(w.lines[i], buf)
		w.tokenized++
	}
	if end < len(w.lines) {
		w.checkpoints.set(end, sc.Cursor())
	}
	return out
}

// SetMaxWindows bounds the number of cached windows; non-positive values reset
// the default. It is safe to call on a nil receiver.
func (w *WindowIndex) SetMaxWindows(n int) {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return
	}
	w.cache.setMax(n)
}

// TokenizedLines reports how many lines have been tokenized so far. Skipped
// lines that only advanced scanner state are not counted.
func (w *WindowIndex) TokenizedLines() int {
	if w == nil {
		return 0
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.tokenized
}

// Close releases cached tokens, checkpoints, and the source line reference.
// It is idempotent and safe to call on a nil receiver.
func (w *WindowIndex) Close() {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return
	}
	w.cache.clear()
	w.checkpoints.clear()
	w.lines = nil
	w.closed = true
}

// HunkIndex lazily tokenizes only line ranges belonging to diff hunks. Hunks
// are 0-based half-open ranges over lines; empty or out-of-range hunks are
// dropped and overlapping or adjacent hunks are merged. Each hunk is split into windows and
// tokenized on demand, with scanner checkpoints seeded at hunk starts so a
// request inside a hunk does not tokenize unrelated lines.
//
// Lines passed to [HunkIndex.Line] are 1-based to match [Index]; lines outside
// every hunk return nil. A HunkIndex is safe for concurrent use, and all
// methods are safe to call on a nil *HunkIndex.
type HunkIndex struct {
	mu          sync.Mutex
	lang        *crayon.Language
	lines       []string
	hunks       []LineRange
	window      int
	checkpoints checkpointTable
	cache       tokenCache
	tokenized   int
	closed      bool
}

// NewHunkIndex returns a lazy hunk-window index for lines, hunks, and lang, or
// nil if lang is nil. windowLines defaults to 64 when non-positive.
func NewHunkIndex(lang *crayon.Language, lines []string, hunks []LineRange, windowLines int) *HunkIndex {
	if lang == nil {
		return nil
	}
	if windowLines <= 0 {
		windowLines = defaultWindowLines
	}
	h := &HunkIndex{
		lang:   lang,
		lines:  lines,
		hunks:  normalizeHunks(hunks, len(lines)),
		window: windowLines,
	}
	h.checkpoints.init()
	h.cache.init(defaultMaxWindows)
	return h
}

func normalizeHunks(hunks []LineRange, n int) []LineRange {
	out := make([]LineRange, 0, len(hunks))
	for _, r := range hunks {
		r.Start = max(r.Start, 0)
		r.End = min(r.End, n)
		if r.End > r.Start {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Start != out[j].Start {
			return out[i].Start < out[j].Start
		}
		return out[i].End < out[j].End
	})
	merged := out[:0]
	for _, r := range out {
		if k := len(merged); k > 0 && r.Start <= merged[k-1].End {
			if r.End > merged[k-1].End {
				merged[k-1].End = r.End
			}
			continue
		}
		merged = append(merged, r)
	}
	if len(merged) == 0 {
		return nil
	}
	return merged
}

func (h *HunkIndex) findHunk(idx int) (LineRange, bool) {
	lo, hi := 0, len(h.hunks)
	for lo < hi {
		mid := (lo + hi) / 2
		if h.hunks[mid].End <= idx {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo < len(h.hunks) && h.hunks[lo].Start <= idx && idx < h.hunks[lo].End {
		return h.hunks[lo], true
	}
	return LineRange{}, false
}

// Line returns the packed tokens for the 1-based line when it lies inside a
// hunk, or nil otherwise, including out-of-range lines, a closed index, or a
// nil receiver.
func (h *HunkIndex) Line(line int) []crayon.Token {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || h.lang == nil || line < 1 || line > len(h.lines) {
		return nil
	}
	idx := line - 1
	hunk, ok := h.findHunk(idx)
	if !ok {
		return nil
	}
	chunkStart := hunk.Start + ((idx-hunk.Start)/h.window)*h.window
	chunkEnd := min(chunkStart+h.window, hunk.End)
	toks, ok := h.cache.get(chunkStart)
	if !ok {
		toks = h.buildChunk(hunk, chunkStart, chunkEnd)
		h.cache.put(chunkStart, toks)
	}
	off := idx - chunkStart
	if off < 0 || off >= len(toks) {
		return nil
	}
	return toks[off]
}

func (h *HunkIndex) buildChunk(hunk LineRange, start, end int) [][]crayon.Token {
	if hunk.Start > 0 {
		// Seed the hunk-start checkpoint before advancing inside the hunk.
		_ = scannerAt(h.lang, h.lines, &h.checkpoints, hunk.Start, h.window)
	}
	sc := scannerAt(h.lang, h.lines, &h.checkpoints, start, h.window)
	out := make([][]crayon.Token, end-start)
	var buf []crayon.Span
	for i := start; i < end; i++ {
		buf = sc.ScanLine(buf[:0], h.lines[i])
		out[i-start] = packSpansTokens(h.lines[i], buf)
		h.tokenized++
	}
	if end < len(h.lines) {
		h.checkpoints.set(end, sc.Cursor())
	}
	return out
}

// SetMaxWindows bounds the number of cached windows; non-positive values reset
// the default. It is safe to call on a nil receiver.
func (h *HunkIndex) SetMaxWindows(n int) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	h.cache.setMax(n)
}

// TokenizedLines reports how many lines have been tokenized so far. Lines
// skipped to seed a hunk checkpoint are not counted.
func (h *HunkIndex) TokenizedLines() int {
	if h == nil {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.tokenized
}

// Close releases cached tokens, checkpoints, and the source line reference.
// It is idempotent and safe to call on a nil receiver.
func (h *HunkIndex) Close() {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	h.cache.clear()
	h.checkpoints.clear()
	h.lines = nil
	h.hunks = nil
	h.closed = true
}
