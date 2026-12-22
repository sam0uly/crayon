---
slug: tutorial-codecat-layers
title: "Adding tree-sitter and LSP layers"
summary: "Replace layers.go and add ts.go and lsp.go so codecat can parse with tree-sitter, highlight captures, show syntax issues, run an auto-detected language server, and display diagnostics and semantic tokens."
---

## Goal

Turn the `T` and `L` keys in `codecat` into real optional layers. Tree-sitter adds parsing, an S-expression AST, syntax issues, and capture highlighting. LSP starts an installed language server, sends changes, and shows diagnostics and semantic tokens. Crayon remains the lexical layer and wins colors while enabled.

## What you'll change

Replace `layers.go` with the complete version below and add `ts.go` and `lsp.go`. `main.go`, `editor.go`, and `model.go` do not change because `model.go` already delegates layer work to the `layers` type. Add `github.com/odvcencio/gotreesitter v0.59.0` to `go.mod` and run `go mod tidy`.

The tree-sitter layer is independent of Crayon and LSP. `detectTSGrammar` tries the path, a line-1 shebang, the Crayon language name, then `"x"` plus each registered extension. Pressing `T` parses with a 3-second timeout, walks at most 20,000 nodes and 100 issues, and highlights with another 3-second timeout. An `ERROR` node becomes `syntax error`; a `MISSING` node becomes `missing <type>`, with 0-based `StartPoint` coordinates shown one-based. Capture names split at the first `.`, and unknown captures map to `Plain`. Tree-sitter colors require Crayon off and a grammar. The `A` panel shows the S-expression truncated at 2,000 bytes; the `D` panel shows issues, `tree-sitter: none`, or a no-grammar notice. There is no tree-sitter outline. Turning `T` off releases the tree, and edits reparse while the layer is on.

The LSP layer is intentionally narrow. It talks to an installed language server over standard input and output using JSON-RPC 2.0 with `Content-Length` framing. `lspServerTable` maps common languages to server commands such as `gopls`, `rust-analyzer`, `clangd`, `typescript-language-server`, `pyright-langserver` and `pylsp`, `bash-language-server`, `lua-language-server`, `yaml-language-server`, `solargraph`, and `jdtls`; `exec.LookPath` picks the first available command. Language IDs are Crayon names except `tsx` (`typescriptreact`), `shell` (`shellscript`), and a nil language (`plaintext`).

Startup sends `initialize` with a 5-second timeout and advertises diagnostics, full-text sync, and semantic tokens using `semantic.DefaultLegend()`. Semantic support is accepted when the server's `full` capability is `true` or an object, and the client stores the server's token type names. It then sends `initialized` and `textDocument/didOpen`. Each edit sends full-text `textDocument/didChange` with an incremented version; the client never sends `didSave`. Semantic tokens refresh asynchronously after open and changes, and `S` requests a refresh. `publishDiagnostics` for other URIs is ignored. Severity 1–4 displays as error, warning, info, or hint; values at or below 0 display diagnostic, and above 4 display hint. The diagnostics panel prints the server's UTF-16 `character+1` position unconverted and truncates by panel height.

The LSP layer converts UTF-16 token positions to byte spans, counts supplementary runes as two units, and ignores modifiers. Mapping is limited to the types in `semanticClasses`: keywords, types, namespaces, functions, strings, numbers, comments, operators, properties, macros, modifiers, decorators, labels, and regular expressions. Other server types, including `variable` and `parameter`, render plain. The semantic panel shows Crayon's encoder output when Crayon is on, the server's tokens when LSP is connected, or both. Turning `L` off detaches and closes the client through a command; updates arrive asynchronously and never block `Update`. Closing sends `shutdown` and `exit` with a 1-second timeout, then kills if needed; startup failures abort with a notice. Fallback notices include `lsp: no language detected`, `lsp: no server mapping for <lang>`, `lsp: no server found for <lang> (tried ...)`, `lsp: cannot start <bin>: ...`, and `lsp: connection closed`. The layer does not implement completion, hover, go-to-definition, rename, or refactoring.

Colors follow **Crayon > tree-sitter > LSP > plain**. Turning Crayon off with `C` lets tree-sitter captures or LSP tokens show; otherwise the buffer is plain. With Crayon on, the outline and semantic panel stay available, diagnostics merge tree-sitter and LSP results, and the AST panel remains tree-sitter only. The status bar shows the grammar name or `no-grammar` after `T:`, and the server name, `<server>/starting`, or `off` after `L:`. After enabling tree-sitter with a running `gopls`, for example, it reads `testdata/sample.go 1:1 NORMAL | C:on T:go L:gopls | color:crayon | ...`.

## Code

