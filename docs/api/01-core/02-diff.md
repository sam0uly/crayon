---
slug: api-diff
title: "package crayon/diff"
summary: "Two-sided diff indexing, word/diff tokens, pairing, ranges, anchors, moved blocks, and lazy window/hunk indexes."
---

`import "samouly.fun/crayon/diff"` builds two-sided syntax indexes on top of `crayon`. Feed unchanged lines through `Context` and edited lines through `Old` or `New`; the builder keeps independent scanner state per side while sharing one scan and slab storage whenever the sides agree.

The package also provides word and token diffs, line pairing, range summaries, content anchors, moved-block detection, and lazy window or hunk indexes. All analysis is deterministic and lexical: it uses the scanner’s spans and classes rather than parsing either side.

## Example

```go title="diff.go"
package main

import (
	"fmt"
	"samouly.fun/crayon"
	"samouly.fun/crayon/diff"
)

func main() {
	b := diff.NewBuilder(crayon.Lookup("go"))
	b.Context("x := 1", 1, 1)
	b.Old("y := 2", 2)
	b.New("y := 3", 2)
	idx := b.Build()
	fmt.Println(len(idx.Old(2)), len(idx.New(2)), diff.WordDiff("a b", "a c"))
}
```

## Building an index

`Builder` is mutable, single-goroutine, nil-safe, and not reusable after `Build`; `NewBuilder` and `NewBuilderCap` return `nil` for a nil language. `Context`, `Old`, `New`, `Skip*`, and the line slices passed to analysis helpers take individual lines without trailing `\n` or `\r`, so strip endings first.

The old and new scanners start synced. `Old` and `New` unsync by cloning the old cursor into the new scanner before divergence, and `Context` re-syncs whenever `EqualState` holds, so shared context resumes one scan after an edit closes an open construct.

`*Index` is immutable and concurrent-safe; all methods are nil-safe, and returned token slices alias slab storage. `Index` starts with one shared old side, and `Old`, `New`, or a line-shifted or unsynced `Context` diverges by cloning the old directory and leaf blocks; context-only builds never allocate a second side table.

### Builder reference

| Member | Behavior |
| --- | --- |
| `NewBuilder(lang *crayon.Language) *Builder` | Creates old and new scanners sharing one index; a nil language returns `nil`. |
| `NewBuilderCap(lang *crayon.Language, lines int) *Builder` | As `NewBuilder`, pre-sizing slab storage for roughly `lines` source lines. |
| `Context(src string, oldLine, newLine int)` | Tokenizes one unchanged line on both sides; when synced or converging, scans once and shares storage, while diverged or line-shifted writes store each side independently. |
| `Old(src string, line int)` / `New(src string, line int)` | Tokenize one old-side or new-side line without a diff sign at a 1-based line; each call unsyncs the scanners and ensures the sides have diverged. |
| `SkipContext(src string)` / `SkipOld(src string)` / `SkipNew(src string)` | Advance state without storing tokens; `SkipContext` shares one scan when both sides agree, while `SkipOld` and `SkipNew` bridge one-side gaps. |
| `SetMaxLineBytes(n int)` | Applies the emission cap to both scanners; longer lines advance state while emitting zero tokens, and non-positive values disable the cap. |
| `Cursors()` / `SetCursors(old, new)` | Capture immutable checkpoints for both sides, or restore them and recompute synced state through `EqualState`; a cursor from another language resets that side and marks it degraded. |
| `SeedMidFile(oldFirst, newFirst string, oldStartLine, newStartLine int)` | Marks frontmatter fences seen and enters PHP mode for unclosed PHP open tags; seeds once when synced with matching first lines and start lines. |
| `Reset()` / `ResetOld()` / `ResetNew()` | Clear scanner state, embeds, heredocs, raw delimiters, and degradation; `Reset` clears both sides and marks them synced, while the side-specific methods clear only one side. Stored tokens are not cleared. |
| `Bytes() int` / `Build() *Index` | `Bytes` reports resident heap under construction, and `Build` returns the immutable `*Index` or `nil` for a nil builder. |

### Index reference

| Method | Behavior |
| --- | --- |
| `(x *Index) Old(line int) []crayon.Token` | Packed tokens for a 1-based old-side line, or `nil` when absent or on a nil receiver; the slice aliases slab storage. |
| `(x *Index) New(line int) []crayon.Token` | Packed tokens for a 1-based new-side line, or `nil` when absent; before divergence it reads the shared old-side table. |
| `(x *Index) Language() *crayon.Language` | Language the index was built for, or `nil` for a nil receiver. |
| `(x *Index) Bytes() int` | Approximate resident heap: a fixed 520-byte header on 64-bit plus slab storage and both side directories or leaves; zero for a nil receiver. |
| Packing | Matches `crayon.Token`: start `0..16,383`, biased length `1..8,192`, 5-bit class, and 1-based lines up to `1<<28`, with the same clipping, splitting, and 65,535-token line cap as core indexes. |

