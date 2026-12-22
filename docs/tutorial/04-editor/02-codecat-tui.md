---
slug: tutorial-codecat-tui
title: "Building the codecat TUI"
summary: "Build a complete borderless inline Bubble Tea editor with editing modes, a keybinding status bar, Crayon highlighting, and switchable panels."
---

## Goal

Build `codecat`, a real borderless inline terminal editor. In this chapter it opens a file, supports normal and insert editing, saves and undoes changes, highlights with Crayon, shows a keybinding bar along the bottom, and opens Crayon-aware panels. The next chapter adds the optional tree-sitter and LSP layers.

## What you'll change

Create a new module named `codecat` with four Go files: `main.go`, `editor.go`, `model.go`, and `layers.go`. This chapter contains the complete source for each file. `editor.go` owns the buffer and all text edits; it does not know about Bubble Tea. `model.go` implements the Bubble Tea model, key handling, viewport, panels, and status bar. `layers.go` owns the optional layer integration; in this chapter it keeps Crayon only, and the next chapter replaces it and adds two more files.

The editor renders inline, without an alternate screen, borders, boxes, or prompt. `View` returns `tea.NewView(...)` with the window title set and `AltScreen` left off. That keeps output above a fixed block, so the terminal scrollback remains intact and `View().Content` can be tested without a terminal. The default height is 24 rows: one status row, optional panel rows, and a viewport of `max(total-1-panelRows, 1)` rows. Short files pad with `~`, and the window centers the cursor. A panel can use at most `max(height-1-3, 1)` rows and ends with `... (N more line(s))` when truncated.

The bottom row is a single bold status line, truncated to at most `width-1` runes when the width is known. It shows the file name and a `*` when dirty, the 1-based line and column, the mode, the three layer states, the active color source, and either a key hint or the active panel name plus any notice. In this chapter the status looks like `<file> <line>:<col> <MODE> | C:<on|off> T:<off|no-grammar|grammar> L:<off|server/starting|server> | color:<crayon|ts|lsp|plain> | <hint or panel> [| notice]`. With no panel, the hint reads `? help`, `C/T/L layers`, `O/S/D/A/P panels`, `i/a insert`, `s save`, and `q quit`. With a panel open, the tail becomes `panel:<name> Esc close P next`.

In normal mode, `h`, `j`, `k`, `l`, arrows, `Home`, `End`, `PgUp`, and `PgDn` move the cursor; `0` and `$` jump to line start and end; `g` and `G` jump to the first and last line. `i` enters insert mode, and `a` moves one rune right before entering it. `Enter`, `Backspace`, `Delete`, and `x` edit the buffer, and `u` restores the previous snapshot without redo. `s` or `Ctrl+S` saves; `q` or `Ctrl+C` quits. `C` toggles Crayon, while `T` and `L` report that the optional layers are not included yet; the next chapter makes them active. `O`, `S`, `D`, and `A` open the outline, semantic, diagnostics, and AST panels, `P` cycles through them, `?` toggles help, and `Esc` closes a panel. In insert mode, printable keys type text, `Enter` inserts a newline, `Backspace` and `Delete` edit, navigation keys still work, and `Esc` returns to normal mode.

Cursor positions are a 0-based line index and a 0-based rune column. Edits convert lines to `[]rune`, and undo stores a copy of the text slice together with the cursor, column, and dirty flag. Saving writes mode `0644`, preserves an existing trailing newline only, and never creates directories; a failed save becomes a notice and keeps the buffer dirty. A missing file opens as one empty line. Language detection uses `crayon.DetectContent(path, content)`, and `--lang` overrides it.

## Code

Create the module with this `go.mod`. If Crayon is a local checkout, adjust the `replace` path and run `go mod tidy`. If you fetch Crayon instead, remove the `replace` line and run `go get samouly.fun/crayon@latest` before tidying.

```go title="go.mod"
module example.com/codecat

go 1.27.3

require (
	charm.land/bubbletea/v2 v2.3.0
	samouly.fun/crayon v0.0.0
)

replace samouly.fun/crayon => /path/to/crayon
```

The entry point parses flags, opens the editor, applies an optional theme or language override, and starts the Bubble Tea program on standard input and output without the alternate screen.

