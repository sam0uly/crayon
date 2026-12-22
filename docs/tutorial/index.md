---
slug: tutorial-index
title: "Ready to get in?"
summary: "Build codeprint, a small syntax-highlighting CLI, one chapter at a time, then add diffing, rendering, editor helpers, and a complete inline TUI editor named codecat."
---

Crayon scans source one line at a time, remembers open comments, strings, heredocs, JSX, and embedded languages, and returns ordered byte spans tagged with semantic classes. This tutorial uses that model to build two small programs. First you build `codeprint`, a command-line highlighter that grows chapter by chapter. Then you build `codecat`, a borderless inline terminal editor, with complete source code for every file.

`codeprint` stays small on purpose. It needs only the standard library and `samouly.fun/crayon`, and each chapter leaves the project in a runnable state. The `codecat` module is self-contained as well; it adds Bubble Tea v2 for the terminal interface when you reach the editor chapters.

> [!NOTE] Before you start
> You need Go 1.27.3 or newer and a terminal. The tutorial also uses the packages `charm.land/bubbletea/v2` and `github.com/odvcencio/gotreesitter` for the editor chapters. The optional LSP layer talks to a language server that you already have installed.

## What you will build

By the end of the rendering section, `codeprint` reads a file, detects or overrides its language, streams a line range with checkpoints, prints packed token statistics, lists or explains languages, applies built-in or custom themes and ANSI profiles, and writes inline or CSS-class HTML. The later sections apply the same spans to two-sided diffs, lexical editor helpers, annotations, semantic tokens, and the `codecat` editor.

## Learning path

1. [Fundamentals](/docs/tutorial/fundamentals/setup) builds the first version of `codeprint`: installation, span printing, line streaming with checkpoints, packed indexes, and language detection.
2. [Diffing](/docs/tutorial/diffing/diff) adds a two-sided token index and teaches word diffs, line pairing, ranges, anchors, moved blocks, and lazy indexes.
3. [Rendering](/docs/tutorial/rendering/output) adds themes, ANSI profiles, HTML output, and finishes the `codeprint` command.
4. [Editor features](/docs/tutorial/editor/editor-features) covers the lexical editor helpers, then builds the complete `codecat` TUI and its optional tree-sitter and LSP layers.
5. [Production](/docs/tutorial/production/recipes) collects short integration recipes, troubleshooting notes, limits, and performance guidance.

Every chapter follows the same shape: **Goal**, **What you'll change**, **Code**, **Run it**, and **Takeaways / Next**. Most chapters are short and add one file. The two `codecat` chapters are longer because they contain every file needed to build and run the editor, with no hidden dependencies on code outside the tutorial.

> [!TIP] Looking for a type?
> The [API Reference](/docs/api) lists every exported type, method, default, and limit.
