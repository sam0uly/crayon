package crayon

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func requireDegradedCursor(t *testing.T, lang *Language, context string, cursor Cursor) {
	t.Helper()
	if !cursor.Degraded() {
		t.Fatalf("%s: cursor was not marked degraded", context)
	}
	if cursor.Equal(cursor) {
		t.Fatalf("%s: degraded cursor compared equal to itself", context)
	}
	restored := NewScanner(lang)
	restored.SetCursor(cursor)
	if !restored.Cursor().Degraded() {
		t.Fatalf("%s: snapshot/restore discarded degradation", context)
	}
}

func requireAllScannerModesDegraded(t *testing.T, lang *Language, lines ...string) {
	t.Helper()
	modes := []struct {
		name string
		run  func(*Language, []string) Cursor
	}{
		{
			name: "ScanLine",
			run: func(l *Language, ls []string) Cursor {
				s := NewScanner(l)
				for _, line := range ls {
					s.ScanLine(nil, line)
				}
				return s.Cursor()
			},
		},
		{
			name: "SkipLine",
			run: func(l *Language, ls []string) Cursor {
				s := NewScanner(l)
				for _, line := range ls {
					s.SkipLine(line)
				}
				return s.Cursor()
			},
		},
		{
			name: "IndexBuilder.Add",
			run: func(l *Language, ls []string) Cursor {
				b := NewIndexBuilder(l)
				for i, line := range ls {
					b.Add(line, i+1)
				}
				return b.Cursor()
			},
		},
		{
			name: "IndexBuilder.Skip",
			run: func(l *Language, ls []string) Cursor {
				b := NewIndexBuilder(l)
				for _, line := range ls {
					b.Skip(line)
				}
				return b.Cursor()
			},
		},
	}
	for _, mode := range modes {
		t.Run(mode.name, func(t *testing.T) {
			requireDegradedCursor(t, lang, mode.name, mode.run(lang, lines))
		})
	}
}

func TestCursorSaturationAcrossScannerModes(t *testing.T) {
	tests := []struct {
		name  string
		lang  *Language
		lines []string
	}{
		{name: "nested comments", lang: rustLang, lines: []string{strings.Repeat("/*", 8) + "*/"}},
		{name: "JSX element depth", lang: typescriptJSX, lines: []string{"const view = " + strings.Repeat("<>", 16) + "</>"}},
		{name: "JSX expression braces", lang: typescriptJSX, lines: []string{"const view = <div>{" + strings.Repeat("{", 16) + "}"}},
		{name: "JSX generic depth", lang: typescriptJSX, lines: []string{"const view = <Table" + strings.Repeat("<", 16) + ">"}},
		{name: "JSX return stack", lang: typescriptJSX, lines: []string{"const view = <A>{<B>{<C>{<D />}}}"}},
		{name: "JSX saved expression brace", lang: typescriptJSX, lines: []string{"const view = <A>{" + strings.Repeat("{", 16) + "<B>"}},
		{name: "multiline interpolation depth", lang: javascriptLang, lines: []string{"const s = `${" + strings.Repeat("{", 32), "} `;"}},
		{name: "Rust raw hash run", lang: rustLang, lines: []string{"r" + strings.Repeat("#", 16) + `"body"` + strings.Repeat("#", 16)}},
		{name: "Swift raw hash run", lang: swiftLang, lines: []string{strings.Repeat("#", 16) + `"body"` + strings.Repeat("#", 16)}},
		{name: "Lua raw equals run", lang: luaLang, lines: []string{"[" + strings.Repeat("=", 16) + "[body]" + strings.Repeat("=", 16) + "]"}},
		{name: "C sharp raw quote run", lang: csharpLang, lines: []string{strings.Repeat(`"`, 16) + "body" + strings.Repeat(`"`, 16)}},
		{name: "C sharp interpolation dollar run", lang: csharpLang, lines: []string{strings.Repeat("$", 8) + `"""body"""`}},
		{name: "nine heredocs", lang: shellLang, lines: []string{"cat <<A0 <<A1 <<A2 <<A3 <<A4 <<A5 <<A6 <<A7 <<A8"}},
		{name: "overlong heredoc terminator", lang: shellLang, lines: []string{"cat <<" + strings.Repeat("A", heredocWordMax+1)}},
		{name: "oversized fence", lang: markdownLang, lines: []string{strings.Repeat("`", 65536) + "go", strings.Repeat("`", 65535)}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			requireAllScannerModesDegraded(t, test.lang, test.lines...)
		})
	}
}

