# Crayon architecture, algorithms, and references

This document maps the data structures, algorithms, and mechanisms in `samouly.fun/crayon`, plus the papers, books, and specifications that informed them. Crayon is a hand-written lexical engine, not a parser generator or AST library.

## Design goals and non-goals

- **Line-incremental:** scan one line at a time while carrying a compact state across lines.
- **Zero allocation on the hot path:** reuse destination slices; avoid heap work while scanning ordinary lines.
- **Static tables:** language data, detection data, prepared keyword tables, and formatter state are static or built once into fixed pools with zero retained-heap startup cost.
- **Deterministic resume:** `Cursor` snapshots let callers skip file regions, seed mid-file, and detect convergence between old and new scans.
- **Bounded behavior:** fixed-depth embed/heredoc/JSX stacks; saturating state fields; line-byte caps; bounded caches and analysis passes.
- **Non-goals:** crayon does not parse ASTs, resolve scopes, perform type checking, run LSP, or guarantee semantic equivalence with tree-sitter queries. Optional packages such as `fold`, `brackets`, and `semantic` are lexical helpers over crayon spans.

> But yeah, if I find a good approach that can get close to tree-sitter without compromising crayon's line-incremental, zero-allocation, static-table design (and performance/small binary size), I will be super happy, and you too :D

## Package map

| Package                | Role                                                                                                                  |
| ---------------------- | --------------------------------------------------------------------------------------------------------------------- |
| `crayon`               | Scanner, packed state, tokens/spans, detection, cursor checkpoints, index, `StateInfo`, `DetectCandidates`            |
| `crayon/internal/slab` | Geometric non-copying token slabs and two-level sparse line directory                                                 |
| `crayon/internal/gen`  | Development generator for `prepared_gen.go` registry and static pool capacities                                       |
| `crayon/diff`          | Two-sided token index, cursor convergence, word diff, line pairing, ranges/anchors, moved blocks, window/hunk indexes |
| `crayon/theme`         | Static sRGB palettes and semantic styles                                                                              |
| `crayon/format/ansi`   | TrueColor/ANSI256/ANSI16/NoColor SGR rendering                                                                        |
| `crayon/format/html`   | Escaped HTML and CSS class rendering                                                                                  |
| `crayon/brackets`      | Lexer-aware bracket pairing, depth, rainbow, diagnostics                                                              |
| `crayon/fold`          | Fold regions, outline, breadcrumbs, sticky chains                                                                     |
| `crayon/meta`          | Per-line spans, layers, state, embed language, position lookup                                                        |
| `crayon/annotate`      | Byte-range overlays and layered ANSI/HTML rendering                                                                   |
| `crayon/semantic`      | LSP semantic-token legend, mapping, and UTF-16 delta encoder                                                          |

## Data structures

### `Span` and packed `Token`

- `Span{Start, End int32; Class Class}` is a half-open byte range within a line. Span APIs (`ScanLine`, `Tokenize`, `annotate`, `brackets`, `fold`, `meta`) emit full-line coverage, including spans beyond 16 KB.
- `Token` is a 32-bit packed word used by `Index` and `diff.Index`:
  - bits 18-31: start byte offset (14 bits, `0..16,383`)
  - bits 5-17: biased length minus one (13 bits, `1..8,192` bytes)
  - bits 0-4: `Class` tag (5 bits)
- `Index` splits spans longer than 8,192 bytes into multiple packed tokens and omits starts beyond the packed limit. `Class` has 23 public values; the packed 5-bit slot leaves room for future classes and internal sentinel `ctxSentinel = 31`.

### `scanState` bitfield

Cross-line state is one `scanState` (`uint64`) bitfield. Fields cover open block comments and nesting depth, string/raw/triple/interpolation mode, quote rule, C++ raw delimiter index, heredoc flag, preprocessor continuation, JSX mode/depth/brace stack and two saved JSX-in-expression frames, YAML block-scalar indentation, and expression-start hints. Mutually exclusive modes intentionally alias bit ranges; comments in `state.go` document the aliases.

Fields saturate at fixed bounds instead of growing without limit (for example JSX depth and brace depth cap at 15, block-comment nesting caps at 7, raw run caps at 15, interpolation/heredoc/embed stacks cap at fixed slots). Saturation sets the scanner `degraded` flag, reported by `Cursor.Degraded`; degraded cursors do not compare equal for convergence, and the scanner conservatively continues in a degraded state rather than allocating.

### `Cursor` and `StateInfo`

