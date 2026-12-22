---
slug: api-internals
title: "Internals & Benchmarks"
summary: "State packing, packed tokens, prepared and detection tables, SWAR fast paths, embed/heredoc/raw limits, slabs, benchmarks, and invariants."
---

This chapter documents the exact implementation contracts that shape Crayon’s public API: packed state, token bits, prepared and detection tables, fast paths, bounded side tables, slab storage, benchmark methodology, and extension rules. For the design overview, see [Architecture & Design](/docs/api/architecture).

## Example

```go title="internals.go"
package main

import (
	"fmt"
	"samouly.fun/crayon"
)

func main() {
	tok, ok := crayon.Span{Start: 5, End: 11, Class: crayon.String}.Pack()
	start, end, class := tok.Unpack()
	fmt.Println(ok, start, end, class) // true 5 11 String
}
```

## Packed state and saturation

`Scanner.ScanLine` consumes one line without a trailing newline, appends ordered non-overlapping spans to `dst`, and carries packed `scanState` (`uint64`) plus side tables for multiline comments, strings, raw strings, heredocs, JSX, interpolations, and at most two embedded frames. Most cross-line state fits in the `uint64`; non-fixed-width data such as open C++ raw and PostgreSQL dollar delimiters and queued heredoc terminators lives in side structures snapshotted into `Cursor`.

| Bits | Fields and meanings |
| --- | --- |
| `0..10` | `stateRule` (`0..3`) for string-rule index plus one or raw kind when `stateRaw`; flags for triple, doc, tag, block, and expression-start hint; JSX `stateMode` (`9..10`) for `js`, `tag`, `children`, or `expr`. |
| `11..24` | `stateDepth` (`11..14`) JSX element depth saturating at 15; `stateBrace` (`15..18`) JSX expression brace depth saturating at 15 and aliasing multiline JSX generic depth in `tag` mode; closing-tag bit `19`; `stateRaw` bit `20`; `stateRun` (`21..24`) raw hash, equals, or quote run saturating at 15. |
| `25..37` | `stateCDepth` (`25..27`) nested block-comment depth saturating at 7 and aliasing C# raw interpolated dollar count when raw; `stateDelim` (`28..32`) one-based side raw delimiter index `1..31` (`0` means none or empty); heredoc bit `33`; preprocessor bit `34`; interpolation bit `35`; alternate block-comment bit `36`; YAML block-scalar bit `37`. |
| `38..43` | `stateIndent` YAML block-scalar minimum indent saturating at 63, aliased with multiline interpolation: bit `38` marks active interpolation and bits `39..43` store brace or paren depth saturating at 31. |
| `44..63` | Two 10-bit JSX-inside-`{expr}` return frames (`stateJSXFrame0` and `stateJSXFrame1`); each frame stores an active bit, target depth, saved brace depth, and saved return bit. |

### Saturation and degradation

The scanner is marked degraded when the full JSX return stack is occupied, an active JSX frame reaches target depth or saved brace 15, block or alternate comment depth reaches 7, a Lua or raw run reaches 15, multiline interpolation depth reaches 31, a C# raw interpolated dollar count reaches 7, block-scalar indent reaches 63, or JSX element or brace depth reaches 15 outside `js` mode. `len(dels) > 31`, a missing delimiter lookup, embed stack overflow, or heredoc overflow also saturate a side.

Degradation is sticky: once any side saturates or overflows, `degraded` stays true until `Reset`, `ResetOld`, `ResetNew`, or restoring a non-degraded `Cursor` clears it. `Cursor.Degraded()` and `StateInfo.Degraded` expose it, and `Cursor.Equal` or `Scanner.EqualState` refuse equality when degraded so saturated histories such as 7 versus 8 nested comments do not compare equal.

### Cursor snapshots and equality

A cursor snapshot contains the language, packed `scanState`, `seenHost`, `degraded`, a two-frame embed stack copy with each frame’s immutable rule pointer, classes, fence and line-fence flags, and cloned heredoc queue, a cloned host heredoc queue, and at most three raw delimiter strings for host and two embed frames. Snapshotting sets `degraded` if the side is saturated, clones heredoc queues, and normalizes each raw delimiter index to its actual string while clearing the index from the copied state.

`SetCursor` re-interns non-empty delimiter strings into the new scanner’s side table when the restored state is raw; a cursor from another language resets state, `seenHost`, heredocs, and embeds and marks the scanner degraded. An unresolved delimiter index keeps the index and records `missingRawDelimiter` (`"\x00"`), an impossible delimiter that prevents premature raw-string close and keeps the cursor degraded on restore.

