---
slug: tutorial-indexing
title: "Indexing tokens"
summary: "Add stats.go to build an immutable packed token index with IndexDocument or IndexBuilder and print counts by semantic class."
---

## Goal

Add random access to `codeprint`: build an immutable token index for a file and print how many tokens each class contains.

## What you'll change

Add `stats.go` and wire a `--stats` flag into `main.go`. Crayon offers three ways to get tokens, depending on what you need. `crayon.Tokenize(lang, src)` returns one `[]crayon.Span` per line with full byte offsets and no packed ceiling. `crayon.IndexDocument(lang, src)` builds a packed `*crayon.Index` in one call. For streaming input, `crayon.NewIndexBuilder(lang)` and `NewIndexBuilderCap(lang, lines)` accept lines through `Add(src, line)` and `Skip(src)`, support cursors, `SetMaxLineBytes`, and `SeedMidFile`, and produce an immutable index with `Build()`.

An `Index` stores packed 32-bit tokens for 1-based lines. It is immutable after `Build`, safe for concurrent reads, and nil-safe. `Index.Line(n)` returns a slice that aliases slab storage, so treat it as read-only. Builders are single-goroutine and must not be used after `Build`. `Index.Bytes()` reports approximate resident heap.

Packed tokens are compact, but they have limits worth knowing before storing large documents. Start offsets cover bytes `0..16,383`, lengths cover `1..8,192`, and a line can store at most 65,535 tokens. Index emission splits longer spans, clips ends at 16,383, and drops bytes at or past 16,383. `ScanLine` and `Tokenize` are not subject to the packed offset ceiling. `Span.Pack()` rejects an empty or inverted span, a start outside `0..16,383`, or a length over 8,192. The [packed-token API](/docs/api/core/crayon#spans-and-packed-tokens) contains the bit layout.

## Code

Add `stats.go`. The diff below updates `main.go` from the streaming chapter; the `strings` import is already present.

```go title="stats.go"
package main

import (
	"fmt"
	"io"
	"strings"

	"samouly.fun/crayon"
)

func buildIndex(lang *crayon.Language, src string) *crayon.Index {
	lines := strings.Split(strings.TrimSuffix(src, "\n"), "\n")
	b := crayon.NewIndexBuilderCap(lang, len(lines))
	for i, line := range lines {
		b.Add(strings.TrimSuffix(line, "\r"), i+1)
	}
	return b.Build()
}

func printTokenStats(w io.Writer, idx *crayon.Index, totalLines int) {
	if idx == nil {
		fmt.Fprintln(w, "no language detected")
		return
	}
	var counts [crayon.ClassCount]int
	for n := 1; n <= totalLines; n++ {
		for _, tok := range idx.Line(n) {
			_, _, cls := tok.Unpack()
			if cls < crayon.ClassCount {
				counts[cls]++
			}
		}
	}
	fmt.Fprintf(w, "language=%s bytes=%d\n", idx.Language().Name(), idx.Bytes())
	for c := crayon.Class(0); c < crayon.ClassCount; c++ {
		if counts[c] > 0 {
			fmt.Fprintf(w, "  %-10s %5d  (fallback: %s)\n", c, counts[c], c.Fallback())
		}
	}
}
```

```diff title="main.go (diff)"
@@ -13,9 +13,10 @@
 func main() {
 	start := flag.Int("start", 1, "first line")
 	end := flag.Int("end", 0, "last line (0 = EOF)")
+	stats := flag.Bool("stats", false, "print token counts")
 	flag.Parse()
 	if flag.NArg() != 1 {
-		fmt.Fprintln(os.Stderr, "usage: codeprint [--start N] [--end N] <file>")
+		fmt.Fprintln(os.Stderr, "usage: codeprint [flags] <file>")
 		os.Exit(2)
 	}
 	raw, err := os.ReadFile(flag.Arg(0))
@@ -25,6 +26,14 @@
 	}
 	src := string(raw)
 	lang := crayon.DetectContent(flag.Arg(0), src)
+	if *stats {
+		lines := 0
+		if src != "" {
+			lines = strings.Count(strings.TrimSuffix(src, "\n"), "\n") + 1
+		}
+		printTokenStats(os.Stdout, buildIndex(lang, src), lines)
+		return
+	}
 	f := ansi.New(ansi.Options{Profile: ansi.NoColor})
 	if _, err := streamRange(os.Stdout, strings.NewReader(src), lang, f, *start, *end, 0); err != nil {
 		fmt.Fprintln(os.Stderr, "codeprint:", err)
```

## Run it

```sh title="terminal"
go run . --stats samples/hello.go
```

```text title="output"
language=go bytes=4512
  Keyword        3  (fallback: Keyword)
  Function       2  (fallback: Function)
  String         2  (fallback: String)
  Punct          7  (fallback: Punct)
```

The reported byte count is an approximation of resident heap, not the file size. Use `IndexDocument` for a small in-memory file, `IndexBuilder` when reading from disk or skipping regions, and `Tokenize` when you need full-line byte spans and no random access. For a very long minified line, stream it with `ScanLine` and `FormatLine`, cap emission with `SetMaxLineBytes`, or use `Tokenize`; do not rely on packed storage beyond 16,383 bytes.

## Takeaways / Next

`Index` gives cheap random access and safe concurrent reads, while packed tokens have hard offset and length limits. `IndexBuilder` fits streaming input. Next, add language lookup and detection commands in `lang.go`.

[Languages and detection →](/docs/tutorial/fundamentals/languages)