```go title="main.go"
package main

import (
	"flag"
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
	"samouly.fun/crayon"
	"samouly.fun/crayon/theme"
)

func main() {
	fs := flag.NewFlagSet("codecat", flag.ContinueOnError)
	crayonOn := fs.Bool("crayon", true, "enable the Crayon highlighting and panels layer")
	tsOn := fs.Bool("treesitter", false, "enable the tree-sitter layer")
	lspOn := fs.Bool("lsp", false, "enable the LSP layer when a server is installed")
	themeName := fs.String("theme", "", "syntax theme name (for example dracula)")
	langName := fs.String("lang", "", "language name override (for example go)")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "usage: codecat [--crayon=true|false] [--treesitter] [--lsp] [--theme name] [--lang name] <file>")
		fs.PrintDefaults()
	}
	if err := fs.Parse(os.Args[1:]); err != nil {
		os.Exit(2)
	}
	if fs.NArg() != 1 {
		fs.Usage()
		os.Exit(2)
	}
	e, err := NewEditor(fs.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, "codecat:", err)
		os.Exit(1)
	}
	if *themeName != "" {
		th := theme.Lookup(*themeName)
		if th == nil {
			fmt.Fprintln(os.Stderr, "codecat: unknown theme:", *themeName)
			os.Exit(1)
		}
		e.th = th
	}
	if *langName != "" {
		lang := crayon.Lookup(*langName)
		if lang == nil {
			fmt.Fprintln(os.Stderr, "codecat: unknown language:", *langName)
			os.Exit(1)
		}
		e.setLang(lang)
	}
	m := NewModel(e, *crayonOn, *tsOn, *lspOn)
	p := tea.NewProgram(m, tea.WithInput(os.Stdin), tea.WithOutput(os.Stdout))
	if _, err := p.Run(); err != nil {
		m.Close()
		fmt.Fprintln(os.Stderr, "codecat:", err)
		os.Exit(1)
	}
	m.Close()
}
```

The editor file contains the buffer model and every text operation. It has no Bubble Tea imports or rendering code.

