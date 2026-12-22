---
slug: tutorial-editor-features
title: "Editor helpers, annotations, and semantic tokens"
summary: "Use brackets, fold, meta, annotate, and semantic over Crayon spans: matching, folding, outlines, layers, overlays, and UTF-16 token encoding."
---

## Goal

Use Crayon's lexical editor helpers on a buffer: bracket matching, fold regions, an outline with breadcrumbs, per-line metadata, annotation overlays, and LSP semantic-token encoding.

## What you'll change

Save the complete program below as `editordemo/main.go` inside the `codeprint` module and run `go run ./editordemo`. It uses only `samouly.fun/crayon` and is not part of the `codeprint` command. All five packages consume scanner spans and state rather than a parser, so they work on incomplete files with bounded heuristics.

`brackets.Analyze(lang, src)` confirms `()`, `[]`, and `{}` outside strings, comments, doc comments, regexes, and escapes; brackets tagged `Plain` still count. `Pos` is a 0-based line, byte column, and byte offset. A `Pair` records its bracket `Kind`, open and close positions, 1-based `Depth`, and `Rainbow` level `(Depth-1)%6`. A `Diagnostic` records the offending position, kind, whether it is a closing bracket, and a message. On a mismatch, a closing bracket looks deeper for a matching opener, reports openers above it as unmatched, or reports the closer itself when no opener matches. `Result.Depth` is the remaining unmatched stack depth, and `MaxDepth` is the deepest active depth.

`fold.Analyze(lang, src)` returns 0-based inclusive regions: multi-line curly blocks derived from `brackets.Analyze`, multi-line block comments detected from scanner state (adjacent `//` lines are not merged), and Markdown fences and heading sections. Only curly brackets fold. Regions are sorted by start line, then end line descending, then kind; unclosed comments and fences extend to the end of the file. `fold.Outline` returns `Item{Name, Kind, Line, Col, Depth, Parent}` with 0-based lines, byte columns, at most one item per line, and nesting from curly depth or indentation. `Breadcrumbs(items, line)` includes an item declared on `line`; `Sticky(items, line)` uses only items strictly before `line`. These items are navigation hints, not a grammar.

`meta.NewInspector(lang)` is stateful and single-goroutine. `InspectLine(line)` returns copied spans, the post-line state, layers that partition the line into code, comment, and string, and the embedded language at the start of the line. `Inspect(src)` splits lines like `Tokenize`. `TokenAt` and `LayerAt` binary-search byte offsets, and `Reset` restarts at line 0.

`annotate` attaches metadata to half-open UTF-8 byte ranges: `Overlay{Start, End, Kind, URL, Color, Severity, Message, Text}` with kinds `Link`, `Swatch`, `Diagnostic`, and `Prose`. Rendering order is `Swatch < Prose < Diagnostic < Link`; swatches set a background, prose is italic, diagnostics and links are underlined, and links supply a target. `Overlay.Clip` snaps inward to rune boundaries and drops invalid or empty ranges. `Resolve`, or `Renderer.Annotations`, returns `Annotation` values with 1-based lines and 1-based rune columns with an exclusive end. `annotate.New(Options{Theme, Standalone, NoColor})` is immutable. `RenderANSI` emits OSC 8 links after sanitizing control bytes from URLs; `RenderHTML` escapes source and metadata and rejects `javascript:`, `vbscript:`, and `data:` URLs. `NoColor` removes ANSI escapes while still normalizing CRLF and stripping trailing `
`; it is not a raw byte copy. Normal ANSI preserves source bytes, so sanitize untrusted controls yourself.

