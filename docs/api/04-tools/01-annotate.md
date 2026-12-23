---
slug: api-annotate
title: "package crayon/annotate"
summary: "Overlay annotations (links, swatches, diagnostics, prose), clipping/resolution, layered ANSI/HTML rendering, and link safety."
---

`import "samouly.fun/crayon/annotate"` adds opt-in annotation overlays on Crayon token spans. An overlay attaches presentation metadata to a half-open UTF-8 byte range of source: a hyperlink, color swatch, lexical diagnostic, or prose note. `RenderANSI` and `RenderHTML` combine syntax highlighting with overlays while preserving source text and token styling, and `Resolve` or `Annotations` expose a resolved side channel with 1-based coordinates.

## Example

```go title="annotate.go"
package main

import (
	"fmt"
	"samouly.fun/crayon"
	"samouly.fun/crayon/annotate"
	"samouly.fun/crayon/theme"
)

func main() {
	src := "x"
	overlays := []annotate.Overlay{
		{Start: 0, End: 1, Kind: annotate.KindProse, Text: "name"},
		{Start: 0, End: 1, Kind: annotate.KindDiagnostic, Severity: annotate.Error, Message: "unused"},
	}
	for _, a := range annotate.Resolve(src, overlays) {
		fmt.Printf("%d:%d-%d:%d %s\n", a.StartLine, a.StartColumn, a.EndLine, a.EndColumn, a.Kind)
	}
	fmt.Println(annotate.RenderHTML(crayon.Lookup("go"), src, theme.GitHubDark, overlays))
}
```

```text title="output"
1:1-1:2 Prose
1:1-1:2 Diagnostic
<span class="crayon-diagnostic crayon-diagnostic-error" data-severity="error" title="unused"><span class="crayon-prose" title="name"><span style="font-style:italic;text-decoration:underline;">x</span></span></span>
```

## Model and coordinates

Overlays are clipped to the source and snapped inward to UTF-8 rune boundaries, and invalid entries are dropped rather than causing errors. `Resolve` returns annotations ordered by clipped start offset, while renderers order overlays by layer.

| `Overlay` field | Type | Meaning |
| --- | --- | --- |
| `Start`, `End` | `int` | Half-open UTF-8 byte range in the original source, clipped during rendering and resolution. |
| `Kind` | `Kind` | Presentation role: link, swatch, diagnostic, or prose. |
| `URL` | `string` | Link HTML target or ANSI OSC 8 target. |
| `Color` | `theme.Color` | Swatch background, ignored unless `Set` is true. |
| `Severity` | `Severity` | Diagnostic class and data attribute, and a side-channel field. |
| `Message` | `string` | Optional link tooltip or title, and the diagnostic message. |
| `Text` | `string` | Prose note text. |

`Annotation` embeds `Overlay` and adds 1-based `StartLine`, `StartColumn`, `EndLine`, and `EndColumn` fields with end-exclusive coordinates. It exposes those fields directly with no extra methods.

Coordinates count `\n` bytes for lines and runes from the last newline for columns; line endings are not normalized, so a `\r` before `\n` counts as a rune. Resolve ordering is independent of rendering: renderers re-sort overlays by layer rather than by start offset.

## Kinds, layers, and severities

Each overlay kind maps to a compositing layer. Rendering orders overlays from lowest to highest layer, and within the same layer input slice order applies so later entries win conflicting attributes.

| `Kind` (`uint8`) | Constants | Layer | `String()` |
| --- | --- | --- | --- |
| `Link` | `Link`, `KindLink` (`0`) | `LayerLink` (`3`) | `"Link"` |
| `Swatch` | `Swatch`, `KindSwatch` (`1`) | `LayerSwatch` (`0`) | `"Swatch"` |
| `Diagnostic` | `Diagnostic`, `KindDiagnostic` (`2`) | `LayerDiagnostic` (`2`) | `"Diagnostic"` |
| `Prose` | `Prose`, `KindProse` (`3`) | `LayerProse` (`1`) | `"Prose"` |

Invalid kinds stringify as `"Unknown"`, and `Kind.Layer()` maps them to `Layer(255)`, which sorts after all valid layers. Layers composite lowest to highest as `LayerSwatch` `0` `"Swatch"` for background colors, `LayerProse` `1` `"Prose"` for prose note markup and the side channel, `LayerDiagnostic` `2` `"Diagnostic"` for diagnostic markup, decoration, and the side channel, and `LayerLink` `3` `"Link"` for hyperlink markup, sequences, and decoration; invalid layers stringify as `"Unknown"`.

