# crayon

**crayon** is a zero-dependency, line-incremental syntax tokenizer in pure Go for 150 languages. It targets CLI printers, pagers, TUI editors, static site generators, web renderers, and two-sided diff viewers.

**Architecture, data structures, algorithms, mechanisms, and references:** see [`ARCHITECTURE.md`](ARCHITECTURE.md).

- **Zero dependencies:** standard library only, no cgo, no `unsafe`, no generated parser runtime.
- **Line-incremental:** carries compact state across block comments, multiline/raw strings, heredocs, JSX, interpolations, and nested embedded languages.
- **Zero-alloc hot path:** reuse a `[]Span` buffer with `Scanner.ScanLine`; normal scanned lines allocate nothing.
- **Compact storage:** 32-bit packed tokens in geometric slabs with a two-level sparse line directory.
- **Static tables:** language definitions, detection tables, keyword hash tables, and formatter tables are static data with zero retained-heap startup cost.
- **Optional modules:** diff indexing and analysis, themes, ANSI/HTML formatters, brackets, folding/outline, metadata inspection, annotation overlays, and LSP semantic-token encoding.

## Packages

| Package | Purpose |
| --- | --- |
| `samouly.fun/crayon` | Core `Scanner`, `Tokenize`, `Index`, `IndexBuilder`, `Language`, detection, `Cursor`, `StateInfo`, `DetectCandidates`, 23 `Class` values |
| `samouly.fun/crayon/diff` | Two-sided diff token index (`Builder`, `Index`), cursors, word diff, line pairing, ranges/anchors, moved blocks, lazy window/hunk indexes |
| `samouly.fun/crayon/theme` | Immutable sRGB palettes and semantic styles; 15 built-in themes plus custom `Spec` |
| `samouly.fun/crayon/format/ansi` | ANSI SGR output: TrueColor, ANSI256, ANSI16, NoColor; line numbers and background fill |
| `samouly.fun/crayon/format/html` | Escaped HTML with inline styles or semantic CSS classes, standalone document/CSS helpers |
| `samouly.fun/crayon/brackets` | Lexer-aware `()[]{}` pairing, depth, rainbow levels, and unmatched/mismatched diagnostics |
| `samouly.fun/crayon/fold` | Heuristic fold regions plus outline, breadcrumbs, and sticky-scroll chains |
| `samouly.fun/crayon/meta` | Line-level `Inspector`: spans, layers (code/comment/string), embed language, state, token/layer lookup |
| `samouly.fun/crayon/annotate` | Overlay links, color swatches, diagnostics, and prose over byte ranges; ANSI/HTML layered renderers |
| `samouly.fun/crayon/semantic` | Crayon class to LSP semantic-token mapping, legend validation, UTF-16 delta encoding |
| `samouly.fun/crayon/internal/gen` | Development generator for the static prepared registry and pool capacities |

Install the module:

```sh
go get samouly.fun/crayon
```

## Quick Start

### Streaming scanner

```go
import "samouly.fun/crayon"

lang := crayon.Detect("main.go", "")
s := crayon.NewScanner(lang)
s.SetMaxLineBytes(2048) // longer lines advance state without emitting tokens

var spans []crayon.Span
for _, line := range lines {
	spans = s.ScanLine(spans[:0], line)
	_ = spans
}
```

### Whole-document index

```go
idx := crayon.IndexDocument(crayon.Lookup("go"), src)
for _, tok := range idx.Line(2) {
	start, end, class := tok.Unpack()
	_, _, _ = start, end, class
}
```

### Checkpoints

```go
cp := s.Cursor() // immutable checkpoint at the current line boundary
resumed := crayon.NewScanner(cp.Language())
resumed.SetCursor(cp)
spans = resumed.ScanLine(spans[:0], nextLine)
```

`Cursor.Equal` compares scanner state; `StateInfo` explains the active construct; `DetectCandidates` returns ranked language hypotheses with scores and reasons.

### Two-sided diff indexing

```go
import "samouly.fun/crayon/diff"

b := diff.NewBuilder(crayon.Lookup("go"))
b.Context("package demo", 1, 1)
b.Old("/* old opens block comment", 2)
b.New("x := 1", 2)
b.Context("return x", 3, 3)

idx := b.Build()
oldTokens := idx.Old(3)
newTokens := idx.New(3)
_, _ = oldTokens, newTokens
```

Diff helpers also cover `SkipOld`/`SkipNew`/`SkipContext`, `Reset`/`ResetOld`/`ResetNew`, `SeedMidFile`, `Bytes`, `WordDiff`, `PairLines`, `RangeDiff`, `LineAnchors`, `MovedBlocks`, `WindowIndex`, and `HunkIndex`.

### Rendering

```go
import (
	"os"

	"samouly.fun/crayon/format/ansi"
	"samouly.fun/crayon/format/html"
	"samouly.fun/crayon/theme"
)

lang := crayon.Detect("main.go", "")
af := ansi.New(ansi.Options{Theme: theme.CatppuccinMocha, Profile: ansi.TrueColor, LineNumbers: true})
_ = af.Format(os.Stdout, lang, src)

hf := html.New(html.Options{Theme: theme.GitHubDark, WithClasses: true, Standalone: true})
css := html.CSS(theme.GitHubDark, "")
snippet := hf.FormatString(lang, src)
_, _ = css, snippet
```

### Optional analysis helpers