## Comparing lines

The analysis helpers work on plain string slices and return deterministic values. They strip newline characters at splitting time only; callers should pass clean lines without trailing endings.

### Word and token diffs

`WordDiff` splits whitespace runs, identifier or number runs (`_`, `$`, Unicode letters, digits, and marks), and single non-word runes, then trims common prefixes and suffixes before a bounded LCS pass. `DiffLineTokens` adds scanner classes to prevent cross-role matches, while same-class gaps retain word-level precision; over-budget class-aware matching falls back to `WordDiff`.

| API | Behavior |
| --- | --- |
| `Change` | Pairs differing half-open byte ranges with `OldStart`, `OldEnd`, `NewStart`, and `NewEnd`; either side may be empty for a pure insertion or deletion. |
| `WordDiff(oldLine, newLine string) []Change` | Returns `nil` for identical lines; the LCS budget is 4,096 tokens per side and `1<<20` cells, and over budget it returns one change covering the whole unmatched middle. |
| `DiffLineTokens(lang *crayon.Language, oldLine, newLine string) []Change` | Tags tokens with a fresh scanner per line; a nil language behaves like `WordDiff`, and class-aware LCS over budget falls back to `WordDiff` on the whole line. Results are ordered by old-line appearance. |

For example, `WordDiff("hello beautiful world", "hello awesome world")` returns one change from byte 6..15 on the old side to 6..13 on the new side. `DiffLineTokens(crayon.Lookup("go"), "if x {", "for x {")` returns one change from bytes 0..2 to 0..3.

### Line pairing

`PairLines` pairs exact common prefixes and suffixes directly, then uses exact unique lines on both sides as patience anchors ordered by a longest-increasing-subsequence pass. Remaining gaps use bounded optimal similarity alignment up to 4,096 cells and a windowed greedy pass with a 16-line window beyond that.

Candidate similarity requires at least `0.5`; matches weigh exact text and class as 4, same text with a different class as 3, and same class with different text as 1, divided by four times the larger non-space token count. Lines with more than 96 tokens use multiset token-bag similarity instead of LCS, and a nil language uses word tokens with `Plain` classes.

| API | Behavior |
| --- | --- |
| `Pair` | Aligns one old line with one new line; `Old` and `New` are 0-based indices, `-1` marks an insertion or deletion, and both are never `-1`. |
| `PairLines(lang *crayon.Language, oldLines, newLines []string) []Pair` | Returns deterministic pairs accounting for every line on both sides, preserving multiline state through one sequential scanner per side; empty inputs may return `nil`. |

For `old = ["a","b","c"]` and `new = ["a","B","c","d"]`, `PairLines` returns `{0,0}`, `{1,-1}`, `{-1,1}`, `{2,2}`, and `{-1,3}`.

### Ranges

`LineRange` is a half-open `[Start, End)` span over 0-based lines; `Len` returns the line count and `Empty` reports `Len() == 0`. `RangeDiff` summarizes `PairLines` output, mapping each pair to one equal, modified, deleted, or added range and merging consecutive same-kind changes when both sides are contiguous.

| API | Behavior |
| --- | --- |
| `RangeKind` | Values `RangeEqual` (`"equal"`), `RangeModified` (`"modified"`), `RangeDeleted` (`"deleted"`), and `RangeAdded` (`"added"`); `String()` returns `"unknown"` out of range. |
| `RangeChange` | Fields `Kind`, `Old LineRange`, and `New LineRange`; a deletion has an empty `New` range at the insertion point, an addition has an empty `Old` range, and equal or modified ranges are non-empty on both sides. |
| `RangeDiff(lang *crayon.Language, oldLines, newLines []string) []RangeChange` | Maps the whole document in order using `PairLines`; results may be empty. For `old = ["a","b","c"]` and `new = ["a","B","c","d"]`, it yields equal `[0,1)→[0,1)`, deleted `[1,2)→[1,1)`, added `[2,2)→[1,2)`, equal `[2,3)→[2,3)`, and added `[3,3)→[3,4)`. |

### Anchors and moved blocks