`Severity` is `uint8` with zero value `SeverityInfo`. Values are `SeverityInfo` or `Info` (`0`, `"info"`), `SeverityWarning` or `Warning` (`1`, `"warning"`), `SeverityError` or `Error` (`2`, `"error"`), and `SeverityHint` or `Hint` (`3`, `"hint"`); invalid values stringify as `"unknown"`.

## Clipping and resolution

`Overlay.Clip(src string) (Overlay, bool)` clips to `[0, len(src)]` and snaps inward to UTF-8 rune boundaries. It returns `false` for invalid kinds greater than `Prose`, empty or inverted ranges, and ranges entirely outside `src`; `Start < 0` clamps to 0, `End > len(src)` clamps to `len(src)`, `Start` moves forward to a rune start, `End` moves backward to a rune start, and an empty snapped range returns `false`.

`Resolve(src string, overlays []Overlay) []Annotation` clips each overlay, omits invalid or empty entries, computes 1-based line and rune coordinates, and sorts stably by ascending clipped `Start` while preserving input order on ties. `Annotations(src, overlays)` and `(*Renderer).Annotations` are aliases for `Resolve`.

## Renderer API

`Options` configures a renderer; its zero value uses `theme.Default`, fragment HTML output, and colored ANSI output. `New(opts Options) *Renderer` returns an immutable, concurrent-safe renderer, and methods on a nil `*Renderer` use `New(Options{})`.

| `Options` field | Type | Default | Description |
| --- | --- | --- | --- |
| `Theme` | `*theme.Theme` | `theme.Default` | Palette; nil selects the default. |
| `Standalone` | `bool` | `false` | Wraps HTML output in `<pre><code>...</code></pre>`; no effect on ANSI. |
| `NoColor` | `bool` | `false` | Disables all ANSI escapes including hyperlinks; original source line endings are preserved. |

Package `RenderANSI`, `RenderHTML`, `Resolve`, and `Annotations` are stateless and concurrent-safe. `RenderANSI` and `RenderHTML` package functions build a renderer with `Options{Theme: th}` and use `theme.Default` when `th` is nil.

| Member | Signature and behavior |
| --- | --- |
| `(*Renderer).RenderANSI` | `(r *Renderer) RenderANSI(lang *crayon.Language, src string, overlays []Overlay) string`: syntax plus overlays as ANSI; nil `lang` renders without syntax styling. |
| `(*Renderer).RenderHTML` | `(r *Renderer) RenderHTML(lang *crayon.Language, src string, overlays []Overlay) string`: syntax plus overlays as escaped HTML; nil `lang` escapes without syntax styling. |
| `(*Renderer).Annotations` | `(r *Renderer) Annotations(src string, overlays []Overlay) []Annotation`: returns `Resolve(src, overlays)` and ignores renderer options. |
| `RenderANSI` (package) | `RenderANSI(lang *crayon.Language, src string, th *theme.Theme, overlays []Overlay) string`: renders ANSI with syntax and overlays; nil `th` uses `theme.Default`. |
| `RenderHTML` (package) | `RenderHTML(lang *crayon.Language, src string, th *theme.Theme, overlays []Overlay) string`: renders HTML with syntax and overlays; nil `th` uses `theme.Default`. |
| `Annotations` (package) | Alias for `Resolve`. |
| `Document` | Fields `Lang *crayon.Language`, `Source string`, and `Overlays []Overlay`; `Annotations()` resolves overlays, and `RenderANSI(th)` or `RenderHTML(th)` use `Options{Theme: th}` with `theme.Default` for nil. |

## Rendering behavior

### Lines and clipping

Source is split on `\n`, with a preceding `\r` included in a CRLF ending rather than line content. Each line's original ending (`""`, `"\n"`, or `"\r\n"`) is emitted unchanged and undecorated; a lone trailing `\r` remains in line content and can be overlaid.

Overlays are clipped to the source once and then intersected per line. A multi-line overlay decorates each line’s overlapping text segments separately and never decorates the newline byte itself. Lines are partitioned into style segments at token-span boundaries, clipped overlay boundaries, and line ends, so an overlay spanning differently styled tokens can produce multiple adjacent wrappers or OSC 8 sequences on one line.

Empty lines emit only a newline, with no styling or wrappers for empty line text, including inside `Standalone` HTML. Empty source yields ANSI `""` and HTML `""` unless `Standalone` is true, which yields `<pre><code></code></pre>` with no theme attributes; a source of just `"\n"` is one empty line, so ANSI yields `"\n"` and standalone HTML yields `<pre><code>\n</code></pre>`.

