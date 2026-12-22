package crayon

import (
	"reflect"
	"testing"
)

func TestFastTripleQuoteCloserParity(t *testing.T) {
	cases := []struct {
		name  string
		lines []string
	}{
		{"single-line opener", []string{`a = """x"""" + """y"""`, `b = 1`}},
		{"four-quote continuation", []string{`a = """`, `x"""" + """y"""`, `b = 1`}},
		{"five-quote continuation", []string{`a = """`, `x""""" + """y"""`, `b = 1`}},
		{"six-quote boundary", []string{`a = """`, `x""""""`}},
	}
	oldFS := pythonLang.fastScan
	defer func() { pythonLang.fastScan = oldFS }()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pythonLang.fastScan = fsNone
			general := NewScanner(pythonLang)
			pythonLang.fastScan = oldFS
			fast := NewScanner(pythonLang)
			for i, line := range tc.lines {
				wantSpans := general.ScanLine(nil, line)
				wantState := general.st
				wantInfo := general.StateInfo()
				wantCursor := general.Cursor()
				gotSpans := fast.ScanLine(nil, line)
				gotInfo := fast.StateInfo()
				gotCursor := fast.Cursor()
				if !reflect.DeepEqual(gotSpans, wantSpans) {
					t.Errorf("line %d: fast spans = %v, general spans = %v", i+1, gotSpans, wantSpans)
				}
				if fast.st != wantState {
					t.Errorf("line %d: fast state = %d, general state = %d", i+1, fast.st, wantState)
				}
				if !reflect.DeepEqual(gotInfo, wantInfo) {
					t.Errorf("line %d: fast StateInfo = %+v, general StateInfo = %+v", i+1, gotInfo, wantInfo)
				}
				if !gotCursor.Equal(wantCursor) {
					t.Errorf("line %d: fast Cursor state = %d, general Cursor state = %d", i+1, gotCursor.state, wantCursor.state)
				}
			}
		})
	}
}