`Anchor` identifies a line by content and nearby context rather than by line number, so insertions elsewhere leave the digest stable. `AnchorID` covers the target line and up to two neighbors on each side, hashing a 4-byte little-endian relative offset (`line - lo`), then each covered line’s 4-byte little-endian length and bytes with SHA-256, and hex-encoding the first eight digest bytes as 16 lowercase hex characters.

`MovedBlocks` starts from unpaired old and new lines after `PairLines` and nominates candidate starts from exact lines and token-shape buckets. Buckets hold at most 128 lines and each old line considers at most 64 candidates; contiguous lines match byte-for-byte or with similarity at least `0.65`, and the best candidate is the longest, then highest average similarity, then lowest new index.

| API | Behavior |
| --- | --- |
| `Anchor{Line int; ID string}` | Identifies one line by content plus context; `Line` is 0-based and `ID` is the digest. |
| `AnchorID(lines []string, line int) string` / `LineAnchors(lines []string) []Anchor` | Return a stable digest for one 0-based line or one `Anchor` per line in order; out-of-range lines return `""` and empty input returns `nil`. |
| `MovedBlock{Old, New LineRange; Renamed bool; Similarity float64}` | Describes a contiguous block found at different positions; `Renamed` is true when paired lines are token-similar rather than byte-identical, and `Similarity` is average line similarity in `[0,1]`. |
| `MovedBlocks(lang *crayon.Language, oldLines, newLines []string) []MovedBlock` | Returns blocks in ascending old-line order; whitespace-only blocks on either side and unmatched blank lines are ignored, and exact lines score `1.0`. |

## Lazy window and hunk indexes

`WindowIndex` and `HunkIndex` lazily tokenize windows on one side using cursor checkpoints and a bounded LRU cache. They are concurrent-safe through an internal mutex, all methods are nil-safe, and `Close` is idempotent. Token slices alias cached storage and may be evicted; copy them if you need to retain them across further `Line` calls.

| Setting or method | Default | Behavior |
| --- | --- | --- |
| `windowLines` argument | `64` | Non-positive values use `64`; windows align to this size. |
| Max cached windows | `4` | `SetMaxWindows(n)`; non-positive values reset to `4`, and calls are no-ops after `Close` or on a nil receiver. |
| Checkpoint table | `64` entries | FIFO eviction of the oldest recorded line boundary. |
| `Line(line int) []crayon.Token` | — | Packed tokens for a 1-based line, or `nil` out of range, outside every hunk, after `Close`, or on a nil receiver; may lazily tokenize the containing window or chunk. |
| `TokenizedLines() int` / `Close()` | — | `TokenizedLines` counts lines actually tokenized, excluding skipped seeding lines; `Close` releases cache, checkpoints, source lines, and normalized hunks. |
| `NewWindowIndex(lang, lines, windowLines)` | — | Returns `nil` for a nil language; windows align to `(idx / windowLines) * windowLines` over 0-based indices, prior windows stay in the LRU cache, and boundary checkpoints let later windows resume. |
| `NewHunkIndex(lang, lines, hunks, windowLines)` | — | Returns `nil` for a nil language; hunks are 0-based half-open ranges clamped to `[0, len(lines)]`, sorted, and merged when overlapping or adjacent. Chunks align relative to hunk start and cap at hunk end. |

A hunk starting after line 0 seeds a checkpoint at `hunk.Start` so in-hunk requests do not tokenize unrelated lines. Both indexes still preserve multiline state by skipping earlier lines, so comments, strings, heredocs, and embeds receive context-accurate tokens; checkpoints let later windows or hunks resume without rescanning from the beginning.

## Limits and ownership

Builder methods and line-slice APIs never split or normalize `\n` or `\r`; pass lines without trailing endings. `Builder` is mutable and single-goroutine, `Index` is immutable and concurrent-safe, and `WindowIndex` or `HunkIndex` values are mutex-protected with idempotent `Close`.

`Index` storage shares `crayon.Token` limits: starts before 16,383, ends clipped at 16,383, spans over 8,192 bytes split, and at most 65,535 tokens per line. `ScanLine` spans have no packed ceiling.

Analysis bounds are fixed: `WordDiff` and `DiffLineTokens` use 4,096 tokens per side and `1<<20` cells, `PairLines` uses 4,096-cell optimal regions with a 16-line greedy window and 96-token similarity fallback, and `MovedBlocks` caps buckets at 128 and candidates at 64. Lazy indexes default to 64-line windows, 4 cached windows, and 64 checkpoints.

## Related pages

Return to [package crayon](/docs/api/core/crayon), [the Language Registry](/docs/api/core/languages), and the [API Reference](/docs/api). For workflows, see the [Diffing and analysis tutorial](/docs/tutorial/diffing/diff).