`semantic` is an encoder, not a server. `DefaultLegend()` has 16 token types and 10 modifiers; `Legend.Validate()` rejects empty lists, empty names, and duplicates. `MapClass` omits `Plain` and out-of-range classes, maps `Constant` and `Builtin` to `variable` with `readonly` or `defaultLibrary`, maps `Doc` to `comment` with `documentation`, maps `Directive` and `Macro` to `macro`, and maps the other non-plain classes to matching roles. `EncodeLSP(lang, src, legend)` validates first, returns an empty slice for a nil language or empty source, and emits delta-encoded five-tuples (`deltaLine`, `deltaStart`, `length`, `tokenType`, `tokenModifiers`) with UTF-16 columns and lengths. `NewEncoder(legend)` plus `AddLine(line, text, spans)` requires strictly increasing 0-based line numbers, stably sorts and clips spans, trims overlaps, skips unmapped classes, ignores modifiers absent from the legend, errors on a missing token type, and leaves accumulated tokens unchanged on error. `Tokens()` returns a copy; a nil encoder errors on `AddLine` and returns an empty slice from `Tokens`.

## Code

```go title="editordemo/main.go"
package main

import (
	"fmt"
	"strings"

	"samouly.fun/crayon"
	"samouly.fun/crayon/annotate"
	"samouly.fun/crayon/brackets"
	"samouly.fun/crayon/fold"
	"samouly.fun/crayon/meta"
	"samouly.fun/crayon/semantic"
	"samouly.fun/crayon/theme"
)

const sample = `package main

func greet(name string) string {
	if name == "" {
		return "hello"
	}
	return "hello, " + name
}
`

func main() {
	lang, src := crayon.Lookup("go"), sample
	br := brackets.Analyze(lang, src)
	fmt.Printf("brackets: pairs=%d depth=%d max=%d diags=%d\n", len(br.Pairs), br.Depth, br.MaxDepth, len(br.Diagnostics))
	for _, r := range fold.Analyze(lang, src) {
		fmt.Printf("fold: %d-%d %s\n", r.StartLine+1, r.EndLine+1, r.Kind)
	}
	for _, it := range fold.Outline(lang, src) {
		fmt.Printf("outline: %s %s line=%d depth=%d\n", it.Kind, it.Name, it.Line+1, it.Depth)
	}
	li := meta.NewInspector(lang).Inspect(src)[2]
	sp, _ := li.TokenAt(5)
	fmt.Printf("meta: line=%d spans=%d layers=%d token@5=%s embed=%q\n", li.Line+1, len(li.Spans), len(li.Layers), sp.Class, li.EmbedLanguage)

	start := strings.Index(src, "greet")
	swatch, _ := theme.Hex("#ffd166")
	overlays := []annotate.Overlay{
		{Start: start, End: start + 5, Kind: annotate.Diagnostic, Severity: annotate.Error, Message: "rename"},
		{Start: start, End: start + 5, Kind: annotate.Swatch, Color: swatch},
	}
	for _, a := range annotate.Resolve(src, overlays) {
		fmt.Printf("annotate: %d:%d-%d:%d %s\n", a.StartLine, a.StartColumn, a.EndLine, a.EndColumn, a.Kind)
	}
	out := annotate.RenderHTML(lang, src, theme.GitHubDark, overlays)
	fmt.Println("html hooks:", strings.Contains(out, "crayon-diagnostic"), strings.Contains(out, "crayon-swatch"))

	legend := semantic.DefaultLegend()
	data, err := semantic.EncodeLSP(lang, src, legend)
	if err != nil {
		panic(err)
	}
	fmt.Printf("semantic: tokens=%d legend=%d/%d\n", len(data)/5, len(legend.TokenTypes), len(legend.TokenModifiers))
}
```

## Run it

```sh title="terminal"
go run ./editordemo
```

```text title="output"
brackets: pairs=3 depth=0 max=2 diags=0
fold: 3-8 block
fold: 4-6 block
outline: function greet line=3 depth=0
meta: line=3 spans=7 layers=1 token@5=Function embed=""
annotate: 3:6-3:11 Diagnostic
annotate: 3:6-3:11 Swatch
html hooks: true true
semantic: tokens=19 legend=16/10
```

## Takeaways / Next

These packages stay lexical: run them when the document or panel changes, cache results for large buffers, and use the scanner's line methods for visible text. Next, build the self-contained `codecat` editor, which uses these helpers for its panels and layers.

[Building the codecat TUI →](/docs/tutorial/editor/codecat-tui)
