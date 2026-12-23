package crayon

import (
	"reflect"
	"strings"
	"testing"
)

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

func TestStateInfoMetadataDegradedParity(t *testing.T) {
	tests := []struct {
		name, fence string
		want        bool
	}{
		{name: "oversized fence", fence: strings.Repeat("`", 65536) + "go", want: true},
		{name: "normal fence control", fence: "```go", want: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := NewScanner(markdownLang)
			s.SkipLine(tc.fence)
			cursor := s.Cursor()
			got, want := s.StateInfo(), cursor.StateInfo()
			if got.Degraded != tc.want || got.Degraded != cursor.Degraded() {
				t.Errorf("Degraded = %v, cursor = %v, want %v", got.Degraded, cursor.Degraded(), tc.want)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("Scanner StateInfo = %+v, Cursor StateInfo = %+v", got, want)
			}
		})
	}
}

func TestStateInfoMetadataHTMLEmbedDegradation(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
		want  bool
	}{
		{name: "saturated opener", lines: []string{"<script>const s = `${" + strings.Repeat("{", 32), "} `;"}, want: true},
		{name: "ordinary opener control", lines: []string{"<script>const s = `ok`", "const n = 1"}, want: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fast, general := NewScanner(htmlLang), NewScanner(htmlLang)
			for i, line := range tc.lines {
				fast.SkipLine(line)
				_, general.st = general.scan(nil, line, general.st, &general.in, &general.hd, &general.seenHost)
				general.updateDegraded(&general.degraded, general.st, &general.in, general.hd)
				gotFast, gotGeneral := fast.StateInfo(), general.StateInfo()
				if fast.degraded != tc.want || general.degraded != tc.want || gotFast.Degraded != tc.want || gotGeneral.Degraded != tc.want {
					t.Errorf("line %d: degraded fast/general = %v/%v, StateInfo = %v/%v, want %v", i+1, fast.degraded, general.degraded, gotFast.Degraded, gotGeneral.Degraded, tc.want)
				}
				if gotFast.Degraded != fast.Cursor().Degraded() || !reflect.DeepEqual(gotFast, gotGeneral) {
					t.Errorf("line %d: fast StateInfo = %+v, cursor degraded = %v, general = %+v", i+1, gotFast, fast.Cursor().Degraded(), gotGeneral)
				}
			}
		})
	}
}
