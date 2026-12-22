---
slug: api-crayon
title: "package crayon"
summary: "Detection and registry, Scanner, Cursor, Span/Token, Tokenize, Index, StateInfo, and DetectionCandidate."
---

`import "samouly.fun/crayon"` provides the line-incremental scanner, static language registry, checkpoint cursors, one-shot helpers, and packed random-access index underlying the other Crayon packages. It is a lexical scanner, not a parser: lines become spans while compact state crosses line boundaries.

## Example

```go title="detect_scan.go"
package main

import (
	"fmt"
	"samouly.fun/crayon"
)

func main() {
	lang := crayon.Detect("main.go", "package main")
	spans := crayon.NewScanner(lang).ScanLine(nil, `fmt.Println("hi")`)
	fmt.Println(len(spans), spans[0].Class)
}
```

## The scanning model

A `Span{Start, End int32; Class Class}` is a half-open `[Start, End)` byte range within one line. Emitted spans are ordered and non-overlapping, uncovered bytes are plain text with no `Plain` span, and `Scanner.ScanLine` accepts a line without trailing `\n` or `\r`.

A `Scanner` carries state across block comments, strings, raw and triple strings, heredocs, JSX, interpolations, and up to two nested embedded frames. Create it with `NewScanner`; the zero value is unusable, while all methods are nil-safe.

`Cursor` is an immutable line-boundary checkpoint copied by value, and a zero `Cursor` means start-of-file. `StateInfo` projects the active scanner or cursor state into readable fields.

`*Language`, `Cursor`, and `*Index` are immutable and safe to share across goroutines; `Scanner` and `IndexBuilder` are mutable and belong to one goroutine. Reuse `dst[:0]` in `ScanLine` to avoid per-line heap allocation on normal lines.

Saturating a bounded counter, such as deep comments or JSX, many heredocs or raw delimiters, or oversized fences, sets `StateInfo().Degraded` and `Cursor().Degraded()` and disables fast paths. Degraded scanners and cursors never compare equal; clear degradation with `Reset` or by restoring a non-degraded same-language `Cursor`, and note that `Reset` keeps `SetMaxLineBytes`.

## Detection and lookup

`Detect` chooses a table from a path and optional first line, while `DetectContent` adds leading source for overloaded extensions and unknown paths. `DetectCandidates` returns deterministic ranked hypotheses, `Lookup` resolves names, aliases, extensions, filenames, and fence tags, and `Languages` returns a fresh sorted slice of all tables.