`Cursor` is an immutable value snapshot of scanner state plus open embed/heredoc structures at a line boundary. `SetCursor` restores it; `EqualState` compares two scanners; `SeedMidFile` is a best-effort heuristic when a caller jumps into a file without earlier checkpoints. `StateInfo` is a readable projection of the packed state and open delimiters for diagnostics, inspectors, and tests.

### `Language` and `prepared` profiles

`Language` values are immutable static tables: canonical name, aliases, extensions/filenames, keyword sections, flags, string/embed/heredoc rules, and fast-scan kind. `*Language` exposes only metadata; language rules stay internal.

At package initialization, each language receives a static `prepared` profile pointing into package-wide fixed pools:

- `dispatch [256]uint8`: byte-dispatch action (space, identifier, digit, punctuation, operator, quote, slash, hash, other, special)
- `charClass` / identifier-continuation tables: byte classification for fast scanners
- keyword lookup:
  - **Hot languages:** `fastTab` open-addressed table for words up to 7 bytes packed into a `uint64` key (class and declaration bit included), using Fibonacci/multiply-shift mixing and linear probing with a second mix.
  - **General/case-insensitive languages:** `wordTab` power-of-two open-addressed `uint32` slots storing offset, length, class, and declaration flag; hash mixes first/middle/last byte and length.
  - **Long-tail languages:** `wordSorted` sorted entries referencing base word strings, binary-searched with case-fold comparison; base-language inheritance is resolved offline so runtime does not merge lists.
- profile flags (`pf...`) and contextual keyword rules (`ctxRule`/`ctxPos`) hoisted out of hot loops.

`crayon/internal/gen` parses the language tables with `go/parser` (without importing crayon), evaluates integer constants (`iota`, masks, shifts), and emits `crayon/prepared_gen.go`: `preparedLangList` (150 public tables plus internal template-expression tables, 158 entries), `preparedLangCount`, and pool capacities (`staticFastSlots`, `staticTabSlots`, `staticSortedEntries`). The generator does not duplicate rule data; it is the derived registry and sizing layer. `state.go` fills the fixed pools from those tables in `init`.

### Slab storage and sparse line directory

`internal/slab` stores packed tokens without copying on growth:

- `Store[T ~uint32]` keeps geometric slabs starting at 512 words (2 KiB) and doubling up to 65,536 words (256 KiB). Older slabs are never reallocated, so previously returned token slices remain valid while appending.
- `Commit` packs a line entry into `uint64`: `slabIdx<<32 | off<<16 | cnt`, where `cnt` is token count and `off` is the word offset in the slab.
- `Side` is a two-level sparse directory keyed by 1-based line number (max `1<<28`); each leaf holds 256 line entries and is allocated lazily on first write. `Lookup` walks the sparse directory and returns the slab slice directly.

`IndexBuilder` streams lines into the slab store and can skip out-of-range line numbers while still advancing scanner state.

### Detection tables

Detection uses static sorted blobs for extensions, exact filenames, and Markdown fence tags, plus compact indexes. `detectIdx` packs a 11-bit offset, 5-bit length, and 8-bit language index. Lookup binary-searches the relevant sorted blob; `DetectCandidates` runs exact-filename, extension, content/modeline/shebang, and fence heuristics and returns ranked `DetectionCandidate{Language, Score, Reason}` values.

### Diff data structures

- `diff.Builder` owns old/new `Scanner`s, tracks line counts and cursors, and produces an immutable two-sided `diff.Index`; unchanged context can share token storage until old/new scanner state diverges.
- `diff.Index` exposes `Old(line)` / `New(line)` packed tokens; `Bytes` reports memory; reset/skip/cursor methods support paged and embedded diffs.
- `WordDiff` works on tokenized words/runs and returns `Change{OldStart, OldEnd, NewStart, NewEnd}`; `PairLines` returns `Pair{Old, New}`; `RangeDiff` produces `LineRange`/`RangeChange`; `LineAnchors` computes stable `AnchorID`s from line text plus nearby context; `MovedBlocks` detects similar moved regions.
- `WindowIndex` / `HunkIndex` lazily index bounded 512-line windows behind an LRU cache with cursor checkpoints, mutex protection, and explicit `Close`.

### Optional analysis structures