```go title="editor.go"
package main

import (
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"samouly.fun/crayon"
	"samouly.fun/crayon/theme"
)

type snapshot struct {
	lines  []string
	cursor int
	col    int
	dirty  bool
}

// Editor holds the buffer and performs all text edits. The cursor is a
// 0-based line index and a 0-based rune column.
type Editor struct {
	path       string
	lines      []string
	cursor     int
	col        int
	lang       *crayon.Language
	th         *theme.Theme
	trailingNL bool
	dirty      bool
	undo       []snapshot
	onChange   func()
}

func NewEditor(path string) (*Editor, error) {
	e := &Editor{path: path, th: theme.Default}
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if err == nil {
		content := string(data)
		e.trailingNL = strings.HasSuffix(content, "\n")
		e.lines = strings.Split(strings.TrimSuffix(content, "\n"), "\n")
		e.lang = crayon.DetectContent(path, content)
	} else {
		e.lines = []string{""}
		e.lang = crayon.DetectContent(path, "")
	}
	return e, nil
}

func (e *Editor) source() string { return strings.Join(e.lines, "\n") }

func (e *Editor) pathLabel() string {
	if e.path == "" {
		return "(buffer)"
	}
	return e.path
}

func langLabel(l *crayon.Language) string {
	if l == nil {
		return "plain"
	}
	return l.Name()
}

func (e *Editor) setLang(l *crayon.Language) { e.lang = l }

func (e *Editor) lineLen(line int) int {
	if line < 0 || line >= len(e.lines) {
		return 0
	}
	return utf8.RuneCountInString(e.lines[line])
}

func (e *Editor) clampCol() { e.col = min(max(e.col, 0), e.lineLen(e.cursor)) }

func (e *Editor) changed() {
	if e.onChange != nil {
		e.onChange()
	}
}

func (e *Editor) pushUndo() {
	e.undo = append(e.undo, snapshot{append([]string(nil), e.lines...), e.cursor, e.col, e.dirty})
}

func (e *Editor) moveCol(delta int) {
	if delta < 0 && e.col == 0 && e.cursor > 0 {
		e.cursor--
		e.col = e.lineLen(e.cursor)
		return
	}
	if delta > 0 && e.col == e.lineLen(e.cursor) && e.cursor < len(e.lines)-1 {
		e.cursor++
		e.col = 0
		return
	}
	e.col = max(0, min(e.col+delta, e.lineLen(e.cursor)))
}

func (e *Editor) moveLine(delta int) {
	e.cursor = max(0, min(e.cursor+delta, len(e.lines)-1))
	e.clampCol()
}

func (e *Editor) insertText(s string) {
	if s == "" {
		return
	}
	e.clampCol()
	line := []rune(e.lines[e.cursor])
	before, after := string(line[:e.col]), string(line[e.col:])
	e.pushUndo()
	parts := strings.Split(s, "\n")
	if len(parts) == 1 {
		e.lines[e.cursor] = before + s + after
		e.col += utf8.RuneCountInString(s)
	} else {
		ins := make([]string, len(parts))
		ins[0], ins[len(parts)-1] = before+parts[0], parts[len(parts)-1]+after
		copy(ins[1:], parts[1:len(parts)-1])
		e.lines = append(e.lines[:e.cursor:e.cursor], append(ins, e.lines[e.cursor+1:]...)...)
		e.cursor += len(ins) - 1
		e.col = utf8.RuneCountInString(parts[len(parts)-1])
	}
	e.dirty = true
	e.changed()
}

func (e *Editor) backspace() {
	e.clampCol()
	line := []rune(e.lines[e.cursor])
	if e.col > 0 {
		e.pushUndo()
		e.lines[e.cursor] = string(append(line[:e.col-1], line[e.col:]...))
		e.col--
		e.dirty = true
		e.changed()
		return
	}
	if e.cursor == 0 {
		return
	}
	prev := e.cursor - 1
	e.pushUndo()
	joinCol := e.lineLen(prev)
	e.lines[prev] += e.lines[e.cursor]
	e.lines = append(e.lines[:e.cursor], e.lines[e.cursor+1:]...)
	e.cursor, e.col, e.dirty = prev, joinCol, true
	e.changed()
}

func (e *Editor) deleteForward() {
	e.clampCol()
	if e.col < e.lineLen(e.cursor) {
		e.deleteChar()
		return
	}
	if e.cursor >= len(e.lines)-1 {
		return
	}
	e.pushUndo()
	e.lines[e.cursor] += e.lines[e.cursor+1]
	e.lines = append(e.lines[:e.cursor+1], e.lines[e.cursor+2:]...)
	e.dirty = true
	e.changed()
}

func (e *Editor) deleteChar() bool {
	e.clampCol()
	if e.col >= e.lineLen(e.cursor) {
		return false
	}
	line := []rune(e.lines[e.cursor])
	e.pushUndo()
	e.lines[e.cursor] = string(append(line[:e.col], line[e.col+1:]...))
	e.dirty = true
	e.changed()
	return true
}

func (e *Editor) undoLast() bool {
	if len(e.undo) == 0 {
		return false
	}
	s := e.undo[len(e.undo)-1]
	e.undo = e.undo[:len(e.undo)-1]
	e.lines, e.cursor, e.col, e.dirty = s.lines, s.cursor, s.col, s.dirty
	e.clampCol()
	e.changed()
	return true
}

func (e *Editor) save() (string, error) {
	content := e.source()
	if e.trailingNL {
		content += "\n"
	}
	if err := os.WriteFile(e.path, []byte(content), 0o644); err != nil {
		return "", err
	}
	e.dirty = false
	return fmt.Sprintf("saved %d line(s) to %s", len(e.lines), e.path), nil
}

func (e *Editor) crayonSpans() [][]crayon.Span {
	out := make([][]crayon.Span, len(e.lines))
	sc := crayon.NewScanner(e.lang)
	var buf []crayon.Span
	for i, line := range e.lines {
		buf = sc.ScanLine(buf[:0], line)
		if len(buf) > 0 {
			out[i] = append([]crayon.Span(nil), buf...)
		}
	}
	return out
}
```

The model file wires editing keys, navigation, panels, the viewport, and the status bar. Its `layers` field delegates optional work to `layers.go`, so the next chapter can swap layers without touching this file.