Update the dependency block in `go.mod` and run `go mod tidy`:

```diff title="go.mod (diff)"
 require (
 	charm.land/bubbletea/v2 v2.3.0
+	github.com/odvcencio/gotreesitter v0.59.0
 	samouly.fun/crayon v0.0.0
 )
```

Replace `layers.go` with the complete integration below.

```go title="layers.go"
package main

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"samouly.fun/crayon"
	"samouly.fun/crayon/semantic"
)

// layers owns the optional tree-sitter and LSP integrations. Model calls
// these methods without knowing which layers are active.
type layers struct {
	autoTS, autoLSP bool
	ts              tsState
	client          *lspClient
	lspStarting     string
}

func (l *layers) setup(m *Model, autoTS, autoLSP bool) {
	l.autoTS, l.autoLSP = autoTS, autoLSP
}

func (l *layers) init(m *Model) tea.Cmd {
	if l.autoTS {
		l.ts.enable(m)
		m.notice = l.ts.report(m)
	}
	if l.autoLSP {
		return l.beginLSP(m)
	}
	return nil
}

func (l *layers) beginLSP(m *Model) tea.Cmd {
	e := m.e
	if e.lang == nil {
		m.notice = "lsp: no language detected"
		return nil
	}
	srv, ok, tried := detectLSP(e.lang.Name())
	if len(tried) == 0 {
		m.notice = fmt.Sprintf("lsp: no server mapping for %s", e.lang.Name())
		return nil
	}
	if !ok {
		m.notice = fmt.Sprintf("lsp: no server found for %s (tried %s)", e.lang.Name(), strings.Join(tried, ", "))
		return nil
	}
	abs, err := filepath.Abs(e.path)
	if err != nil {
		abs = e.path
	}
	langID, src, root := lspLanguageID(e.lang), e.source(), filepath.Dir(abs)
	l.lspStarting, m.notice = srv.Name, "lsp: starting "+srv.Name
	return func() tea.Msg {
		c, err := startLSP(srv, root, abs, langID, src, lspStartTimeout)
		if err != nil {
			err = fmt.Errorf("cannot start %s: %w", srv.Name, err)
		}
		return lspStartMsg{client: c, err: err}
	}
}

func (l *layers) update(m *Model, msg tea.Msg) (bool, tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case lspStartMsg:
		l.lspStarting = ""
		if msg.err != nil {
			m.notice = "lsp: " + msg.err.Error()
			if msg.client != nil {
				c := msg.client
				return true, m, func() tea.Msg { c.Close(); return nil }
			}
			return true, m, nil
		}
		if msg.client == nil {
			m.notice = "lsp: start failed"
			return true, m, nil
		}
		l.client, m.notice = msg.client, "lsp: on ("+msg.client.serverName+")"
		return true, m, waitLSPUpdate(msg.client)
	case lspUpdateMsg:
		if l.client == nil || msg.client != l.client {
			return true, m, nil
		}
		if msg.closed {
			c := l.client
			l.client, l.lspStarting, m.notice = nil, "", "lsp: connection closed"
			return true, m, func() tea.Msg { c.Close(); return nil }
		}
		return true, m, waitLSPUpdate(l.client)
	}
	return false, m, nil
}

func (l *layers) changed(m *Model) {
	if l.ts.Enabled {
		l.ts.parse(m)
	}
	if l.client != nil {
		_ = l.client.DidChange(m.e.source())
	}
}

func (l *layers) close(m *Model) {
	l.ts.release()
	if l.client != nil {
		l.client.Close()
		l.client = nil
	}
}

func (l *layers) toggleTS(m *Model) {
	if l.ts.Enabled {
		l.ts.disable()
		m.notice = "tree-sitter: off"
		return
	}
	l.ts.enable(m)
	m.notice = l.ts.report(m)
}

func (l *layers) toggleLSP(m *Model) tea.Cmd {
	if l.client != nil {
		c := l.client
		l.client, l.lspStarting, m.notice = nil, "", "lsp: off"
		return func() tea.Msg { c.Close(); return nil }
	}
	if l.lspStarting != "" {
		m.notice = "lsp: already starting " + l.lspStarting
		return nil
	}
	return l.beginLSP(m)
}

func (l *layers) refreshSemantic(m *Model) tea.Cmd {
	if l.client != nil && l.client.semanticSupported {
		return semanticRefreshCmd(l.client)
	}
	return nil
}

func (l *layers) status(m *Model) (string, string) {
	ts, lsp := "off", "off"
	if l.ts.Enabled {
		ts = "no-grammar"
		if l.ts.Entry != nil {
			ts = l.ts.Entry.Name
		}
	}
	if l.lspStarting != "" {
		lsp = l.lspStarting + "/starting"
	} else if l.client != nil {
		lsp = l.client.serverName
	}
	return ts, lsp
}

func (l *layers) colorSource(m *Model) string {
	if m.layerCrayon {
		return "crayon"
	}
	if l.ts.Enabled && l.ts.Entry != nil {
		return "ts"
	}
	if l.client != nil {
		if toks, _ := l.client.SemanticSnapshot(); len(toks) > 0 {
			return "lsp"
		}
	}
	return "plain"
}

func (l *layers) spans(m *Model) [][]crayon.Span {
	switch l.colorSource(m) {
	case "crayon":
		return m.e.crayonSpans()
	case "ts":
		return l.ts.lineSpans(m.e.lines)
	case "lsp":
		toks, types := l.client.SemanticSnapshot()
		return lspLineSpans(toks, types, m.e.lines)
	}
	return nil
}

func (l *layers) panel(m *Model, name string) (string, []string, bool) {
	switch name {
	case "semantic":
		return l.semanticPanel(m)
	case "diagnostics":
		return l.diagnosticsPanel(m)
	case "ast":
		return l.astPanel(m)
	}
	return "", nil, false
}

func (l *layers) semanticPanel(m *Model) (string, []string, bool) {
	e := m.e
	var parts, lines []string
	if m.layerCrayon {
		parts = append(parts, "crayon")
		legend := semantic.DefaultLegend()
		data, err := semantic.EncodeLSP(e.lang, e.source(), legend)
		if err != nil {
			lines = append(lines, "crayon error: "+err.Error())
		} else {
			lines = append(lines, fmt.Sprintf("crayon language=%s tokens=%d legend=%d types/%d modifiers",
				langLabel(e.lang), len(data)/5, len(legend.TokenTypes), len(legend.TokenModifiers)))
			lines = append(lines, decodeTokens("  ", data, legend.TokenTypes, 10)...)
		}
	}
	if l.client != nil {
		parts = append(parts, "lsp")
		srv := l.client.serverName
		toks, types := l.client.SemanticSnapshot()
		switch {
		case !l.client.semanticSupported:
			lines = append(lines, fmt.Sprintf("lsp %s: semantic tokens not supported", srv))
		case len(toks) == 0:
			lines = append(lines, fmt.Sprintf("lsp %s: no semantic tokens yet (press S to refresh)", srv))
		default:
			lines = append(lines, fmt.Sprintf("lsp %s tokens=%d legend=%d types", srv, len(toks)/5, len(types)))
			lines = append(lines, decodeTokens("  lsp ", toks, types, 10)...)
		}
	}
	if len(parts) == 0 {
		return "semantic (unavailable)", []string{"enable Crayon (C) or LSP (L) to see semantic tokens."}, true
	}
	return "semantic (" + strings.Join(parts, "+") + ")", lines, true
}

var severityNames = [...]string{"diagnostic", "error", "warning", "info", "hint"}

func lspSeverityName(sev int) string { return severityNames[min(max(sev, 0), 4)] }

func (l *layers) diagnosticsPanel(m *Model) (string, []string, bool) {
	e := m.e
	var parts, lines []string
	if l.ts.Enabled {
		parts = append(parts, fmt.Sprintf("tree-sitter %d", len(l.ts.Issues)))
		if l.ts.Entry == nil {
			lines = append(lines, "tree-sitter: no grammar for "+e.pathLabel())
		}
		if l.ts.ParseErr != nil {
			lines = append(lines, "tree-sitter parse error: "+l.ts.ParseErr.Error())
		}
		if l.ts.Entry != nil && len(l.ts.Issues) == 0 {
			lines = append(lines, "tree-sitter: none")
		}
		for _, is := range l.ts.Issues {
			lines = append(lines, fmt.Sprintf("tree-sitter error %d:%d %s", is.Line+1, is.Col+1, is.Message))
		}
	}
	if l.client != nil {
		diags := l.client.Diagnostics()
		parts = append(parts, fmt.Sprintf("lsp %d", len(diags)))
		if len(diags) == 0 {
			lines = append(lines, fmt.Sprintf("lsp (%s): none", l.client.serverName))
		}
		for _, d := range diags {
			lines = append(lines, fmt.Sprintf("lsp %s %d:%d %s", lspSeverityName(d.Severity), d.Range.Start.Line+1, d.Range.Start.Character+1, strings.TrimSpace(d.Message)))
		}
	}
	if len(parts) == 0 {
		return "diagnostics (unavailable)", []string{"enable tree-sitter (T) or LSP (L)."}, true
	}
	return "diagnostics (" + strings.Join(parts, ", ") + ")", lines, true
}

func (l *layers) astPanel(m *Model) (string, []string, bool) {
	e := m.e
	if !l.ts.Enabled {
		return "ast (tree-sitter: off)", []string{"enable tree-sitter (T)."}, true
	}
	if l.ts.Entry == nil {
		return "ast (tree-sitter)", []string{"no grammar available for " + e.pathLabel()}, true
	}
	title := "ast (tree-sitter: " + l.ts.Entry.Name + ")"
	if l.ts.ParseErr != nil {
		return title, []string{"parse error: " + l.ts.ParseErr.Error()}, true
	}
	sexpr := l.ts.sexpr()
	if sexpr == "" {
		return title, []string{"no parse tree"}, true
	}
	if len(sexpr) > 2000 {
		sexpr = sexpr[:2000] + " ... (truncated)"
	}
	return title, []string{sexpr}, true
}
```

