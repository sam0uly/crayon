package crayon

import (
	"runtime"
	"strings"
	"testing"
	"unsafe"
	"weak"
)

func TestRawDelimiterDoesNotRetainSourceLine(t *testing.T) {
	tests := []struct {
		name      string
		lang      *Language
		prefix    string
		suffix    string
		close     string
		wantClose string
	}{
		{name: "C++ multiline", lang: cppLang, prefix: `auto s = R"tag(`, close: `)tag";`, wantClose: `)tag"`},
		{name: "PostgreSQL multiline", lang: sqlLang, prefix: `SELECT $tag$`, close: `$tag$`, wantClose: `$tag$`},
		{name: "C++ single-line closed control", lang: cppLang, prefix: `auto s = R"tag(`, suffix: `)tag";`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			line := tc.prefix + strings.Repeat("x", 4096) + tc.suffix
			source := weak.Make(unsafe.StringData(line))
			s := NewScanner(tc.lang)
			s.ScanLine(nil, line)
			cursor := s.Cursor()
			if tc.close == "" && s.st.raw() {
				t.Fatal("single-line control did not close")
			}
			if tc.close != "" && !s.st.raw() {
				t.Fatal("multiline opener did not remain open")
			}

			runtime.GC()
			runtime.GC()
			runtime.KeepAlive(s)
			runtime.KeepAlive(cursor)
			if source.Value() != nil {
				t.Errorf("source line is still retained")
			}
			if tc.close == "" {
				return
			}

			restored := NewScanner(tc.lang)
			restored.SetCursor(cursor)
			for i, scanner := range []*Scanner{s, restored} {
				spans := scanner.ScanLine(nil, tc.close)
				if scanner.st.raw() {
					t.Errorf("scanner %d did not close", i)
				}
				if len(spans) == 0 || spans[0].Class != String || tc.close[spans[0].Start:spans[0].End] != tc.wantClose {
					t.Errorf("scanner %d closing spans = %v, want String %q", i, spans, tc.wantClose)
				}
			}
		})
	}
}

func TestRawDelimiterClearBackingArrayOnResetAndSetCursor(t *testing.T) {
	const (
		alpha = "alpha0123456789A"
		beta  = "beta0123456789AB"
	)
	tests := []struct {
		name         string
		run          func(*Scanner, Cursor)
		cursor       Cursor
		want         []string
		wantRetained bool
	}{
		{name: "retained control", want: []string{alpha, beta}, wantRetained: true},
		{name: "Reset", run: func(s *Scanner, _ Cursor) { s.Reset() }},
		{name: "SetCursor zero", run: func(s *Scanner, c Cursor) { s.SetCursor(c) }},
		{
			name: "SetCursor fewer active delimiters",
			run:  func(s *Scanner, c Cursor) { s.SetCursor(c) },
			cursor: Cursor{
				lang:  cppLang,
				state: rawStringState(rawCpp, 0, 0),
				delim: [3]string{strings.Clone(alpha)},
			},
			want: []string{alpha},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := NewScanner(cppLang)
			if got := addDelim(&s.dels, strings.Clone(alpha)); got != 1 {
				t.Fatalf("first delimiter index = %d, want 1", got)
			}
			if got := addDelim(&s.dels, strings.Clone(beta)); got != 2 {
				t.Fatalf("second delimiter index = %d, want 2", got)
			}
			old := [2]weak.Pointer[byte]{
				weak.Make(unsafe.StringData(s.dels[0])),
				weak.Make(unsafe.StringData(s.dels[1])),
			}

			if tc.run != nil {
				tc.run(s, tc.cursor)
			}
			if len(s.dels) != len(tc.want) {
				t.Errorf("len(dels) = %d, want %d", len(s.dels), len(tc.want))
			}
			for i, want := range tc.want {
				if i < len(s.dels) && s.dels[i] != want {
					t.Errorf("dels[%d] = %q, want %q", i, s.dels[i], want)
				}
			}
			full := s.dels[:cap(s.dels)]
			for i := len(s.dels); i < len(full); i++ {
				if full[i] != "" {
					t.Errorf("tail slot %d = %q, want zero", i, full[i])
				}
			}

			runtime.GC()
			runtime.GC()
			runtime.KeepAlive(s)
			runtime.KeepAlive(tc.cursor)
			for i, pointer := range old {
				if retained := pointer.Value() != nil; retained != tc.wantRetained {
					t.Errorf("old delimiter %d retained = %v, want %v", i, retained, tc.wantRetained)
				}
			}
		})
	}
}