| Function | Behavior |
| --- | --- |
| `Detect(path, firstLine string) *Language` | Exact filenames, extensions, filename conventions, overloaded extensions (`.h`, `.m`, `.pp`), or first-line shebangs, headers, and modelines; accepts `/` and `\`, strips trailing separators, and returns `nil` when unknown. |
| `DetectContent(path, head string) *Language` | Line 1 uses `Detect`; overloaded-extension disambiguation inspects at most 40 lines or 2,048 bytes of `head`, and unknown paths check lines 2–5 plus the last non-empty line. |
| `DetectCandidates(path, head string) []DetectionCandidate` | Returns ranked hypotheses once per language with its strongest evidence; ties break by `Language.Name()` then `Reason`; returns `nil` when no evidence matches. |
| `Lookup(name string) *Language` | Case-insensitive after trimming ASCII spaces and tabs; accepts canonical names, aliases (`ts`, `c++`, `golang`, `phtml`), extensions (`".go"`), filenames (`"Makefile"`), and Markdown fence tags; returns `nil` when unknown. |
| `Languages() []*Language` | Returns a fresh slice of 150 tables sorted by `Name()`; there are 149 distinct names because `php` appears twice, once for standalone PHP and once for HTML-embedded pages. |
| `Language` methods | Opaque immutable nil-safe type with no exported fields; `Name()` returns the canonical name or `""`, `String()` returns `Name()`, `Extensions()` returns a fresh leading-dot copy or `nil`, and `Filenames()` returns a fresh exact-name copy or `nil`. |
| `DetectionCandidate` | Fields `Language *Language`, `Score int`, and `Reason string`; evidence comes from a basename, extension, content or modeline, shebang, leading Markdown fence tag, or alias lookup. |

Path detection uses the final basename and recognizes `Dockerfile.*`, `Containerfile.*`, `.env.*`, and `Makefile.*` conventions; `.h`, `.m`, and `.pp` are disambiguated from the first line or leading content. Modelines use Vim `ft=` or `filetype=` syntax and Emacs `-*- mode: ... -*-` syntax through the fence-tag table. Shebangs skip `/usr/bin/env` flags and assignments to recognize versioned interpreters such as `python3`, `ruby3.2`, and `node20`.

Scores rank evidence from strongest to weakest; each language appears at most once in `DetectCandidates`.

| Score | Reason | Evidence |
| --- | --- | --- |
| `100` | `"exact filename"` | Registered exact filename. |
| `99` | `"filename convention"` | Prefix convention such as `Dockerfile.*`, `Containerfile.*`, `.env.*`, or `Makefile.*`. |
| `95` | `"content disambiguation"` | `DetectContent` differs from the extension-only hit. |
| `91` | `"extension disambiguated by first line"` | First-line marker disambiguates an overloaded extension. |
| `90` | `"extension"` | Registered extension. |
| `80` | `"shebang"` | First line `#!` resolves through the shebang table, including `/usr/bin/env` flags and assignments. |
| `70` | `"content"` or `"first line"` | Content or modeline evidence without an extension match, or a lower-ranked first-line candidate alongside a path match. |
| `60` | `"fence tag"` | First non-blank line opens a Markdown fence with a known tag. |
| `50` | `"alias"` | Basename resolves through `Lookup`, for example `"golang"`. |

For example, `DetectCandidates("lib.h", "#include <vector>\nclass Foo {};\n")` returns C++ first at score 95 and includes C at score 90. See the [Language Registry](/docs/api/core/languages) for all table entries.

## Scanner

`NewScanner` returns `nil` for a nil language, and every scanner method is nil-safe. `ScanLine` appends spans to `dst` while preserving `dst[:len(dst)]`; `SkipLine` advances state with the same parity without emitting spans.

| Method | Behavior |
| --- | --- |
| `NewScanner(lang *Language) *Scanner` | Scanner for `lang`, or `nil` when `lang` is nil. |
| `(s *Scanner) Language() *Language` | Configured language, or `nil` for a nil receiver. |
| `(s *Scanner) ScanLine(dst []Span, line string) []Span` | Tokenizes one line without a trailing newline; appends to `dst`, preserving existing elements; a nil receiver returns `dst` unchanged. |
| `(s *Scanner) SkipLine(line string)` | Advances cross-line state across `line` without spans. |
| `(s *Scanner) SeedMidFile(firstLine string, startLine int)` | When `startLine > 1`, marks leading frontmatter fences seen; HTML-embedded PHP page scanners enter PHP mode when `firstLine` leaves `<?php`, `<?=`, or bare `<?` (except `<?xml`) unclosed outside HTML comments. |
| `(s *Scanner) SetMaxLineBytes(n int)` | Suppresses span emission when `len(line) > n` while still advancing state; a non-positive value disables the cap. |
| `(s *Scanner) Cursor() Cursor` / `SetCursor(c Cursor)` | Checkpoint at the current boundary, or restore `c` or start-of-file for a zero cursor; a cursor from another language resets state and marks the scanner degraded. |
| `(s *Scanner) EqualState(other *Scanner) bool` | Compares state without building cursors on the fast path; degraded, different-language, or saturating state returns false; nil receivers equal only when both are nil. |
| `(s *Scanner) StateInfo() StateInfo` | Readable snapshot at the current boundary; a nil scanner yields the zero value. |
| `(s *Scanner) Reset()` | Clears block and string state, embedded frames, heredoc queues, raw delimiter tables, frontmatter tracking, and degradation for the same language while keeping `SetMaxLineBytes`. |

