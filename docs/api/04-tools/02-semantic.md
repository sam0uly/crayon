---
slug: api-semantic
title: "package crayon/semantic"
summary: "LSP semantic-token legend, class mapping, UTF-16 delta encoder, and theme helpers."
---

`import "samouly.fun/crayon/semantic"` is an opt-in LSP semantic-token adapter and theme-helper layer. It maps Crayon classes to LSP types and modifiers and encodes line-local spans as delta-encoded five-integer tuples with UTF-16 columns and lengths.

It is an adapter, not an LSP server or parser. `Plain` and out-of-range classes are omitted; spans are clipped to the source line, snapped inward to UTF-8 rune boundaries, and stably sorted by start then end. Overlapping spans are trimmed at the previously emitted token’s end, with input order breaking exact ties.

## Example

```go title="semantic.go"
package main

import (
	"fmt"
	"samouly.fun/crayon"
	"samouly.fun/crayon/semantic"
)

func main() {
	tokens, err := semantic.EncodeLSP(crayon.Lookup("go"), "var x = 1\n", semantic.DefaultLegend())
	if err != nil {
		panic(err)
	}
	fmt.Println(tokens) // [0 0 3 0 0 0 6 1 7 0 0 2 1 5 0]
}
```

Decoded with `DefaultLegend()`, this is three tokens on line 0: `keyword` at start 0 with length 3, `operator` at 6 with length 1, and `number` at 8 with length 1. The identifier `x` is `Plain` and spaces are gaps.

## Token types and modifiers

`TokenType` and `TokenModifier` are `string`-based names. `Legend` holds ordered slices whose indexes become encoded token-type indexes and modifier bit positions.

| Primary constant | Alias | Value | Primary constant | Alias | Value |
| --- | --- | --- | --- | --- | --- |
| `TokenTypeKeyword` | `Keyword` | `"keyword"` | `TokenTypeType` | `Type` | `"type"` |
| `TokenTypeFunction` | `Function` | `"function"` | `TokenTypeVariable` | `Variable` | `"variable"` |
| `TokenTypeString` | `String` | `"string"` | `TokenTypeNumber` | `Number` | `"number"` |
| `TokenTypeComment` | `Comment` | `"comment"` | `TokenTypeOperator` | `Operator` | `"operator"` |
| `TokenTypeNamespace` | `Namespace` | `"namespace"` | `TokenTypeParameter` | `Parameter` | `"parameter"` |
| `TokenTypeProperty` | `Property` | `"property"` | `TokenTypeMacro` | `Macro` | `"macro"` |
| `TokenTypeModifier` | `Modifier` | `"modifier"` | `TokenTypeDecorator` | `Decorator` | `"decorator"` |
| `TokenTypeLabel` | `Label` | `"label"` | `TokenTypeRegexp` | `Regexp` | `"regexp"` |

| Primary constant | Value | Default `MapClass` use | Primary constant | Value | Default `MapClass` use |
| --- | --- | --- | --- | --- | --- |
| `ModDeclaration` | `"declaration"` | — | `ModDefinition` | `"definition"` | — |
| `ModReadonly` | `"readonly"` | `Constant` | `ModStatic` | `"static"` | — |
| `ModDeprecated` | `"deprecated"` | — | `ModAbstract` | `"abstract"` | — |
| `ModAsync` | `"async"` | — | `ModModification` | `"modification"` | — |
| `ModDocumentation` | `"documentation"` | `Doc` | `ModDefaultLibrary` | `"defaultLibrary"` | `Builtin` |

The default `MapClass` does not emit the standard `namespace`, `parameter`, or `modifier` types; they are available for custom mappings and legends. Unused modifiers remain available for custom mapping and legends.

## Legend and validation