- `brackets`: `Pos{Line, Col, Offset}` (0-based), `Pair{Kind, Open, Close, Depth, Rainbow}`, `Diagnostic`, and `Result{Pairs, Depth, MaxDepth, Diagnostics}`. `Kind` is Parent/Square/Curly; rainbow is `(depth-1)%6`.
- `fold`: `Region{StartLine, EndLine, Kind}` (`RegionBlock`, `RegionComment`, `RegionFence`, `RegionSection`) with 0-based inclusive lines; `Item{Name, Kind, Line, Col, Depth, Parent}` for `ItemFunction`, `ItemClass`, `ItemType`, `ItemHeading`, `ItemImport`. `Outline` returns items; `Breadcrumbs`/`Sticky` derive ancestor chains.
- `meta`: `Inspector` wraps the scanner; `LineInfo{Line, Spans, State, Layers, EmbedLanguage}`; `Layer{Kind, Start, End, Embed, Language}` for `CodeLayer`, `CommentLayer`, `StringLayer`; `TokenAt`/`LayerAt` query positions.
- `annotate`: `Overlay{Start, End, Kind, URL, Color, Severity, Message, Text}` over half-open source byte ranges; `Kind` is Link/Swatch/Diagnostic/Prose; `Layer` ordering is Swatch, Prose, Diagnostic, Link; `Annotation` is a resolved 1-based line/col entry. Renderers clip overlays, preserve syntax spans, order layers, emit OSC 8 links in ANSI, and escape HTML while neutralizing unsafe URL schemes.
- `semantic`: LSP `TokenType`/`TokenModifier` constants, `Legend{TokenTypes, TokenModifiers}`, `DefaultLegend`, `MapClass`, `Encoder`, and `EncodeLSP` producing delta-encoded 5-tuples `(deltaLine, deltaStart, length, tokenType, tokenModifiers)` with UTF-16 columns.

## Algorithms and mechanisms

### Hand-written line scanner

Crayon does not run a regex engine or generated DFA. `Scanner.ScanLine` dispatches on language-specific fast-scan kinds (`code`, JS, CSS, JSON, YAML, TOML, shell, Markdown, markup) when state and flags permit, otherwise uses the generic scanner. The fast loop reads the 256-entry dispatch table, handles spaces/identifiers/numbers/punctuation/operators/quotes/comments in specialized loops, and writes spans directly into the destination capacity (`appendSpanAt`/`appendSpanGrow`). Rare syntax (embeds, multiline delimiters, heredocs, malformed tokens) falls into cold helpers. There are no function-pointer or interface calls in the token hot loop.

Fast paths and generic scanning are checked against each other with differential tests and corpus/oracle tests. `ScanLine` preserves `dst[:len]` and appends; reusing `dst[:0]` gives zero allocations on ordinary lines. `SkipLine` advances state without emitting; `SetMaxLineBytes` caps emission while state still tracks constructs.

### State machine, embeds, heredocs, JSX

String rules use preset rule tables (quotes, escapes, raw/triple flags, interpolation kind) rather than one scanner per language. Embedded languages use a fixed-depth embed frame stack storing hidden host state and a delimiter stack; closing tags/parentheses pop to the right frame. Heredocs use an eight-slot queue with quoting/indentation/expansion flags. JSX uses packed modes and depth/brace fields plus saved frames so nested expressions and comments/template literals restore correctly. When a fixed stack saturates, state degrades deterministically.

### Keywords and identifier classification

Word lookup first tries the prepared profile table (packed Fibonacci-hashed fast table, general open-addressed table, or sorted binary-search table). Contextual keywords use a `ctxRule` bitmask of position predicates (line start, after delimiter/dot/`=`, before `(`, and so on). Misses pass through a precedence-ordered classifier: table hit, contextual rule, structural key/separator rules, call/declaration shape, casing/type heuristics, language hook, then Plain. Delimiter and separator context is maintained during the line scan instead of backward searches per identifier.

### SWAR word-at-a-time scanning

Default builds are pure Go with no assembly or `unsafe`. `strops.go` loads 8 bytes with `encoding/binary.LittleEndian.Uint64` from bounds-checked slices and uses the classic zero-byte test `(x - 0x0101010101010101) &^ x & 0x8080808080808080` with `bits.TrailingZeros64` to find hit positions. This accelerates space runs, Markdown plain text, and string/comment stop-byte sets (quote, backslash, `%`, braces) while falling back to scalar iteration at tails and for short runs.

### Cursor convergence for diffs

The diff builder keeps independent old/new scanners and snapshots cursors. When old and new sides are in identical non-degraded state (`EqualState`), unchanged lines can share context indexing; when state diverges, each side scans independently until convergence. `SeedMidFile` and window checkpoints allow paging into huge files without scanning from line 1.

