package crayon

import (
	"reflect"
	"testing"
)

func TestFastInterpolationStateParity(t *testing.T) {
	cases := []struct {
		name  string
		lang  *Language
		lines []string
	}{
		{"kotlin dollar continuation", kotlinLang, []string{`"""`, `$name`, `"""`, `val done = true`}},
		{"kotlin interpolation expression close", kotlinLang, []string{`"""${`, `foo + bar}`, `"""`, `val done = true`}},
		{"kotlin interpolation triple quotes", kotlinLang, []string{`"""${`, `"""`, `} """`, `val done = true`}},
		{"kotlin full multiline sequence", kotlinLang, []string{
			`"""`, `hello ${`, `user.id`, `}`, `"""`, `val done = true`,
		}},
		{"java non-interpolated text block", javaLang, []string{`"""`, `body`, `"""`, `int done = 1;`}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			oldFS := tc.lang.fastScan
			defer func() { tc.lang.fastScan = oldFS }()

			tc.lang.fastScan = fsNone
			general := NewScanner(tc.lang)
			tc.lang.fastScan = oldFS
			fast := NewScanner(tc.lang)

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