`Legend` has `TokenTypes []string` and `TokenModifiers []string`; a token type’s position maps to the encoded `tokenType` integer and a modifier’s position maps to `1 << position` in the modifier bitmask. `DefaultLegend()` returns fresh slices with 16 token types in the order `keyword`, `type`, `function`, `variable`, `string`, `number`, `comment`, `operator`, `namespace`, `parameter`, `property`, `macro`, `modifier`, `decorator`, `label`, `regexp`, and 10 modifiers in the order `declaration`, `definition`, `readonly`, `static`, `deprecated`, `abstract`, `async`, `modification`, `documentation`, `defaultLibrary`.

`Legend.Validate() error` rejects, in order: no token types (`semantic: legend has no token types`); an empty token type at index N (`semantic: token type at index N is empty`); a duplicate token type (`semantic: duplicate token type "name"`); an empty token modifier at index N (`semantic: token modifier at index N is empty`); and a duplicate token modifier (`semantic: duplicate token modifier "name"`). An empty `TokenModifiers` list is valid, and the two lists are checked independently so the same name may appear once in each.

## Class mapping

`MapClass(c crayon.Class) (ClassMapping, bool)` maps every valid non-`Plain` class and returns `false` for `crayon.Plain` and out-of-range classes at or above `crayon.ClassCount`. `ClassMapping` has `Type TokenType` and `Modifiers []string`; returned modifier slices are fresh copies, and out-of-range classes return `(ClassMapping{}, false)`.

| `crayon.Class` | `TokenType` | `Modifiers` | `crayon.Class` | `TokenType` | `Modifiers` |
| --- | --- | --- | --- | --- | --- |
| `Plain` | — | omitted | `Keyword` | `keyword` | — |
| `Type` | `type` | — | `Function` | `function` | — |
| `String` | `string` | — | `Escape` | `string` | — |
| `Number` | `number` | — | `Constant` | `variable` | `readonly` |
| `Boolean` | `keyword` | — | `Key` | `property` | — |
| `Tag` | `type` | — | `Comment` | `comment` | — |
| `Doc` | `comment` | `documentation` | `Operator` | `operator` | — |
| `Punct` | `operator` | — | `Directive` | `macro` | — |
| `Attribute` | `decorator` | — | `Builtin` | `variable` | `defaultLibrary` |
| `Heading` | `keyword` | — | `Macro` | `macro` | — |
| `Label` | `label` | — | `Regex` | `regexp` | — |
| `Property` | `property` | — | — | — | — |

## Encoder

`NewEncoder(legend Legend) (*Encoder, error)` validates the legend through `Validate`, returns `nil, err` for invalid input, and builds name-to-position lookup maps. `Encoder` is not concurrent-safe; on a nil `*Encoder`, `AddLine` returns an error and `Tokens` returns an empty slice.

| Member | Signature | Description |
| --- | --- | --- |
| `AddLine` | `(e *Encoder) AddLine(line int, text string, spans []crayon.Span) error` | Encodes spans for one line; `line` is 0-based and `text` has no trailing newline or carriage return. |
| `Tokens` | `(e *Encoder) Tokens() []int` | Returns a copy of the flat five-integer tuples `deltaLine`, `deltaStart`, `length`, `tokenType` index, and `tokenModifiers` bitmask; a nil encoder returns an empty slice. |

### AddLine rules

#### Ordering and normalization

A nil encoder returns `semantic: nil encoder`, a negative line returns `semantic: negative line number %d`, and a line not greater than the previous `AddLine` line returns `semantic: line %d is not after line %d`. Errors leave previously encoded tokens and the previous line unchanged; line numbers may skip, but each call must be strictly greater than the last call’s line even if that call emitted no tokens.

Spans are copied and stably sorted by `Start` then `End`, with exact ties preserving input order. Each span is clipped to `[0, len(text)]` and snapped inward to UTF-8 rune boundaries; empty, out-of-range, or collapsed spans are dropped.

#### Overlap, mapping, and encoding

Spans are processed in sorted order with `lastEnd` starting at 0. A span starting before `lastEnd` moves its start to `lastEnd` and is dropped if empty, and only an emitted mapped token advances `lastEnd`; non-emitting spans such as `Plain` or out-of-range classes do not consume overlap space and cannot mask later mapped spans.

