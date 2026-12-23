---
slug: api-ansi
title: "package crayon/format/ansi"
summary: "ANSI SGR renderer: options, formatter methods, profiles, line numbers, background, and line handling."
---

`import "samouly.fun/crayon/format/ansi"` renders `crayon` spans and packed `crayon.Token` values as ANSI SGR for terminals. Create a formatter once, reuse it across writes, and choose the color profile your terminal supports; `*Formatter` is immutable after `New` and concurrent-safe, and methods on a nil receiver use default options.

## Example

```go title="ansi.go"
package main

import (
	"fmt"
	"samouly.fun/crayon"
	"samouly.fun/crayon/format/ansi"
)

func main() {
	f := ansi.New(ansi.Options{Profile: ansi.ANSI256, LineNumbers: true})
	fmt.Print(f.FormatString(crayon.Lookup("go"), "var x = 1\n"))
	plain := ansi.New(ansi.Options{Profile: ansi.NoColor, LineNumbers: true})
	fmt.Print(plain.FormatString(crayon.Lookup("go"), "var x = 1\n"))
}
```

The first call emits ANSI256-colored output with a `1 ` gutter; `NoColor` emits `1 var x = 1` followed by a newline with no escapes.

## Options and profiles

`Options` configures a `Formatter`; its zero value selects `theme.Default`, `TrueColor`, no line numbers, line number `1`, and a transparent background. A nil `*theme.Theme` selects `theme.Default`, and a nil `*Formatter` receiver falls back to `New(Options{})`.

| `Options` field | Type | Default | Description |
| --- | --- | --- | --- |
| `Theme` | `*theme.Theme` | `theme.Default` | Palette; nil selects `theme.Default`. |
| `Profile` | `Profile` | `TrueColor` (`0`) | Terminal color capability. |
| `LineNumbers` | `bool` | `false` | Prefix each line with a gutter line number. |
| `StartLine` | `int` | `1` | First 1-based line; non-positive becomes `1`. |
| `Background` | `bool` | `false` | Emit the theme background when set and the theme foreground when set for each line. |

`Profile` and `Options` are plain values; quantization for `ANSI256` and `ANSI16` happens once in `New`. A `Formatter` precomputes SGR strings per class for the chosen profile, plus gutter and background sequences, when constructed.

| `Profile` (`uint8`) | Value | Behavior |
| --- | --- | --- |
| `TrueColor` | `0` | Emits 24-bit SGR `38;2;r;g;b` foreground and `48;2;r;g;b` background. |
| `ANSI256` | `1` | Quantizes each color to the xterm-256 palette using the nearest 6×6×6 cube channel or grayscale ramp slot near the average channel, choosing the smaller squared-RGB distance and preferring the cube on ties; emits `38;5;n` and `48;5;n`. |
| `ANSI16` | `2` | Picks the nearest of 16 fixed VGA/xterm colors by squared RGB distance; emits `30..37` or `90..97` foreground and `40..47` or `100..107` background. |
| `NoColor` | `3` | Disables all ANSI escapes, including colors, backgrounds, and line-number styling, and emits plain text; plain right-aligned line numbers still appear when `LineNumbers` is set, and `Background` has no effect. |

## Formatting API

`New(opts Options) *Formatter` returns an immutable formatter that is safe for concurrent use; methods are nil-safe and fall back to default options on a nil receiver. Package helpers use default options for one-shot TrueColor output.

| API | Behavior |
| --- | --- |
| `Format(w io.Writer, lang *crayon.Language, src string, th *theme.Theme) error` | Scans `src` with `lang` and writes TrueColor output to `w`; nil `th` or `theme.Default` uses the default formatter, while another theme builds a TrueColor formatter with default options. A nil writer or empty source returns `nil` without writing. |
| `FormatString(lang *crayon.Language, src string, th *theme.Theme) string` | One-shot TrueColor output into a `strings.Builder`; writer errors are discarded. |
| `(*Formatter) Format(w io.Writer, lang *crayon.Language, src string) error` | Scans `src` line by line with a fresh `crayon.Scanner` and writes styled output; nil `lang` writes unstyled text while applying line numbers, background, and line splitting. Returns `nil` for a nil writer or empty source. |
| `(*Formatter) FormatString(lang *crayon.Language, src string) string` | `Format` into a `strings.Builder`. |
| `(*Formatter) FormatLine(w io.Writer, line string, spans []crayon.Span) error` | Renders one tokenized line without a trailing newline, line number, or wrapper; out-of-bounds or overlapping spans are clamped or skipped safely and background fill applies when enabled. |
| `(*Formatter) FormatTokens(w io.Writer, line string, tokens []crayon.Token) error` | Converts tokens through `Token.Span()` and formats them like `FormatLine`, adding no line number or trailing newline. |

## Line and stream behavior

Full-document formatting splits on `\n`, strips a trailing `\r` only when paired with that `\n` for scanning and rendering, and preserves original line endings: it emits `\r\n` for CRLF, `\n` for LF, and nothing when no LF follows. Mixed endings and empty final lines are preserved, and a lone trailing `\r` remains in the rendered line. Line endings are emitted after token and background SGR sequences, including the final reset; no trailing line ending is added. Empty source returns immediately with no output even when line numbers are enabled. A writer error is returned on the first failed buffered write.

Line numbers are computed across the whole source before writing. The right-aligned gutter width spans from `StartLine` through the last line number, and the gutter style uses the theme `Comment` foreground plus `Faint`, padded to digit width plus one space; `StartLine` increments per rendered line. `FormatLine` and `FormatTokens` never add line numbers, so viewport callers can prepend their own gutter, and `NoColor` keeps plain unstyled numbers when `LineNumbers` is enabled.

When `Background` is enabled, each line emits the theme foreground when set and the theme background when set, in that order, unless the profile is `NoColor`; if neither is set, no base SGR is emitted. Styled spans append `\x1b[0m` after their text and re-apply the enabled base colors so color does not leak, and each line with a base SGR ends with a reset. A nil `lang` leaves text unchanged without ANSI escaping, but line numbers, background, and line-ending preservation still apply.

## SGR construction and limits

Styled segments emit SGR codes in the order bold `1`, faint `2`, italic `3`, underline `4`, strikethrough `9`, foreground, then background, joined with semicolons. Zero styles emit no escape, so unstyled spans and gaps remain raw text, and `NoColor` returns early from SGR construction and never emits escapes. Scratch buffers and span slices are pooled through `sync.Pool`, while a `Formatter` holds only immutable strings and arrays.

A nil writer or empty source returns `nil` with no output, and a nil language preserves line splitting, line numbers, and background while writing text unstyled. Quantization applies only to `ANSI256` and `ANSI16`; `TrueColor` keeps 24-bit colors and `NoColor` emits no escapes or background. Formatters are immutable after `New`, concurrent-safe, and nil-safe, and span ranges are clamped or skipped safely.

## Related pages

See [theme](/docs/api/rendering/theme) and [HTML formatter](/docs/api/rendering/html). For a guided example, read the [Rendering tutorial](/docs/tutorial/rendering/output), or return to the [API Reference](/docs/api).
