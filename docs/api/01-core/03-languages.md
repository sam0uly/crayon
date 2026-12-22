---
slug: api-languages
title: "Language Registry"
summary: "Built-in language names, extensions, and exact filenames."
---

The language registry is static data exposed by `crayon.Languages()`, not a separate package. It describes 150 registered language tables covering 149 distinct names; the table below is a snapshot, so use `crayon.Languages()` at runtime as the authoritative list of canonical names, extensions, and exact filenames.

`Lookup` also resolves aliases, extensions, filenames, and Markdown fence tags such as `ts`, `c++`, `phtml`, `twig`, and `jsx`. `Detect`, `DetectContent`, and `DetectCandidates` choose a table from a path and leading content, including overloaded `.h`, `.m`, and `.pp` disambiguation.

## Example

```go title="languages.go"
package main

import (
	"fmt"
	"samouly.fun/crayon"
)

func main() {
	langs := crayon.Languages()
	fmt.Println("tables:", len(langs), "first:", langs[0].Name())

	head := "// header\n@interface Widget : NSObject\n@end\n"
	fmt.Println("detected:", crayon.DetectContent("Widget.h", head).Name())
	for _, c := range crayon.DetectCandidates("Widget.h", head) {
		fmt.Printf("%d %s %s\n", c.Score, c.Language.Name(), c.Reason)
	}
	cpp := crayon.DetectContent("vec.h", "#include <vector>\nclass Foo {};\n")
	fmt.Println("cpp:", cpp.Name(), "twig:", crayon.Lookup("twig").Name())
}
```

```text title="output"
tables: 150 first: ada
detected: objc
95 objc content disambiguation
90 c extension
cpp: cpp twig: jinja
```

## Registry model

`crayon.Languages()` returns 150 tables sorted alphabetically by `Name()`, covering 149 distinct names because `php` appears twice. Standalone PHP (`Name() == "php"`, no extension) is used by `Lookup("php")` and Markdown `php` fences, while the HTML-embedded page scanner (extensions `.php` and `.phtml`) is used by `Detect("index.php", "")` and `Lookup("phtml")`.

Each `*Language` exposes metadata through `Name()`, `Extensions()`, and `Filenames()`, which return fresh copies so caller mutation cannot affect the registry. `Extensions()` includes leading dots even though the table below omits them, and `Filenames()` returns exact names such as `Makefile` or `Dockerfile`.

## Language table

The table lists each table’s canonical name, registered extensions without leading dots, and exact filenames; `—` means none. Names are sorted alphabetically, and the two `php` entries describe standalone PHP and HTML-embedded pages.

