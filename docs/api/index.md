---
slug: api-overview
title: "The Recipe"
summary: "Package map, a first scan, and cross-package rules for lines, ownership, limits, and compatibility."
---

This reference covers the exported surface of Crayon (`samouly.fun/crayon`), a zero-dependency, line-incremental syntax highlighter. Crayon is a lexical scanner rather than a parser: each line yields ordered, non-overlapping byte spans tagged with a semantic `crayon.Class`, while compact scanner state carries comments, strings, heredocs, JSX, and embedded languages across lines.

Everything here targets Go 1.27.3 or newer and the exported surface of the pinned module revision. For the design model and package boundaries, see [Architecture & Design](/docs/api/architecture). For implementation limits and benchmark methodology, see [Internals & Benchmarks](/docs/api/internals/internals).

## Example

Pick a language, create a scanner, and scan one line at a time. Reuse the span buffer between lines to avoid per-line allocations on normal input.

```go title="overview.go"
package main

import (
	"fmt"
	"samouly.fun/crayon"
)

func main() {
	lang := crayon.Detect("main.go", "package main")
	s := crayon.NewScanner(lang)
	spans := s.ScanLine(nil, `fmt.Println("hello")`)
	for _, sp := range spans {
		fmt.Println(sp.Start, sp.End, sp.Class)
	}
}
```

## How the pieces fit

A document is scanned as a sequence of lines, and each `Scanner.ScanLine` returns half-open byte spans for that line while advancing cross-line state. `Tokenize`, `IndexDocument`, and the formatters split source on LF or CRLF for you, while `Scanner.ScanLine` and `IndexBuilder.Add` expect a line without its trailing newline.

The same `[]Span` or packed `[]crayon.Token` stream feeds every optional package: indexes, diffs, themes, ANSI and HTML output, editor helpers, annotations, and LSP semantic tokens. This keeps one lexical model behind terminal output, browser output, diff views, and editor panels.

## Package map

The packages are layered from scanning outward: core scanning and indexing, two-sided diff analysis, rendering, editor helpers, and tool adapters. Each category overview lists its packages, and each package page documents signatures, defaults, and limits.

| If you need to... | Use | Read |
| --- | --- | --- |
| Stream lines into colored spans | `samouly.fun/crayon` | [package crayon](/docs/api/core/crayon) |
| Random-access tokens for a file | `IndexDocument` or `IndexBuilder` | [package crayon indexing](/docs/api/core/crayon#whole-document-and-index-apis) |
| Highlight old and new sides of a diff | `samouly.fun/crayon/diff` | [package diff](/docs/api/core/diff) |
| Inspect detection or language tables | `Detect`, `DetectContent`, `DetectCandidates`, `Languages` | [Language Registry](/docs/api/core/languages) |
| Turn spans into terminal, HTML, or styled output | `theme`, `format/ansi`, `format/html` | [Rendering](/docs/api/rendering/theme) |
| Match brackets, fold regions, or inspect lines | `brackets`, `fold`, `meta` | [Editor features](/docs/api/editor/brackets) |
| Draw links, diagnostics, or encode LSP tokens | `annotate`, `semantic` | [Tools](/docs/api/tools/annotate) |
| Understand internals or benchmark methodology | implementation contracts | [Internals](/docs/api/internals/internals) |

## Conventions and limits

### Coordinates, ownership, and limits

Lines and coordinates follow package boundaries. Spans are half-open byte ranges `[Start, End)` within one line. `crayon.Index`, `diff.Index`, `diff.Builder`, and `WindowIndex` or `HunkIndex.Line` use 1-based lines, while `diff.LineRange`, hunk ranges, `Pair`, `brackets`, `fold`, `meta`, and `semantic` use 0-based lines.

`annotate.Annotation` uses 1-based lines and 1-based UTF-8 rune columns with end-exclusive `EndLine` and `EndColumn`, while `semantic` encodes UTF-16 columns.

Ownership is split between mutable and immutable values. `Scanner`, `IndexBuilder`, `diff.Builder`, `meta.Inspector`, and `semantic.Encoder` are single-goroutine state. `*Language`, `Cursor`, `*Index`, `diff.Index`, `WindowIndex`, `HunkIndex`, `*theme.Theme`, ANSI and HTML formatters, and `annotate.Renderer` are immutable or internally synchronized and safe to share.

Pointer receivers are nil-safe, and stateful types require their `New...` constructors; a zero `Cursor` means start-of-file.

Packed indexes (`Index`, `diff.Index`, and builders) store tokens only within the first 16,383 bytes of a line. Non-empty stored tokens start in `0..16,382`, ends clip at 16,383, starts at or past 16,383 are dropped, spans longer than 8,192 bytes are split, and a line stores at most 65,535 tokens.

`ScanLine` and `Tokenize` have no packed limits. Bounded scanner state saturates and sets `Scanner.StateInfo().Degraded` and `Scanner.Cursor().Degraded()`; exact limits are in [Internals](/docs/api/internals/internals).

There is no incremental edit API. Rescan from the edited line or an earlier `Cursor` checkpoint and rebuild immutable indexes and analysis results. Resuming mid-file requires a previously captured `Cursor`; without one, `SeedMidFile` is only a heuristic for leading frontmatter and HTML-embedded PHP mode, not a way to reconstruct arbitrary lexical state.

See the [troubleshooting page](/docs/tutorial/production/troubleshooting#limits-in-practice) for practical rescanning patterns.

### Classes

There are 23 classes. For 15-class palettes (`Plain..Punct`), extended classes fall back to their base class through `Class.Fallback()`. The full table is in the [class reference](/docs/api/core/crayon#classes-and-fallbacks).

## Compatibility

Crayon requires Go 1.27.3 or newer and depends only on the standard library, with no cgo, third-party modules, or build tags. There are no semantic-version tags yet and the module is pre-1.0: pin the exact module revision in `go.mod` and review changes before upgrading.

## Related pages

The [Tutorial overview](/docs/tutorial) is the guided path, and the [Documentation index](/docs/tutorial) maps all guides and references. For the design model and implementation contracts, continue with [Architecture & Design](/docs/api/architecture) and [Internals & Benchmarks](/docs/api/internals/internals).