Add `ts.go` for the optional tree-sitter layer.

```go title="ts.go"
package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/odvcencio/gotreesitter"
	"github.com/odvcencio/gotreesitter/grammars"
	"samouly.fun/crayon"
)

type tsIssue struct {
	Line, Col, StartByte, End int
	Message                   string
}

// tsState holds the optional tree-sitter layer: parse tree, syntax issues,
// and capture-based highlight ranges. It works independently of Crayon.
type tsState struct {
	Enabled     bool
	Entry       *grammars.LangEntry
	Tree        *gotreesitter.Tree
	Highlighter *gotreesitter.Highlighter
	Highlights  []gotreesitter.HighlightRange
	Issues      []tsIssue
	ParseErr    error
}

func detectTSGrammar(path string, lang *crayon.Language, firstLine string) *grammars.LangEntry {
	if e := grammars.DetectLanguage(path); e != nil {
		return e
	}
	if firstLine != "" {
		if e := grammars.DetectLanguageByShebang(firstLine); e != nil {
			return e
		}
	}
	if lang == nil {
		return nil
	}
	if e := grammars.DetectLanguageByName(lang.Name()); e != nil {
		return e
	}
	for _, ext := range lang.Extensions() {
		if e := grammars.DetectLanguage("x" + ext); e != nil {
			return e
		}
	}
	return nil
}

func (t *tsState) release() {
	if t.Tree != nil {
		t.Tree.Release()
	}
	t.Tree, t.Issues, t.Highlights, t.ParseErr = nil, nil, nil, nil
}

func (t *tsState) detect(m *Model) {
	first := ""
	if len(m.e.lines) > 0 {
		first = m.e.lines[0]
	}
	entry := detectTSGrammar(m.e.path, m.e.lang, first)
	if entry != t.Entry {
		t.release()
		t.Entry, t.Highlighter = entry, nil
	}
}

func (t *tsState) enable(m *Model) {
	t.Enabled = true
	if t.Entry == nil {
		t.detect(m)
	}
	t.parse(m)
}

func (t *tsState) disable() {
	t.Enabled = false
	t.release()
}

func (t *tsState) parse(m *Model) {
	if !t.Enabled || t.Entry == nil {
		t.release()
		return
	}
	t.release()
	src := m.e.source()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	tree, err := t.Entry.ParseContext(ctx, []byte(src))
	if err != nil {
		if tree != nil {
			tree.Release()
		}
		t.ParseErr = err
		return
	}
	t.Tree = tree
	if tree == nil {
		return
	}
	visited := 0
	collectTSIssues(tree.RootNode(), t.Entry.Language(), &t.Issues, &visited)
	if t.Highlighter == nil {
		t.Highlighter, err = t.Entry.NewHighlighter(gotreesitter.WithHighlighterTimeoutMicros(3_000_000))
	}
	if err == nil && t.Highlighter != nil {
		t.Highlights = t.Highlighter.Highlight([]byte(src))
	}
}

func collectTSIssues(n *gotreesitter.Node, lang *gotreesitter.Language, issues *[]tsIssue, visited *int) {
	if n == nil || *visited >= 20000 || len(*issues) >= 100 {
		return
	}
	*visited++
	if n.IsError() || n.IsMissing() {
		start, msg := n.StartPoint(), "syntax error"
		if n.IsMissing() {
			msg = "missing " + n.Type(lang)
		}
		*issues = append(*issues, tsIssue{int(start.Row), int(start.Column), int(n.StartByte()), int(n.EndByte()), msg})
	}
	for i := 0; i < n.ChildCount(); i++ {
		collectTSIssues(n.Child(i), lang, issues, visited)
	}
}

func (t *tsState) sexpr() string {
	if t.Tree == nil || t.Entry == nil {
		return ""
	}
	if root := t.Tree.RootNode(); root != nil {
		return root.SExpr(t.Entry.Language())
	}
	return ""
}

func (t *tsState) report(m *Model) string {
	if t.Entry == nil {
		return "tree-sitter: on (no grammar for " + m.e.pathLabel() + ")"
	}
	s := fmt.Sprintf("tree-sitter: on (%s, %d error(s))", t.Entry.Name, len(t.Issues))
	if t.ParseErr != nil {
		s += " parse-error=" + t.ParseErr.Error()
	}
	return s
}

var captureClasses = map[string]crayon.Class{
	"keyword": crayon.Keyword, "conditional": crayon.Keyword, "repeat": crayon.Keyword, "include": crayon.Keyword, "exception": crayon.Keyword,
	"preproc": crayon.Keyword, "define": crayon.Keyword, "storageclass": crayon.Keyword, "modifier": crayon.Keyword,
	"type": crayon.Type, "constructor": crayon.Type, "structure": crayon.Type, "namespace": crayon.Type,
	"function": crayon.Function, "method": crayon.Function, "string": crayon.String, "character": crayon.String, "escape": crayon.String,
	"number": crayon.Number, "integer": crayon.Number, "float": crayon.Number, "constant": crayon.Constant, "boolean": crayon.Constant,
	"comment": crayon.Comment, "operator": crayon.Operator, "punctuation": crayon.Punct, "delimiter": crayon.Punct, "bracket": crayon.Punct,
	"special": crayon.Punct, "tag": crayon.Tag, "attribute": crayon.Attribute, "decorator": crayon.Attribute, "property": crayon.Property,
	"field": crayon.Property, "label": crayon.Label, "regexp": crayon.Regex, "regex": crayon.Regex, "builtin": crayon.Builtin,
}

func classForCapture(cap string) crayon.Class {
	cap, _, _ = strings.Cut(cap, ".")
	return captureClasses[cap]
}

func (t *tsState) lineSpans(lines []string) [][]crayon.Span {
	if !t.Enabled || len(t.Highlights) == 0 || len(lines) == 0 {
		return nil
	}
	out := make([][]crayon.Span, len(lines))
	starts := make([]int, len(lines)+1)
	for i, line := range lines {
		starts[i+1] = starts[i] + len(line) + 1
	}
	ri := 0
	for i, line := range lines {
		ls, le := starts[i], starts[i]+len(line)
		for ri < len(t.Highlights) && int(t.Highlights[ri].EndByte) <= ls {
			ri++
		}
		for j := ri; j < len(t.Highlights) && int(t.Highlights[j].StartByte) < le; j++ {
			h := t.Highlights[j]
			s, e := max(int(h.StartByte), ls), min(int(h.EndByte), le)
			if s >= e {
				continue
			}
			if cls := classForCapture(h.Capture); cls != crayon.Plain {
				out[i] = append(out[i], crayon.Span{Start: int32(s - ls), End: int32(e - ls), Class: cls})
			}
		}
	}
	return out
}
```

