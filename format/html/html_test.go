package html_test

import (
	"bytes"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"samouly.fun/crayon"
	"samouly.fun/crayon/format/html"
	"samouly.fun/crayon/theme"
)

func TestInlineStylesClassesAndCSS(t *testing.T) {
	lang := crayon.Lookup("go")
	src := "func f() int { return 1 }\n"

	inline := html.FormatString(lang, src, theme.GitHubDark)
	if !strings.Contains(inline, `<span style="color:#ff7b72;">func</span>`) {
		t.Fatalf("inline HTML missing expected keyword span: %s", inline)
	}

	classed := html.New(html.Options{
		Theme:       theme.Dracula,
		WithClasses: true,
		ClassPrefix: "hl-",
		Standalone:  true,
		LineNumbers: true,
		StartLine:   5,
	})
	out := classed.FormatString(lang, src)
	if !strings.HasPrefix(out, `<pre class="hl-pre"><code>`) || !strings.HasSuffix(out, "</code></pre>") {
		t.Fatalf("standalone wrapper malformed: %s", out)
	}
	if !strings.Contains(out, `<span class="hl-ln">5 </span>`) {
		t.Fatalf("line number missing: %s", out)
	}
	if !strings.Contains(out, `<span class="hl-kw">func</span>`) {
		t.Fatalf("class span missing: %s", out)
	}

	css := html.CSS(theme.Dracula, "hl-")
	if !strings.Contains(css, `.hl-pre { background-color:#282a36;color:#f8f8f2; }`) ||
		!strings.Contains(css, `.hl-kw { color:#ff79c6; }`) {
		t.Fatalf("CSS output unexpected:\n%s", css)
	}

	// Adversarial prefix characters must be sanitized safely.
	adv := html.New(html.Options{WithClasses: true, ClassPrefix: `"><script>`}).FormatString(lang, "return\n")
	if strings.Contains(adv, `<script>`) {
		t.Fatalf("unsanitized ClassPrefix leaked into HTML: %s", adv)
	}
}

func TestXSSEscapingNilAndClamping(t *testing.T) {
	var nilFmt *html.Formatter
	escaped := nilFmt.FormatString(nil, `<script>alert("x&y'z")</script>`)
	want := `&lt;script&gt;alert(&quot;x&amp;y&#39;z&quot;)&lt;/script&gt;`
	if escaped != want {
		t.Fatalf("escaped = %q, want %q", escaped, want)
	}

	standaloneEmpty := html.New(html.Options{Standalone: true}).FormatString(nil, "")
	if standaloneEmpty != `<pre style="background-color:#201f26;color:#ecebf0;"><code></code></pre>` {
		t.Fatalf("empty standalone HTML = %s", standaloneEmpty)
	}

	idx := crayon.IndexDocument(crayon.Lookup("go"), "const a = 2\n")
	var b1, b2 bytes.Buffer
	if err := html.New(html.Options{}).FormatTokens(&b1, "const a = 2", idx.Line(1)); err != nil {
		t.Fatalf("FormatTokens error: %v", err)
	}
	spans := crayon.Tokenize(crayon.Lookup("go"), "const a = 2\n")[0]
	if err := html.New(html.Options{}).FormatLine(&b2, "const a = 2", spans); err != nil {
		t.Fatalf("FormatLine error: %v", err)
	}
	if b1.String() != b2.String() {
		t.Fatalf("FormatTokens = %q != FormatLine = %q", b1.String(), b2.String())
	}

	var clamped bytes.Buffer
	if err := html.New(html.Options{WithClasses: true}).FormatLine(&clamped, "<a&b>", []crayon.Span{
		{Start: -2, End: 2, Class: crayon.Tag},
		{Start: 1, End: 99, Class: crayon.Keyword},
	}); err != nil {
		t.Fatalf("clamped FormatLine error: %v", err)
	}
	if !strings.Contains(clamped.String(), "&lt;a") || !strings.Contains(clamped.String(), "&amp;b&gt;") {
		t.Fatalf("clamped escaped HTML = %s", clamped.String())
	}
}

