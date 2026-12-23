package crayon

import (
	"slices"
	"testing"
)

func TestRubyUnclosedStringFallback(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
		want  [][]Span
		info  []StateInfo
	}{
		{
			name:  "unclosed",
			lines: []string{`s = "hello`, `world"`, `next = 1`},
			want: [][]Span{
				{{2, 3, Operator}, {4, 10, String}},
				{{0, 6, String}},
				{{0, 4, Keyword}, {5, 6, Operator}, {7, 8, Number}},
			},
			info: []StateInfo{{String: true, Quote: '"', OpenDelimiters: 1}, {}, {}},
		},
		{
			name:  "trailing escaped quote",
			lines: []string{`s = "hello\"`, `world"`, `next = 1`},
			want: [][]Span{
				{{2, 3, Operator}, {4, 10, String}, {10, 12, Escape}},
				{{0, 6, String}},
				{{0, 4, Keyword}, {5, 6, Operator}, {7, 8, Number}},
			},
			info: []StateInfo{{String: true, Quote: '"', OpenDelimiters: 1}, {}, {}},
		},
		{
			name:  "closed control",
			lines: []string{`s = "hello"`},
			want:  [][]Span{{{2, 3, Operator}, {4, 11, String}}},
			info:  []StateInfo{{}},
		},
	}
	prefix := Span{Start: 1000, End: 1001, Class: Doc}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := NewScanner(rubyLang)
			for i, line := range tc.lines {
				dst := make([]Span, 1, 128)
				dst[0] = prefix
				got := s.ScanLine(dst, line)
				want := append([]Span{prefix}, tc.want[i]...)
				if len(got) == 0 || got[0] != prefix || !slices.Equal(got, want) {
					t.Fatalf("line %d: spans = %v, want prefix-first %v", i+1, got, want)
				}
				gotInfo, wantInfo := s.StateInfo(), tc.info[i]
				if gotInfo.String != wantInfo.String || gotInfo.Quote != wantInfo.Quote ||
					gotInfo.OpenDelimiters != wantInfo.OpenDelimiters {
					t.Fatalf("line %d: state = %+v, want %+v", i+1, gotInfo, wantInfo)
				}
			}
		})
	}
}

func TestRubyQuotedHeredocFallback(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
		want  [][]Span
		info  []StateInfo
	}{
		{
			name:  "quoted heredoc",
			lines: []string{`s = <<"EOF"`, `body #{x}`, `EOF`, `next = 1`},
			want: [][]Span{
				{{2, 3, Operator}, {4, 6, Operator}, {6, 11, String}},
				{{0, 5, String}, {5, 7, Punct}, {8, 9, Punct}},
				{{0, 3, String}},
				{{0, 4, Keyword}, {5, 6, Operator}, {7, 8, Number}},
			},
			info: []StateInfo{
				{Heredoc: true, HeredocCount: 1, OpenDelimiters: 1},
				{Heredoc: true, HeredocCount: 1, OpenDelimiters: 1},
				{}, {},
			},
		},
		{
			name:  "append controls",
			lines: []string{`arr << "EOF"`, `items[0]<<"hello"`},
			want: [][]Span{
				{{7, 12, String}},
				{{5, 6, Punct}, {6, 7, Number}, {7, 8, Punct}, {10, 17, String}},
			},
			info: []StateInfo{{}, {}},
		},
	}
	prefix := Span{Start: 1000, End: 1001, Class: Doc}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := NewScanner(rubyLang)
			for i, line := range tc.lines {
				dst := make([]Span, 1, 128)
				dst[0] = prefix
				got := s.ScanLine(dst, line)
				want := append([]Span{prefix}, tc.want[i]...)
				if len(got) == 0 || got[0] != prefix || !slices.Equal(got, want) {
					t.Fatalf("line %d: spans = %v, want prefix-first %v", i+1, got, want)
				}
				gotInfo, wantInfo := s.StateInfo(), tc.info[i]
				if gotInfo.Heredoc != wantInfo.Heredoc || gotInfo.HeredocCount != wantInfo.HeredocCount ||
					gotInfo.OpenDelimiters != wantInfo.OpenDelimiters {
					t.Fatalf("line %d: state = %+v, want %+v", i+1, gotInfo, wantInfo)
				}
			}
		})
	}
}