Add `lsp.go` for the optional language-server client and its rendering helpers.

```go title="lsp.go"
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"samouly.fun/crayon"
	"samouly.fun/crayon/semantic"
)

type lspCandidate struct {
	Bin  string
	Args []string
}

type lspServer struct {
	Name, Path string
	Args       []string
}

// lspServerTable maps Crayon language names to common servers. The first
// binary found with exec.LookPath wins.
var lspServerTable = map[string][]lspCandidate{
	"go": {{Bin: "gopls"}}, "rust": {{Bin: "rust-analyzer"}}, "c": {{Bin: "clangd"}}, "cpp": {{Bin: "clangd"}},
	"javascript": {{Bin: "typescript-language-server", Args: []string{"--stdio"}}},
	"typescript": {{Bin: "typescript-language-server", Args: []string{"--stdio"}}},
	"tsx":        {{Bin: "typescript-language-server", Args: []string{"--stdio"}}},
	"python":     {{Bin: "pyright-langserver", Args: []string{"--stdio"}}, {Bin: "pylsp"}},
	"shell":      {{Bin: "bash-language-server", Args: []string{"start"}}}, "bash": {{Bin: "bash-language-server", Args: []string{"start"}}},
	"lua": {{Bin: "lua-language-server"}}, "yaml": {{Bin: "yaml-language-server", Args: []string{"--stdio"}}},
	"ruby": {{Bin: "solargraph", Args: []string{"stdio"}}}, "java": {{Bin: "jdtls"}},
}

var lookPath = exec.LookPath

const lspStartTimeout = 5 * time.Second

func detectLSP(langName string) (lspServer, bool, []string) {
	cands := lspServerTable[strings.ToLower(langName)]
	var tried []string
	for _, c := range cands {
		tried = append(tried, c.Bin)
		if p, err := lookPath(c.Bin); err == nil {
			return lspServer{Name: c.Bin, Path: p, Args: c.Args}, true, tried
		}
	}
	return lspServer{}, false, tried
}

func lspLanguageID(lang *crayon.Language) string {
	if lang == nil {
		return "plaintext"
	}
	if id := map[string]string{"tsx": "typescriptreact", "shell": "shellscript"}[lang.Name()]; id != "" {
		return id
	}
	return lang.Name()
}

func fileURI(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	return (&url.URL{Scheme: "file", Path: filepath.ToSlash(path)}).String()
}

type lspPosition struct {
	Line, Character int
}

type lspRange struct {
	Start, End lspPosition
}

type lspDiagnostic struct {
	Range    lspRange
	Severity int
	Message  string
}

type rpcError struct {
	Code    int
	Message string
}

type rpcMessage struct {
	ID     json.RawMessage
	Method string
	Params json.RawMessage
	Result json.RawMessage
	Error  *rpcError
}

// lspClient is a small JSON-RPC 2.0 client speaking LSP over stdio with
// Content-Length framing. It tracks diagnostics and semantic tokens only.
type lspClient struct {
	cmd               *exec.Cmd
	stdin             io.WriteCloser
	writeMu           sync.Mutex
	mu                sync.Mutex
	nextID            int
	version           int
	pending           map[int]chan rpcMessage
	diagnostics       []lspDiagnostic
	tokens            []int
	tokenTypes        []string
	serverName, uri   string
	semanticSupported bool
	updates           chan struct{}
	closed            chan struct{}
	closeOnce         sync.Once
}

func startLSP(server lspServer, rootDir, docPath, langID, text string, timeout time.Duration) (*lspClient, error) {
	cmd := exec.Command(server.Path, server.Args...)
	cmd.Dir, cmd.Stderr = rootDir, io.Discard
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	c := &lspClient{cmd: cmd, stdin: stdin, pending: map[int]chan rpcMessage{}, updates: make(chan struct{}, 1), closed: make(chan struct{}), serverName: server.Name, uri: fileURI(docPath)}
	go c.readLoop(bufio.NewReader(stdout))
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	legend, rootURI := semantic.DefaultLegend(), fileURI(rootDir)
	initParams := map[string]any{
		"processId": nil, "rootUri": rootURI,
		"capabilities": map[string]any{"textDocument": map[string]any{
			"publishDiagnostics": map[string]any{}, "synchronization": map[string]any{"didSave": true},
			"semanticTokens": map[string]any{"requests": map[string]any{"full": true}, "tokenTypes": legend.TokenTypes, "tokenModifiers": legend.TokenModifiers},
		}},
	}
	raw, err := c.call(ctx, "initialize", initParams)
	if err != nil {
		c.abort()
		return nil, err
	}
	var result struct {
		Capabilities struct {
			SemanticTokensProvider *struct {
				Legend struct{ TokenTypes, TokenModifiers []string }
				Full   any
			}
		}
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		c.abort()
		return nil, fmt.Errorf("initialize response: %w", err)
	}
	if p := result.Capabilities.SemanticTokensProvider; p != nil && p.Full != nil {
		if b, ok := p.Full.(bool); !ok || b {
			c.semanticSupported = true
			c.tokenTypes = append([]string(nil), p.Legend.TokenTypes...)
		}
	}
	if err := c.notify("initialized", map[string]any{}); err != nil {
		c.abort()
		return nil, err
	}
	if err := c.notify("textDocument/didOpen", map[string]any{"textDocument": map[string]any{"uri": c.uri, "languageId": langID, "version": 1, "text": text}}); err != nil {
		c.abort()
		return nil, err
	}
	c.version = 1
	if c.semanticSupported {
		go c.refreshSemanticTokens()
	}
	return c, nil
}

func (c *lspClient) writeMessage(v any) error {
	body, err := json.Marshal(v)
	if err != nil {
		return err
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if _, err := io.WriteString(c.stdin, "Content-Length: "+strconv.Itoa(len(body))+"\r\n\r\n"); err != nil {
		return err
	}
	_, err = c.stdin.Write(body)
	return err
}

func (c *lspClient) notify(method string, params any) error {
	return c.writeMessage(map[string]any{"jsonrpc": "2.0", "method": method, "params": params})
}

func (c *lspClient) drop(id int) {
	c.mu.Lock()
	delete(c.pending, id)
	c.mu.Unlock()
}

func (c *lspClient) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	c.mu.Lock()
	c.nextID++
	id, ch := c.nextID, make(chan rpcMessage, 1)
	c.pending[id] = ch
	c.mu.Unlock()
	if err := c.writeMessage(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}); err != nil {
		c.drop(id)
		return nil, err
	}
	select {
	case msg, ok := <-ch:
		if !ok {
			return nil, errors.New("lsp: connection closed")
		}
		if msg.Error != nil {
			return nil, fmt.Errorf("lsp %s: %s", method, msg.Error.Message)
		}
		return msg.Result, nil
	case <-ctx.Done():
		c.drop(id)
		return nil, fmt.Errorf("lsp %s: %w", method, ctx.Err())
	case <-c.closed:
		return nil, errors.New("lsp: connection closed")
	}
}

func readRPCMessage(r *bufio.Reader) (rpcMessage, error) {
	length := -1
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return rpcMessage{}, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		if k, v, ok := strings.Cut(line, ":"); ok && strings.EqualFold(strings.TrimSpace(k), "Content-Length") {
			if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
				length = n
			}
		}
	}
	if length < 0 {
		return rpcMessage{}, errors.New("lsp: missing Content-Length")
	}
	body := make([]byte, length)
	if _, err := io.ReadFull(r, body); err != nil {
		return rpcMessage{}, err
	}
	var msg rpcMessage
	if err := json.Unmarshal(body, &msg); err != nil {
		return rpcMessage{}, err
	}
	return msg, nil
}

func (c *lspClient) readLoop(r *bufio.Reader) {
	defer func() {
		close(c.closed)
		c.mu.Lock()
		for id, ch := range c.pending {
			close(ch)
			delete(c.pending, id)
		}
		c.mu.Unlock()
	}()
	for {
		msg, err := readRPCMessage(r)
		if err != nil {
			return
		}
		switch {
		case len(msg.ID) > 0 && msg.Method == "":
			var id int
			if json.Unmarshal(msg.ID, &id) != nil {
				continue
			}
			c.mu.Lock()
			ch := c.pending[id]
			delete(c.pending, id)
			c.mu.Unlock()
			if ch != nil {
				ch <- msg
			}
		case len(msg.ID) > 0:
			c.answerServerRequest(msg)
		case msg.Method != "":
			c.handleNotification(msg)
		}
	}
}

func (c *lspClient) answerServerRequest(msg rpcMessage) {
	var result any
	var p struct{ Items []json.RawMessage }
	if msg.Method == "workspace/configuration" && json.Unmarshal(msg.Params, &p) == nil {
		result = make([]any, len(p.Items))
	}
	_ = c.writeMessage(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": result})
}

func (c *lspClient) handleNotification(msg rpcMessage) {
	if msg.Method != "textDocument/publishDiagnostics" {
		return
	}
	var params struct {
		URI         string
		Diagnostics []lspDiagnostic
	}
	if json.Unmarshal(msg.Params, &params) != nil || (c.uri != "" && params.URI != "" && params.URI != c.uri) {
		return
	}
	c.mu.Lock()
	c.diagnostics = append([]lspDiagnostic(nil), params.Diagnostics...)
	c.mu.Unlock()
	c.signalUpdate()
}

func (c *lspClient) signalUpdate() {
	if c.updates != nil {
		select {
		case c.updates <- struct{}{}:
		default:
		}
	}
}

func (c *lspClient) Diagnostics() []lspDiagnostic {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]lspDiagnostic(nil), c.diagnostics...)
}

func (c *lspClient) SemanticSnapshot() ([]int, []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]int(nil), c.tokens...), append([]string(nil), c.tokenTypes...)
}

func (c *lspClient) DidChange(text string) error {
	c.mu.Lock()
	c.version++
	version := c.version
	c.mu.Unlock()
	err := c.notify("textDocument/didChange", map[string]any{
		"textDocument":   map[string]any{"uri": c.uri, "version": version},
		"contentChanges": []map[string]any{{"text": text}},
	})
	if err == nil && c.semanticSupported {
		go c.refreshSemanticTokens()
	}
	return err
}

func (c *lspClient) requestSemanticTokens(ctx context.Context) ([]int, error) {
	if !c.semanticSupported {
		return nil, errors.New("server does not advertise semantic tokens")
	}
	raw, err := c.call(ctx, "textDocument/semanticTokens/full", map[string]any{"textDocument": map[string]any{"uri": c.uri}})
	if err != nil {
		return nil, err
	}
	var result struct{ Data []int }
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, err
	}
	return result.Data, nil
}

func (c *lspClient) refreshSemanticTokens() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	data, err := c.requestSemanticTokens(ctx)
	if err != nil {
		return
	}
	c.mu.Lock()
	c.tokens = append([]int(nil), data...)
	c.mu.Unlock()
	c.signalUpdate()
}

func (c *lspClient) abort() {
	if c.cmd == nil {
		return
	}
	if c.cmd.Process != nil {
		_ = c.cmd.Process.Kill()
	}
	_ = c.stdin.Close()
	select {
	case <-c.closed:
	case <-time.After(time.Second):
	}
	_ = c.cmd.Wait()
}

func (c *lspClient) Close() {
	if c == nil {
		return
	}
	c.closeOnce.Do(func() {
		if c.cmd == nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		_, _ = c.call(ctx, "shutdown", nil)
		cancel()
		_ = c.notify("exit", nil)
		_ = c.stdin.Close()
		select {
		case <-c.closed:
		case <-time.After(500 * time.Millisecond):
			if c.cmd.Process != nil {
				_ = c.cmd.Process.Kill()
			}
			select {
			case <-c.closed:
			case <-time.After(time.Second):
			}
		}
		_ = c.cmd.Wait()
	})
}

type lspStartMsg struct {
	client *lspClient
	err    error
}

type lspUpdateMsg struct {
	client *lspClient
	closed bool
}

func waitLSPUpdate(c *lspClient) tea.Cmd {
	return func() tea.Msg {
		if c == nil || c.updates == nil || c.closed == nil {
			return lspUpdateMsg{c, true}
		}
		select {
		case <-c.updates:
			return lspUpdateMsg{c, false}
		case <-c.closed:
			return lspUpdateMsg{c, true}
		}
	}
}

func semanticRefreshCmd(c *lspClient) tea.Cmd {
	return func() tea.Msg {
		c.refreshSemanticTokens()
		return nil
	}
}

var semanticClasses = map[string]crayon.Class{
	"keyword": crayon.Keyword, "type": crayon.Type, "namespace": crayon.Type, "function": crayon.Function,
	"string": crayon.String, "number": crayon.Number, "comment": crayon.Comment, "operator": crayon.Operator,
	"property": crayon.Property, "macro": crayon.Macro, "modifier": crayon.Macro, "decorator": crayon.Attribute,
	"label": crayon.Label, "regexp": crayon.Regex,
}

func utf16Col(line string, units int) int {
	u, col := 0, 0
	for _, r := range line {
		if u >= units {
			break
		}
		u += 1 + min(int(max(r-0xFFFF, 0)), 1)
		col += utf8.RuneLen(r)
	}
	return col
}

func lspLineSpans(tokens []int, types []string, lines []string) [][]crayon.Span {
	if len(tokens) < 5 || len(lines) == 0 {
		return nil
	}
	out := make([][]crayon.Span, len(lines))
	line, start := 0, 0
	for i := 0; i+4 < len(tokens); i += 5 {
		if tokens[i] == 0 {
			start += tokens[i+1]
		} else {
			line, start = line+tokens[i], tokens[i+1]
		}
		if line < 0 || line >= len(lines) || tokens[i+2] <= 0 {
			continue
		}
		text := lines[line]
		s, e, name := utf16Col(text, start), utf16Col(text, start+tokens[i+2]), ""
		if idx := tokens[i+3]; idx >= 0 && idx < len(types) {
			name = types[idx]
		}
		if cls := semanticClasses[name]; e > s && cls != crayon.Plain {
			out[line] = append(out[line], crayon.Span{Start: int32(s), End: int32(e), Class: cls})
		}
	}
	return out
}
```

