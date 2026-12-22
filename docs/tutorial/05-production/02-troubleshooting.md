---
slug: tutorial-troubleshooting
title: "Troubleshooting, FAQ, and performance"
summary: "Migrate from other highlighters, diagnose common integration symptoms, understand limits, and cite performance and accuracy numbers honestly."
---

## Goal

Diagnose common integration problems, understand mid-file and long-line limits, and quote Crayon performance with reproducible context.

## Troubleshooting

**Output is plain.** Check detection: a nil language and plain gaps produce no spans. Use `DetectCandidates` or `--explain-lang`, or force a language with `--lang`. Unknown paths stay plain.

**A `.h` file colors as C.** `Detect` sees only the first line, while `DetectContent` scans up to 40 lines or 2,048 bytes to separate Objective-C from C++ and falls back to C. Pass enough leading source, or pass an explicit language. Extensionless scripts need a line-1 shebang; `DetectContent` checks lines 2–5 and the last non-empty line of `head` for other evidence.

**A long line or token is missing.** `SetMaxLineBytes` suppresses emission while preserving state. Packed indexes clip or omit bytes past 16,383 and split spans over 8,192 bytes, and `bufio.Scanner` has a 64 KiB token limit by default. Use `ScanLine` or `Tokenize`, raise the reader buffer, or stream one line at a time.

**Line numbers do not appear.** `FormatLine` and `FormatTokens` never add a gutter; `LineNumbers` applies only to `Format`. Non-positive `StartLine` becomes 1 and offsets numbering without skipping lines.

**HTML has no colors or classes.** With `WithClasses`, include the generated CSS; prefixes keep ASCII letters, digits, `-`, and `_`, and invalid prefixes become `crayon-`. Never build markup by hand: use `format/html` or `annotate.RenderHTML`. ANSI preserves control characters, so strip controls from untrusted input.

**Diff state bleeds between sides.** Use `Builder.Context` for unchanged lines, `Skip*` across known gaps, and `Reset*` across unknown gaps. `Old`, `New`, `Context`, and `Index.Line` are 1-based; `LineRange`, `Pair`, and `HunkIndex` hunks are 0-based.

**Semantic tokens are incomplete.** `Plain` and unmapped classes are omitted, a missing legend token type is an error, and `Encoder.AddLine` needs strictly increasing 0-based lines. `EncodeLSP` uses UTF-16 columns, `annotate.Resolve` uses rune columns, and overlays use UTF-8 byte offsets.

**Brackets or folds are missed.** A nil language or ignored classes suppress results; only curly braces fold as blocks, while `fold.Analyze` also folds block comments and Markdown fences and sections. `fold.Outline` is heuristic.

**A CRLF file produces odd tokens.** Strip `\r` or use `Tokenize`, `IndexDocument`, and the formatters. If a shared palette looks wrong, fall back to `theme.Default` and share only immutable values.

## Limits in practice

Mid-file starts are exact only through a sequential scan: save a `Cursor` and restore it with `SetCursor`. `SeedMidFile` is only a heuristic for leading frontmatter and an unclosed PHP page tag; it cannot reconstruct comments, strings, heredocs, JSX, interpolation, or embedded frames.

There is no incremental rehighlight API. An edit invalidates state after the edited line and later checkpoints, so rescan and rebuild indexes and derived results. Builders are invalid after `Build`; `codecat` recomputes results from the buffer.

Malformed source stays safe but can differ from a parser until delimiters close. Saturating a counter sets `Degraded`; reset or restore a clean checkpoint to clear it, and use tree-sitter or LSP for grammar errors. Limits include comment depth 7, raw delimiters 31, JSX depth 15, interpolation 31, heredocs 8, and embeds 2; see [StateInfo](/docs/api/core/crayon#state-snapshots).

## Migration

From regex-based highlighters, use `DetectContent` or `Lookup` with `format/ansi` or `format/html`, map scopes to the 23 classes, recreate palettes with `theme.Spec`, and stream with `Scanner`.

If you already use tree-sitter or LSP, keep them for ASTs, symbols, diagnostics, completion, and refactoring, and use Crayon for line painting, ANSI and HTML, diff colors, folds, brackets, outlines, annotations, and semantic encoding. The `codecat` client consumes LSP diagnostics and semantic tokens only.

From an ad-hoc highlighter, adopt `Scanner`, `SkipLine`, `Cursor`, `Span`, `Token`, `Index` or `diff.Index`, and the formatters instead of prefix state, custom token structs, full rescans, and manual escaping.

## Performance and benchmarks

Crayon is pure Go with no regex engine, parser generator, cgo, assembly, or `unsafe`. Static tables fill once at init, features share spans and classes, optional packages are separate imports, and bounded counters saturate into `Degraded`.

Normal `ScanLine` with a reused `[]Span` allocates zero per line after warmup; growth, long lines, lazy heredoc or raw state, builders, and feature packages can allocate. Measure with `testing.AllocsPerRun`:

```go title="main.go"
package main

import (
	"fmt"
	"testing"

	"samouly.fun/crayon"
)

func main() {
	lang := crayon.Lookup("go")
	scan := crayon.NewScanner(lang)
	line := `func add(a, b int) int { return a + b }`
	spans := make([]crayon.Span, 0, 64)
	spans = scan.ScanLine(spans[:0], line) // warm up
	allocs := testing.AllocsPerRun(1000, func() {
		spans = scan.ScanLine(spans[:0], line)
	})
	fmt.Printf("spans=%d allocs/line=%.0f\n", len(spans), allocs)
}
```

```text title="output"
spans=11 allocs/line=0
```

A dated snapshot with Go 1.27.3, `GOMAXPROCS=1`, and six runs reported 144 files with 136 scored, 86.09% full agreement and 90.52% high-coverage agreement against gotreesitter v0.59.0 queries, zero retained heap, and roughly 716 KiB stripped binary delta. Quote it with those conditions and full methodology. Local benchmarks: `go test . ./diff -run '^$' -bench . -benchmem`; see [Internals](/docs/api/internals/internals).

## FAQ

<accordion multiple>
<accordion-item title="Is Crayon a parser or AST library?">
No: it is a lexical scanner with ordered spans and multiline state, not a tree, type, or symbol resolver. Use tree-sitter or LSP for structure.
</accordion-item>
<accordion-item title='Why are there two "php" entries in Languages()?'>
Bare PHP (`Lookup("php")`) differs from HTML pages with embedded PHP islands, which detection selects for files such as `index.php`.
</accordion-item>
<accordion-item title="What does Degraded mean?">
A bounded counter saturated; scans stay safe but may lose exactness. Reset or restore a clean cursor to clear it.
</accordion-item>
<accordion-item title="How do I handle very long lines?">
`ScanLine` and `Tokenize` cover the whole line; packed indexes cap offsets and lengths. `SetMaxLineBytes` suppresses emission while preserving state.
</accordion-item>
</accordion>

## Takeaways / Next

Most problems come from fighting the lexical model: expecting parser precision, sharing scanners, or exceeding packed token limits. See the [API Reference](/docs/api) for exact types and limits.

> [!TIP] Keep the model small
> Detect or scan lines, checkpoint state, convert coordinates at boundaries, and keep one palette.