| Language | Extensions | Exact filenames |
| --- | --- | --- |
| `ada` | `ada`, `adb`, `ads` | — |
| `asciidoc` | `adoc`, `asciidoc` | — |
| `asm` | `s`, `asm`, `nasm` | — |
| `astro` | `astro` | — |
| `awk` | `awk` | — |
| `batch` | `bat`, `cmd` | — |
| `bicep` | `bicep`, `bicepparam` | — |
| `c` | `c`, `h` | — |
| `caddy` | `caddy` | `Caddyfile` |
| `cairo` | `cairo` | — |
| `capnp` | `capnp` | — |
| `clojure` | `clj`, `cljs`, `cljc`, `edn` | — |
| `cmake` | `cmake` | `CMakeLists.txt` |
| `cobol` | `cob`, `cbl`, `cpy` | — |
| `cpp` | `cc`, `cpp`, `cxx`, `hpp`, `hh`, `hxx`, `ino`, `cppm`, `ixx`, `inl` | — |
| `crystal` | `cr` | — |
| `csharp` | `cs`, `csx` | — |
| `css` | `css`, `sass` | — |
| `csv` | `csv`, `tsv` | — |
| `cuda` | `cu`, `cuh` | — |
| `cue` | `cue` | — |
| `d` | `d`, `di` | — |
| `dart` | `dart` | — |
| `dhall` | `dhall` | — |
| `diff` | `diff`, `patch` | — |
| `dockerfile` | `dockerfile` | `Dockerfile`, `Containerfile` |
| `earthfile` | — | `Earthfile` |
| `editorconfig` | — | `.editorconfig` |
| `ejs` | `ejs` | — |
| `elixir` | `ex`, `exs` | — |
| `elm` | `elm` | — |
| `erb` | `erb` | — |
| `erlang` | `erl`, `hrl` | — |
| `fennel` | `fnl` | — |
| `fish` | `fish` | — |
| `forth` | `fth`, `4th`, `forth` | — |
| `fortran` | `f`, `f90`, `f95`, `f03`, `f08`, `for` | — |
| `fsharp` | `fs`, `fsi`, `fsx` | — |
| `gdscript` | `gd` | — |
| `gitcommit` | — | `COMMIT_EDITMSG`, `MERGE_MSG`, `SQUASH_MSG` |
| `gitconfig` | `gitconfig`, `gitmodules` | `.gitconfig`, `.gitmodules` |
| `gitignore` | — | `.gitignore`, `.gitattributes`, `.dockerignore` |
| `gleam` | `gleam` | — |
| `glsl` | `glsl`, `vert`, `frag`, `geom`, `tesc`, `tese`, `comp` | — |
| `gn` | `gn`, `gni` | — |
| `go` | `go` | — |
| `gomod` | — | `go.mod`, `go.work` |
| `graphql` | `graphql`, `gql` | — |
| `groovy` | `groovy`, `gradle`, `gvy` | `Jenkinsfile` |
| `hack` | `hack`, `hhi` | — |
| `handlebars` | `hbs`, `handlebars`, `mustache` | — |
| `hare` | `ha` | — |
| `haskell` | `hs`, `lhs` | — |
| `haxe` | `hx`, `hxml` | — |
| `hcl` | `tf`, `tfvars`, `hcl`, `nomad`, `tofu` | — |
| `heex` | `eex`, `heex`, `leex` | — |
| `hlsl` | `hlsl`, `hlsli`, `fx`, `fxh` | — |
| `html` | `html`, `htm`, `xhtml` | — |
| `http` | `http`, `rest` | — |
| `hurl` | `hurl` | — |
| `ini` | `ini`, `cfg`, `conf` | — |
| `janet` | `janet` | — |
| `java` | `java` | — |
| `javascript` | `js`, `jsx`, `mjs`, `cjs` | — |
| `jinja` | `jinja`, `jinja2`, `j2`, `njk`, `twig` | — |
| `jq` | `jq` | — |
| `json` | `json`, `jsonc`, `jsonl`, `ndjson`, `webmanifest` | `.eslintrc`, `.prettierrc`, `.babelrc`, `.swcrc` |
| `json5` | `json5` | — |
| `jsonnet` | `jsonnet`, `libsonnet` | — |
| `julia` | `jl` | — |
| `just` | `just` | `Justfile`, `.justfile` |
| `kdl` | `kdl` | — |
| `kotlin` | `kt`, `kts` | — |
| `latex` | `tex`, `sty`, `cls` | — |
| `less` | `less` | — |
| `liquid` | `liquid` | — |
| `lisp` | `lisp`, `el` | — |
| `llvm` | `ll` | — |
| `lua` | `lua` | — |
| `luau` | `luau` | — |
| `makefile` | `mk`, `mak` | `Makefile`, `GNUmakefile` |
| `markdown` | `md`, `markdown`, `mdown`, `mdx` | — |
| `matlab` | `mlx` | — |
| `mermaid` | `mmd`, `mermaid` | — |
| `meson` | — | `meson.build`, `meson_options.txt` |
| `mojo` | `mojo`, `🔥` | — |
| `move` | `move` | — |
| `nginx` | — | `nginx.conf` |
| `nickel` | `ncl` | — |
| `nim` | `nim`, `nims`, `nimble` | — |
| `ninja` | `ninja` | `build.ninja` |
| `nix` | `nix` | — |
| `nushell` | `nu` | — |
| `objc` | `m`, `mm` | — |
| `ocaml` | `ml`, `mli` | — |
| `odin` | `odin` | — |
| `pascal` | `pas`, `pp`, `dpr`, `lpr` | — |
| `perl` | `pl`, `pm`, `t` | — |
| `php` (standalone) | — | — |
| `php` (HTML pages) | `php`, `phtml` | — |
| `pkl` | `pkl` | — |
| `powershell` | `ps1`, `psm1`, `psd1` | — |
| `prisma` | `prisma` | — |
| `prolog` | `pro`, `prolog` | — |
| `promql` | `promql` | — |
| `properties` | `properties` | — |
| `proto` | `proto` | — |
| `puppet` | — | — |
| `purescript` | `purs` | — |
| `python` | `py`, `pyi`, `pyw` | `SConstruct`, `SConscript` |
| `r` | `r` | — |
| `racket` | `rkt`, `rktl` | — |
| `raku` | `raku`, `rakumod`, `p6`, `pl6`, `pm6` | — |
| `rego` | `rego` | — |
| `requirements` | — | `requirements.txt`, `constraints.txt` |
| `rescript` | `res`, `resi` | — |
| `ron` | `ron` | — |
| `rst` | `rst` | — |
| `ruby` | `rb`, `rake`, `gemspec` | `Gemfile`, `Rakefile`, `Vagrantfile`, `Podfile`, `Fastfile`, `Brewfile` |
| `rust` | `rs` | — |
| `scala` | `scala`, `sc` | — |
| `scheme` | `scm`, `ss`, `sld` | — |
| `scss` | `scss` | — |
| `shell` | `sh`, `bash`, `zsh`, `ksh` | `.env`, `.env.example`, `.env.local`, `.envrc`, `.bashrc`, `.bash_profile`, `.zshrc`, `.zprofile`, `.profile` |
| `solidity` | `sol` | — |
| `sparql` | `rq`, `sparql` | — |
| `sql` | `sql`, `psql` | — |
| `sshconfig` | — | `ssh_config`, `sshd_config` |
| `starlark` | `star`, `bzl`, `bazel` | `BUILD`, `BUILD.bazel`, `WORKSPACE`, `WORKSPACE.bazel` |
| `svelte` | `svelte` | — |
| `swift` | `swift` | — |
| `tcl` | `tcl`, `tk`, `exp`, `itcl` | — |
| `textproto` | `textproto`, `txtpb`, `pbtxt` | — |
| `thrift` | `thrift` | — |
| `toml` | `toml` | `Cargo.lock` |
| `tsx` | `tsx` | — |
| `turtle` | `ttl` | — |
| `typescript` | `ts`, `mts`, `cts` | — |
| `typst` | `typ` | — |
| `vala` | `vala`, `vapi` | — |
| `vb` | `vb`, `vbs`, `bas` | — |
| `verilog` | `v`, `sv`, `svh`, `vh` | — |
| `vhdl` | `vhd`, `vhdl` | — |
| `vim` | `vim` | `.vimrc`, `vimrc` |
| `vue` | `vue` | — |
| `wat` | `wat`, `wast` | — |
| `wgsl` | `wgsl` | — |
| `xml` | `xml`, `plist`, `svg`, `xsd`, `xsl`, `rss`, `csproj`, `xaml` | — |
| `yaml` | `yml`, `yaml` | — |
| `zig` | `zig` | — |

## Behavior and limits

`crayon.Languages()` is authoritative and the table above is only a snapshot. Callers should prefer `Name()`, `Extensions()`, and `Filenames()` over reading table data directly, and should treat returned slices as fresh copies.

The two `php` entries are intentional. Use `Lookup("php")` for standalone PHP code and `Detect("index.php", "")` or `Lookup("phtml")` for HTML-embedded PHP pages; `Detect` and `DetectContent` preserve this distinction when a path ends in `.php` or `.phtml`.

Path detection handles exact filenames, extensions, filename conventions, overloaded extensions, shebangs, headers, and modelines, while `DetectCandidates` returns ranked scores and reasons. See [package crayon detection](/docs/api/core/crayon#detection-and-lookup) for the scoring table and disambiguation rules.

## Related pages

For detection functions, cursors, and scanning APIs, read [package crayon](/docs/api/core/crayon#detection-and-lookup) and the [API Reference](/docs/api). For a guided tour of language lookup and detection, see the [Languages tutorial](/docs/tutorial/fundamentals/languages); for design context, see [Architecture & Design](/docs/api/architecture) and [Internals & Benchmarks](/docs/api/internals/internals).