### Word diff, pairing, anchors, and moved blocks

- `WordDiff` splits lines into whitespace, word, and single-rune tokens while preserving UTF-8 byte offsets and token classes. It trims common prefixes/suffixes, then runs a bounded LCS dynamic-programming pass (`maxLCSTokens`, `maxLCSCells`) with a windowed fallback for large inputs, converting matches into paired `Change` ranges.
- `PairLines` uses exact unique lines as patience anchors (longest order-preserving anchor set), recursively aligning gaps with a bounded maximum-similarity pass and a windowed greedy fallback (`pairThreshold`, `pairWindow`, `maxPairCells`, `maxSimTokens`). Every old/new line is accounted for deterministically.
- `RangeDiff` groups equal/modified/deleted/added ranges; `LineAnchors` hashes line text with two lines of context on each side into a 16-hex SHA-256 `AnchorID`; `MovedBlocks` compares unmatched ranges by similarity and reports renames/moves.
- `WindowIndex`/`HunkIndex` materialize bounded windows on demand and evict with an LRU cache; cursor checkpoints keep state resumable.

### Brackets, folding, and outline

`brackets.Analyze` scans token spans and ignores brackets in String/Comment/Doc/Regex/Escape classes while still considering Plain bytes (so languages that leave punctuation plain, like JSON, still pair). A stack matches `()`, `[]`, `{}`; pairs record opening/closing positions, depth, and rainbow index. Mismatches/unmatched delimiters produce diagnostics; depth is max active stack depth.

`fold.Analyze` combines multi-line curly pairs from `brackets.Analyze`, multiline comment state from a scanner, and Markdown fences/heading sections into inclusive line regions. `fold.Outline` identifies functions/classes/types/headings/imports from token/text heuristics; nesting uses brace depth when curly pairs exist, otherwise indentation (tabs = 4 spaces) or Markdown heading level. `Breadcrumbs`/`Sticky` walk the outline parent chain for a line. These are lexical heuristics, not AST truth.

### Metadata, annotations, semantic tokens

`meta.Inspector` scans lines once and exposes code/comment/string layers and embedded language regions alongside spans and state; `TokenAt`/`LayerAt` query by byte offset. `annotate` resolves overlays against source length/clip bounds, orders layers, and renders overlays over syntax while preserving source text; HTML rendering escapes all source/labels and blocks `javascript:`, `vbscript:`, and `data:` URLs. `semantic` maps crayon classes to LSP token types/modifiers via a configurable `ClassMapping`, validates legends, and encodes tokens with UTF-16 column tracking and delta encoding for LSP `textDocument/semanticTokens`.

### Formatters and themes

`theme` stores immutable sRGB colors and style bits in static palettes. ANSI formatting uses precomputed SGR escape strings per class and profile (TrueColor, ANSI256, ANSI16, NoColor), with optional line numbers and background fill. HTML formatting escapes source bytes, emits inline styles or class names (with optional class prefix), and can produce standalone `<pre><code>` documents plus CSS. Both reuse buffers and avoid per-token allocations where practical.

## References and further reading

