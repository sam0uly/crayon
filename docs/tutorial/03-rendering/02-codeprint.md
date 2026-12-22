---
slug: tutorial-codeprint
title: "Completing codeprint"
summary: "Wire the final main.go, confirm the self-contained module layout, and run the finished codeprint CLI."
---

## Goal

Finish `codeprint` by wiring `scan.go`, `stats.go`, `lang.go`, and `render.go` into one `main.go`, then run the complete command.

## What you'll change

Replace `main.go` with the final version below. The module now has a clear layout: `go.mod`, `main.go`, `scan.go`, `stats.go`, `lang.go`, and `render.go`, plus `samples/hello.go` and `samples/widget.h`. The command depends only on the standard library and `samouly.fun/crayon`. All the flags work together now. `--list-langs`, `--list-themes`, `--stats`, `--explain-lang`, and `--lang` run without extra packages. `--theme` accepts built-in names, aliases, or `forest`. `--profile` accepts `truecolor` or `24bit`, `256` or `ansi256`, `16` or `ansi16`, and `none` or `nocolor`. `--html` with optional `--classes` writes a full HTML document and rejects `--start` or `--end`; `--classes` requires `--html`.

## Code

```go title="main.go"
package main
import (
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"samouly.fun/crayon/format/ansi"
	"samouly.fun/crayon/theme"
)
func main() {
	langFlag := flag.String("lang", "", "language override")
	themeName := flag.String("theme", "charmtone", "theme name or 'forest'")
	profileFlag := flag.String("profile", "truecolor", "truecolor|256|16|none")
	asHTML := flag.Bool("html", false, "render HTML")
	classes := flag.Bool("classes", false, "use CSS classes with --html")
	stats := flag.Bool("stats", false, "print token counts")
	listLangs := flag.Bool("list-langs", false, "list languages")
	listThemes := flag.Bool("list-themes", false, "list themes")
	explain := flag.Bool("explain-lang", false, "show ranked detection candidates")
	start := flag.Int("start", 1, "first terminal line to print")
	end := flag.Int("end", 0, "last terminal line to print (0 = EOF)")
	flag.Parse()
	if *listLangs {
		listLanguages(os.Stdout)
		return
	}
	if *listThemes {
		for _, t := range theme.All() {
			fmt.Println(t.Name())
		}
		return
	}
	if *classes && !*asHTML {
		log.Fatal("--classes requires --html")
	}
	path := flag.Arg(0)
	if path == "" {
		fmt.Fprintln(os.Stderr, "usage: codeprint [flags] <file>")
		os.Exit(2)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		log.Fatal(err)
	}
	src := string(raw)
	if *explain {
		explainLanguage(os.Stdout, path, src)
		return
	}
	language := resolveLanguage(*langFlag, path, src)
	if *stats {
		lines := 0
		if src != "" {
			lines = strings.Count(strings.TrimSuffix(src, "\n"), "\n") + 1
		}
		printTokenStats(os.Stdout, buildIndex(language, src), lines)
		return
	}
	th, err := resolveTheme(*themeName)
	if err != nil {
		log.Fatal(err)
	}
	if *asHTML {
		if *start != 1 || *end != 0 {
			log.Fatal("--start and --end apply only to terminal output")
		}
		if err := writeHTML(os.Stdout, language, src, th, *classes); err != nil {
			log.Fatal(err)
		}
		return
	}
	prof, err := parseProfile(*profileFlag)
	if err != nil {
		log.Fatal(err)
	}
	af := ansi.New(ansi.Options{Theme: th, Profile: prof})
	if _, err := streamRange(os.Stdout, strings.NewReader(src), language, af, *start, *end, 0); err != nil {
		log.Fatal(err)
	}
}
```

## Run it

Run these from the module root. Terminal color support and timing vary, so `--profile none` produces deterministic text:

```sh title="terminal"
go run . --theme forest --profile none --start 1 --end 4 samples/hello.go
go run . --stats samples/hello.go
```

```text title="output"
   1 │ package main
   2 │ 
   3 │ import "fmt"
   4 │ 
language=go bytes=4512
  Keyword        3  (fallback: Keyword)
  Function       2  (fallback: Function)
  String         2  (fallback: String)
  Punct          7  (fallback: Punct)
```

`--html` writes a complete HTML document; add `--classes` to place generated CSS in the head and use `cr-` classes. `writeHTML` always uses `Standalone: true`, so the body contains the `<pre class="cr-pre"><code>` snippet. `--list-themes` prints the 15 sorted built-in names, `--list-langs` prints the language tables, and `--explain-lang` prints ranked detection candidates.

## Takeaways / Next

`codeprint` now covers the core Crayon pipeline end to end with only the standard library and `samouly.fun/crayon`. Next, apply the same spans to editor helpers, annotations, semantic tokens, and the self-contained `codecat` terminal editor.

[Editor features →](/docs/tutorial/editor/editor-features)