```go title="model.go"
package main

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"samouly.fun/crayon/fold"
	"samouly.fun/crayon/format/ansi"
)

const defaultHeight, minViewport, pageRows = 24, 3, 20

type editMode uint8

const (
	modeNormal editMode = iota
	modeInsert
)

func (m editMode) modeName() string { return [...]string{"NORMAL", "INSERT"}[m] }

// Model is the Bubble Tea model: editor state, key handling, panels, and the
// bottom status bar. Borderless inline output comes from leaving AltScreen off.
type Model struct {
	e           *Editor
	mode        editMode
	panel       string
	notice      string
	layerCrayon bool
	layers      layers
	width       int
	height      int
}

func NewModel(e *Editor, crayonOn, tsOn, lspOn bool) *Model {
	m := &Model{e: e, layerCrayon: crayonOn}
	e.onChange = func() { m.layers.changed(m) }
	m.layers.setup(m, tsOn, lspOn)
	return m
}

func (m *Model) Init() tea.Cmd { return m.layers.init(m) }
func (m *Model) Close()        { m.layers.close(m) }

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if handled, model, cmd := m.layers.update(m, msg); handled {
		return model, cmd
	}
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyPressMsg:
		return m.handleKey(msg.Key())
	}
	return m, nil
}

func (m *Model) save() {
	msg, err := m.e.save()
	if err != nil {
		m.notice = "save failed: " + err.Error()
		return
	}
	m.notice = msg
}

func (m *Model) handleKey(k tea.Key) (tea.Model, tea.Cmd) {
	if k.Mod&tea.ModCtrl != 0 {
		switch k.Code {
		case 'c', 'C':
			return m, tea.Quit
		case 's', 'S':
			m.save()
		}
		return m, nil
	}
	if m.mode == modeInsert {
		return m.handleInsertKey(k)
	}
	return m.handleNormalKey(k)
}

func printableKey(k tea.Key) string {
	if k.Mod&(tea.ModCtrl|tea.ModAlt|tea.ModMeta) != 0 {
		return ""
	}
	if k.Text != "" {
		return k.Text
	}
	if k.Code >= 32 && k.Code <= unicode.MaxRune && k.Code != 0x7f {
		return string(k.Code)
	}
	return ""
}

var navActions = map[rune]func(*Editor){
	tea.KeyUp: func(e *Editor) { e.moveLine(-1) }, tea.KeyDown: func(e *Editor) { e.moveLine(1) },
	tea.KeyLeft: func(e *Editor) { e.moveCol(-1) }, tea.KeyRight: func(e *Editor) { e.moveCol(1) },
	tea.KeyHome: func(e *Editor) { e.col = 0 }, tea.KeyEnd: func(e *Editor) { e.col = e.lineLen(e.cursor) },
	tea.KeyPgUp: func(e *Editor) { e.moveLine(-pageRows) }, tea.KeyPgDown: func(e *Editor) { e.moveLine(pageRows) },
}

func (m *Model) handleNav(k tea.Key) bool {
	f := navActions[k.Code]
	if f == nil {
		return false
	}
	f(m.e)
	return true
}

func (m *Model) handleInsertKey(k tea.Key) (tea.Model, tea.Cmd) {
	if m.handleNav(k) {
		return m, nil
	}
	switch k.Code {
	case tea.KeyEsc:
		m.mode = modeNormal
	case tea.KeyEnter, tea.KeyKpEnter:
		m.e.insertText("\n")
	case tea.KeyBackspace:
		m.e.backspace()
	case tea.KeyDelete:
		m.e.deleteForward()
	default:
		if s := printableKey(k); s != "" {
			m.e.insertText(s)
		}
	}
	return m, nil
}

func (m *Model) handleNormalKey(k tea.Key) (tea.Model, tea.Cmd) {
	e := m.e
	if m.handleNav(k) {
		return m, nil
	}
	switch k.Code {
	case tea.KeyEsc:
		m.panel = ""
		return m, nil
	case tea.KeyEnter, tea.KeyKpEnter:
		e.insertText("\n")
		return m, nil
	case tea.KeyBackspace:
		e.backspace()
		return m, nil
	case tea.KeyDelete:
		e.deleteForward()
		return m, nil
	}
	key := printableKey(k)
	switch key {
	case "i":
		m.mode, m.panel = modeInsert, ""
	case "a":
		e.col = min(e.col+1, e.lineLen(e.cursor))
		m.mode, m.panel = modeInsert, ""
	case "h":
		e.moveCol(-1)
	case "j":
		e.moveLine(1)
	case "k":
		e.moveLine(-1)
	case "l":
		e.moveCol(1)
	case "0":
		e.col = 0
	case "$":
		e.col = e.lineLen(e.cursor)
	case "g":
		e.cursor, e.col = 0, 0
	case "G":
		e.cursor = len(e.lines) - 1
		e.clampCol()
	case "x":
		e.deleteChar()
	case "u":
		if e.undoLast() {
			m.notice = "undo"
		} else {
			m.notice = "nothing to undo"
		}
	case "s":
		m.save()
	case "q":
		return m, tea.Quit
	case "C":
		m.layerCrayon = !m.layerCrayon
		m.notice = map[bool]string{true: "crayon: on", false: "crayon: off"}[m.layerCrayon]
	case "T":
		m.layers.toggleTS(m)
	case "L":
		return m, m.layers.toggleLSP(m)
	case "?":
		if m.panel == "help" {
			m.panel = ""
		} else {
			m.panel = "help"
		}
		m.notice = ""
	case "S":
		m.panel, m.notice = "semantic", ""
		return m, m.layers.refreshSemantic(m)
	case "D":
		m.panel, m.notice = "diagnostics", ""
	case "A":
		m.panel, m.notice = "ast", ""
	case "O":
		m.panel, m.notice = "outline", ""
	case "P":
		m.cyclePanel()
		m.notice = ""
	}
	return m, nil
}

var nextPanel = map[string]string{
	"": "outline", "outline": "semantic", "semantic": "diagnostics",
	"diagnostics": "ast", "ast": "help", "help": "",
}

func (m *Model) cyclePanel() { m.panel = nextPanel[m.panel] }

func crayonUnavailable(name string) (string, []string) {
	return name + " (crayon off)", []string{"Crayon layer is off; press C to enable."}
}

func (m *Model) helpLines() []string {
	return []string{
		"normal: i/a insert, Esc normal; arrows/hjkl Home/End PgUp/PgDn g/G; Enter Backspace Delete x; u undo; s or Ctrl+S save; q/Ctrl+C quit",
		"insert: printable text, Enter newline, Backspace/Delete, arrows/Home/End/PgUp/PgDn, Esc normal",
		"layers: C/T/L toggle Crayon, tree-sitter, LSP; colors follow Crayon > tree-sitter > LSP > plain",
		"panels: O outline, S semantic, D diagnostics, A AST, P next, ? help, Esc close",
		fmt.Sprintf("file: %s  language: %s  theme: %s", m.e.pathLabel(), langLabel(m.e.lang), m.e.th.Name()),
	}
}

func (m *Model) panelData() (string, []string) {
	e := m.e
	switch m.panel {
	case "help":
		return "help (keybindings)", m.helpLines()
	case "outline":
		if !m.layerCrayon {
			return crayonUnavailable("outline")
		}
		return "outline (crayon)", outlineLines(e)
	case "semantic", "diagnostics", "ast":
		if title, lines, ok := m.layers.panel(m, m.panel); ok {
			return title, lines
		}
	}
	return "", nil
}

func (m *Model) screenHeight() int {
	if m.height > 0 {
		return m.height
	}
	return defaultHeight
}

func (m *Model) panelForView() (string, []string, int) {
	if m.panel == "" {
		return "", nil, 0
	}
	title, lines := m.panelData()
	maxRows := max(m.screenHeight()-1-minViewport, 1)
	if 1+len(lines) > maxRows {
		if maxRows == 1 {
			lines = nil
		} else {
			keep := min(max(maxRows-2, 0), len(lines))
			lines = append(append([]string(nil), lines[:keep]...), fmt.Sprintf("... (%d more line(s))", len(lines)-keep))
		}
	}
	return title, lines, 1 + len(lines)
}

func (m *Model) renderViewport(b *strings.Builder, rows int) {
	e := m.e
	start := max(0, min(e.cursor-rows/2, len(e.lines)-rows))
	width := max(len(strconv.Itoa(len(e.lines))), 1)
	spans := m.layers.spans(m)
	formatter := ansi.New(ansi.Options{Theme: e.th})
	for row := 0; row < rows; row++ {
		if row > 0 {
			b.WriteByte('\n')
		}
		lineNo := start + row
		if lineNo >= len(e.lines) {
			fmt.Fprintf(b, "  %*s ", width, "~")
			continue
		}
		fmt.Fprintf(b, "%s %*d ", map[bool]string{true: ">", false: " "}[lineNo == e.cursor], width, lineNo+1)
		rendered := e.lines[lineNo]
		if len(spans) > lineNo && len(spans[lineNo]) > 0 {
			var rb strings.Builder
			_ = formatter.FormatLine(&rb, rendered, spans[lineNo])
			rendered = rb.String()
		}
		if lineNo == e.cursor {
			rendered = overlayCursor(rendered, e.col)
		}
		b.WriteString(rendered)
	}
}

func overlayCursor(s string, col int) string {
	var b strings.Builder
	runeIdx, inserted := 0, false
	for i := 0; i < len(s); {
		if s[i] == 0x1b {
			j := i + 2
			for j < len(s) && s[j] != 'm' {
				j++
			}
			j = min(j+1, len(s))
			b.WriteString(s[i:j])
			i = j
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if !inserted && runeIdx == col {
			b.WriteString("\x1b[7m")
			b.WriteRune(r)
			b.WriteString("\x1b[27m")
			inserted = true
		} else {
			b.WriteString(s[i : i+size])
		}
		runeIdx++
		i += size
	}
	if !inserted {
		b.WriteString("\x1b[7m \x1b[27m")
	}
	return b.String()
}

func (m *Model) statusLine() string {
	e := m.e
	name := e.pathLabel()
	if e.dirty {
		name += "*"
	}
	ts, lsp := m.layers.status(m)
	tail := "hint: ? help  C/T/L layers  O/S/D/A/P panels  i/a insert  s save  q quit"
	if m.panel != "" {
		tail = "panel:" + m.panel + "  Esc close  P next"
	}
	if m.notice != "" {
		tail += " | " + m.notice
	}
	line := fmt.Sprintf("%s %d:%d %s | C:%s T:%s L:%s | color:%s | %s",
		name, e.cursor+1, e.col+1, m.mode.modeName(),
		map[bool]string{true: "on", false: "off"}[m.layerCrayon], ts, lsp, m.layers.colorSource(m), tail)
	if m.width > 0 {
		if r := []rune(line); len(r) > m.width {
			line = string(r[:max(m.width-1, 1)])
		}
	}
	return "\x1b[1m" + line + "\x1b[0m"
}

func (m *Model) View() tea.View {
	total := m.screenHeight()
	title, panelLines, panelRows := m.panelForView()
	var b strings.Builder
	m.renderViewport(&b, max(total-1-panelRows, 1))
	if panelRows > 0 {
		b.WriteString("\n\x1b[1m" + title + "\x1b[0m")
		for _, line := range panelLines {
			b.WriteByte('\n')
			b.WriteString(line)
		}
	}
	b.WriteByte('\n')
	b.WriteString(m.statusLine())
	v := tea.NewView(b.String())
	v.WindowTitle = "codecat"
	return v
}

func decodeTokens(prefix string, data []int, types []string, limit int) []string {
	var out []string
	line, start := 0, 0
	for i := 0; i+4 < len(data) && i/5 < limit; i += 5 {
		if data[i] == 0 {
			start += data[i+1]
		} else {
			line, start = line+data[i], data[i+1]
		}
		name := "?"
		if idx := data[i+3]; idx >= 0 && idx < len(types) {
			name = types[idx]
		}
		out = append(out, fmt.Sprintf("%sline=%d col=%d len=%d type=%s mods=0x%x", prefix, line+1, start+1, data[i+2], name, data[i+4]))
	}
	return out
}

func outlineLines(e *Editor) []string {
	items := fold.Outline(e.lang, e.source())
	if len(items) == 0 {
		return []string{"(none)"}
	}
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, fmt.Sprintf("%s%s %s (line %d)", strings.Repeat("  ", it.Depth), it.Kind, it.Name, it.Line+1))
	}
	return out
}
```