`EqualState` skips cursor construction when both scanners are non-nil, same-language, non-degraded, equal in state and `seenHost`, neither raw nor in a heredoc, at embed depth 0 without overflow, with empty or non-overflow heredoc sets, delimiter tables of length at most 31, and unsaturated state; otherwise it compares snapshots exactly. `Cursor.Equal` compares non-degraded state, language identity, `seenHost`, the three delimiter strings, heredoc queues where overflow fails equality, and embed frames where overflow fails equality.

## Packed token layout

A packed `crayon.Token` is 32 bits wide: bits `18..31` store the start offset `0..16,383` (`TokenMax = (1<<14)-1`), bits `5..17` store `length-1` for `1..8,192` bytes (`TokenMaxLen = 1<<13`), and bits `0..4` store a class mask `0..31` with public values `0..22` (23 public classes, with `31` reserved internally as `ctxSentinel`).

Index emission and the equivalent in `diff` skip negative starts, starts past `TokenMax`, and empty ranges; clip ends to `TokenMax`; split spans longer than `TokenMaxLen` into consecutive tokens; and cap each line at `0xffff` (65,535) tokens. `Span.Pack` validates `0 <= Start <= TokenMax` and `1 <= End-Start <= TokenMaxLen` and rejects anything else.

## Prepared and detection tables

The prepared registry contains `preparedLangCount` 158 language profiles: 150 public `Languages()` entries plus 8 internal template-expression or helper tables, with `php` appearing twice in the public list. Fixed pools hold 1792 `uint64` fast slots, 952 `uint32` open-addressed slots, and 7658 `uint32` sorted entries, and the static store is filled once deterministically during initialization.

Language definitions store words in six `|`-separated sections in fixed order: keywords, types, constants, booleans, functions, and builtins, with base and own words prepared together at initialization. Hot case-sensitive languages without case folding and with a single word source and `fsCode`, `fsJS`, or `fsShell` use a cuckoo-hashed `fastTab` for 1–7-byte words combined with an open-addressed `wordTab` for longer words and remaining contextual rules; other hot languages put all words in `wordTab`. Long-tail, mixed, and case-insensitive languages use compact sorted `wordSorted` entries with binary search and ASCII case folding, contextual entries use `ctxSentinel = 31`, and `wordLenMask [64]uint16` rejects identifier lengths that cannot match keywords by first byte.

| Detection table | Entries | Keys and target |
| --- | --- | --- |
| Exact filename table | 57 | Case-insensitive exact filenames mapped to language indices. |
| Extension table | 286 | Extensions without a leading dot mapped to language indices. |
| Fence-tag table | 325 | Markdown fence tags and name aliases mapped to language indices. |
| Packed lookup entries | — | Each entry is a compact 3-byte `detectIdx`: an 11-bit blob-string offset, a 5-bit key length, and an 8-bit index into the ordered language slice. Keys are lowercase and sorted, and lookup uses a case-folding binary search with no allocations. |

Per-language extension and filename specifications back `Language.Extensions()` and `Filenames()` through each language’s `extIdx`, while name aliases and fence tags live in the fence-tag table. The exact filename, extension, and fence-tag tables are kept sorted so lookups stay allocation-free.

## Fast paths and SWAR

Portable SWAR helpers perform 8-byte word-at-a-time scans with safe slicing, scalar shifts, and ORs, without `unsafe` or `encoding/binary`. `skipSpacesLong` accelerates runs of ASCII spaces only, ending at a tab or other non-space while its scalar tail handles fewer than 8 bytes; `skipMDPlainLong` advances through Markdown prose bytes that cannot start inline constructs; and `scanStringStopLong` scans to a quote or selected stop set using the zero-byte test `(x - 0x0101010101010101) &^ x & 0x8080808080808080` with `bits.TrailingZeros64`.

