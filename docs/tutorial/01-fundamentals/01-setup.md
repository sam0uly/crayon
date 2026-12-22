---
slug: tutorial-setup
title: "Install and first highlighter"
summary: "Create the codeprint module, learn how spans, classes, and line state fit together, and print the tokens in your first file."
---

## Goal

Install Crayon, create the `codeprint` module, and print the class and text of every span in a small Go file.

## What you'll change

Create the module directory, a sample file under `samples/`, and the first `main.go`. Crayon is a **lexical scanner**, not a parser: it does not build an AST and does not resolve symbols across files. It reads one line at a time, emits spans with compact state for open block comments, multiline and raw strings, heredoc queues, JSX, and embedded languages, and leaves uncovered text unchanged.

A `Span` contains a half-open byte range within one line and a semantic `Class`. There are 23 classes (`crayon.ClassCount`): 15 base roles such as `Keyword`, `String`, and `Comment`, plus eight extended roles such as `Directive` and `Heading`. `Class.Fallback()` maps extended roles onto base roles, so a smaller palette can still color them sensibly. The [class table](/docs/api/core/crayon#classes-and-fallbacks) lists every value.

A `Scanner` is a single-goroutine state machine for one `*crayon.Language`. Every call to `ScanLine` advances state even when it emits no spans, so a comment opened on one line still colors a later line and a heredoc suppresses shell keywords until its terminator. A `Cursor` is an immutable checkpoint at a line boundary; the streaming chapter restores it with `SetCursor`. A nil language means plain text: `NewScanner(nil)` returns nil, methods on a nil scanner are safe, and `ScanLine` returns its destination slice unchanged.

## Code

Save the sample as `samples/hello.go`. The subdirectory keeps its `package main` separate from the module's own `main.go`.

```go title="samples/hello.go"
package main

import "fmt"

func main() {
	fmt.Println("hello, crayon")
}
```

Save the first version of `main.go` at the module root. Later chapters add named files beside it and update `main.go`; the finished version appears in [Completing codeprint](/docs/tutorial/rendering/codeprint).

```go title="main.go"
package main

import (
	"fmt"
	"os"
	"strings"

	"samouly.fun/crayon"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: codeprint <file>")
		os.Exit(2)
	}
	raw, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "codeprint:", err)
		os.Exit(1)
	}
	src := strings.TrimSuffix(string(raw), "\n")
	lang := crayon.DetectContent(os.Args[1], src)
	fmt.Println("language:", lang.Name())
	sc := crayon.NewScanner(lang)
	var spans []crayon.Span
	for i, line := range strings.Split(src, "\n") {
		line = strings.TrimSuffix(line, "\r")
		spans = sc.ScanLine(spans[:0], line)
		for _, sp := range spans {
			fmt.Printf("L%d %-8s %q\n", i+1, sp.Class, line[sp.Start:sp.End])
		}
	}
}
```

## Run it

Create the module, add the dependency, and run the first checkpoint. If you are building against a local Crayon checkout, add `replace samouly.fun/crayon => /path/to/crayon` to `go.mod`.

```sh title="terminal"
mkdir codeprint && cd codeprint
mkdir samples
go mod init example.com/codeprint
go get samouly.fun/crayon@latest
go run . samples/hello.go
```

The output is the complete span list. Plain gaps such as spaces and the `fmt` identifier emit no span:

```text title="output"
language: go
L1 Keyword  "package"
L3 Keyword  "import"
L3 String   ""fmt""
L5 Keyword  "func"
L5 Function "main"
L5 Punct    "("
L5 Punct    ")"
L5 Punct    "{"
L6 Punct    "."
L6 Function "Println"
L6 Punct    "("
L6 String   ""hello, crayon""
L6 Punct    ")"
L7 Punct    "}"
```

`ScanLine` appends to any spans already in `dst`. Passing `spans[:0]` reuses the buffer capacity, which is the pattern used for the zero-allocation loop on the next pages. The returned slice shares its backing array with the next call, so copy it if you need to keep it.

## When Crayon fits

Crayon is designed for line-oriented display: command-line highlighters, pagers, terminal editors, diff viewers, documentation tools, and log viewers. Its strengths are predictable per-line cost, compact state, resumable checkpoints, and one token model shared by ANSI, HTML, indexing, diffing, folding, and annotations. Use a parser such as tree-sitter when you need an AST or structural selection, and an LSP server when you need language-server features. The `codecat` editor later in this tutorial shows how the three layers fit together, with LSP limited to diagnostics and semantic tokens.

## Takeaways / Next

Spans are ordered, non-overlapping byte ranges, state lives in one `Scanner`, and a nil language means plain text. Next, add `scan.go` to stream a line range while advancing past hidden lines without emitting their spans.

[Streaming lines and checkpoints →](/docs/tutorial/fundamentals/streaming)
