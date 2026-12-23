---
slug: api-html
title: "package crayon/format/html"
summary: "Escaped HTML spans with inline styles or CSS classes, wrappers, line numbers, and stylesheets."
---

`import "samouly.fun/crayon/format/html"` emits escaped HTML for Crayon tokens: inline CSS styles, semantic class names with a configurable prefix, standalone `<pre><code>` blocks, 1-based line numbers, and generated CSS stylesheets. Use classes with your own stylesheet or inline styles for self-contained snippets; `*Formatter` is immutable after `New` and concurrent-safe, and methods on a nil receiver use default options.

## Example

```go title="html.go"
package main

import (
	"fmt"
	"samouly.fun/crayon"
	"samouly.fun/crayon/format/html"
)

func main() {
	lang := crayon.Lookup("go")
	inline := html.New(html.Options{Standalone: true})
	fmt.Println(inline.FormatString(lang, "return 42"))
	f := html.New(html.Options{WithClasses: true, ClassPrefix: "code-", Standalone: true, LineNumbers: true, StartLine: 5})
	fmt.Println(f.FormatString(lang, "return 1\n"))
	fmt.Println(html.CSS(nil, "code-"))
}
```

The class-mode standalone output contains this snippet:

```text
<pre class="code-pre"><code><span class="code-ln">5 </span><span class="code-kw">return</span> <span class="code-num">1</span>
</code></pre>
```

`html.CSS(nil, "code-")` emits the matching stylesheet, while the inline formatter wraps its output in a `<pre style="..."><code>` element using the theme’s base colors.

## Options

`Options` configures a `Formatter`; its zero value uses `theme.Default`, inline style attributes, class prefix `"crayon-"`, bare span output, line number `1`, and no line numbers. Class prefixes keep ASCII letters, digits, `-`, and `_`; other bytes are dropped. After filtering, a prefix starting with a digit or with `-` followed by a digit falls back to `"crayon-"`, as does an empty or all-invalid prefix. Letter/underscore starts, `-` followed by a letter, `_`, or `-`, a single `-` prefix (with the guaranteed letter suffix), and double-hyphen forms such as `--1-` remain valid.

| `Options` field | Type | Default | Description |
| --- | --- | --- | --- |
| `Theme` | `*theme.Theme` | `theme.Default` | Palette for token and base styles; nil selects `theme.Default`. |
| `WithClasses` | `bool` | `false` | Emit `class="..."` attributes instead of inline styles. |
| `ClassPrefix` | `string` | `"crayon-"` | Prefix for generated classes when `WithClasses` is set and for CSS; a valid prefix is verbatim, so include a trailing `-` if desired (`"hl-"` produces `hl-kw` and `hl-pre`). After ASCII filtering, digit starts and hyphen-digit starts use `"crayon-"`; CSS Syntax Level 3 forms including `_1-`, `-a-`, `-`, and `--1-` are preserved. |
| `Standalone` | `bool` | `false` | Wrap full `Format` output in `<pre ...><code>...</code></pre>`; this is a standalone block, not a full HTML document. |
| `LineNumbers` | `bool` | `false` | Prefix each rendered line with a line-number span. |
| `StartLine` | `int` | `1` | First 1-based line; non-positive becomes `1`. |

A `Formatter` precomputes wrappers, line-number tags, and per-class opening tags in `New`. A nil `*theme.Theme` selects `theme.Default`, and methods on a nil `*Formatter` receiver fall back to `New(Options{})`.

## Formatting API

`New(opts Options) *Formatter` returns an immutable, concurrent-safe formatter. Package helpers use default options for inline HTML, and `CSS` returns a stylesheet using the supplied prefix.

| API | Behavior |
| --- | --- |
| `Format(w io.Writer, lang *crayon.Language, src string, th *theme.Theme) error` | Scans `src` and writes inline-style HTML to `w`; nil `th` or `theme.Default` uses the default formatter, while another theme builds `New(Options{Theme: th})`. A nil writer returns `nil`. |
| `FormatString(lang *crayon.Language, src string, th *theme.Theme) string` | One-shot inline HTML; writer errors are discarded. |
| `CSS(th *theme.Theme, prefix string) string` | Returns the stylesheet for `th` using `prefix`, with an empty prefix becoming `"crayon-"` and nil `th` selecting `theme.Default`; equivalent to constructing a class formatter and calling `CSS`. |
| `(*Formatter) Format(w io.Writer, lang *crayon.Language, src string) error` | Scans line by line and writes escaped HTML; nil `lang` escapes text without token spans while honoring wrappers, line numbers, and line splitting. Returns `nil` for a nil writer. |
| `(*Formatter) FormatString(lang *crayon.Language, src string) string` | `Format` into a `strings.Builder`. |
| `(*Formatter) FormatLine(w io.Writer, line string, spans []crayon.Span) error` | Emits HTML for one line without a newline, standalone wrapper, or line number; out-of-bounds or overlapping spans are clamped safely. |
| `(*Formatter) FormatTokens(w io.Writer, line string, tokens []crayon.Token) error` | Converts tokens through `Token.Span()` and formats them like `FormatLine`. |
| `(*Formatter) CSS(w io.Writer) error` | Writes a stylesheet matching the formatter’s theme and sanitized prefix regardless of `WithClasses` at construction; a nil writer returns `nil`. |