func TestCursorCollidingNestedCommentHistories(t *testing.T) {
	scan := func(source string) Cursor {
		s := NewScanner(rustLang)
		s.ScanLine(nil, source)
		return s.Cursor()
	}
	overflowed := scan(strings.Repeat("/*", 8) + "*/")
	atCap := scan(strings.Repeat("/*", 7) + "*/")
	if overflowed.state != atCap.state {
		t.Fatalf("test histories no longer collide: %#x versus %#x", uint64(overflowed.state), uint64(atCap.state))
	}
	if overflowed.Equal(atCap) {
		t.Fatal("colliding saturated histories compared equal")
	}
	requireDegradedCursor(t, rustLang, "overflowed", overflowed)
	requireDegradedCursor(t, rustLang, "at cap", atCap)

	belowCap := scan(strings.Repeat("/*", 6) + "*/")
	if belowCap.Degraded() {
		t.Fatal("history below the comment cap must remain exact")
	}
	if !belowCap.Equal(belowCap) {
		t.Fatal("exact cursor must compare equal to itself")
	}
}

func TestCursorDelimiterOverflowAndMissingLookup(t *testing.T) {
	t.Run("thirty second distinct delimiter", func(t *testing.T) {
		s := NewScanner(cppLang)
		for i := range 32 {
			s.ScanLine(nil, fmt.Sprintf(`const char *s = R"D%d(unterminated`, i))
			if i < 31 && s.Cursor().Degraded() {
				t.Fatalf("delimiter %d unexpectedly degraded the cursor", i+1)
			}
			// Close the open raw string without resetting the delimiter table.
			s.ScanLine(nil, fmt.Sprintf(`)D%d";`, i))
		}
		requireDegradedCursor(t, cppLang, "32nd delimiter", s.Cursor())
	})

	t.Run("missing positive delimiter index", func(t *testing.T) {
		s := NewScanner(cppLang)
		s.st = rawStringState(rawCpp, 0, 1)
		s.ScanLine(nil, `)TAG";`)
		cursor := s.Cursor()
		requireDegradedCursor(t, cppLang, "missing delimiter", cursor)

		restored := NewScanner(cppLang)
		restored.SetCursor(cursor)
		if !restored.degraded {
			t.Fatal("restoring a missing delimiter lookup cleared degradation")
		}
	})

	for _, test := range []struct {
		name string
		lang *Language
		kind rawKind
		src  string
	}{
		{name: "NUL cannot close a missing C++ delimiter", lang: cppLang, kind: rawCpp, src: ")\x00\""},
		{name: "NUL cannot close a missing SQL delimiter", lang: sqlLang, kind: rawSQLDollar, src: "$\x00$"},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := NewScanner(test.lang)
			s.st = rawStringState(test.kind, 0, 1)
			s.ScanLine(nil, test.src)
			requireDegradedCursor(t, test.lang, test.name, s.Cursor())
		})
	}
}

func TestCursorPreservesDelimiterHistory(t *testing.T) {
	tests := []struct {
		name        string
		lang        *Language
		open, close string
		bare        string
	}{
		{name: "C++", lang: cppLang, open: `const char *s = R"D%d(unterminated`, close: `)D%d";`, bare: `)"`},
		{name: "SQL", lang: sqlLang, open: `$D%d$unterminated`, close: `$D%d$`, bare: `$$`},
	}
	for _, test := range tests {
		for _, closer := range []struct{ name, line string }{{"bare", test.bare}, {"real", fmt.Sprintf(test.close, 31)}} {
			t.Run(test.name+" "+closer.name, func(t *testing.T) {
				original := NewScanner(test.lang)
				for i := range 31 {
					original.ScanLine(nil, fmt.Sprintf(test.open, i))
					original.ScanLine(nil, fmt.Sprintf(test.close, i))
				}
				checkpoint := original.Cursor()
				if checkpoint.Degraded() {
					t.Fatal("31 closed delimiters unexpectedly degraded the checkpoint")
				}
				restored := NewScanner(test.lang)
				restored.SetCursor(checkpoint)

				open := fmt.Sprintf(test.open, 31)
				gotOriginal := original.ScanLine(nil, open)
				gotRestored := restored.ScanLine(nil, open)
				if !slices.Equal(gotRestored, gotOriginal) {
					t.Fatalf("32nd opener tokens = %v, original = %v", gotRestored, gotOriginal)
				}
				gotOriginal = original.ScanLine(nil, closer.line)
				gotRestored = restored.ScanLine(nil, closer.line)
				if !slices.Equal(gotRestored, gotOriginal) {
					t.Fatalf("closer tokens = %v, original = %v", gotRestored, gotOriginal)
				}
				if !original.Cursor().Degraded() || !restored.Cursor().Degraded() {
					t.Fatalf("32nd delimiter degradation = original %v, restored %v", original.Cursor().Degraded(), restored.Cursor().Degraded())
				}
			})
		}
	}

	t.Run("repeated delimiter and Reset control", func(t *testing.T) {
		s := NewScanner(cppLang)
		for range 32 {
			s.ScanLine(nil, fmt.Sprintf(tests[0].open, 0))
			s.ScanLine(nil, fmt.Sprintf(tests[0].close, 0))
		}
		restored := NewScanner(cppLang)
		restored.SetCursor(s.Cursor())
		restored.ScanLine(nil, fmt.Sprintf(tests[0].open, 1))
		if len(s.dels) != 1 || s.Cursor().Degraded() || restored.Cursor().Degraded() {
			t.Fatalf("repeated delimiter left %d entries, original degraded = %v, restored degraded = %v", len(s.dels), s.Cursor().Degraded(), restored.Cursor().Degraded())
		}
		for i := range 31 {
			s.ScanLine(nil, fmt.Sprintf(tests[0].open, i))
			s.ScanLine(nil, fmt.Sprintf(tests[0].close, i))
		}
		s.ScanLine(nil, fmt.Sprintf(tests[0].open, 31))
		s.Reset()
		if len(s.dels) != 0 || s.Cursor().Degraded() {
			t.Fatalf("Reset left %d delimiters, degraded = %v", len(s.dels), s.Cursor().Degraded())
		}
	})
}

