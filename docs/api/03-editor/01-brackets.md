---
slug: api-brackets
title: "package crayon/brackets"
summary: "Lexer-aware bracket matching for (), [], and {} with depth, rainbow levels, and diagnostics."
---

`import "samouly.fun/crayon/brackets"` adds bracket analysis on top of `crayon` tokenization. It is a lexical helper, not a parser: it matches `()`, `[]`, and `{}` outside strings, comments, docs, regexes, and escapes, and reports pairs, nesting depth, rainbow levels, and unmatched or mismatched diagnostics.

## Example

```go title="brackets.go"
package main

import (
	"fmt"
	"samouly.fun/crayon"
	"samouly.fun/crayon/brackets"
)

func main() {
	res := brackets.Analyze(crayon.Lookup("go"), "if (a) {\n}\n")
	fmt.Println(res.MaxDepth, len(res.Pairs)) // 1 2: () closes first, then {}
}
```

## How analysis works

`Analyze(lang *crayon.Language, src string) Result` scans `src` with `lang`; a nil language or empty source returns the zero `Result`. Line splitting handles LF and CRLF, drops one trailing newline, and retains carriage returns for source-offset accounting, while `crayon.Tokenize` supplies the token spans. `Pos.Offset` is the true byte offset in the original source, including both bytes of CRLF.

`Analyze` iterates bytes in order while tracking the active span class at each byte. Bracket bytes in `String`, `Comment`, `Doc`, `Regex`, and `Escape` classes are ignored; other bytes, including `Plain` gaps, still count, so languages that omit punctuation spans still match brackets. It performs no grammar checks, works on incomplete or malformed files, and pairs brackets even in languages where they are not grouping syntax.

## Reference

| `Kind` | Value | `Open()` | `Close()` |
| --- | --- | --- | --- |
| `Paren` | `0` | `'('` | `')'` |
| `Square` | `1` | `'['` | `']'` |
| `Curly` | `2` | `'{'` | `'}'` |

`(k Kind) Open() byte` and `(k Kind) Close() byte` return the delimiter byte, or `0` for an unknown kind. `KindOf(b byte) (kind Kind, opening, ok bool)` reports whether `b` is a bracket, its family, and whether it is an opener; a non-bracket returns `(0, false, false)`.

| Type | Fields | Meaning |
| --- | --- | --- |
| `Pos` | `Line`, `Col`, `Offset int` | 0-based line index, 0-based byte column within the line (not a rune column), and `Offset` as the true byte offset in the original source, including both bytes of CRLF. |
| `Pair` | `Kind Kind`, `Open Pos`, `Close Pos`, `Depth int`, `Rainbow int` | Bracket family, opening and closing positions, 1-based stack depth of the pair, and rainbow level `(Depth-1) % 6` in `0..5`. |
| `Diagnostic` | `Pos Pos`, `Kind Kind`, `Closing bool`, `Message string` | Position and family of the offending bracket byte, `true` for an unmatched closer or `false` for an unmatched opener, and the exact diagnostic message. |
| `Result` | `Pairs []Pair`, `Depth int`, `MaxDepth int`, `Diagnostics []Diagnostic` | Matched pairs appended in closing order, final stack depth after the last line, deepest stack depth seen, and diagnostics in emission order. |

The stack rules are simple and deterministic:

| Step | Behavior |
| --- | --- |
| Opener | Pushes a stack entry with family, position, and depth `len(stack)+1`; `MaxDepth` tracks the deepest stack. |
| Matching closer | Pops the top entry and records a `Pair` with depth and rainbow level; `Pairs` are appended in closing order, and an empty stack produces a `Closing: true` diagnostic with `"unmatched closing bracket"`. |
| Mismatched family | Searches deeper in the stack for the same family; if none exists, the closer gets `"unmatched closing bracket"` and the stack is unchanged. If one exists, every opener above it is reported as `Closing: false` with `"unmatched opening bracket"` in top-down stack order, then the matching opener and those openers are popped and the matching opener is paired with the closer. |
| End of input | Remaining stack entries become unmatched-opening diagnostics in bottom-up stack order (outermost first), and `Depth` is the final stack depth. |

## Positions and diagnostics

`Pos.Col` is a 0-based byte column rather than a rune column, and `Pos.Offset` is the true byte offset in the original source, including both bytes of CRLF. Mixed line endings retain their actual byte widths, and malformed UTF-8 is handled byte-wise.

Final unterminated lines are analyzed normally, and dropping one trailing newline means a file ending in `\n` does not add an extra empty line. In `([)]`, the `)` finds `(` deeper in the stack, reports `[` above it as an unmatched opening, and pairs `()`; the final `]` then has no opener and becomes an unmatched closing. The result is one `Paren` pair and two diagnostics in emission order: `"unmatched opening bracket"` for `[`, then `"unmatched closing bracket"` for `]`.

The only diagnostic messages are `"unmatched opening bracket"` with `Closing: false` and `"unmatched closing bracket"` with `Closing: true`; `Kind` is always the family of the offending bracket byte. Diagnostics are emitted as encountered for unmatched closers and openers displaced by a mismatched closer, then for leftover openers at the end of input.

## Limits and behavior

`Analyze` trusts Crayon span classes to suppress brackets in strings, comments, docs, regexes, and escapes and performs no language-specific grammar validation. There is no fixed cap on nesting depth or result size: the stack grows with maximum nesting depth and result allocation scales with the document.

Returned slices are fresh, and `Analyze` holds no mutable global state, so it is safe for concurrent use. A nil language or empty source returns the zero `Result`, and malformed or incomplete input never panics.

## Related pages

See [fold](/docs/api/editor/fold) and [meta](/docs/api/editor/meta). For a guided example, read the [Editor tutorial](/docs/tutorial/editor/editor-features), or return to the [API Reference](/docs/api).