In this chapter `layers.go` owns only the Crayon path. It resolves spans through the editor, reports `T:off` and `L:off`, renders the semantic panel through Crayon's encoder, and explains that the optional layers arrive next. The next chapter replaces this file completely.

```go title="layers.go"
package main

import (
	"fmt"
	"samouly.fun/crayon"
	"samouly.fun/crayon/semantic"

	tea "charm.land/bubbletea/v2"
)

// layers owns the optional tree-sitter and LSP integrations. This core
// version keeps Crayon only; the layers chapter replaces this file.
type layers struct {
	autoTS, autoLSP bool
}

func (l *layers) setup(m *Model, autoTS, autoLSP bool) { l.autoTS, l.autoLSP = autoTS, autoLSP }

func (l *layers) init(m *Model) tea.Cmd {
	if l.autoTS {
		m.notice = "tree-sitter: added in the optional layers chapter"
	}
	if l.autoLSP {
		m.notice = "lsp: added in the optional layers chapter"
	}
	return nil
}

func (l *layers) update(m *Model, msg tea.Msg) (bool, tea.Model, tea.Cmd) { return false, m, nil }
func (l *layers) changed(m *Model)                                        {}
func (l *layers) close(m *Model)                                          {}

func (l *layers) toggleTS(m *Model) {
	m.notice = "tree-sitter: added in the optional layers chapter"
}

func (l *layers) toggleLSP(m *Model) tea.Cmd {
	m.notice = "lsp: added in the optional layers chapter"
	return nil
}

func (l *layers) refreshSemantic(m *Model) tea.Cmd { return nil }

func (l *layers) status(m *Model) (string, string) { return "off", "off" }

func (l *layers) colorSource(m *Model) string {
	if m.layerCrayon {
		return "crayon"
	}
	return "plain"
}

func (l *layers) spans(m *Model) [][]crayon.Span {
	if !m.layerCrayon {
		return nil
	}
	return m.e.crayonSpans()
}

func (l *layers) panel(m *Model, name string) (string, []string, bool) {
	switch name {
	case "semantic":
		if !m.layerCrayon {
			return "semantic (unavailable)", []string{"enable Crayon (C) to see semantic tokens."}, true
		}
		legend := semantic.DefaultLegend()
		data, err := semantic.EncodeLSP(m.e.lang, m.e.source(), legend)
		if err != nil {
			return "semantic (crayon)", []string{"crayon error: " + err.Error()}, true
		}
		lines := []string{fmt.Sprintf("crayon language=%s tokens=%d legend=%d types/%d modifiers",
			langLabel(m.e.lang), len(data)/5, len(legend.TokenTypes), len(legend.TokenModifiers))}
		lines = append(lines, decodeTokens("  ", data, legend.TokenTypes, 10)...)
		return "semantic (crayon)", lines, true
	case "diagnostics":
		return "diagnostics (unavailable)", []string{"enable tree-sitter (T) or LSP (L)."}, true
	case "ast":
		return "ast (tree-sitter: off)", []string{"enable tree-sitter (T)."}, true
	}
	return "", nil, false
}
```

