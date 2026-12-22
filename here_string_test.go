package crayon

import (
	"reflect"
	"slices"
	"testing"
)

func TestShellHereStringParity(t *testing.T) {
	cases := []struct {
		name   string
		lines  []string
		want   [][]Span
		wantHD []bool
	}{
		{name: "here-string", lines: []string{`cat <<<EOF`}, want: [][]Span{{{4, 7, Operator}}}},
		{name: "here-string fallback", lines: []string{`cat <<< "$x"`}, want: [][]Span{{{4, 7, Operator}, {8, 9, String}, {9, 11, Constant}, {11, 12, String}}}},
		{name: "here-string trailing op", lines: []string{`cat <<<-1`}, want: [][]Span{{{4, 8, Operator}, {8, 9, Number}}}},
		{name: "four-lt run", lines: []string{`cat <<<<EOF`}, want: [][]Span{{{4, 8, Operator}}}},
		{
			name:  "heredoc and arith shift control",
			lines: []string{`echo $((1<<2)) $((1 << 2)); ((1 << 2))`, `cat <<EOF`, `body`, `EOF`, `cat <<-END`, "\tEND"},
			want: [][]Span{
				{{0, 4, Function}, {5, 8, Punct}, {8, 9, Number}, {9, 11, Operator}, {11, 12, Number}, {12, 14, Punct},
					{15, 18, Punct}, {18, 19, Number}, {20, 22, Operator}, {23, 24, Number}, {24, 26, Punct}, {26, 27, Punct},
					{28, 29, Punct}, {29, 30, Punct}, {30, 31, Number}, {32, 34, Operator}, {35, 36, Number}, {36, 37, Punct}, {37, 38, Punct}},
				{{4, 6, Operator}, {6, 9, String}},
				{{0, 4, String}},
				{{0, 3, String}},
				{{4, 7, Operator}, {7, 10, String}},
				{{0, 4, String}},
			},
			wantHD: []bool{false, true, true, false, true, false},
		},
	}
	oldFS := shellLang.fastScan
	defer func() { shellLang.fastScan = oldFS }()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			shellLang.fastScan = fsNone
			general := NewScanner(shellLang)
			shellLang.fastScan = fsShell
			fast := NewScanner(shellLang)
			for i, line := range tc.lines {
				generalSpans := general.ScanLine(nil, line)
				fastSpans := fast.ScanLine(nil, line)
				generalInfo := general.StateInfo()
				fastInfo := fast.StateInfo()
				generalCursor := general.Cursor()
				fastCursor := fast.Cursor()
				wantHD := i < len(tc.wantHD) && tc.wantHD[i]
				if !slices.Equal(generalSpans, tc.want[i]) || !slices.Equal(fastSpans, tc.want[i]) {
					t.Errorf("line %d: spans general %v fast %v, want %v", i+1, generalSpans, fastSpans, tc.want[i])
				}
				if general.st != fast.st {
					t.Errorf("line %d: general state %d, fast state %d", i+1, general.st, fast.st)
				}
				if generalInfo.Heredoc != wantHD || fastInfo.Heredoc != wantHD {
					t.Errorf("line %d: heredoc general/fast %v/%v, want %v", i+1, generalInfo.Heredoc, fastInfo.Heredoc, wantHD)
				}
				if !reflect.DeepEqual(generalInfo, fastInfo) {
					t.Errorf("line %d: StateInfo general %+v, fast %+v", i+1, generalInfo, fastInfo)
				}
				if !generalCursor.Equal(fastCursor) {
					t.Errorf("line %d: Cursor state general %d, fast %d", i+1, generalCursor.state, fastCursor.state)
				}
			}
		})
	}
}