func TestFSharpUnclosedStringFallback(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
		want  [][]Span
		info  []StateInfo
	}{
		{
			name:  "continuation",
			lines: []string{`let s = "hello\`, `world"`, `let t = 1`},
			want: [][]Span{
				{{0, 3, Keyword}, {6, 7, Operator}, {8, 15, String}},
				{{0, 6, String}},
				{{0, 3, Keyword}, {4, 5, Function}, {6, 7, Operator}, {8, 9, Number}},
			},
			info: []StateInfo{{String: true, Quote: '"', OpenDelimiters: 1}, {}, {}},
		},
		{
			name:  "internal escape",
			lines: []string{`let s = "a\nb\`, `world"`, `let t = 1`},
			want: [][]Span{
				{{0, 3, Keyword}, {6, 7, Operator}, {8, 10, String}, {10, 12, Escape}, {12, 14, String}},
				{{0, 6, String}},
				{{0, 3, Keyword}, {4, 5, Function}, {6, 7, Operator}, {8, 9, Number}},
			},
			info: []StateInfo{{String: true, Quote: '"', OpenDelimiters: 1}, {}, {}},
		},
		{
			name:  "closed control",
			lines: []string{`let s = "hello"`, `let s = "@"`},
			want: [][]Span{
				{{0, 3, Keyword}, {4, 5, Function}, {6, 7, Operator}, {8, 15, String}},
				{{0, 3, Keyword}, {4, 5, Function}, {6, 7, Operator}, {8, 11, String}},
			},
			info: []StateInfo{{}, {}},
		},
	}
	prefix := Span{Start: 1000, End: 1001, Class: Doc}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := NewScanner(fsharpLang)
			for i, line := range tc.lines {
				dst := make([]Span, 1, 128)
				dst[0] = prefix
				got := s.ScanLine(dst, line)
				want := append([]Span{prefix}, tc.want[i]...)
				if len(got) == 0 || got[0] != prefix || !slices.Equal(got, want) {
					t.Fatalf("line %d: spans = %v, want prefix-first %v", i+1, got, want)
				}
				gotInfo, wantInfo := s.StateInfo(), tc.info[i]
				if gotInfo.String != wantInfo.String || gotInfo.Quote != wantInfo.Quote ||
					gotInfo.OpenDelimiters != wantInfo.OpenDelimiters {
					t.Fatalf("line %d: state = %+v, want %+v", i+1, gotInfo, wantInfo)
				}
			}
		})
	}
}

func TestFSharpVerbatimStringFallback(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
		want  [][]Span
		info  []StateInfo
	}{
		{
			name:  "multiline",
			lines: []string{`let s = @"hello`, `world"`, `let t = 1`},
			want: [][]Span{
				{{0, 3, Keyword}, {6, 7, Operator}, {8, 15, String}},
				{{0, 6, String}},
				{{0, 3, Keyword}, {4, 5, Function}, {6, 7, Operator}, {8, 9, Number}},
			},
			info: []StateInfo{{String: true, Raw: true, RawKind: "csharp-verbatim", OpenDelimiters: 1}, {}, {}},
		},
		{
			name:  "backslash and doubled quote",
			lines: []string{`let s = @"a\b""c"`},
			want:  [][]Span{{{0, 3, Keyword}, {6, 7, Operator}, {8, 17, String}}},
			info:  []StateInfo{{}},
		},
		{
			name:  "append operator control",
			lines: []string{`let xs = a @ b`},
			want:  [][]Span{{{0, 3, Keyword}, {4, 6, Function}, {7, 8, Operator}}},
			info:  []StateInfo{{}},
		},
	}
	prefix := Span{Start: 1000, End: 1001, Class: Doc}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := NewScanner(fsharpLang)
			for i, line := range tc.lines {
				dst := make([]Span, 1, 128)
				dst[0] = prefix
				got := s.ScanLine(dst, line)
				want := append([]Span{prefix}, tc.want[i]...)
				if len(got) == 0 || got[0] != prefix || !slices.Equal(got, want) {
					t.Fatalf("line %d: spans = %v, want prefix-first %v", i+1, got, want)
				}
				gotInfo, wantInfo := s.StateInfo(), tc.info[i]
				if gotInfo.String != wantInfo.String || gotInfo.Raw != wantInfo.Raw ||
					gotInfo.RawKind != wantInfo.RawKind || gotInfo.OpenDelimiters != wantInfo.OpenDelimiters {
					t.Fatalf("line %d: state = %+v, want %+v", i+1, gotInfo, wantInfo)
				}
			}
		})
	}
}