func TestFormatPreservesLineEndings(t *testing.T) {
	tests := []struct{ name, src string }{
		{"CRLF", "a\r\nb\r\n"},
		{"CRLF empty final", "a\r\n\r\n"},
		{"lone trailing CR", "a\r"},
		{"mixed endings", "a\r\nb\nc\r\nd\r"},
		{"LF control", "a\nb\n"},
	}
	formatter := html.New(html.Options{})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := formatter.FormatString(nil, tt.src); got != tt.src {
				t.Errorf("FormatString(nil, %q) = %q, want %q", tt.src, got, tt.src)
			}
		})
	}
	const src = "a\r\nb\r\n"
	standalone := html.New(html.Options{Standalone: true, Theme: &theme.Theme{}})
	if got, want := standalone.FormatString(nil, src), "<pre><code>"+src+"</code></pre>"; got != want {
		t.Errorf("standalone CRLF = %q, want %q", got, want)
	}
}

func TestFormatLineUTF8Clipping(t *testing.T) {
	f := html.New(html.Options{WithClasses: true})
	tests := []struct {
		name  string
		line  string
		spans []crayon.Span
		want  string
	}{
		{name: "two-byte mid-rune", line: "éx", spans: []crayon.Span{{Start: 0, End: 1, Class: crayon.Keyword}}, want: "éx"},
		{name: "four-byte mid-rune", line: "😀x", spans: []crayon.Span{{Start: 1, End: 3, Class: crayon.Keyword}}, want: "😀x"},
		{name: "adjacent spans split rune", line: "aébc", spans: []crayon.Span{{Start: 0, End: 2, Class: crayon.Keyword}, {Start: 2, End: 5, Class: crayon.Plain}}, want: `<span class="crayon-kw">a</span>ébc`},
		{name: "aligned rune and malformed control", line: "éa\x80", spans: []crayon.Span{{Start: 0, End: 2, Class: crayon.Keyword}, {Start: 2, End: 3, Class: crayon.Keyword}}, want: "<span class=\"crayon-kw\">é</span><span class=\"crayon-kw\">a</span>\x80"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var out strings.Builder
			if err := f.FormatLine(&out, tc.line, tc.spans); err != nil {
				t.Fatal(err)
			}
			got := out.String()
			if got != tc.want {
				t.Errorf("output = %q, want %q", got, tc.want)
			}
			if utf8.ValidString(tc.line) && !utf8.ValidString(got) {
				t.Errorf("output is invalid UTF-8: %q", got)
			}
			if !utf8.ValidString(tc.line) && !strings.HasSuffix(got, "\x80") {
				t.Errorf("malformed byte not preserved: %q", got)
			}
		})
	}
}

func TestConcurrentHTMLFormatting(t *testing.T) {
	f := html.New(html.Options{Theme: theme.CatppuccinMocha, Standalone: true, LineNumbers: true})
	lang := crayon.Lookup("go")
	const src = "package p\nfunc g() int { return 7 }\n"
	want := f.FormatString(lang, src)

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 25 {
				if got := f.FormatString(lang, src); got != want {
					t.Errorf("concurrent FormatString mismatch")
					return
				}
			}
		}()
	}
	wg.Wait()
}

func TestClassPrefixCSSSelectors(t *testing.T) {
	tests := []struct {
		name, prefix, want, invalid, control string
	}{
		{"leading digit", "1-", "crayon-", "1-", ""},
		{"hyphen then digit", "-1-", "crayon-", "-1-", ""},
		{"stripped character exposes digit", "!1-", "crayon-", "1-", ""},
		{"valid identifier starts", "_1-", "_1-", "", "--1-"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, prefix := range []string{tt.prefix, tt.control} {
				if prefix == "" {
					continue
				}
				want := tt.want
				if prefix == tt.control {
					want = prefix
				}
				t.Run(prefix, func(t *testing.T) {
					f := html.New(html.Options{WithClasses: true, ClassPrefix: prefix, Standalone: true})
					out := f.FormatString(crayon.Lookup("go"), "func f() {}\n")
					var css strings.Builder
					if err := f.CSS(&css); err != nil {
						t.Fatal(err)
					}
					if !strings.Contains(out, `<pre class="`+want+`pre">`) || !strings.Contains(out, `<span class="`+want+`kw">`) {
						t.Errorf("HTML does not use prefix %q: %s", want, out)
					}
					if !strings.Contains(css.String(), "."+want+"pre {") || !strings.Contains(css.String(), "."+want+"kw {") {
						t.Errorf("CSS does not use prefix %q:\n%s", want, css.String())
					}
					if tt.invalid != "" && (strings.Contains(out, `class="`+tt.invalid) || strings.Contains(css.String(), "."+tt.invalid+"pre {") || strings.Contains(css.String(), "."+tt.invalid+"kw {")) {
						t.Errorf("invalid prefix %q remains in HTML or CSS", tt.invalid)
					}
				})
			}
		})
	}
}