## Run it

From the `codecat` module directory, add the parser dependency, tidy, and run it:

```sh title="terminal"
go get github.com/odvcencio/gotreesitter@v0.59.0
go mod tidy
go run . testdata/sample.go
go run . --treesitter --lsp --theme dracula testdata/sample.go
go run . --crayon=false --treesitter testdata/sample.go
```

Use `testdata/sample.go` from the previous chapter or a file. `T`, `L`, and `C` toggle the three layers; `A`, `D`, and `S` open the AST, diagnostics, and semantic panels; `O` shows the outline when Crayon is on. The `--treesitter` and `--lsp` flags enable optional layers at startup. If no grammar matches, `T:` shows `no-grammar` and `A` explains why; if no server is installed, pressing `L` lists the commands tried. With Crayon on, colors remain Crayon colors, so use `--crayon=false` or press `C` when comparing layers.

## Takeaways / Next

You now have the complete `codecat` editor in a clean module: buffer operations, an inline Bubble Tea view, a keybinding status bar, and three independent layers with a clear split of responsibilities. Crayon supplies fast lexical colors and lightweight structure, tree-sitter adds parsing and syntax errors, and LSP adds diagnostics and semantic tokens when a server is installed. The LSP layer is only a diagnostics and semantic-token client, and tree-sitter is optional.

Next, move to the production section for integration recipes, troubleshooting guidance, limits, and performance notes.

[Recipes and integrations →](/docs/tutorial/production/recipes)