Each mapped span returns a `MapClass` result. A mapped `TokenType` missing from `legend.TokenTypes` returns `semantic: legend missing token type %q for class %s`; no tokens from that call are appended and `lastLine` and tokens remain unchanged. Modifiers absent from `legend.TokenModifiers` are silently ignored, while present modifiers set bit `1 << legend position`, with multiple modifiers ORed together.

Start columns and lengths are UTF-16 code units: BMP runes count 1 and runes at or above `0x10000` count 2. `length` is `utf16Len(text[start:end])`, zero lengths are dropped, and `start` is `utf16Len(text[:start])`; each emitted token appends `deltaLine`, `deltaStart`, `length`, `tokenType`, and `tokenModifiers`.

`deltaLine` is `line - prevLine`, and `deltaStart` is relative to the previous emitted token’s start when `deltaLine == 0` or absolute when `deltaLine > 0`. `prevLine` and `prevStart` start at 0 and update only when a token is emitted, while `lastLine` updates after every `AddLine`; a first emitted token on line `N > 0` has `deltaLine == N` and absolute `deltaStart`, and a first token on line 0 has `deltaLine == 0` and `deltaStart == start`.

## EncodeLSP

`EncodeLSP(lang *crayon.Language, src string, legend Legend) ([]int, error)` always validates the legend first through `NewEncoder`, so an invalid legend returns `nil, err` even when `lang` is nil or `src` is empty. After validation, a nil language or empty source returns `[]int{}` and a nil error; otherwise it creates a `crayon.Scanner` and walks lines split on LF with 0-based line numbers. A trailing `\r` is stripped only when paired with LF (CRLF); an unterminated final line retains a lone trailing `\r`. Scanner spans are passed to `Encoder.AddLine`, and `EncodeLSP` returns a copy of the delta tuples.

A trailing LF does not create an extra empty final line, while internal blank lines are still scanned and advance line numbers and a source with no trailing newline encodes its final line normally. To decode, step `i` by 5 and read `deltaLine`, `deltaStart`, `length`, `tokenType`, and `tokenModifiers`; standard LSP accumulation is `line += deltaLine`, and if `deltaLine == 0` then `start += deltaStart`, else `start = deltaStart`.

## Theme helpers

`RoleForClass(c crayon.Class) crayon.Class` returns `c` for valid values `Plain..ClassCount-1` and returns `crayon.Plain` for out-of-range classes. `StyleForClass(th *theme.Theme, c crayon.Class) theme.Style` selects the style for `c` through `RoleForClass`, using `theme.Default` when `th` is nil; if that style is zero and the role is not `Plain`, it checks `role.Fallback()` only when the fallback differs and returns that fallback style when non-zero, otherwise returning the zero style.

`ColorForClass(th *theme.Theme, c crayon.Class) theme.Color` returns `StyleForClass(th, c).Foreground` when set and otherwise `th.Foreground()`; a nil theme uses `theme.Default`, and an unset theme foreground returns the zero `Color`. These helpers let custom themes and external tokenizers reuse built-in palette roles and fallbacks. `theme.New` already applies extended-class fallbacks at construction for its own tables, and `StyleForClass` adds a guarded fallback check for custom themes whose style value may be zero.

## Limits and behavior

`Plain` and classes outside the mapping are silently omitted, and the default mapping does not emit `namespace`, `parameter`, or `modifier` token types. Spans are line-local byte ranges snapped to rune boundaries and encoded in UTF-16 code units; line numbers passed to `AddLine` must strictly increase, and errors are atomic for that call.

`Encoder` is single-goroutine state, while package helpers, `EncodeLSP`, `DefaultLegend`, `MapClass`, and the theme helpers are stateless and safe for concurrent use.

## Related pages

See [annotate](/docs/api/tools/annotate). For theme-side context, read [theme](/docs/api/rendering/theme); for a guided example, read the [Editor helpers, annotations, and semantic tokens tutorial](/docs/tutorial/editor/editor-features), or return to the [API Reference](/docs/api).