| Fast scanner | Runs for | Notes |
| --- | --- | --- |
| `fsNone` | No dedicated fast scanner | Top-level line-only languages such as SCSS, Less, JSON5, INI, Typst, and many long-tail tables go through prepared line scanning; markup, JSX, heredoc, or embed languages fall through to generic scanning. Base definitions do not inherit `fastScan`. |
| `fsCode` | `lineCodeFast` | Go, Rust, Python, C/C++, Java, C#, Kotlin, Swift, Dart, and other brace or indent code tables. |
| `fsJS` / `fsCSS` | `lineJSFast` / `lineCSSFast` | JavaScript, TypeScript, TSX, and CSS; SCSS and Less stay on `fsNone`. |
| `fsJSON` / `fsYAML` / `fsTOML` | `lineJSONFast` / `lineYAMLFast` / `lineTOMLFast` | JSON; YAML including indented block-scalar continuation; TOML and `gitconfig`, while INI uses dedicated line handling. |
| `fsShell` / `fsMarkdown` | `lineShellFast` / `lineMarkdownFast` | Shell and fish including heredoc queue integration; Markdown prose and headings, with fence open and close bypassing the embed host scanner. Typst backtick raw fences are handled inside Typst line handling rather than `fsMarkdown` or embed frames. |

### Dispatch and gating

The outer gate is `!degraded` and a line length within `maxLineBytes` when set; degraded scanners and over-length lines use generic scanning, which still advances state accurately while suppressing emission for over-length lines. The top-level `fsCode` no-state shortcut requires no embed, no markup, embed depth 0, zero state, and no active heredoc; active heredoc bodies at depth 0 handle quoted or plain bodies as one `String` span and close a terminator ending at end of line directly, while interpolation-bearing bodies and trailing code after a PHP terminator fall through.

A fenced frame at depth 1 closes its fence directly, and a non-embed inner language whose `fastScan` is `fsCode` with no active heredoc calls `lineCodeFast` with the frame’s state; other inner languages fall through. At top level with depth 0 and no active heredoc, blank lines and simple `//` or `#` comments return early, Markdown prose and headings use `lineMarkdownFast`, Markdown fence openers with zero state push a fence frame directly, and markup hosts use markup line handling with fallback to generic scanning when embedding.

Otherwise dispatch follows `fastScan`: `fsCode` and `fsCSS` handle some carried states inline and fall back to prepared line scanning for complex states, `fsJS` runs only for non-JSX tables or JSX `js` mode while JSX `tag`, `children`, and `expr` stay generic, and `fsJSON`, `fsTOML`, `fsYAML`, and `fsShell` fall back when carried state is non-zero, with YAML resuming a carried block scalar fast.

### Parity and fuzzing

Parity tests force `fastScan = fsNone` as a baseline and compare fast output span-for-span and state-for-state across fixtures and line sets, while fuzz targets feed arbitrary single lines to every language three times in sequence and verify ordered, non-overlapping, in-bounds, valid-class, rune-aligned spans for valid UTF-8. Index and diff fuzz targets check cursor resume parity and token packing invariants across embed-capable paths.

## Embeds, heredocs, and raw delimiters

### Embedded frames and fences

An embed rule holds literal open and close markers, an optional language, fence flags (`Fence`, `BacktickOnly`, `LineFence`), and optional open and close classes where zero means `Tag`. Presets include HTML `<script>` and `<style>`, Vue, Svelte, Astro, PHP pages (`<?php`, `<?=`, `<?`), EEx, HEEx, ERB, EJS, Jinja, Handlebars, Mustache, Liquid, and Markdown fences, and each side holds at most two open frames; pushing past two sets overflow and degrades the side.

A fence opens only from a line whose first non-blank run, skipping space, tab, and CR, is at least 3 backticks or tildes; backtick fences reject any later backtick on the same line, `BacktickOnly` disables tildes, the tag ends at whitespace, `{`, or `,`, and a fence closes on a line with at least the same run count and only whitespace after it. A line fence matches whole trimmed lines such as Astro `---` frontmatter, and `seenHost` prevents later horizontal rules from reopening TypeScript mode after real host content. Inline embeds such as `<?php`, `<%=`, `{{`, `{%`, and `{#` open mid-line and may stay open across lines; close scanning is aware of inner-language strings and comments, `openTag` scans multiline `<script ...>` attributes as host markup until `>`, and attribute hints such as `lang="ts"` on script or `lang="scss"` on style can select a specialized inner table.

### Heredoc queue

Heredoc kinds are shell, Ruby, Perl, PHP, and HCL. Each scanner side has a FIFO queue of up to 8 open heredocs with terminator words up to 24 bytes, and slot flags cover indentation allowance, tab-only indentation for shell `<<-`, word-boundary closing for PHP, and quoted delimiters that suppress interpolation; opening fails and sets overflow when the queue is full or a delimiter is too long.

