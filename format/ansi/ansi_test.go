package ansi_test

import (
	"bytes"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"samouly.fun/crayon"
	"samouly.fun/crayon/format/ansi"
	"samouly.fun/crayon/theme"
)

func TestBackgroundForeground(t *testing.T) {
	spec := theme.Spec{
		Background: theme.RGB(10, 20, 30),
		Foreground: theme.RGB(240, 241, 242),
		Styles: [crayon.ClassCount]theme.Style{
			crayon.Keyword: {Foreground: theme.RGB(200, 100, 50)},
		},
	}
	backgroundOnly := spec
	backgroundOnly.Foreground = theme.Color{}
	const keyword = "\x1b[38;2;200;100;50m"
	const both = "\x1b[38;2;240;241;242;48;2;10;20;30m"
	const background = "\x1b[48;2;10;20;30m"
	tests := []struct {
		name                string
		th                  *theme.Theme
		background          bool
		want                string
		backgroundFalseWant string
	}{
		{
			name:       "foreground and background",
			th:         theme.New(spec),
			background: true,
			want:       both + keyword + "return\x1b[0m" + both + " x\x1b[0m\n" + both + "y\x1b[0m",
		},
		{
			name:                "compatibility controls",
			th:                  theme.New(backgroundOnly),
			background:          true,
			want:                background + keyword + "return\x1b[0m" + background + " x\x1b[0m\n" + background + "y\x1b[0m",
			backgroundFalseWant: keyword + "return\x1b[0m x\ny",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ansi.New(ansi.Options{Theme: tc.th, Background: tc.background}).FormatString(crayon.Lookup("go"), "return x\ny")
			if got != tc.want {
				t.Errorf("output = %q, want %q", got, tc.want)
			}
			if tc.backgroundFalseWant != "" {
				got = ansi.New(ansi.Options{Theme: theme.New(spec), Background: false}).FormatString(crayon.Lookup("go"), "return x\ny")
				if got != tc.backgroundFalseWant {
					t.Errorf("Background false output = %q, want %q", got, tc.backgroundFalseWant)
				}
			}
		})
	}
}

func TestFormatProfilesAndNoColor(t *testing.T) {
	lang := crayon.Lookup("go")
	src := "package main\nvar ok = true\n"

	plain := ansi.New(ansi.Options{Profile: ansi.NoColor}).FormatString(lang, src)
	if plain != src {
		t.Fatalf("NoColor output = %q, want exact source %q", plain, src)
	}

	for _, prof := range []ansi.Profile{ansi.TrueColor, ansi.ANSI256, ansi.ANSI16} {
		out := ansi.New(ansi.Options{Theme: theme.Dracula, Profile: prof}).FormatString(lang, src)
		if !strings.Contains(out, "\x1b[") || !strings.Contains(out, "\x1b[0m") {
			t.Fatalf("profile %d missing ANSI escapes: %q", prof, out)
		}
		if !strings.Contains(out, "package") || !strings.Contains(out, "true") {
			t.Fatalf("profile %d dropped text: %q", prof, out)
		}
	}

	tc := ansi.FormatString(lang, "func f() {}", theme.GitHubDark)
	if !strings.Contains(tc, "\x1b[38;2;255;123;114mfunc\x1b[0m") {
		t.Fatalf("unexpected TrueColor keyword sequence: %q", tc)
	}
}

func TestLineNumbersBackgroundAndMultiline(t *testing.T) {
	lang := crayon.Lookup("go")
	src := "/* open\nclose */\nvar x = 1"

	f := ansi.New(ansi.Options{
		Theme:       theme.Nord,
		LineNumbers: true,
		StartLine:   9,
		Background:  true,
	})
	out := f.FormatString(lang, src)
	if !strings.Contains(out, " 9 ") || !strings.Contains(out, "10 ") || !strings.Contains(out, "11 ") {
		t.Fatalf("missing aligned line numbers starting at 9: %q", out)
	}
	if !strings.Contains(out, "\x1b[38;2;216;222;233;48;2;46;52;64m") {
		t.Fatalf("missing combined foreground/background SGR: %q", out)
	}
	if strings.HasSuffix(out, "\n") {
		t.Fatalf("unexpected trailing newline appended: %q", out)
	}
}

