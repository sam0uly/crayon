---
slug: api-fold
title: "package crayon/fold"
summary: "Heuristic fold regions (braces, comments, Markdown), outlines, breadcrumbs, and sticky chains."
---

`import "samouly.fun/crayon/fold"` provides opt-in lexical folding and navigation helpers built on `crayon` tokens and `brackets.Analyze`. Declarations and ranges are inferred from tokens and keywords rather than parsed from a grammar, so it works on incomplete files but can miss unusual syntax or produce approximate names.

All line numbers are 0-based. Regions use inclusive `StartLine` and `EndLine` with `StartLine <= EndLine`, and the package allocates only for the analyzed document.

## Example

```go title="fold.go"
package main

import (
	"fmt"
	"samouly.fun/crayon"
	"samouly.fun/crayon/fold"
)

func main() {
	lang := crayon.Lookup("go")
	src := "func outer() {\n\tfunc inner() {}\n}\n"
	items := fold.Outline(lang, src)
	for _, it := range items {
		fmt.Printf("%s:%d depth=%d parent=%d\n", it.Name, it.Line, it.Depth, it.Parent)
	}
	// outer:0 depth=0 parent=-1
	// inner:1 depth=1 parent=0
	fmt.Println(len(fold.Breadcrumbs(items, 1)), len(fold.Sticky(items, 1))) // 2 1
	fmt.Println(len(fold.Analyze(lang, src)))                                 // 1
}
```

## Fold regions

`Analyze(lang *crayon.Language, src string) []Region` returns all fold regions for `src` in `lang`, or `nil` for a nil language, empty source, or no regions. Regions come from curly-brace pairs, block comment state, and, for Markdown, fences and headings, without merging sources.

| Constant | Value | `String()` | Meaning |
| --- | --- | --- | --- |
| `RegionBlock` | `0` | `"block"` | Multi-line curly-brace pair from `brackets.Analyze`. |
| `RegionComment` | `1` | `"comment"` | Multi-line block comment detected by scanner state. |
| `RegionFence` | `2` | `"fence"` | Markdown fenced code block including delimiters. |
| `RegionSection` | `3` | `"section"` | Markdown heading section. |

`Region` has `StartLine int`, `EndLine int`, and `Kind RegionKind`. Most regions span at least two lines, but an unclosed block comment or Markdown fence that opens on the final line yields `StartLine == EndLine`.

| Source | Rules |
| --- | --- |
| Brace blocks | Curly pairs from `brackets.Analyze` with `Close.Line > Open.Line` become `RegionBlock`; brackets in strings, comments, docs, regexes, and escapes are ignored, while `Plain` brackets still count and single-line pairs produce no region. |
| Block comments | A scanner advances with `SkipLine`; a region starts on the first line whose post-scan `StateInfo` reports `Block`, `BlockAlt`, or `BlockDepth > 0` and ends on the line where that state clears, with an unclosed comment extending through the last source line. |
| Markdown fences | Only when `lang.Name() == "markdown"`: the opener’s first non-space or tab run must be at least 3 backticks or tildes, a backtick fence is rejected if another backtick appears later on the same line, and a fence closes on a line whose first non-space or tab run is at least as long with only whitespace after it. |
| Markdown sections | ATX headings use `#` through `######` with up to three leading spaces and whitespace or end-of-line after the run; a section runs from its heading through the line before the next heading of the same or shallower level, and sections shorter than two lines are omitted. Heading detection is skipped inside open fences. |
| Ordering | Regions sort by `StartLine` ascending, then `EndLine` descending (outer before nested), then `Kind` ascending; regions from different sources are not merged even when they overlap. |

## Outline

`Outline(lang *crayon.Language, src string) []Item` extracts a structural outline, or `nil` for a nil language, empty source, or no items. The result is ordered by source line with at most one item per line and handles malformed input without panicking.

| Constant | Value | `String()` | Recognized declarations |
| --- | --- | --- | --- |
| `ItemFunction` | `0` | `"function"` | `func`, `fn`, `def`, `function`, `fun`, `proc`, `sub`, `method`, `macro`, plus fallback function shapes. |
| `ItemClass` | `1` | `"class"` | `class`, `struct`, `object`, `impl`, `trait`, `protocol`, `record`, `union`, `enum`, `actor`, `module`, `namespace`. |
| `ItemType` | `2` | `"type"` | `type`, `interface`. |
| `ItemHeading` | `3` | `"heading"` | Markdown ATX headings and lines carrying `crayon.Heading` spans in other markup. |
| `ItemImport` | `4` | `"import"` | `import`, `from ...`, `use`, `include`, `require`, `using`, and `#` followed by an import keyword after optional punctuation. |

`Item` has `Name string` for the declaration name, heading text, or import target; `Kind ItemKind`; `Line int`; `Col int` (0-based byte column); `Depth int` (0 at top level or Markdown heading level minus one); and `Parent int` (index of the enclosing item in the returned slice, or `-1` at top level).