Unquoted bodies highlight interpolation, while quoted heredocs and closing terminator lines emit one `String` span. PHP terminator lines emit the terminator as `String` up to the identifier end and, when the last queued heredoc closes with trailing code such as `EOT;` or `EOT . " world";`, scan that suffix as normal code with shifted spans; PHP close matching accepts a word boundary followed by spaces or end, or a valid continuation byte. Multiple openers on one line close FIFO, and freed slots are zeroed so equality comparisons remain exact.

### Raw delimiters and mid-file seeding

C++ raw strings (`R"tag(...)tag"`) and PostgreSQL dollar-quoted strings carry only a 5-bit delimiter index in `scanState`, while non-empty strings live in a per-side intern table called `dels`. Empty delimiters (`R"(...)"`, `$$...$$`) use index 0 without interning, and up to 31 distinct delimiters are interned at indices `1..31`.

Overflow appends an empty 32nd sentinel so `len(dels) > 31` marks the scanner or cursor degraded, but the open path receives index 0 from delimiter interning, so that literal is stored as if it had an empty delimiter and can close on a bare `)"` or `$$`. Unresolved delimiter indices return `missingRawDelimiter` (`"\x00"`), an impossible delimiter that prevents raw-literal close, and that path applies to degraded or corrupt indices rather than normal open overflow; raw delimiters are snapshotted into cursors and restored into fresh scanners.

`SeedMidFile(firstLine, startLine)` sets `seenHost = true` when `startLine > 1`, so leading frontmatter and line-fence guards behave as if earlier host lines existed. On HTML-embedded PHP pages it enters PHP mode when `firstLine` opens an unclosed `<?php`, `<?=`, or bare `<?` except `<?xml` outside HTML comments. This is an approximation, not a checkpoint substitute when the first visible line lies inside open constructs; exact state needs a `Cursor` captured from the start or a known boundary.

## Slabs and line directories

The slab package provides non-copying token storage shared by `crayon.Index`, `diff.Index`, and lazy indexes. `Store` starts at 512 words (2 KiB) and grows new slabs to `min(previous capacity * 2, 65,536 words)` (256 KiB), raised to the request when larger; earlier slabs are never reallocated, so `Lookup` token slices stay valid as lines append.

| Component | Contract |
| --- | --- |
| Slab store | `Init(lines)` pre-allocates only when `lines > 0`, using `min(max(lines*6, 512), 65536)` words. `Commit` produces `(slabIdx << 32) \| (offsetInSlab << 16) \| count`, `Lookup` slices directly from the slab, and the 16-bit count matches the 65,535 token cap. `Store.Bytes` counts `4 * cap(slab)` per slab plus `24 * cap(slabs)` when the slab-pointer slice grows past its inline 12-slot array. |
| Two-level sparse side | Lines are 1-based up to `1<<28`; anchors begin at the 256-line block containing the first write (`base`), lazily allocating 256-entry leaf pages of 2 KiB each and growing leaf chunks through 1, 2, 4, and 8 pages. Directory pointers stay inline in a 4-slot array until growth needs a heap slice, and writes below `base` shift or prepend directory pointers without copying leaf blocks. `Side.Bytes` counts spilled directory backing (`8 * cap(dir)` when capacity exceeds the 4-slot inline array) plus 2048 bytes per non-nil leaf referenced by the directory and per remaining unused page in the current chunk. |
| Diff sharing and bytes | `diff.Index` starts with one shared old side; `Builder.Old`, `New`, and a line-shifted or unsynced `Context` diverge by cloning the old directory and leaf blocks into a new side on first divergence, so context-only builds use one side table. `Index.Bytes()` is a fixed approximation on 64-bit (416 bytes for core, 520 for diff, including inline headers) plus store, slab, and side directory or leaf allocations. |

## Benchmarks

The cross-engine harness, corpus, and run scripts are kept separately from the library source, and generated results are not API constants; the snapshot below is a reproducible dated run. Suites compare Crayon with Glint, Chroma, and gotreesitter through public APIs using Go 1.27.3, `GOMAXPROCS=1`, and 6 runs.

