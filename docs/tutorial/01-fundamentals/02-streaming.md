---
slug: tutorial-streaming
title: "Streaming lines and checkpoints"
summary: "Add scan.go to print a line range, advance past hidden lines without emitting spans, reuse a span buffer, and save a cursor checkpoint."
---

## Goal

Show a range such as lines 400–440 of a large file without building an index or allocating spans for earlier lines, and capture a checkpoint at the first visible line.

## What you'll change

Add `scan.go` and replace `main.go` so `codeprint` accepts `--start` and `--end`. The new `streamRange` helper walks lines with `SkipLine` until the requested range begins, saves `scanner.Cursor()` at the first visible line, reuses `spans[:0]`, and renders each visible line with `FormatLine`.

The scanner methods used here are the same ones you will use in every viewport. `ScanLine(dst, line)` emits spans for a line and advances state. `SkipLine(line)` advances the same state without producing spans. `SetMaxLineBytes(n)` suppresses span output for lines longer than `n` while still updating state, and `Cursor()`/`SetCursor(c)` save and restore checkpoints at line boundaries. `SeedMidFile(firstLine, startLine)` is a limited convenience for starting partway through a file: it marks leading frontmatter fences as seen and can enter HTML-embedded PHP mode from an unclosed page tag. It cannot reconstruct open comments, strings, heredocs, JSX, or embedded languages, so use `SkipLine` or a saved cursor when exact state matters. `Reset()` returns a scanner to the start of a new same-language document. A scanner belongs to one goroutine, and methods on a nil scanner are safe.

`FormatLine` writes one tokenized line without a gutter or newline wrapper, so `streamRange` adds its own `%4d │` prefix. `NoColor` keeps the output deterministic; themes arrive in the rendering section.

## Code

Add `scan.go` and replace `main.go` with the version below. Both files are complete.

```go title="scan.go"
package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"

	"samouly.fun/crayon"
	"samouly.fun/crayon/format/ansi"
)

// streamRange renders lines startLine..endLine and returns a checkpoint at startLine.
func streamRange(w io.Writer, r io.Reader, lang *crayon.Language, f *ansi.Formatter, startLine, endLine, maxLineBytes int) (crayon.Cursor, error) {
	if startLine < 1 {
		startLine = 1
	}
	if endLine > 0 && endLine < startLine {
		return crayon.Cursor{}, nil
	}
	sc := crayon.NewScanner(lang)
	sc.SetMaxLineBytes(maxLineBytes)
	spans := make([]crayon.Span, 0, 64)
	var buf bytes.Buffer
	var cp crayon.Cursor
	br := bufio.NewScanner(r)
	for n := 1; br.Scan(); n++ {
		line := br.Text()
		if n < startLine {
			sc.SkipLine(line)
			continue
		}
		if n == startLine {
			cp = sc.Cursor()
		}
		spans = sc.ScanLine(spans[:0], line)
		buf.Reset()
		if err := f.FormatLine(&buf, line, spans); err != nil {
			return cp, err
		}
		fmt.Fprintf(w, "%4d │ %s\n", n, buf.String())
		if endLine > 0 && n >= endLine {
			break
		}
	}
	return cp, br.Err()
}
```

```go title="main.go"
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"samouly.fun/crayon"
	"samouly.fun/crayon/format/ansi"
)

func main() {
	start := flag.Int("start", 1, "first line")
	end := flag.Int("end", 0, "last line (0 = EOF)")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: codeprint [--start N] [--end N] <file>")
		os.Exit(2)
	}
	raw, err := os.ReadFile(flag.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, "codeprint:", err)
		os.Exit(1)
	}
	src := string(raw)
	lang := crayon.DetectContent(flag.Arg(0), src)
	f := ansi.New(ansi.Options{Profile: ansi.NoColor})
	if _, err := streamRange(os.Stdout, strings.NewReader(src), lang, f, *start, *end, 0); err != nil {
		fmt.Fprintln(os.Stderr, "codeprint:", err)
		os.Exit(1)
	}
}
```

`bufio.Scanner` has a 64 KiB token limit by default. Raise its buffer or use a reader that handles longer lines when your input may contain minified files. `SetMaxLineBytes` caps span emission, not the input size.

## Run it

```sh title="terminal"
go run . --start 3 --end 6 samples/hello.go
```

```text title="output"
   3 │ import "fmt"
   4 │ 
   5 │ func main() {
   6 │ 	fmt.Println("hello, crayon")
```

Reusing `spans[:0]` avoids per-line allocations on ordinary lines; lazy heredoc queues and raw delimiters may allocate on first use. Because `SkipLine` advances the same state machine as `ScanLine`, a comment or string opened before the visible range keeps coloring later lines. A checkpoint is a plain value: save `scanner.Cursor()`, restore it into a fresh `NewScanner(lang)` with `SetCursor(cp)`, and treat the zero cursor as the start of the file.

## Takeaways / Next

Use `SkipLine` and `Cursor` for viewports, `SetMaxLineBytes` for minified files, and never share a scanner between goroutines. Next, add `stats.go` to build a packed random-access `Index` and print token counts.

[Indexing tokens →](/docs/tutorial/fundamentals/indexing)