### Outline semantics

#### Headings and declarations

Markdown headings become `ItemHeading` with `Name` taken from trimmed heading text with trailing `#` characters removed, `Col` at the first non-space byte, and `Depth = level - 1`; parents nest by heading level. `Outline` scans line by line without fence tracking, so heading-looking lines inside fenced blocks can be reported. For non-Markdown languages, concatenated `crayon.Heading` spans produce one `ItemHeading` at depth 0.

Declaration detection masks spans classified `Comment`, `Doc`, `String`, `Escape`, and `Regex` to spaces before scanning words, so keywords or names inside them are ignored. Leading modifiers such as `export`, `default`, `async`, `pub`, `public`, `private`, `protected`, `internal`, `static`, `final`, `abstract`, `sealed`, `open`, `data`, `inline`, `extern`, `unsafe`, `const`, `readonly`, `override`, `virtual`, `template`, and similar keywords are skipped before declaration recognition.

#### Imports

Import forms share one name extractor. The `#` form requires `#` as the first word token, skips punctuation, and accepts any import keyword case-insensitively, while ordinary import keywords are matched on the first word after modifiers and `from` has its own branch.

The extractor prefers the first `crayon.String` span anywhere on the line, trimming outer quotes, backticks, or angle brackets; without a string span it takes the masked text after the keyword or `from`, trims it, cuts at the first `;`, and stops at whitespace, tab, or comma. A name with no ASCII letter, digit, or non-ASCII byte is rejected, and invalid or empty import lines emit nothing without falling through to function fallback.

#### Names and fallback functions

After a function keyword, the immediately following word token is used if non-punctuation, with Go’s `func (recv Type) Name` skipping the balanced receiver parentheses first; after a class or type keyword, the next non-punctuation word is used. If a recognized declaration keyword cannot produce a name, processing falls through to the fallback shape check.

The fallback function shape requires the first word after modifiers to be non-punctuation and not a control keyword, and the trimmed masked line must contain `{` or end with `:`. `Outline` then looks for a word classified `crayon.Function` immediately followed by `(`; a candidate is skipped when `=` appears before it, and accepted when it is the first word or some span ending at or before it is classified `Keyword` or `Type`. Control keywords such as `if`, `for`, `while`, `switch`, `return`, `case`, `catch`, `defer`, `go`, `match`, `loop`, `try`, `yield`, and similar forms are excluded at the first word.

#### Depth and nesting

If the document has any matched curly pair from `brackets.Analyze`, including a single-line pair, item depth uses curly depth and ignores indentation. A multi-line pair adds 1 to depth from the line after its opener through its closing line inclusive, so a declaration on the opening line is at outer depth while one on the closing line is still at inner depth; unmatched braces and closers do not shift depth, and a closer matching a deeper opener still forms a pair.

If no matched curly pair exists, depth uses an indentation stack over item lines only: space counts 1, tab counts 4, the same or deeper indent pops previous levels, and strictly deeper indent nests. Because a single-line curly pair selects curly mode without contributing depth, brace-and-indentation files with only inline braces get depth 0 instead of indentation nesting.

Markdown always uses heading level minus one, parent links point to the nearest previous item with strictly smaller depth, and invalid UTF-8 is handled byte-wise.

## Breadcrumbs and sticky chains

`Breadcrumbs(items []Item, line int) []Item` returns the chain in effect at `line`, from outermost ancestor to the last item declared at or before `line` inclusive. `Sticky(items []Item, line int) []Item` returns the chain for items declared strictly before `line`, so an item declared on `line` is not yet sticky.

For an `inner` item declared at line 15, `Breadcrumbs(items, 15)` returns `outer -> inner`, `Sticky(items, 15)` returns only `outer`, and `Sticky(items, 16)` returns `outer -> inner`. Both helpers return a fresh slice ordered outermost first by following `Item.Parent` links, or `nil` when `items` is empty or no item precedes `line`; ties choose the later slice entry, invalid parent links terminate safely, and a seen set prevents loops on cyclic links.

## Limits and behavior

Declarations are inferred from lexical tokens and keywords, not grammar; unusual syntax, macro-generated declarations, or multi-line signature fragments may be missed or named approximately. Results grow with document size and nesting, and there are no configurable depth caps.

`Analyze` and `Outline` return `nil` for a nil language, empty source, or no results, and malformed input never panics. `Region`, `RegionKind`, `Item`, and `ItemKind` are plain values, and `Breadcrumbs` and `Sticky` never mutate their inputs.

## Related pages

See [brackets](/docs/api/editor/brackets) and [meta](/docs/api/editor/meta). For a guided example, read the [Editor tutorial](/docs/tutorial/editor/editor-features), or return to the [API Reference](/docs/api).