## Run it

Create a sample file under `testdata/` so it stays separate from the module's `main` package:

```go title="testdata/sample.go"
package main

import "fmt"

func main() {
	fmt.Println("hello from codecat")
}
```

Tidy the module and start the editor:

```sh title="terminal"
go mod tidy
go run . testdata/sample.go
```

The editor opens inline with the cursor on line 1 and the status bar at the bottom:

```text title="status bar (initial)"
testdata/sample.go 1:1 NORMAL | C:on T:off L:off | color:crayon | hint: ? help  C/T/L layers  O/S/D/A/P panels  i/a insert  s save  q quit
```

Press `?` to see the full keybinding panel, `O` to list outline items, `S` to inspect Crayon's semantic-token encoding, or `i` to edit and `s` to save. Try `C` to turn Crayon off: the colors and the outline/semantic panels become unavailable, while the status bar shows `C:off`. Press `T` or `L` and the notice explains that those layers belong to the next chapter. Quit with `q` or `Ctrl+C`.

## Takeaways / Next

You now have a complete inline editor built from four files with a clean split between buffer operations, the Bubble Tea model, and optional layers. The editor has no alternate screen, keeps the cursor visible in a centered viewport, and recomputes Crayon spans from the current buffer on each frame.

Next, replace `layers.go` and add `ts.go` and `lsp.go` to turn the `T` and `L` keys into real tree-sitter and language-server layers.

[Adding tree-sitter and LSP layers →](/docs/tutorial/editor/codecat-layers)