## Full-document formatting

`Format` splits on `\n`, strips `\r` only when paired with LF before scanning or escaping, and preserves the original per-line endings: it emits `\r\n` for CRLF, `\n` for LF, and nothing otherwise. Original CRLF, LF, mixed endings, empty final lines, and lone trailing CR are preserved instead of CRLF being normalized to LF; a lone trailing `\r` remains in the rendered line, and no trailing newline is added. With a nil `lang`, all source bytes are escaped without token spans while line numbers, wrappers, and line splitting still apply. `FormatLine` and `FormatTokens` emit no standalone wrapper, line number, or trailing newline.

When `Standalone` is true, output starts with `<pre class="<prefix>pre"><code>` in class mode, or `<pre style="..."><code>` in inline mode when the theme has a base background or foreground, or `<pre><code>` when neither is set. The block ends with `</code></pre>`; empty source still emits an empty wrapper, while non-standalone empty source emits nothing.

Line numbers use the widest line number from `StartLine` through the last line, right-aligned in that width plus one space. In class mode the gutter is `<span class="<prefix>ln">`; inline mode uses `<span style="[color:#rrggbb;]user-select:none;">` with the theme `Comment` foreground when set.

## Escaping and inline styles

Source text is always HTML-escaped: `&`, `<`, `>`, `"`, and `'` become `&amp;`, `&lt;`, `&gt;`, `&quot;`, and `&#39;` for token text and unstyled gaps, preventing markup or script injection. Theme colors come only from `Color.Hex()` or fixed hex digits, and class prefixes are sanitized before use.

Inline styles use a fixed property order: foreground as `color:#rrggbb;`, background as `background-color:#rrggbb;`, bold as `font-weight:bold;`, italic as `font-style:italic;`, faint as `opacity:0.75;`, underline plus strikethrough as `text-decoration:underline line-through;`, underline alone as `text-decoration:underline;`, and strikethrough alone as `text-decoration:line-through;`.

In class mode, a span is emitted only when its class opening tag is non-empty and it covers at least one byte; `Plain` has no suffix and scanner gaps are never wrapped. Inline mode emits a span only for classes with non-zero style, and built-in themes leave `Plain` unstyled.

## CSS classes and stylesheet

With `WithClasses`, names are the sanitized `ClassPrefix` followed by a class suffix; `Plain` has an empty suffix and is never wrapped. Line numbers use the prefix plus `ln`, and the standalone wrapper uses the prefix plus `pre`.

| Class | Suffix | Class | Suffix |
| --- | --- | --- | --- |
| `Plain` | `""` (none) | `Keyword` | `kw` |
| `Type` | `ty` | `Function` | `fn` |
| `String` | `str` | `Escape` | `esc` |
| `Number` | `num` | `Constant` | `const` |
| `Boolean` | `bool` | `Key` | `key` |
| `Tag` | `tag` | `Comment` | `cmt` |
| `Doc` | `doc` | `Operator` | `op` |
| `Punct` | `punct` | `Directive` | `dir` |
| `Attribute` | `attr` | `Builtin` | `builtin` |
| `Heading` | `heading` | `Macro` | `macro` |
| `Label` | `label` | `Regex` | `regex` |
| `Property` | `prop` | — | — |

`Formatter.CSS` writes rules in order, each ending with a newline: a prefix-plus-`pre` rule when the theme background or foreground is set, a prefix-plus-`ln` rule with `user-select:none` and the comment color when set, and one rule per class `Keyword..Property` with non-zero style. It uses the same sanitized prefix as HTML: invalid digit or hyphen-digit starts such as `1-` and `-1-` fall back to `crayon-`, producing `.crayon-pre` and `.crayon-kw`, while valid `--1-` is preserved. For example, `html.CSS(th, "code-")` produces `.code-pre`, `.code-ln`, and token rules such as `.code-kw { color:#rrggbb; }`; embed the stylesheet in `<style>` alongside class output.

With `WithClasses`, generated CSS colors token spans and defines the prefix-plus-`pre` rule for the `Standalone` wrapper, but bare class fragments lack the theme’s base background and foreground, so use a styled container or `Standalone`. In inline mode, base colors likewise apply only to a standalone `<pre>`, not to bare spans outside it.

## Behavior and limits

Nil themes select `theme.Default`, nil writers return `nil`, and nil languages escape text while still applying wrappers, line numbers, and line splitting. Empty source emits nothing when not standalone and an empty wrapper when standalone; `StartLine` affects numbering only.

`FormatLine` and `FormatTokens` emit no wrapper, line numbers, or trailing newline. Source text is escaped, theme colors are constrained to hex colors, and class prefixes are sanitized to ASCII letters, digits, `-`, and `_`; after filtering, digit starts and `-` followed by a digit fall back to `"crayon-"`, while valid CSS Syntax Level 3 identifier starts are preserved.

## Related pages

See [theme](/docs/api/rendering/theme) and [ANSI formatter](/docs/api/rendering/ansi). For a guided example, read the [Rendering tutorial](/docs/tutorial/rendering/output), or return to the [API Reference](/docs/api).
