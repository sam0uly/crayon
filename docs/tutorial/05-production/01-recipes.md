---
slug: tutorial-recipes
title: "Recipes and integrations"
summary: "Short, compile-checked fragments for CLI and viewport scanning, HTTP rendering, semantic tokens, review diffs, Markdown fences, annotations, and themes."
---

These fragments assume `package main` in a module that imports `samouly.fun/crayon`. The full runnable CLI lives on the [Completing codeprint](/docs/tutorial/rendering/codeprint) page. For a custom palette, use the canonical `forestTheme` from [render.go](/docs/tutorial/rendering/output#code): define `theme.New(theme.Spec{...})` once, let zero extended styles inherit through `Class.Fallback()`, and fall back to `theme.Default` when `theme.Lookup` returns nil.

## A CLI highlighter

The finished `codeprint` command supports `--lang`, `--theme`, `--profile`, `--start` and `--end`, `--stats`, `--html` and `--classes`, `--list-langs`, `--list-themes`, and `--explain-lang`. Reuse its `streamRange` pattern when you embed a viewer: skip hidden lines, save a `Cursor` at the first visible line, then scan and format each visible line. `FormatLine` adds no gutter, so prepend your own line number prefix.

```sh title="terminal"
go run . --theme forest --profile none --start 3 --end 6 samples/hello.go
```

Stream from disk for large files, and strip ASCII control characters except tab and newline before showing untrusted output in a terminal.

## Viewport editor scanning

This fragment assumes `crayon` is imported. It scans only the visible window and copies the spans you keep:

```go title="fragment: viewport"
func scanViewport(lines []string, lang *crayon.Language, top, height int) [][]crayon.Span {
	top, height = max(top, 0), max(height, 0)
	end := min(top+height, len(lines))
	s := crayon.NewScanner(lang)
	for i := 0; i < top && i < len(lines); i++ {
		s.SkipLine(lines[i])
	}
	rows := make([][]crayon.Span, 0, max(end-top, 0))
	buf := make([]crayon.Span, 0, 64)
	for i := top; i < end; i++ {
		buf = s.ScanLine(buf[:0], lines[i])
		rows = append(rows, append([]crayon.Span(nil), buf...))
	}
	return rows
}
```

This rebuilds state from line 1 on every call. In an interactive viewport, keep one scanner and cache a `Cursor` at the viewport top, restoring it with `SetCursor` when scrolling back. Call `SetMaxLineBytes(4096)` for minified files, or use `diff.NewWindowIndex` when you need lazy random access.

## Server-side HTML and ANSI

This fragment assumes `crayon`, `ansi`, `html`, `theme`, `fmt`, `io`, and `net/http` are imported:

```go title="fragment: HTTP handler"
func codeHandler(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, (512<<10)+1))
	if err != nil || len(raw) > 512<<10 {
		http.Error(w, "source too large", http.StatusRequestEntityTooLarge)
		return
	}
	src := string(raw)
	lang := crayon.DetectContent(r.URL.Query().Get("path"), src)
	if name := r.URL.Query().Get("lang"); name != "" {
		lang = crayon.Lookup(name)
	}
	if r.URL.Query().Get("format") == "ansi" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_ = ansi.New(ansi.Options{Theme: theme.GitHubDark, Profile: ansi.ANSI256, LineNumbers: true}).Format(w, lang, src)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	hf := html.New(html.Options{Theme: theme.GitHubDark, WithClasses: true, ClassPrefix: "code-", Standalone: true})
	fmt.Fprintf(w, "<!doctype html><meta charset=\"utf-8\"><style>%s</style>", html.CSS(theme.GitHubDark, "code-"))
	_ = hf.Format(w, lang, src)
}
```

Wire it with `http.HandleFunc("/code", codeHandler)` and POST source to `/code?path=samples/hello.go`, or add `&format=ansi`. Never build `<span>` markup by hand, and cache generated CSS per theme and prefix. To embed in an existing page, put `html.CSS` in the head and keep `Standalone: true` for the `<pre><code>` wrapper.

## LSP semantic-token adapter

This fragment assumes `crayon`, `encoding/json`, and `semantic` are imported:

```go title="fragment: semantic tokens"
func semanticTokensResult(lang *crayon.Language, src string) (json.RawMessage, error) {
	data, err := semantic.EncodeLSP(lang, src, semantic.DefaultLegend())
	if err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{"data": data})
}
```

Advertise the same legend in the server capabilities and in the encoder; `EncodeLSP` errors if a mapped class needs a token type that the legend does not contain. For range requests, advance a `crayon.Scanner` with `SkipLine` on earlier lines, then pass each visible line's spans to `Encoder.AddLine` with strictly increasing 0-based line numbers.

## Code review diff

This fragment assumes `diffRow` from the [diffing chapter](/docs/tutorial/diffing/diff), plus `bytes`, `fmt`, `io`, `crayon/diff`, and `format/ansi`:

```go title="fragment: diff rows"
func renderReviewRows(b *diff.Builder, rows []diffRow, f *ansi.Formatter, w io.Writer) error {
	idx := b.Build() // b fed with Context/Old/New as in the diffing chapter
	for _, row := range rows {
		toks := idx.New(row.newLine)
		if row.sign == '-' {
			toks = idx.Old(row.oldLine)
		}
		var buf bytes.Buffer
		if err := f.FormatTokens(&buf, row.text, toks); err != nil {
			return err
		}
		if _, err := fmt.Fprintf(w, "%c %s\n", row.sign, buf.String()); err != nil {
			return err
		}
	}
	return nil
}
```

For the rows in the diffing chapter, the output is `  package demo`, `- /* legacy comment`, `+ x := 1`, and `  return x`. Use `DiffLineTokens` for inline emphasis and `Reset*` or `Cursors()` across unknown hunk gaps.

## Markdown fences

This fragment assumes `crayon`, `theme`, and `ansi` are imported and returns ANSI strings rather than HTML:

```go title="fragment: markdown fences"
func renderMarkdownFence(fenceText, tag, bodyText string) (string, string) {
	f := ansi.New(ansi.Options{Theme: theme.GitHubDark})
	fenceANSI := f.FormatString(crayon.Lookup("markdown"), fenceText)
	bodyANSI := f.FormatString(crayon.Lookup(tag), bodyText)
	return fenceANSI, bodyANSI
}
```

Pass the full fenced block as `fenceText`. `Lookup("markdown")` reads the delimiter and tag, pushes the embedded scanner, highlights the body, and stops at the closing fence. Unknown or missing tags produce plain bodies, and `Lookup(tag)` returning nil formats plain. Use `bodyText` only for separate chrome.
