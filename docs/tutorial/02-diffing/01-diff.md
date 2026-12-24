---
slug: tutorial-diff
title: "Diffing and analysis"
summary: "Highlight both sides of a diff with independent scanner state, render unified rows, and use word diffs, pairing, ranges, anchors, moves, and lazy windows."
---

## Goal

Highlight a two-sided diff without letting one side's scanner state leak into the other, then summarize the same change with word diffs, line pairing, ranges, anchors, moved blocks, and lazy indexes.

## What you'll change

Save the complete program below as `diffdemo/main.go` in the `codeprint` module and run it with `go run ./diffdemo`. `diff.NewBuilder(lang)` and `diff.NewBuilderCap(lang, rows)` each own one scanner per side and return nil for a nil language. `Context(src, oldLine, newLine)` shares one scan while the scanner states agree. `Old` and `New` tokenize one side, `SkipOld`, `SkipNew`, and `SkipContext` advance state across known gaps without storing tokens, and `Reset`, `ResetOld`, and `ResetNew` clear state across unknown gaps. `Cursors` and `SetCursors` save and restore checkpoints, `SetMaxLineBytes` caps emission, and `SeedMidFile` provides limited mid-file hints. Source strings passed to the builder omit diff signs, builder lines are 1-based, and builders are single-goroutine and unusable after `Build`.

`diff.Index` is immutable and safe for concurrent reads. `Old(line)` and `New(line)` return packed `[]crayon.Token` for 1-based lines, or nil when a line is missing. The token slices alias slab storage, and the same [packed limits](/docs/api/core/crayon#spans-and-packed-tokens) apply to both sides. In the sample, the deleted comment opener on the old side stays comment-colored there while the new side tokenizes its own line normally; with `ansi.NoColor`, output mirrors the source text.

The analysis helpers are line-oriented and bounded. `diff.WordDiff(oldLine, newLine)` returns half-open byte `Change` ranges over word runs, trims common prefixes and suffixes, and uses a bounded LCS with a budget of 4,096 tokens per side and 1,048,576 cells; over budget it returns one range covering the unmatched middle. `diff.DiffLineTokens(lang, oldLine, newLine)` tags tokens with scanner classes to prevent cross-role matches, while same-class gaps retain word-level precision. Over-budget class-aware matching falls back to `WordDiff`, and a nil language behaves like `WordDiff`. It tokenizes each line independently, so it sees only line-local state.

`diff.PairLines(lang, oldLines, newLines)` aligns lines by similarity using exact prefixes and suffixes, unique-line patience anchors, bounded optimal alignment for `n*m <= 4096`, and a windowed greedy pass over 16 lines for larger gaps. Candidate similarity must reach 0.5, and lines with more than 96 tokens use token-bag similarity; every line appears once and order is preserved. `diff.RangeDiff` merges adjacent same-kind pairs into 0-based half-open `LineRange` changes with kinds `equal`, `modified`, `deleted`, and `added`. `diff.MovedBlocks` finds relocated contiguous blocks with similarity of at least 0.65 and marks them `Renamed` when any paired line differs bytewise. `diff.AnchorID(lines, line)` hashes a line and up to two neighbors into 16 hex characters, and `LineAnchors` returns every anchor. `NewWindowIndex(lang, lines, windowLines)` and `NewHunkIndex(lang, lines, hunks, windowLines)` tokenize lazily with an LRU cache, a 64-entry FIFO checkpoint table, a mutex, nil safety, and idempotent `Close`; the default window is 64 lines, and first access to a late window still advances state with `SkipLine` across earlier lines. The [package reference](/docs/api/core/diff) lists the exact thresholds.

## Code

```go title="diffdemo/main.go"
package main

import (
	"bytes"
	"fmt"

	"samouly.fun/crayon"
	"samouly.fun/crayon/diff"
	"samouly.fun/crayon/format/ansi"
)

type diffRow struct {
	sign             byte // ' ', '-', '+'
	oldLine, newLine int  // 1-based, or 0
	text             string
}

func main() {
	lang := crayon.Lookup("go")
	rows := []diffRow{{' ', 1, 1, "package demo"}, {'-', 2, 0, "/* legacy comment"}, {'+', 0, 2, "x := 1"}, {' ', 3, 3, "return x"}}
	b := diff.NewBuilderCap(lang, len(rows))
	for _, r := range rows {
		switch r.sign {
		case ' ':
			b.Context(r.text, r.oldLine, r.newLine)
		case '-':
			b.Old(r.text, r.oldLine)
		case '+':
			b.New(r.text, r.newLine)
		}
	}
	idx := b.Build()
	f := ansi.New(ansi.Options{Profile: ansi.NoColor})
	var buf bytes.Buffer
	for _, r := range rows {
		toks := idx.New(r.newLine)
		if r.sign == '-' {
			toks = idx.Old(r.oldLine)
		}
		buf.Reset()
		_ = f.FormatTokens(&buf, r.text, toks)
		fmt.Printf("%c %s\n", r.sign, buf.String())
	}
	fmt.Println("line 3 classes:", idx.Old(3)[0].Class(), idx.New(3)[0].Class())

	oldLines := []string{`x := "hello world"`, "func moved() {"}
	newLines := []string{`x := "hello crayon"`, "func moved() {"}
	for _, ch := range diff.WordDiff(oldLines[0], newLines[0]) {
		fmt.Printf("word: %q -> %q\n", oldLines[0][ch.OldStart:ch.OldEnd], newLines[0][ch.NewStart:ch.NewEnd])
	}
	for _, p := range diff.PairLines(lang, oldLines, newLines) {
		fmt.Printf("pair: %d/%d\n", p.Old, p.New)
	}
	for _, r := range diff.RangeDiff(lang, oldLines, newLines) {
		fmt.Printf("range: %s %v %v\n", r.Kind, r.Old, r.New)
	}
	fmt.Println("anchor:", diff.AnchorID(oldLines, 0))
	h := diff.NewHunkIndex(lang, newLines, []diff.LineRange{{Start: 0, End: 2}}, 4)
	defer h.Close()
	fmt.Println("hunk line 2 tokens:", len(h.Line(2)))
}
```

## Run it

```sh title="terminal"
go run ./diffdemo
```

```text title="output"
  package demo
- /* legacy comment
+ x := 1
  return x
line 3 classes: Comment Keyword
word: "world" -> "crayon"
pair: 0/0
pair: 1/1
range: modified {0 1} {0 1}
range: equal {1 2} {1 2}
anchor: 2532274fb655c87f
hunk line 2 tokens: 5
```

## Takeaways / Next

Use `diff.Builder` for independent old and new state and `Reset*` across unknown gaps. Use `WordDiff` and `PairLines` for review summaries, and keep 1-based index calls separate from 0-based analysis ranges. Next, render `codeprint` output with themes, ANSI profiles, and HTML.

[Themes, ANSI, and HTML output →](/docs/tutorial/rendering/output)