| Suite or metric | Definition |
| --- | --- |
| Suites | `files/scored` is input files over files with a usable gotreesitter grammar or highlight query; `full/high-coverage` is all scored rows over rows whose reference query colors at least 50% of non-whitespace bytes. **Main** covers 15 common-language samples (`c`, `cpp`, `css`, `go`, `html`, `java`, `js`, `json`, `md`, `py`, `rs`, `sh`, `toml`, `ts`, `yaml`); **Long tail** covers 129 files with 121 scored; **Conformance** covers 21 messy embed, template, SCSS, TSX, Prisma, and WGSL files; **Real bench** covers 11 vscode-textmate or syntect samples; **Upstream** covers 227 tree-sitter, nvim-treesitter, and sublime syntax fixtures; **Overall** combines Main and long tail at 144 files and 136 scored. |
| Measurement | Accuracy is per-byte agreement over non-whitespace bytes versus gotreesitter v0.59.0 highlight queries, mapping both engines into 13 coarse classes including `Plain`; reports include full and high-coverage accuracy, coverage, precision, recall, F1, confusion pairs, and longest mismatch spans per row. Speed is median ns/line at `GOMAXPROCS=1` after warmup, allocations use `testing.AllocsPerRun` with reused buffers, binary delta is the stripped difference between a tiny detect-and-tokenize program and an empty Go program built with `-trimpath -ldflags="-s -w"` and `CGO_ENABLED=0`, and retained heap is the `HeapAlloc` delta after warming Main in a fresh process, GC, `FreeOSMemory`, and GC again. |

| Tool | Main geomean ns/line | Allocs/line (mean) | Stripped binary delta | Retained heap |
| --- | --- | --- | --- | --- |
| Crayon | ~69 | 0 | 733,184 B (~716 KiB) | 0 B |
| Glint | ~90 | 0 | 331,776 B (~324 KiB) | ~22 KiB |
| Chroma | ~27,585 | ~189.4 | 4,952,064 B (~4.7 MiB) | ~1.8 MiB |
| gotreesitter | ~7,092 | ~3.68 | 29,999,104 B (~28.6 MiB) | per-document tree |

Accuracy at full and high coverage is: Main 93.8%/94.0%, Long tail 85.1%/90.0%, Conformance 88.8%/90.7%, Real bench 95.2%/94.7%, Upstream 86.6%/91.4%, and Overall 86.1%/90.5%. Microbenchmarks cover line scanning, viewport rendering, indexing, detection, per-language samples, and diff indexing.

## Invariants and extension guidance

### Contracts and allocations

Emitted line spans are ordered, non-overlapping, half-open byte ranges within the line, and consumers rely on that for HTML and ANSI rendering, bracket scanning, and annotation segmentation. Spans cover only non-`Plain` regions; uncovered bytes such as spaces, omitted punctuation, and unmarked identifiers are `Plain` by convention and produce no `Plain` span. Scanner methods receive a line without trailing `\r` or `\n`, while `Tokenize`, `IndexDocument`, and formatters split LF or CRLF and strip CR; `Index` line keys are 1-based and bounded by `1<<28`.

`Language`, `Cursor`, `Theme`, formatters, `Renderer`, and built indexes are immutable after construction, and prepared tables are filled once at initialization and never mutated at runtime. All cross-line counters are bounded; at the cap the scanner marks degraded rather than silently wrapping, and `Cursor.Equal` and `EqualState` remain conservative under saturation. A new fast scanner or optimization must match generic spans and next-line state on every line, including error and edge cases, covered by parity tests.

Normal `ScanLine` with reused `dst[:0]` and sufficient capacity performs zero per-line allocations for ordinary lines, as asserted by allocation tests. Lazy allocations remain: the first heredoc opener allocates its heredoc set, growing the raw-delimiter intern table allocates `dels`, `SkipLine` allocates its scratch buffer on first use, `StateInfo()` allocates `EmbedLanguages` while embeds are open, and cursor snapshots or clones allocate; static language and prepared tables perform no lazy per-scan allocation.

### Extension guidance

When adding or editing language metadata, keep the ordered language list, packed detection tables, aliases and fence tags, and extension and filename specifications consistent, and regenerate the prepared registry after language changes rather than hand-editing generated output. For new multiline semantics, add a bit field or bounded side table, include it in `Cursor` snapshot and equality plus `StateInfo`, update saturation detection and tests, and audit aliased bit ranges. For a new or changed fast scanner, add parity tests and confirm `ScanLine` guards route complex cases to generic scanning; when classes change, update formatting, theme, HTML suffix, and semantic mappings, then run the full test suite including race runs and relevant benchmark regressions.

The prepared registry has a generated header and must be regenerated rather than edited by hand; it reflects the prepared language list and fixed pool capacities. Detection tables are packed arrays whose language bytes index the ordered language list, so out-of-order edits can silently map a filename or fence tag to the wrong language while still compiling.

## Related pages

See [Architecture & Design](/docs/api/architecture) and the [API Reference](/docs/api). For core scanning details, return to [package crayon](/docs/api/core/crayon) and [package diff](/docs/api/core/diff).
