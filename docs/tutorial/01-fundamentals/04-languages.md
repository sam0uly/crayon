---
slug: tutorial-languages
title: "Languages and detection"
summary: "Add lang.go to list the language registry, resolve overrides or detected languages, and inspect ranked detection candidates and their limits."
---

## Goal

Add language commands to `codeprint`: list the registry, resolve an explicit `--lang` override or a detected language, and explain the ranked detection candidates for a file.

## What you'll change

Add `lang.go` and update `main.go` to use `resolveLanguage` for `--lang` plus the `--list-langs` and `--explain-lang` commands. `crayon.Languages()` returns a fresh slice sorted by name. The registry contains 150 public definitions but 149 distinct names because `php` appears twice: standalone PHP and HTML pages with embedded PHP. `crayon.Lookup` resolves canonical names, aliases such as `ts`, `c++`, `golang`, and `phtml`, extensions such as `.go`, filenames such as `Makefile`, and Markdown fence tags. Unknown input returns nil.

`crayon.Detect(path, firstLine)` checks the final path component for exact filenames, extensions, and filename conventions such as `Dockerfile.*`, `.env.*`, and `Makefile.*`. If the path gives no answer, it looks at first-line shebangs and Vim or Emacs modelines. The function returns nil when nothing matches, which renders as plain text.

`crayon.DetectContent(path, head)` adds leading content for extensions that can mean more than one language. For `.h`, it scans at most 40 lines or 2,048 bytes of `head`, skipping block comments and quoted strings, to distinguish Objective-C from C++ before falling back to C. It uses the same 40-line, 2,048-byte scan for `.m` (Objective-C versus MATLAB) and `.pp` (Pascal versus Puppet). For an unknown path, it checks lines 2–5 and the last non-empty line of the supplied `head` for content markers or modelines; shebangs are recognized only on line 1. Passing a short head shortens both disambiguation and the last-line check, so `codeprint` passes the whole file.

`DetectCandidates(path, head)` returns deduplicated `DetectionCandidate` values sorted by score and then name. Exact filenames score 100, filename conventions 99, content disambiguation 95, extension disambiguated by first line 91, a plain extension 90, shebangs 80, content or first line 70, fence tags 60, and alias lookups 50. The [language registry reference](/docs/api/core/languages) documents the tables and evidence rules.

## Code

Add `lang.go`:

```go title="lang.go"
package main

import (
	"fmt"
	"io"
	"strings"

	"samouly.fun/crayon"
)

func listLanguages(w io.Writer) {
	langs := crayon.Languages()
	fmt.Fprintf(w, "%d languages:\n", len(langs))
	for _, lang := range langs {
		detail := strings.Join(lang.Extensions(), ", ")
		if detail == "" {
			detail = strings.Join(lang.Filenames(), ", ")
		}
		fmt.Fprintf(w, "  %-16s %s\n", lang.Name(), detail)
	}
}

func resolveLanguage(explicit, path, head string) *crayon.Language {
	if explicit != "" {
		return crayon.Lookup(explicit)
	}
	if lang := crayon.DetectContent(path, head); lang != nil {
		return lang
	}
	firstLine, _, _ := strings.Cut(head, "\n")
	return crayon.Detect(path, firstLine)
}

func explainLanguage(w io.Writer, path, head string) {
	for _, cand := range crayon.DetectCandidates(path, head) {
		fmt.Fprintf(w, "%3d  %-14s %s\n", cand.Score, cand.Language.Name(), cand.Reason)
	}
}
```

Then apply this diff to `main.go`. The direct `crayon` import disappears because the file now calls `resolveLanguage` instead of `DetectContent`.

```diff title="main.go (diff)"
@@ -9 +8,0 @@
-	"samouly.fun/crayon"
@@ -16,0 +16,3 @@
+	langName := flag.String("lang", "", "language override")
+	listLangs := flag.Bool("list-langs", false, "list languages")
+	explain := flag.Bool("explain-lang", false, "show ranked detection candidates")
@@ -18 +20,6 @@
-	if flag.NArg() != 1 {
+	if *listLangs {
+		listLanguages(os.Stdout)
+		return
+	}
+	path := flag.Arg(0)
+	if path == "" {
@@ -22 +29 @@
-	raw, err := os.ReadFile(flag.Arg(0))
+	raw, err := os.ReadFile(path)
@@ -28 +35,5 @@
-	lang := crayon.DetectContent(flag.Arg(0), src)
+	if *explain {
+		explainLanguage(os.Stdout, path, src)
+		return
+	}
+	lang := resolveLanguage(*langName, path, src)
```

## Run it

Create a second sample in `samples/widget.h` so detection has content to inspect:

```c title="samples/widget.h"
// header
@interface Widget : NSObject
@end
```

```sh title="terminal"
go run . --explain-lang samples/widget.h
go run . --list-langs | head -4
```

```text title="output"
 95  objc           content disambiguation
 90  c              extension
150 languages:
  ada              .ada, .adb, .ads
  asciidoc         .adoc, .asciidoc
  asm              .s, .asm, .nasm
```

## Adding a language

Crayon compiles its language tables and detection data into the library; there is no runtime registration or grammar compiler. Adding a language means extending the library's own tables, regenerating its prepared data, and adding fixtures and tests, then using it through the same `Lookup` and `Detect` APIs. Inherited word lists merge once at program start into fixed static pools.

## Takeaways / Next

Use path evidence first, pass enough leading content to `DetectContent`, and show `DetectCandidates` when a user needs to override detection. Next, apply the same scanner to two sides of a diff.

[Diffing and analysis →](/docs/tutorial/diffing/diff)
