---
slug: tutorial-output
title: "Themes, ANSI, and HTML output"
summary: "Add render.go for built-in and custom palettes, ANSI profiles, and escaped HTML with inline styles or CSS classes."
---

## Goal

Add `render.go` so `codeprint` can resolve built-in and custom themes, choose an ANSI profile, and write escaped HTML documents.

## What you'll change

Add `render.go`; the next page wires it into `main.go`. The `crayon/theme` package maps semantic classes to `Style` values holding foreground and background colors plus bold, italic, underline, faint, and strikethrough flags. Crayon ships 15 built-in themes with `CharmTonePanther` as `Default`. `theme.Lookup` trims whitespace and matches names and aliases case-insensitively, while `theme.All()` returns a fresh name-sorted slice. `theme.RGB(r, g, b)` constructs an opaque color, and `theme.Hex(s)` accepts 3- or 6-digit hex with an optional `#` and returns `(Color, bool)`. `Color.Hex()` returns lowercase `#rrggbb` or an empty string. `theme.New(theme.Spec{...})` fills zero extended-class styles through `Class.Fallback()`, but it does not fill zero base classes. The `forestTheme` function below is the canonical custom-palette example used by `--theme forest`.

The `crayon/format/ansi` package provides four profiles: `TrueColor` for 24-bit color, `ANSI256`, `ANSI16`, and `NoColor` for plain text. `ansi.New(ansi.Options{Theme, Profile, LineNumbers, StartLine, Background})` defaults to `theme.Default`, `TrueColor`, no line numbers, `StartLine` 1, and no background; a non-positive `StartLine` becomes 1. `Format` and `FormatString` scan a whole source and preserve original line endings, including CRLF, LF, mixed endings, empty final lines, and lone trailing carriage returns, without adding a final line ending. A nil language writes plain text, and a nil writer or empty source returns nil. Line numbers are right-aligned, 1-based, styled with the comment foreground plus faint (plain under `NoColor`), and apply only to `Format`; `StartLine` offsets numbering without skipping lines. `FormatLine` and `FormatTokens` render one line without a gutter or wrapper. The package-level `ansi.Format` and `ansi.FormatString` helpers are one-shot `TrueColor` convenience functions.

For HTML, `html.Options{Theme, WithClasses, ClassPrefix, Standalone, LineNumbers, StartLine}` uses `theme.Default` for a nil theme and inline styles unless `WithClasses` is true. The class prefix defaults to `crayon-`; only ASCII letters, digits, `-`, and `_` are kept, and after ASCII filtering, empty or all-invalid prefixes and prefixes starting with a digit or a hyphen followed by a digit fall back to `crayon-`, while valid CSS Syntax Level 3 starts such as `_1-`, `-a-`, `-`, and `--1-` are preserved. The formatter emits a bare fragment unless `Standalone` is true, in which case it wraps output in `<pre ...><code>...</code></pre>`. `Format` and `FormatString` preserve original line endings, including CRLF, LF, mixed endings, empty final lines, and lone trailing CR, rather than normalizing CRLF to LF or adding a trailing newline; empty source still emits the wrapper when `Standalone` is true and emits nothing otherwise. `Formatter.CSS` and `html.CSS(theme, prefix)` generate rules for `prefix-pre`, `prefix-ln`, and the token class suffixes. Source text is always escaped: `&`, `<`, `>`, `"`, and `'` become `&amp;`, `&lt;`, `&gt;`, `&quot;`, and `&#39;`.

## Code

```go title="render.go"
package main

import (
	"fmt"
	"io"

	"samouly.fun/crayon"
	"samouly.fun/crayon/format/ansi"
	"samouly.fun/crayon/format/html"
	"samouly.fun/crayon/theme"
)

func forestTheme() *theme.Theme {
	hex := func(s string) theme.Color { c, _ := theme.Hex(s); return c }
	var styles [crayon.ClassCount]theme.Style
	styles[crayon.Keyword] = theme.Style{Foreground: hex("#ff906d"), Bold: true}
	styles[crayon.String] = theme.Style{Foreground: hex("#9be6ae")}
	styles[crayon.Comment] = theme.Style{Foreground: theme.RGB(138, 155, 144), Italic: true}
	return theme.New(theme.Spec{Name: "forest", Background: hex("#090e0c"), Foreground: hex("#eff4ee"), Styles: styles})
}

func resolveTheme(name string) (*theme.Theme, error) {
	if name == "forest" {
		return forestTheme(), nil
	}
	if t := theme.Lookup(name); t != nil {
		return t, nil
	}
	return nil, fmt.Errorf("unknown theme %q", name)
}

func parseProfile(name string) (ansi.Profile, error) {
	switch name {
	case "truecolor", "24bit":
		return ansi.TrueColor, nil
	case "256", "ansi256":
		return ansi.ANSI256, nil
	case "16", "ansi16":
		return ansi.ANSI16, nil
	case "none", "nocolor":
		return ansi.NoColor, nil
	}
	return 0, fmt.Errorf("unknown profile %q", name)
}

func writeHTML(w io.Writer, lang *crayon.Language, src string, th *theme.Theme, classes bool) error {
	hf := html.New(html.Options{Theme: th, WithClasses: classes, ClassPrefix: "cr-", Standalone: true, LineNumbers: true})
	if _, err := fmt.Fprintln(w, "<!doctype html>\n<html><head><meta charset=\"utf-8\">"); err != nil {
		return err
	}
	if classes {
		if _, err := fmt.Fprintf(w, "<style>\n%s</style>\n", html.CSS(th, "cr-")); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintln(w, "</head><body>"); err != nil {
		return err
	}
	if err := hf.Format(w, lang, src); err != nil {
		return err
	}
	_, err := fmt.Fprintln(w, "\n</body></html>")
	return err
}
```

## Run it

Before wiring the CLI, run a small formatter demo. Save this as `renderdemo/main.go` inside the `codeprint` module and run `go run ./renderdemo`:

```go title="renderdemo/main.go"
package main

import (
	"fmt"

	"samouly.fun/crayon"
	"samouly.fun/crayon/format/ansi"
	"samouly.fun/crayon/format/html"
	"samouly.fun/crayon/theme"
)

func main() {
	lang := crayon.Lookup("go")
	src := "package main\n"
	af := ansi.New(ansi.Options{Theme: theme.GitHubDark, Profile: ansi.NoColor, LineNumbers: true})
	fmt.Print(af.FormatString(lang, src))
	hf := html.New(html.Options{Theme: theme.GitHubDark, WithClasses: true, ClassPrefix: "code-", Standalone: true})
	fmt.Println(hf.FormatString(lang, src))
}
```

```text title="output"
1 package main
<pre class="code-pre"><code><span class="code-kw">package</span> main
</code></pre>
```

ANSI output preserves source bytes, including control characters, so sanitize untrusted terminal input before printing it. HTML escapes token text and plain gaps. A `Standalone` HTML result is a `<pre><code>` fragment, not a complete document; `writeHTML` in `render.go` adds the document wrapper and an optional stylesheet.

## Takeaways / Next

Keep one palette in `theme.Spec` or a built-in theme, use `NoColor` when output must be deterministic, and generate CSS for class-mode HTML. Next, wire `render.go` into the finished `main.go` and run `codeprint` end to end.

[Completing codeprint →](/docs/tutorial/rendering/codeprint)