func TestEqualStateAndCursorDelimiterHistory(t *testing.T) {
	forward := make([]int, 31)
	different := make([]int, 31)
	reverse := make([]int, 31)
	for i := range 31 {
		forward[i] = i
		different[i] = i + 100
		reverse[i] = 30 - i
	}
	scan := func(order []int) *Scanner {
		s := NewScanner(cppLang)
		s.ScanLine(nil, "int x;")
		for _, i := range order {
			s.ScanLine(nil, fmt.Sprintf(`const char *s = R"D%d(unterminated`, i))
			s.ScanLine(nil, fmt.Sprintf(`)D%d";`, i))
		}
		return s
	}
	tests := []struct {
		name string
		a, b []int
		want bool
	}{
		{name: "31 closed versus zero", a: forward, want: false},
		{name: "same count different set", a: forward, b: different, want: false},
		{name: "same set different order control", a: forward, b: reverse, want: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			a, b := scan(test.a), scan(test.b)
			if got := a.Cursor().Equal(b.Cursor()); got != test.want {
				t.Errorf("Cursor.Equal = %v, want %v", got, test.want)
			}
			if got := a.EqualState(b); got != test.want {
				t.Errorf("EqualState = %v, want %v", got, test.want)
			}
			if test.want {
				if allocs := testing.AllocsPerRun(100, func() { _ = a.EqualState(b) }); allocs != 0 {
					t.Fatalf("EqualState allocated %v times per comparison", allocs)
				}
			}
		})
	}
}

func TestCursorAuxiliaryOverflowPreservation(t *testing.T) {
	s := NewScanner(goLang)
	s.hd = &heredocSet{overflow: true}
	s.in.overflow = true
	s.updateDegraded(&s.degraded, s.st, &s.in, s.hd)
	cur := s.Cursor()
	requireDegradedCursor(t, goLang, "auxiliary overflow", cur)
	if cur.hd == nil || !cur.hd.overflow {
		t.Fatal("empty heredoc overflow was discarded by snapshot")
	}
	if !cur.embed.overflow {
		t.Fatal("embed overflow was discarded by snapshot")
	}
	if heredocSetEqual(cur.hd, cur.hd) {
		t.Fatal("overflowed heredoc sets must not compare equal")
	}
	if embedStackEqual(&cur.embed, &cur.embed) {
		t.Fatal("overflowed embed stacks must not compare equal")
	}
}

func TestBelowCapHistoriesRemainExact(t *testing.T) {
	tests := []struct {
		name   string
		lang   *Language
		source string
	}{
		{name: "Rust raw hashes", lang: rustLang, source: "r" + strings.Repeat("#", 14) + `"body"` + strings.Repeat("#", 14)},
		{name: "Lua raw equals", lang: luaLang, source: "[" + strings.Repeat("=", 14) + "[body]" + strings.Repeat("=", 14) + "]"},
		{name: "C sharp raw quotes", lang: csharpLang, source: strings.Repeat(`"`, 14) + "body" + strings.Repeat(`"`, 14)},
		{name: "JSX elements", lang: typescriptJSX, source: "const view = " + strings.Repeat("<>", 14) + "</>"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			s := NewScanner(test.lang)
			s.ScanLine(nil, test.source)
			cursor := s.Cursor()
			if cursor.Degraded() {
				t.Fatal("below-cap history was unnecessarily degraded")
			}
			if !cursor.Equal(cursor) {
				t.Fatal("below-cap cursor should compare equal")
			}
		})
	}
}
