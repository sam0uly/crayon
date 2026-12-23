---
slug: api-theme
title: "package crayon/theme"
summary: "Color and Style values, immutable themes, 15 built-in palettes, aliases, lookup, and nil behavior."
---

`import "samouly.fun/crayon/theme"` maps each `crayon.Class` to a `Style` with foreground, background, and attributes. Use a built-in palette or build a custom `Theme` from a `Spec`; themes are immutable, concurrent-safe, nil-safe, and depend only on the Go standard library and `samouly.fun/crayon`.

## Example

```go title="theme.go"
package main

import (
	"fmt"
	"samouly.fun/crayon"
	"samouly.fun/crayon/theme"
)

func main() {
	th := theme.Lookup("catppuccin-mocha") // aliases like "catppuccin" work
	st := th.Style(crayon.Keyword)
	fmt.Println(th.Name(), th.Background().Hex(), st.Foreground.Hex(), st.Italic)
}
```

The program prints `catppuccin-mocha #1e1e2e #cba6f7 false`.

## Colors, styles, and specs

A `Color` is 24-bit sRGB plus an explicit `Set` flag. The zero value has `Set == false`, meaning unspecified or transparent, so themes can inherit terminal or host colors; it is ignored by ANSI and HTML style emission rather than rendered as black.

| Color API | Behavior |
| --- | --- |
| `Color` fields | `R`, `G`, `B` (`uint8`) and `Set` (`bool`); a zero `Set` means unspecified or transparent. |
| `RGB(r, g, b uint8) Color` | Returns an opaque color with `Set: true`. |
| `Hex(s string) (Color, bool)` | Parses 3- or 6-digit ASCII hex with an optional leading `#`, trimming surrounding spaces, tabs, `\r`, and `\n`; returns color and true, or zero and false. Three-digit hex expands each nibble, so `#f9e` becomes `#ff99ee`. |
| `(c Color) Hex() string` / `String() string` | Returns lowercase `#rrggbb`, or `""` when `Set` is false; `String` returns `Hex()`. |
| `(c Color) RGBA() (r, g, b, a uint32)` | Implements `image/color.Color` in 16-bit alpha-premultiplied form: `R*0x101`, `G*0x101`, `B*0x101`, and alpha `0xffff`, or all zeros when `Set` is false. |

A `Style` holds `Foreground`, `Background`, `Bold`, `Italic`, `Underline`, `Faint`, and `Strikethrough`, all zero or false by default; `IsZero()` reports no color or attributes. `Spec` is the constructor input to `New`: `Name`, `Background`, `Foreground`, and `Styles [crayon.ClassCount]Style` for the 23 classes.

`New(spec Spec) *Theme` returns an immutable `*Theme`. Zero styles for extended classes (`Directive..Property`) inherit `class.Fallback()` at construction, so 15-class palettes (`Plain..Punct`) remain valid; base classes are not auto-filled, so a zero base style makes `Theme.Style` return zero.

| Theme method | Behavior |
| --- | --- |
| `Name() string` / `String() string` | Returns the canonical name, or `""` when nil; `String` implements `fmt.Stringer` via `Name()`. |
| `Background() Color` / `Foreground() Color` | Returns the base colors, or zero when nil or unspecified. |
| `Style(class crayon.Class) Style` | Returns the style for `class`, or zero when nil or `class >= crayon.ClassCount`; no fallback occurs at lookup because extended-class fallback happens in `New` and built-in initialization. |

## Built-in themes

There are 15 immutable package variables, and `Default` aliases `CharmTonePanther`. Built-ins are stored as compact static data and expanded at initialization with the same fallback rule as `New`: base classes `Keyword..Punct` define foreground colors and optional italic, extended classes inherit fallback styles, and `Plain` stays unstyled.

| Variable | `Name()` | Aliases | Background | Variant |
| --- | --- | --- | --- | --- |
| `CharmTonePanther` | `"charmtone-panther"` | `"charmtone"`, `"panther"` | `#201f26` | dark (default) |
| `CharmToneTigraBlanca` | `"charmtone-tigra-blanca"` | `"tigra-blanca"` | `#f1f0f5` | light |
| `GitHubDark` | `"github-dark"` | `"github"`, `"dark"` | `#0d1117` | dark |
| `GitHubLight` | `"github-light"` | `"light"` | `#ffffff` | light |
| `CatppuccinMocha` | `"catppuccin-mocha"` | `"catppuccin"` | `#1e1e2e` | dark |
| `CatppuccinLatte` | `"catppuccin-latte"` | — | `#eff1f5` | light |
| `GruvboxDark` | `"gruvbox-dark"` | `"gruvbox"` | `#282828` | dark |
| `GruvboxLight` | `"gruvbox-light"` | — | `#fbf1c7` | light |
| `RosePine` | `"rose-pine"` | `"rosepine"` | `#191724` | dark |
| `RosePineDawn` | `"rose-pine-dawn"` | — | `#faf4ed` | light |
| `TokyoNight` | `"tokyo-night"` | `"tokyonight"` | `#1a1b26` | dark |
| `OneDark` | `"one-dark"` | `"onedark"` | `#282c34` | dark |
| `Dracula` | `"dracula"` | — | `#282a36` | dark |
| `Nord` | `"nord"` | — | `#2e3440` | dark |
| `Monokai` | `"monokai"` | — | `#272822` | dark |

## Lookup and helpers

`Lookup(name string) *Theme` trims surrounding spaces, tabs, `\r`, and `\n`, lowercases the name, and returns the built-in or `nil` for unknown or empty input. Canonical names always work alongside the aliases in the table, and `All() []*Theme` returns a fresh slice of all 15 themes sorted by `Name()`.

The `semantic` package provides palette-role helpers `RoleForClass`, `StyleForClass`, and `ColorForClass` for custom themes and external tokenizers. `StyleForClass` applies a guarded fallback when a custom theme leaves a class style zero; see [semantic theme helpers](/docs/api/tools/semantic#theme-helpers).

## Behavior and limits

An unset color (`Color{Set: false}`) emits no ANSI or HTML color, `Color.Hex()` returns `""`, and `RGBA()` returns zeros. Malformed or non-3/6-digit hex input returns zero and false.

`New` and built-in initialization copy extended-class fallback styles once; `Theme.Style` indexes the table directly with no fallback and returns zero for nil or out-of-range classes. Built-in and constructed themes are safe for concurrent reads, `All` returns a fresh slice, and `Hex()` returns a fresh string.

Themes have no line handling; both ANSI and HTML formatting preserve original line endings, including CRLF, LF, mixed endings, empty final lines, and lone trailing carriage returns. Nil themes select `theme.Default` in formatters, `annotate`, and semantic style helpers.

## Related pages

See the [ANSI formatter](/docs/api/rendering/ansi) and [HTML formatter](/docs/api/rendering/html). For a guided walkthrough, read the [Rendering tutorial](/docs/tutorial/rendering/output), or return to the [API Reference](/docs/api).