func TestFormatLineTokensAndNilSafety(t *testing.T) {
	var nilFmt *ansi.Formatter
	out := nilFmt.FormatString(crayon.Lookup("go"), "const x = 1\n")
	if !strings.Contains(out, "const") || !strings.Contains(out, "\x1b[") {
		t.Fatalf("nil Formatter fallback failed: %q", out)
	}
	if nilOut := nilFmt.FormatString(nil, "a < b\n"); nilOut != "a < b\n" {
		t.Fatalf("nil language output = %q", nilOut)
	}

	idx := crayon.IndexDocument(crayon.Lookup("go"), "return 42\n")
	var b1, b2 bytes.Buffer
	if err := ansi.New(ansi.Options{}).FormatTokens(&b1, "return 42", idx.Line(1)); err != nil {
		t.Fatalf("FormatTokens error: %v", err)
	}
	spans := crayon.Tokenize(crayon.Lookup("go"), "return 42\n")[0]
	if err := ansi.New(ansi.Options{}).FormatLine(&b2, "return 42", spans); err != nil {
		t.Fatalf("FormatLine error: %v", err)
	}
	if b1.String() != b2.String() {
		t.Fatalf("FormatTokens = %q != FormatLine = %q", b1.String(), b2.String())
	}

	// Out-of-bounds and overlapping spans must clamp without panicking.
	var clamped bytes.Buffer
	err := ansi.New(ansi.Options{}).FormatLine(&clamped, "abc", []crayon.Span{
		{Start: -5, End: 2, Class: crayon.Keyword},
		{Start: 1, End: 100, Class: crayon.Number},
	})
	if err != nil {
		t.Fatalf("clamped FormatLine error: %v", err)
	}
	if !strings.Contains(clamped.String(), "ab") || !strings.Contains(clamped.String(), "c") {
		t.Fatalf("clamped output = %q", clamped.String())
	}
}

func TestFormatPreservesLineEndings(t *testing.T) {
	tests := []struct {
		name, src  string
		background bool
	}{
		{"CRLF", "a\r\nb\r\n", true},
		{"CRLF empty final", "a\r\n\r\n", false},
		{"lone trailing CR", "// hi\r", false},
		{"mixed endings", "a\r\nb\nc\r\nd\r", false},
		{"LF control", "a\nb\n", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			lang := crayon.Lookup("go")
			got := ansi.New(ansi.Options{Profile: ansi.NoColor}).FormatString(lang, tc.src)
			if got != tc.src {
				t.Errorf("NoColor output = %q, want %q", got, tc.src)
			}
			if tc.background {
				got = ansi.New(ansi.Options{Background: true}).FormatString(lang, tc.src)
				if !strings.Contains(got, "\x1b[0m\r\n") {
					t.Errorf("background output = %q, want reset followed by CRLF", got)
				}
			}
		})
	}
}

func TestFormatLineUTF8Clipping(t *testing.T) {
	f := ansi.New(ansi.Options{Theme: theme.New(theme.Spec{
		Styles: [crayon.ClassCount]theme.Style{crayon.Keyword: {Bold: true}},
	})})
	tests := []struct {
		name  string
		line  string
		spans []crayon.Span
		want  string
	}{
		{name: "two-byte mid-rune", line: "éx", spans: []crayon.Span{{Start: 0, End: 1, Class: crayon.Keyword}}, want: "éx"},
		{name: "four-byte mid-rune", line: "😀x", spans: []crayon.Span{{Start: 1, End: 3, Class: crayon.Keyword}}, want: "😀x"},
		{name: "adjacent spans split rune", line: "aébc", spans: []crayon.Span{{Start: 0, End: 2, Class: crayon.Keyword}, {Start: 2, End: 5, Class: crayon.Plain}}, want: "\x1b[1ma\x1b[0mébc"},
		{name: "aligned rune and malformed control", line: "éa\x80", spans: []crayon.Span{{Start: 0, End: 2, Class: crayon.Keyword}, {Start: 2, End: 3, Class: crayon.Keyword}}, want: "\x1b[1mé\x1b[0m\x1b[1ma\x1b[0m\x80"},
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

func TestConcurrentFormatting(t *testing.T) {
	f := ansi.New(ansi.Options{Theme: theme.TokyoNight, LineNumbers: true})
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
