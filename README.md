# crayon

**crayon** is a zero-dependency, line-incremental syntax highlighter in pure Go. It turns one source line at a time into ordered semantic spans and carries compact state across comments, strings, heredocs, JSX, and embedded languages. It ships 150 registered language tables with 149 distinct names; `php` appears twice so standalone PHP and HTML-embedded PHP pages keep separate lexical rules.

**Architecture, data structures, algorithms, mechanisms, and references:** see [`ARCHITECTURE.md`](ARCHITECTURE.md).

- **Zero dependencies:** standard library only, no cgo, no `unsafe`, no generated parser runtime.
- **Line-incremental:** carries compact state across block comments, multiline/raw strings, heredocs, JSX, interpolations, and nested embedded languages.
- **Zero-alloc hot path:** reuse a `[]Span` buffer with `Scanner.ScanLine`; normal scanned lines allocate nothing.
- **Compact storage:** 32-bit packed tokens in geometric slabs with a two-level sparse line directory.
- **Static tables:** language definitions, detection tables, keyword hash tables, and formatter tables are static data with zero retained-heap startup cost.
- **Optional modules:** diff indexing and analysis, themes, ANSI/HTML formatters, brackets, folding/outline, metadata inspection, annotation overlays, and LSP semantic-token encoding.

Crayon targets CLIs, pagers, TUI editors, diff viewers, static-site pipelines, and server-side renderers. It is a lexical scanner rather than a parser, so it stays predictable on incomplete and streamed input while leaving grammar-level features to other tools.

**Start here:** [Tutorial](docs/tutorial/index.md) · [API Reference](docs/api/index.md) · [Architecture & Design](docs/api/02-architecture.md) · [Documentation index](docs/index.md)

## What it is—and isn't

Use Crayon when you need streaming colors, ANSI or escaped HTML output, random-access token indexes, two-sided diff highlighting, or lexical editor helpers such as brackets, folds, outlines, metadata, annotations, and LSP semantic tokens. Its model is one line in, ordered spans out, with compact state carried to the next line.

Crayon does not build ASTs, resolve scopes, type-check code, run language servers, or implement completion. Pair it with tree-sitter for structural syntax, an LSP server for editor features, or a compiler for semantic analysis. Crayon is strongest when footprint, speed, and deterministic per-line cost matter more than complete grammar coverage.

## Install

Requires Go 1.27.3 or newer. Crayon uses only the standard library: no cgo, `unsafe`, assembly, or third-party modules.

```sh title="terminal"
mkdir codeprint && cd codeprint
go mod init example.com/codeprint
go get samouly.fun/crayon@latest
mkdir sample
```

Save the program below as `main.go` and the sample source as `sample/hello.go`, then run `go run . sample/hello.go`:

```go title="main.go"
package main

import (
    "fmt"
    "log"
    "os"
    "strings"

    "samouly.fun/crayon"
)

func main() {
    if len(os.Args) < 2 {
        log.Fatal("usage: codeprint <file>")
    }
    raw, err := os.ReadFile(os.Args[1])
    if err != nil {
        log.Fatal(err)
    }
    src := strings.TrimSuffix(string(raw), "\n")
    lang := crayon.DetectContent(os.Args[1], src)
    fmt.Println("language:", lang.Name())

    scanner := crayon.NewScanner(lang)
    var spans []crayon.Span
    for i, line := range strings.Split(src, "\n") {
        line = strings.TrimSuffix(line, "\r")
        spans = scanner.ScanLine(spans[:0], line)
        for _, sp := range spans {
            fmt.Printf("L%d %-8s %q\n", i+1, sp.Class, line[sp.Start:sp.End])
        }
    }
}
```

```go title="sample/hello.go"
package main

import "fmt"

func main() {
    fmt.Println("hello, crayon")
}
```

```text title="output"
language: go
L1 Keyword  "package"
...
```

`ScanLine` emits ordered, non-overlapping half-open byte spans only for classified text; plain gaps such as spaces and `fmt` are copied through unchanged. Reuse `spans[:0]` to stay on the zero-allocation fast path for ordinary lines.

## Packages

The core module is [`samouly.fun/crayon`](docs/api/01-core/01-crayon.md): language detection, `Language`, `Scanner`, `Cursor`, `Span` and `Token`, `Tokenize`, `Index` and `IndexBuilder`, and `StateInfo`. The companion [`samouly.fun/crayon/diff`](docs/api/01-core/02-diff.md) package indexes old and new sides together and adds word diffs, line pairing, ranges, anchors, moved blocks, and lazy window or hunk indexes.

Rendering is split across [`theme`](docs/api/02-rendering/01-theme.md) with 15 built-in palettes and custom specs, [`format/ansi`](docs/api/02-rendering/02-ansi.md) with TrueColor, ANSI256, ANSI16, or NoColor output, and [`format/html`](docs/api/02-rendering/03-html.md) with inline styles or class-based CSS.

Editor helpers live in [`brackets`](docs/api/03-editor/01-brackets.md), [`fold`](docs/api/03-editor/02-fold.md), and [`meta`](docs/api/03-editor/03-meta.md). Annotation overlays and LSP semantic-token encoding live in [`annotate`](docs/api/04-tools/01-annotate.md) and [`semantic`](docs/api/04-tools/02-semantic.md).

## Compatibility & security

Crayon requires Go 1.27.3 or newer and is distributed under the Apache License 2.0. It depends only on the standard library, with no cgo, `unsafe`, assembly, or third-party modules. Language and detection tables are static data prepared once at startup.

Immutable values such as `*Language`, `Cursor`, `*Index`, `diff.Index`, `WindowIndex`, `HunkIndex`, `*theme.Theme`, ANSI and HTML formatters, and `annotate.Renderer` are safe to share across goroutines. Mutable values such as `Scanner`, `IndexBuilder`, `diff.Builder`, `meta.Inspector`, and `semantic.Encoder` belong to one goroutine.

Pointer methods are nil-safe, stateful types use their `New...` constructors, and a zero `Cursor` means start-of-file. Scanner state is bounded and saturates to degraded mode rather than growing without limit.

Packed indexes keep tokens only within the first 16,383 bytes of a line, split spans over 8,192 bytes, and cap a line at 65,535 tokens; analysis results scale with input. See [API conventions](docs/api/index.md#conventions) and [Internals](docs/api/05-internals/01-internals.md).

Crayon never evaluates source code or runs language tooling. HTML formatters and `annotate` escape source text, attributes, and titles.

`annotate` rejects `javascript:`, `vbscript:`, and `data:` HTML link targets and strips ASCII control bytes from OSC 8 URLs. Only `annotate` emits OSC 8 hyperlinks; validate untrusted links for your UI context.

## Documentation

The [Tutorial](docs/tutorial/index.md) builds a small highlighting CLI step by step. The [API Reference](docs/api/index.md) covers every exported package, default, and limit, while [Architecture & Design](docs/api/02-architecture.md) and [Internals](docs/api/05-internals/01-internals.md) explain the design model and implementation contracts. The [Language Registry](docs/api/01-core/03-languages.md) lists all 150 language tables, and the [Documentation index](docs/index.md) provides task-based entry points.
