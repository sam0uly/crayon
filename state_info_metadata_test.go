package crayon

import "testing"

func TestStateInfoMetadataActiveFrameLanguage(t *testing.T) {
	tests := []struct {
		name, fence, line string
		lang              *Language
		rule              int
		quote             byte
		interp            bool
		kind              string
	}{
		{name: "python f-string", fence: "```python", line: `x = f"""hello {`, lang: pythonLang, rule: 1, quote: '"', interp: true, kind: "brace"},
		{name: "python single quote", fence: "```python", line: `x = '''open`, lang: pythonLang, rule: 2, quote: '\'', kind: ""},
		{name: "unknown fence", fence: "```unknown", line: `x = f"""hello {`, rule: 0, quote: 0, kind: ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.lang != nil {
				standalone := NewScanner(tc.lang)
				standalone.SkipLine(tc.line)
				got := standalone.StateInfo()
				if got.QuoteRule != tc.rule || got.Quote != tc.quote || got.Interp != tc.interp || got.InterpKind != tc.kind {
					t.Fatalf("standalone metadata = %+v, want rule %d quote %q interp %v kind %q", got, tc.rule, tc.quote, tc.interp, tc.kind)
				}
			}
			s := NewScanner(markdownLang)
			s.SkipLine(tc.fence)
			s.SkipLine(tc.line)
			for _, got := range []StateInfo{s.StateInfo(), s.Cursor().StateInfo()} {
				if got.QuoteRule != tc.rule || got.Quote != tc.quote || got.Interp != tc.interp || got.InterpKind != tc.kind {
					t.Errorf("embedded metadata = %+v, want rule %d quote %q interp %v kind %q", got, tc.rule, tc.quote, tc.interp, tc.kind)
				}
			}
		})
	}
}

func TestStateInfoMetadataRuleInterpolation(t *testing.T) {
	tests := []struct {
		name, line string
		rule       int
		quote      byte
		interp     bool
		kind       string
	}{
		{name: "template", line: "const s = `hello ${", rule: 3, quote: '`', interp: true, kind: "dollar-brace"},
		{name: "single quote control", line: `const s = 'open\`, interp: false, kind: ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := NewScanner(markdownLang)
			s.SkipLine("```javascript")
			s.SkipLine(tc.line)
			for _, got := range []StateInfo{s.StateInfo(), s.Cursor().StateInfo()} {
				if got.Interp != tc.interp || got.InterpKind != tc.kind || tc.rule != 0 && (got.QuoteRule != tc.rule || got.Quote != tc.quote) {
					t.Errorf("metadata = %+v, want rule %d quote %q interp %v kind %q", got, tc.rule, tc.quote, tc.interp, tc.kind)
				}
			}
		})
	}
}

func TestStateInfoMetadataRawBlockDelimiters(t *testing.T) {
	tests := []struct {
		name, line string
		lang       *Language
		want       int
	}{
		{name: "lua raw block", lang: luaLang, line: `--[=[`, want: 1},
		{name: "asciidoc raw block", lang: asciidocLang, line: `////`, want: 1},
		{name: "separate raw string and heredoc control", lang: shellLang, line: `cat <<EOF; echo $'open`, want: 2},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := NewScanner(tc.lang)
			s.SkipLine(tc.line)
			if got := s.StateInfo().OpenDelimiters; got != tc.want {
				t.Errorf("OpenDelimiters = %d, want %d; state = %+v", got, tc.want, s.StateInfo())
			}
		})
	}
}