- **Lexing and finite automata:** Aho, Lam, Sethi, and Ullman, [_Compilers: Principles, Techniques, and Tools_](https://suif.stanford.edu/dragonbook/) (2nd ed., 2006), for the classic table-driven lexer model. Crayon is a hand-specialized deterministic scanner rather than a generated DFA.
- **Hashing and open addressing:** Knuth, [_The Art of Computer Programming, Vol. 3: Sorting and Searching_](https://www-cs-faculty.stanford.edu/~knuth/taocp.html) (2nd ed., 1998), for open addressing, linear probing, and multiplicative/Fibonacci hashing.
- **Bit tricks and SWAR:** Sean Eron Anderson, [_Bit Twiddling Hacks_](https://graphics.stanford.edu/~seander/bithacks.html), for zero-byte detection and word-level bit operations.
- **Vectorized structural scanning inspiration:** Geoff Langdale and Daniel Lemire, ["Parsing Gigabytes of JSON per Second"](https://arxiv.org/abs/1902.08318) (VLDB Journal, 2019; [simdjson](https://github.com/simdjson/simdjson)), and Wojciech Muła, ["SIMD-friendly algorithms for substring searching"](https://0x80.pl/notesen/2016-11-28-simd-strfind.html). Crayon uses portable SWAR rather than AVX2, but follows the same byte-predicate-to-bitmask approach.
- **Incremental analysis and checkpoints:** Thomas Reps, [_Generating Language-Based Environments_](https://scholar.google.com/scholar?q=%22Generating+Language-Based+Environments%22+Reps) (1984); Reps, Teitelbaum, and Demers, ["Incremental Context-Dependent Analysis for Language-Based Editors"](https://scholar.google.com/scholar?q=%22Incremental+Context-Dependent+Analysis+for+Language-Based+Editors%22) (ACM TOPLAS, 1983); and Tim Wagner and Susan Graham, ["Efficient and Flexible Incremental Parsing"](https://doi.org/10.1145/276441.276445) (ACM TOPLAS, 1998), for incremental lexing/analysis state, checkpoints, and convergence-based resynchronization. Crayon applies the incremental-lexer idea, not full incremental context-dependent analysis.
- **Diff and sequence alignment:** Bram Cohen, [patience diff](https://bramcohen.livejournal.com/73318.html), for unique-line anchors; Hunt and Szymanski, ["A Fast Algorithm for Computing Longest Common Subsequences"](https://doi.org/10.1145/359581.359603) (CACM, 1977), and standard LCS dynamic-programming literature for token-level alignment.
- **Grammar and highlighting ecosystem:** [tree-sitter syntax highlighting](https://tree-sitter.github.io/tree-sitter/syntax-highlighting) and [tree-sitter](https://github.com/tree-sitter/tree-sitter); [`gotreesitter`](https://github.com/odvcencio/gotreesitter) (benchmark oracle); the [TextMate language grammar manual](https://macromates.com/manual/en/language_grammars); [Oniguruma](https://github.com/kkos/oniguruma); [Pygments lexers](https://pygments.org/docs/lexers/); and [Chroma](https://github.com/alecthomas/chroma).
- **Prior-art line sync and tokenizers:** [Vim syntax `:syn sync`](https://vimhelp.org/syntax.txt.html) for state synchronization across lines; [VS Code syntax highlighting and Monarch](https://code.visualstudio.com/api/language-extensions/syntax-highlight-guide) for declarative tokenizer state. Both are conceptual lineage for line-incremental highlighting, not runtime dependencies or grammars used by crayon.
- **Perfect hashing / dictionary alternatives considered:** Belazzougui, Botelho, and Dietzfelbinger, ["Hash, Displace, and Compress"](https://scholar.google.com/scholar?q=%22Hash%2C+Displace%2C+and+Compress%22) (ESA 2009); Esposito, Graf, and Vigna, ["RecSplit"](https://arxiv.org/abs/1910.06416) (2019); Daciuk et al., ["Incremental Construction of Minimal Acyclic Finite-State Automata"](https://aclanthology.org/J00-1002/) (_Computational Linguistics_, 2000). Crayon chose open addressing plus sorted binary search for simplicity and predictable speed.
- **Semantic tokens:** [Language Server Protocol specification](https://microsoft.github.io/language-server-protocol/specifications/lsp/3.17/specification/) for semantic tokens (`textDocument/semanticTokens`) and semantic token types/modifiers.
- **Terminal and web output:** [ECMA-48](https://ecma-international.org/publications-and-standards/standards/ecma-48/) / ANSI SGR control sequences, [OSC 8 hyperlinks](https://gist.github.com/egmontkob/eb114294efbcd5adb1944c9f3cb5feda), [HTML escaping and URL scheme restrictions](https://owasp.org/www-project-cheat-sheets/cheatsheets/Cross_Site_Scripting_Prevention_Cheat_Sheet.html), and the [Unicode Standard](https://www.unicode.org/versions/latest/) (UTF-8 and UTF-16 column semantics).

## Limits and deliberate tradeoffs

- Lexical classes are not parser semantics; contextual keywords, template embeddings, and markup heuristics are best-effort and tested against corpora/query oracles rather than formal grammars.
- Fixed-size state, embed, heredoc, and JSX stacks trade unbounded correctness for deterministic bounded memory; extreme nesting is reported as degraded.
- Packed tokens cap start offsets at 16,383 and chunk long spans; use `Span` APIs when full-line byte fidelity beyond packed limits is required.
- Fast paths are duplicated deliberately for throughput and guarded by parity tests; adding a language or rule should update both the generic rules and any matching fast path, then regenerate `prepared_gen.go` with `go run ./internal/gen`.
- Crayon is not an LSP server or AST engine; `semantic` only encodes tokens into LSP wire format, and `fold`/`brackets` are lexical helpers.