`SeedMidFile` is an approximation for resuming after skipped headers; it does not reconstruct arbitrary open comments, strings, heredocs, or embeddings. `Reset` is the cheap way to reuse a scanner, and `SetCursor` restores mid-comment, mid-embed, and mid-heredoc state exactly.

## Cursor

`Cursor` is an opaque immutable checkpoint copied by value; snapshots normalize open raw-delimiter indices into strings so they can move between scanners. Restoring a missing delimiter index keeps the cursor degraded so a raw string cannot close prematurely.

| Method | Behavior |
| --- | --- |
| `(c Cursor) Language() *Language` | Captured language, or `nil` for a zero cursor. |
| `(c Cursor) Degraded() bool` | Reports whether table overflow or packed-state saturation occurred; exact convergence is not guaranteed. |
| `(c Cursor) Equal(other Cursor) bool` | True only when both are non-degraded, share a language, and match packed state, frontmatter tracking, raw delimiter strings, heredoc queues, and embed frames; a degraded cursor never equals anything, including itself. |
| `(c Cursor) StateInfo() StateInfo` | Readable snapshot; a zero cursor yields the zero value. |

## Spans and packed tokens

`Span` values are half-open byte ranges in one line; `Token` packs a start offset, biased length, and 5-bit class into 32 bits with starts `0..16,383` and lengths `1..8,192`. Index emission keeps only bytes before offset 16,383: starts at or past 16,383 drop, ends clip at 16,383, spans over 8,192 bytes split, and a line caps at 65,535 tokens.

| Type | Behavior |
| --- | --- |
| `Span` | `Span{Start, End int32; Class Class}` is a half-open byte range in one line; emitted spans are ordered and non-overlapping. |
| `Span.Pack` | `(s Span) Pack() (Token, bool)` encodes a 32-bit token; returns false when `End <= Start`, `Start < 0`, `Start > 16,383`, or length exceeds 8,192. A span starting at 16,383 can pack, but index emission drops it after clipping the end to 16,383. |
| `Token` | `uint32` with bits `18..31` for start `0..16,383`, bits `5..17` for `length-1` in `1..8,192`, and bits `0..4` for class `0..22`; methods are `Unpack()`, `Start()`, `End()`, `Class()`, and `Span()`. |
| Packed limits | `Index` and `diff.Index` store non-empty tokens starting in `0..16,382` with ends at most 16,383; starts at or past 16,383 drop, long spans split, and a line stores at most 65,535 tokens. `ScanLine` and `Tokenize` have no packed limit. |

### Classes and fallbacks

Classes are values `0..22`, and `ClassCount` is 23 (the array size for themes and counters). `Class.String()` returns the constant name or `"Unknown"` out of range, and `Class.Fallback()` maps extended classes to the 15 base classes (`Plain..Punct`), returning `Plain` out of range.

| Group | Values |
| --- | --- |
| Base roles | `0 Plain`, `1 Keyword`, `2 Type`, `3 Function`, `4 String`, `5 Escape`, `6 Number`, `7 Constant`, `8 Boolean`, `9 Key`, `10 Tag`, `11 Comment`, `12 Doc`, `13 Operator`, `14 Punct`. |
| Extended roles | `15 Directive` → `Keyword`, `16 Attribute` → `Tag`, `17 Builtin` → `Function`, `18 Heading` → `Keyword`, `19 Macro` → `Function`, `20 Label` → `Tag`, `21 Regex` → `String`, `22 Property` → `Key`. |

## Whole-document and index APIs

`Tokenize` and `IndexDocument` are one-shot whole-document helpers; both split LF or CRLF and drop one trailing newline. `IndexBuilder` streams one line at a time without splitting or stripping endings and stores packed tokens at 1-based line numbers up to `1<<28`.