### Segments and style composition

The covering `crayon.Class` is the first scanner span containing the whole segment, or `Plain`, and composition starts from `theme.Style(class)`. Active overlays are applied in layer order: `Swatch` replaces background when `Color.Set`, `Prose` adds italic, `Diagnostic` adds underline, and `Link` adds underline and supplies the target.

Within a kind, a later overlay in input order overrides earlier conflicting attributes. ANSI applies active overlays sequentially in layer order, while HTML tracks the latest active overlay per kind and emits wrappers in fixed layer order.

### ANSI output

Styled segments emit SGR in order: bold `1`, faint `2`, italic `3`, underline `4`, strikethrough `9`, foreground `38;2;r;g;b`, background `48;2;r;g;b`, then text and `\x1b[0m`. Zero styles emit no SGR, and output is always TrueColor with no profile option.

Links emit `\x1b]8;;URL\x1b\\` to open, then SGR if styled, text, SGR reset if styled, and `\x1b]8;;\x1b\\` to close. URLs are sanitized by dropping ASCII control characters below `0x20` and `0x7f`, and an empty sanitized URL emits no hyperlink.

`NoColor` emits only source text with original line endings preserved, disabling SGR and OSC 8; CRLF, LF, and a lone trailing `\r` are retained, so it is a byte-for-byte raw source copy. ANSI does not surface `Severity.Message`, `Prose.Text`, or diagnostic class names, so use `Resolve`, `Annotations`, or HTML for those details; diagnostics and links add underline, and prose adds italic.

### HTML output

Source text, `title`, and `href` values are escaped with `&amp;`, `&lt;`, `&gt;`, `&quot;`, and `&#39;`, so overlay text never injects raw HTML. Wrappers nest from outermost highest layer to innermost lowest layer and close in reverse.

| Layer | Wrapper |
| --- | --- |
| Link | Outermost `<a class="crayon-link" href="...">` when the URL is safe and non-empty, otherwise `<span class="crayon-link">`; optional `title` from `Overlay.Message`. |
| Diagnostic | `<span class="crayon-diagnostic crayon-diagnostic-SEVERITY" data-severity="SEVERITY"[ title="Message"]>` where severity is `info`, `warning`, `error`, `hint`, or `unknown`. |
| Prose | `<span class="crayon-prose"[ title="Text"]>`. |
| Swatch | Innermost and only when `Color.Set`: `<span class="crayon-swatch" data-color="#rrggbb">`. |

Inside wrappers, token style is `<span style="...">escaped text</span>` when the composed style is non-zero and bare escaped text otherwise. Property order matches the HTML formatter: `color`, `background-color`, `font-weight:bold`, `font-style:italic`, `opacity:0.75` for faint, and `text-decoration` as `underline`, `line-through`, or `underline line-through`.

When `Color.Set` is true, a swatch sets the segment background as well as the wrapper: the wrapper carries `data-color="#rrggbb"` while the inner token-style span carries inline `background-color:#rrggbb`, for example `<span class="crayon-swatch" data-color="#ff0000"><span style="background-color:#ff0000;">abc</span></span>`. `Standalone` wraps the whole HTML output in `<pre><code>...</code></pre>` with no class or base-style attributes.

### Link safety

`safeHTMLURL` returns `""` with no `href` and a fallback `<span class="crayon-link">` when the raw URL is empty, contains any byte below `0x20` or `0x7f`, is whitespace-only, or starts case-insensitively with `javascript:`, `vbscript:`, or `data:`. After rejecting control bytes, surrounding whitespace is trimmed before the scheme check, and the accepted trimmed URL is HTML-escaped inside `href`.

ANSI link sanitization drops control characters and applies no scheme restriction, because OSC 8 is a terminal escape channel rather than an executable document context; stripping still prevents terminating or injecting escape sequences. Validate untrusted links for your UI context regardless of renderer.

## Limits and behavior

A nil `lang` renders without syntax styling, a nil theme uses `theme.Default`, and a nil `*Renderer` uses default options. Empty source is `""` for ANSI and HTML unless HTML `Standalone` is set, which returns an empty `<pre><code></code></pre>` wrapper.

Escaping applies to source, attributes, titles, and overlay text. `annotate` validates HTML link schemes and strips ANSI control bytes, but it does not validate link targets for your UI context beyond those rules.

## Related pages

See [semantic](/docs/api/tools/semantic). For a guided example, read the [Editor helpers, annotations, and semantic tokens tutorial](/docs/tutorial/editor/editor-features), or return to the [API Reference](/docs/api).
