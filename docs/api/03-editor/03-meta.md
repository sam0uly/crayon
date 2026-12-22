---
slug: api-meta
title: "package crayon/meta"
summary: "Stateful line inspector, syntactic layers, embed metadata, and span/layer lookups."
---

`import "samouly.fun/crayon/meta"` adds opt-in document metadata on top of the public `crayon` API. It wraps the scanner in a stateful per-line `Inspector` that returns copied spans, layers partitioning each line into code, comment, and string regions, scanner state, and the innermost active embedded language; small lookup helpers find a span or layer by byte offset.

The package targets tooling such as inspectors, status bars, and region classification. It does not affect lexing or hot-path allocations; all line numbers are 0-based, and all byte offsets are half-open `[Start, End)` ranges within a line.

## Example

```go title="meta.go"
package main

import (
	"fmt"
	"samouly.fun/crayon"
	"samouly.fun/crayon/meta"
)

func main() {
	in := meta.NewInspector(crayon.Lookup("go"))
	li := in.InspectLine(`var s = "hi" // c`)
	fmt.Printf("%d %q %d\n", li.Line, li.EmbedLanguage, len(li.Layers)) // 0 "" 4
	for _, l := range li.Layers {
		fmt.Printf("%s[%d:%d] ", l.Kind, l.Start, l.End)
	}
	fmt.Println() // code[0:8] string[8:12] code[12:13] comment[13:17]
	sp, ok := li.TokenAt(8)
	layer, _ := li.LayerAt(13)
	fmt.Println(sp.Class, ok, layer.Kind, layer.Embed, layer.Language) // String true comment false go
	fmt.Println(in.State().Block)                                      // false
}
```

## The inspector model

`NewInspector(lang *crayon.Language) *Inspector` stores the language and creates one `crayon.Scanner`; a nil language yields a nil scanner. The zero `Inspector` is usable and behaves like `NewInspector(nil)`, and a nil `*Inspector` receiver is nil-safe.

`Inspector.InspectLine(line string) LineInfo` returns metadata for one line without a trailing newline, advances the line counter, and captures state before and after scanning. `LineInfo.Spans` are copied, while `Layers`, `EmbedLanguage`, and `Layer` metadata describe the state at the start of the line.

An `Inspector` is stateful and not concurrent-safe, like `crayon.Scanner`. Each `InspectLine` copies spans and allocates fresh layers, and there is no cache or seek API.

## Inspector reference

| Member | Signature | Behavior |
| --- | --- | --- |
| `NewInspector` | `NewInspector(lang *crayon.Language) *Inspector` | Creates an inspector for `lang`; nil is allowed. |
| `Language` | `(in *Inspector) Language() *crayon.Language` | Returns the configured language or `nil`; nil-safe. |
| `Reset` | `(in *Inspector) Reset()` | Clears scanner state and restarts line numbering at 0; nil-safe. |
| `State` | `(in *Inspector) State() crayon.StateInfo` | Returns scanner state at the line boundary, or zero for a nil inspector or language. |
| `InspectLine` | `(in *Inspector) InspectLine(line string) LineInfo` | Scans one line without a trailing newline, advances the inspector, and returns metadata; a nil inspector returns zero without advancing. |
| `Inspect` | `(in *Inspector) Inspect(src string) []LineInfo` | Scans `src`, one `LineInfo` per line, splitting LF or CRLF like `crayon.Tokenize` and dropping one trailing newline; empty source or a nil inspector returns `nil`. |
| `Inspect` (package) | `Inspect(lang *crayon.Language, src string) []LineInfo` | Creates a fresh inspector and calls `Inspect`; returns `nil` for empty source. |

### InspectLine details

`InspectLine` records the current line index, increments the counter, captures pre-scan `StateInfo`, scans the line, copies non-empty spans, builds contiguous layers from the start state, sets `EmbedLanguage` from the last `startState.EmbedLanguages` entry, and stores post-scan `StateInfo`. `LineInfo.Spans` is `nil` when there are no spans.

`LineInfo.EmbedLanguage` is the innermost language active when the line began, or `""` at top level or for an unknown fence. An embed opener has `EmbedLanguage == ""` while post-line `State.EmbedDepth` becomes non-zero, and the next line inside the embed reports the embedded language.

`Inspect(src)` does not reset the inspector; it continues the current scanner state and line number, so after `InspectLine` it starts at the next line index. Use `Reset` or a fresh `NewInspector` for a new document.

## LineInfo and layers

| `LineInfo` field | Type | Description |
| --- | --- | --- |
| `Line` | `int` | 0-based line index. |
| `Spans` | `[]crayon.Span` | Copied highlighted spans, or `nil` when none. |
| `State` | `crayon.StateInfo` | Scanner state after scanning the line. |
| `Layers` | `[]Layer` | Code, comment, and string layers partitioning the line, or `nil` for empty lines and nil-language inspectors. |
| `EmbedLanguage` | `string` | Innermost embedded language active when the line began, or `""` at top level or for an unknown fence. |

`(li LineInfo) TokenAt(offset int) (crayon.Span, bool)` and `(li LineInfo) LayerAt(offset int) (Layer, bool)` forward to the package lookup helpers.

| `LayerKind` | Value | `String()` | Covers |
| --- | --- | --- | --- |
| `CodeLayer` | `0` | `"code"` | `Plain`, keywords, types, numbers, operators, punctuation, and gaps: all classes except the comment and string families. |
| `CommentLayer` | `1` | `"comment"` | `crayon.Comment` and `crayon.Doc`. |
| `StringLayer` | `2` | `"string"` | `crayon.String`, `crayon.Escape`, and `crayon.Regex`. |

`LayerKind.String()` returns `"unknown"` out of range. `Layer` has `Kind LayerKind`, `Start int32`, `End int32` for a contiguous half-open range with `Start < End`, `Embed bool` for a line that began inside an embedded region, and `Language string` for the canonical innermost embedded language while `Embed` is true, otherwise the host language; it is empty when the language is nil or the fence tag is unknown.

Layers partition the entire line text in order for non-empty lines: the first starts at 0, the last ends at `len(line)`, and each end equals the next start. Empty lines and nil-language inspectors produce `nil` layers.

`buildLayers` walks spans in order, inserting `CodeLayer` gaps for uncovered bytes. Each span is clamped to `[0, len(line)]` and trimmed to start at the current cursor, so an overlapping span keeps only its non-overlapping remainder and empty or fully overlapped spans are skipped; adjacent layers with identical kind, embed, and language and contiguous boundaries are merged.

`Embed` and `Language` are constant across all layers of a line, reflecting the line-start state. A line beginning at top level that opens `<script>` midway still reports host metadata for the whole line while post-line `State.EmbedDepth` is 1, and the next line reports embedded metadata.

## Lookup helpers

| Helper | Behavior |
| --- | --- |
| `TokenAt(spans []crayon.Span, offset int) (crayon.Span, bool)` | Returns the span containing `offset`; spans must be ordered and non-overlapping as emitted by Crayon. A negative offset or empty slice returns false, and matching requires `Start <= offset < End`. |
| `LayerAt(layers []Layer, offset int) (Layer, bool)` | Returns the layer containing `offset`; layers must be ordered and non-overlapping as produced by `InspectLine`. A negative offset or empty slice returns false. |

Both helpers use binary search over ordered ranges. An offset equal to a span’s `End` is not inside that span but matches an adjacent span starting there, while gaps return false; for layers partitioning a non-empty line, every offset in `[0, len(line))` resolves, and `len(line)` itself is outside.

## State and embed metadata

`Inspector.State()` returns the current `crayon.StateInfo` documented in [package crayon](/docs/api/core/crayon#state-snapshots), including `EmbedDepth` (`0..2`), `EmbedOverflow`, and `EmbedLanguages` from outermost to innermost. `LineInfo.State` is the state after scanning the line, while `LineInfo.EmbedLanguage` and `Layer.Language` use the state before the line to describe what is active during the line.

## Limits and behavior

The inspector is sequential, not random access: it caches no lines and offers no seek API. For a viewport, keep one inspector sequential or cache the returned `LineInfo` values instead of rescanning a document prefix per frame.

Each `InspectLine` copies non-empty spans and allocates fresh layers for the supplied line; empty lines and nil-language inspectors produce nil layers. Nil `*Inspector` methods are safe (`InspectLine` returns zero without advancing and `Inspect` returns nil), a zero `Inspector` advances `Line` per call with a nil language, and the package never affects lexing or hot-path allocations.

## Related pages

See [brackets](/docs/api/editor/brackets) and [fold](/docs/api/editor/fold). For a guided example, read the [Editor tutorial](/docs/tutorial/editor/editor-features), [package crayon state snapshots](/docs/api/core/crayon#state-snapshots), or return to the [API Reference](/docs/api).
