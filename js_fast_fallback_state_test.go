package crayon

import (
	"slices"
	"testing"
)

func TestJSFastFallbackRestoresEntryState(t *testing.T) {
	prefix := Span{Start: 1000, End: 1001, Class: Doc}
	cases := []struct {
		name  string
		lines []string
	}{
		{
			name: "carried template then ternary",
			lines: []string{
				"const carried = `open",
				"close`; const chosen = ready ? left : right;",
				"const after = 1;",
			},
		},
		{
			name: "carried block comment then unclosed quote",
			lines: []string{
				"/* open",
				"close */ const broken = \"unterminated\\",
				"close\"; const after = 1;",
			},
		},
		{
			name: "template entry interpolation control",
			lines: []string{
				"const carried = `open",
				"${value} close`",
				"const after = 1;",
			},
		},
	}
	oldFS := javascriptLang.fastScan
	defer func() { javascriptLang.fastScan = oldFS }()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			javascriptLang.fastScan = fsNone
			general := NewScanner(javascriptLang)
			javascriptLang.fastScan = fsJS
			fast := NewScanner(javascriptLang)
			for i, line := range tc.lines {
				wantDst := make([]Span, 1, 128)
				gotDst := make([]Span, 1, 128)
				wantDst[0], gotDst[0] = prefix, prefix
				want := general.ScanLine(wantDst, line)
				got := fast.ScanLine(gotDst, line)
				gotInfo, wantInfo := fast.StateInfo(), general.StateInfo()
				if len(got) == 0 || got[0] != prefix || len(want) == 0 || want[0] != prefix ||
					!slices.Equal(got, want) || fast.st != general.st ||
					gotInfo.Degraded != wantInfo.Degraded || gotInfo.Block != wantInfo.Block ||
					gotInfo.String != wantInfo.String || gotInfo.Interp != wantInfo.Interp ||
					gotInfo.Expr != wantInfo.Expr || gotInfo.OpenDelimiters != wantInfo.OpenDelimiters ||
					!fast.Cursor().Equal(general.Cursor()) {
					t.Fatalf("line %d mismatch: got spans %v state %d info %+v cursor %v; want spans %v state %d info %+v cursor %v",
						i+1, got, fast.st, gotInfo, fast.Cursor(), want, general.st, wantInfo, general.Cursor())
				}
			}
		})
	}
}