| API | Behavior |
| --- | --- |
| `Tokenize(lang *Language, src string) [][]Span` | Returns one span slice per line, using `nil` for tokenless lines; returns `nil` when `lang` is nil or `src` is empty. |
| `IndexDocument(lang *Language, src string) *Index` | Returns a one-shot packed index; returns `nil` for a nil language and a non-nil empty index for empty source with a non-nil language. |
| Builders | `NewIndexBuilder(lang)` and `NewIndexBuilderCap(lang, lines)` return `nil` for a nil language; `Build` returns the immutable `*Index` and the builder is not reusable afterward. |
| `IndexBuilder` methods | `Add(src string, line int)` stores packed tokens at a 1-based line (outside `1..1<<28` it only advances state); `Skip(src string)` advances state only; `SetMaxLineBytes`, `SeedMidFile`, `Cursor`, `SetCursor`, and `Reset` mirror the scanner; `Bytes()` reports heap under construction. |
| `*Index` | Immutable, concurrent-safe, and nil-safe; `Line(line int) []Token` returns tokens for a 1-based line or `nil` when absent or out of range, and the slice aliases slab storage. `Language()` returns the built-for language, and `Bytes()` reports approximate resident heap (a 416-byte 64-bit header plus storage). |

## State snapshots

`StateInfo` describes the innermost active context: the top embedded frame when `EmbedDepth > 0`, otherwise the host language. `OpenDelimiters` sums open delimiters across the host and every embedded frame.

| Field group | Meaning |
| --- | --- |
| `Degraded`, `Block*` | `Degraded` reports overflow or saturation; `Block`, `BlockAlt`, `BlockDepth`, and `BlockDoc` cover ordinary and alternate block comments, nested depth (at least 1 while open), and doc comments. |
| `String`, `Raw`, `RawKind`, `Triple`, `Interp`, `InterpKind`, `QuoteRule`, `Quote` | Open quoted or raw strings, raw flavor, triple quotes, interpolation syntax, and the one-based rule index plus delimiter byte of an open non-raw string. `RawKind` names values such as `rust`, `swift`, `swift-multiline`, `csharp-verbatim`, `csharp-raw`, `lua`, `cpp`, `python`, `sql-dollar`, `nim`, `shell-ansi-c`, and `verbatim`; `InterpKind` names values such as `dollar-brace`, `dollar-var`, `shell`, `hash-brace`, `brace`, `backslash`, `brace-luau`, and `nu-paren`. |
| `Heredoc*`, `Preproc`, `Expr`, `Tag`, `JSX*` | `Heredoc` and `HeredocCount` report open or queued heredocs; `Preproc` and `Expr` report preprocessor continuation and expression-start hints; `Tag`, `JSXMode`, `JSXModeName`, `JSXDepth`, and `JSXBrace` report open tags, modes (`js`, `tag`, `children`, `expr`, `unknown`), element depth, and brace depth. |
| `Embed*` | `EmbedDepth` reports open frames (`0`, `1`, or `2`), `EmbedOverflow` reports an overflow, and `EmbedLanguages` lists frame language names from outermost to innermost, using `""` for an unknown fence. |

## Behavior and limits

A nil scanner is a no-op returning zero values, and `ScanLine` returns `dst` unchanged; `NewScanner(nil)` returns `nil`. Pointer methods on `*Language`, `Cursor`, and `*Index` are nil-safe, a zero `Scanner` is unusable, and a zero `Cursor` means start-of-file.

`Tokenize` and `IndexDocument` split LF or CRLF and drop one trailing newline, while `IndexBuilder.Add`, `Skip`, and `Scanner.ScanLine` expect lines without trailing `\n` or `\r` and never split or strip endings. Packed storage keeps tokens only within the first 16,383 bytes of each line, whereas scanner state saturation marks the scanner degraded and analysis results scale with input size.

Degraded cursors and scanners never compare equal. `Reset` or restoring a non-degraded same-language `Cursor` clears degradation, while a cross-language `SetCursor` resets state and degrades the scanner, and a missing raw-delimiter index stays degraded.

## Related pages

Continue with [package crayon/diff](/docs/api/core/diff) for two-sided indexing and [the Language Registry](/docs/api/core/languages) for built-in tables. For workflows, see the [Tutorial setup](/docs/tutorial/fundamentals/setup), [Streaming](/docs/tutorial/fundamentals/streaming), [Indexing](/docs/tutorial/fundamentals/indexing), and [Languages](/docs/tutorial/fundamentals/languages) pages.