```go
import (
	"samouly.fun/crayon/annotate"
	"samouly.fun/crayon/brackets"
	"samouly.fun/crayon/fold"
	"samouly.fun/crayon/meta"
	"samouly.fun/crayon/semantic"
	"samouly.fun/crayon/theme"
)

br := brackets.Analyze(lang, src)            // pairs, depth, rainbow, diagnostics
regions := fold.Analyze(lang, src)           // fold regions
outline := fold.Outline(lang, src)           // functions/classes/types/headings/imports
crumb := fold.Breadcrumbs(outline, 2)
info := meta.Inspect(lang, src)              // per-line spans, layers, state, embed language
htmlOut := annotate.New(annotate.Options{Theme: theme.GitHubDark}).RenderHTML(lang, src, overlays)
lspTokens, err := semantic.EncodeLSP(lang, src, semantic.DefaultLegend())
_, _, _, _, _, _, _ = br, regions, outline, crumb, info, htmlOut, lspTokens, err
```

## Language Discovery

```go
lang := crayon.Detect("Dockerfile.prod", "")               // filename, extension, or shebang
lang  = crayon.DetectContent("Widget.h", "@interface Foo") // leading-content disambiguation
lang  = crayon.Lookup("ts")                                // name, alias, extension, or filename
all   := crayon.Languages()                                // 150 built-in *Language values sorted by Name()
cands := crayon.DetectCandidates("Widget.h", "@interface Foo")
```

`*Language` is opaque and immutable; `Name()`, `Extensions()`, `Filenames()`, and `String()` are nil-safe.

## Token Model & Limits

- **`Class`:** `Plain`, `Keyword`, `Type`, `Function`, `String`, `Escape`, `Number`, `Constant`, `Boolean`, `Key`, `Tag`, `Comment`, `Doc`, `Operator`, `Punct`, `Directive`, `Attribute`, `Builtin`, `Heading`, `Macro`, `Label`, `Regex`, `Property`. `ClassCount` is 23.
- **`Span`:** `{ Start, End int32; Class Class }`, half-open byte offsets in the scanned line.
- **`Token`:** 32-bit packed value: bits 18-31 start offset (0-16,383), bits 5-17 biased length minus one (1-8,192 bytes), bits 0-4 class. `Unpack`, `Start`, `End`, `Class`, and `Span` decode it.
- **Span vs packed coverage:** `ScanLine` and `Tokenize` emit spans across the full line. `Index` stores packed tokens: spans longer than 8,192 bytes are split into multiple tokens and starts past 16,383 are omitted from packed storage.
- **`SetMaxLineBytes(n)`:** suppresses token emission for lines longer than `n` bytes while still advancing multiline state.
- **`Cursor`:** immutable checkpoint; zero value means start-of-file. `Equal` rejects cross-language or degraded cursors. `Degraded` reports saturation of fixed-depth state limits.

## Supported Languages (150 Tables)

Systems and compiled, application and scripting, functional, web/markup/templates, data/schema/config, hardware/shaders/contracts, and long-tail languages. Representative groups:

- **Systems & compiled:** C, C++, Objective-C, CUDA, Rust, Go, Zig, D, Nim, Crystal, Odin, Mojo, Gleam, Fortran, Pascal, Assembly, LLVM IR, WebAssembly Text
- **Application & scripting:** Python, JavaScript, TypeScript, TSX, Java, C#, Kotlin, Swift, Scala, Dart, Groovy, Ruby, PHP, Lua, Luau, GDScript, Perl, Raku, R, Julia, PowerShell, Nushell, Shell, Awk, Tcl, Vim script, Batch
- **Functional:** Haskell, Elm, OCaml, F#, Elixir, Erlang, Clojure, Common Lisp, PureScript
- **Web, markup & templates:** HTML, CSS/SCSS/Sass/Less, XML, Vue, Svelte, Astro, EEx/HEEx, ERB, EJS, Jinja2/Twig/Nunjucks, Handlebars/Mustache, Liquid, Markdown, reStructuredText, AsciiDoc, Typst, LaTeX, Mermaid
- **Data, schema & config:** SQL, JSON/JSONC/JSON5, YAML, TOML, INI, KDL, CUE, Rego, Jsonnet, Prisma, Thrift, GraphQL, Protocol Buffers, HCL/Terraform, Nix, Nginx, Dockerfile, Makefile, CMake, Diff/Patch
- **Hardware, shaders & contracts:** GLSL, WGSL, HLSL, Verilog, VHDL, Solidity, Visual Basic, and additional long-tail languages

Use `crayon.Languages()` for the complete authoritative list.

## Under the Hood and References

See [`ARCHITECTURE.md`](ARCHITECTURE.md) for the full map of **data structures, algorithms, mechanisms, limits, and references/papers**:

- packed `scanState` bitfield and saturation/degradation rules
- byte-dispatch and hand-written scanner fast paths vs generic parity
- static prepared profiles, keyword hash tables, sorted long-tail lookup, and the `internal/gen` generator
- geometric non-copying slabs and sparse line directory
- SWAR scanning and bit tricks
- detection tables and candidate scoring
- embed/heredoc/delimiter stacks and cursor checkpoints
- diff pairing, LCS word diff, anchors, moved blocks, window/hunk indexes
- brackets, folding, metadata layers, annotations, and semantic-token encoding
- references to lexing, hashing, SWAR/SIMD, incremental analysis, diff, compression, and LSP literature

## Testing

```sh
go test ./...
go test -race ./...
go test ./... -run '^$' -bench . -benchmem
```

Tests cover language-table invariants, zero-allocation paths, checkpoints/state saturation, embeddings, diff analysis, formatters, annotations, folding, metadata, and semantic tokens; fuzz targets cover line tokenization.

## License

Apache License 2.0. See `LICENSE`.
