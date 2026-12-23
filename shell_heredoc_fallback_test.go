package crayon

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestShellHeredocFallback(t *testing.T) {
	tests := []struct {
		name     string
		lines    []string
		want     [][]Span
		states   []scanState
		counts   []int
		degraded []bool
		overflow []bool
		retainHD bool
	}{
		{
			name:   "fallback after opener",
			lines:  []string{`cat <<EOF > "$out"`, "body", "EOF", "echo after"},
			states: []scanState{stateHeredoc, stateHeredoc, 0, 0},
			counts: []int{1, 1, 0, 0},
			want: [][]Span{{{4, 6, Operator}, {6, 9, String}, {10, 11, Operator}, {12, 13, String}, {13, 17, Constant}, {17, 18, String}},
				{{0, 4, String}}, {{0, 3, String}}, {{0, 4, Function}}},
		},
		{
			name:     "fallback with overflow",
			lines:    []string{"cat <<ABCDEFGHIJKLMNOPQRSTUVWXY", `cat <<END > "$out"`},
			states:   []scanState{0, stateHeredoc},
			counts:   []int{0, 1},
			degraded: []bool{true, true},
			overflow: []bool{true, true},
			want: [][]Span{{{4, 6, Operator}},
				{{4, 6, Operator}, {6, 9, String}, {10, 11, Operator}, {12, 13, String}, {13, 17, Constant}, {17, 18, String}}},
		},
		{
			name:   "eight openers then fallback",
			lines:  []string{"cat <<A <<B <<C <<D <<E <<F <<G <<H ${USER}"},
			states: []scanState{stateHeredoc},
			counts: []int{heredocSlots},
			want: [][]Span{{{4, 6, Operator}, {6, 7, String}, {8, 10, Operator}, {10, 11, String},
				{12, 14, Operator}, {14, 15, String}, {16, 18, Operator}, {18, 19, String},
				{20, 22, Operator}, {22, 23, String}, {24, 26, Operator}, {26, 27, String},
				{28, 30, Operator}, {30, 31, String}, {32, 34, Operator}, {34, 35, String},
				{36, 38, Punct}, {38, 42, Constant}, {42, 43, Punct}}},
		},
		{
			name:     "fallback after closed heredoc",
			lines:    []string{"cat <<EOF", "body", "EOF", `cat <<END > "$out"`, "next", "END", "echo after"},
			states:   []scanState{stateHeredoc, stateHeredoc, 0, stateHeredoc, stateHeredoc, 0, 0},
			counts:   []int{1, 1, 0, 1, 1, 0, 0},
			retainHD: true,
			want: [][]Span{{{4, 6, Operator}, {6, 9, String}},
				{{0, 4, String}}, {{0, 3, String}},
				{{4, 6, Operator}, {6, 9, String}, {10, 11, Operator}, {12, 13, String}, {13, 17, Constant}, {17, 18, String}},
				{{0, 4, String}}, {{0, 3, String}}, {{0, 4, Function}}},
		},
		{
			name:   "normal opener without fallback",
			lines:  []string{"cat <<EOF", "body", "EOF", "echo after"},
			states: []scanState{stateHeredoc, stateHeredoc, 0, 0},
			counts: []int{1, 1, 0, 0},
			want: [][]Span{{{4, 6, Operator}, {6, 9, String}},
				{{0, 4, String}}, {{0, 3, String}}, {{0, 4, Function}}},
		},
	}

	oldFS := shellLang.fastScan
	defer func() { shellLang.fastScan = oldFS }()
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			shellLang.fastScan = fsNone
			general := NewScanner(shellLang)
			shellLang.fastScan = fsShell
			fast := NewScanner(shellLang)
			var retainedHD *heredocSet
			for i, line := range tc.lines {
				generalSpans := general.ScanLine(nil, line)
				fastSpans := fast.ScanLine(nil, line)
				fastCursor := fast.Cursor()
				generalCursor := general.Cursor()
				wantDegraded := i < len(tc.degraded) && tc.degraded[i]
				wantOverflow := i < len(tc.overflow) && tc.overflow[i]
				fastOverflow := fast.hd != nil && fast.hd.overflow
				generalOverflow := general.hd != nil && general.hd.overflow
				if tc.retainHD && i == 0 {
					retainedHD = fast.hd
				}
				if tc.retainHD && (retainedHD == nil || fast.hd != retainedHD) {
					t.Errorf("line %d: heredoc queue pointer not retained", i+1)
				}
				if !slices.Equal(generalSpans, tc.want[i]) || !slices.Equal(fastSpans, tc.want[i]) {
					t.Errorf("line %d: spans general %v fast %v, want %v", i+1, generalSpans, fastSpans, tc.want[i])
				}
				n := 0
				if fast.hd != nil {
					n = int(fast.hd.n)
				}
				if fast.st != tc.states[i] || n != tc.counts[i] ||
					tc.counts[i] == 0 && !wantOverflow && fast.hd != nil && *fast.hd != (heredocSet{}) ||
					fastCursor.Degraded() != wantDegraded || generalCursor.Degraded() != wantDegraded ||
					fastOverflow != wantOverflow || generalOverflow != wantOverflow {
					t.Errorf("line %d: got state %#x queue %d degraded fast/general %v/%v overflow fast/general %v/%v, want state %#x queue %d degraded %v overflow %v",
						i+1, fast.st, n, fastCursor.Degraded(), generalCursor.Degraded(), fastOverflow, generalOverflow, tc.states[i], tc.counts[i], wantDegraded, wantOverflow)
				}
				if fast.st != general.st || !reflect.DeepEqual(fast.hd, general.hd) ||
					!reflect.DeepEqual(fastCursor.StateInfo(), generalCursor.StateInfo()) ||
					!reflect.DeepEqual(fastCursor, generalCursor) ||
					!fastCursor.Degraded() && !generalCursor.Degraded() && !fastCursor.Equal(generalCursor) {
					t.Errorf("line %d: fast/general state, queue, StateInfo, or Cursor differs", i+1)
				}
			}
		})
	}
}

func TestShellOverlongDelimiterDegradation(t *testing.T) {
	tests := []struct {
		name      string
		delimiter int
		want      bool
	}{
		{name: "overlong delimiter", delimiter: heredocWordMax + 1, want: true},
		{name: "at limit control", delimiter: heredocWordMax, want: false},
	}
	oldFS := shellLang.fastScan
	defer func() { shellLang.fastScan = oldFS }()
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			shellLang.fastScan = fsNone
			general := NewScanner(shellLang)
			shellLang.fastScan = fsShell
			fast := NewScanner(shellLang)
			lines := []string{"cat <<" + strings.Repeat("A", tc.delimiter), "echo after"}
			for i, line := range lines {
				fast.SkipLine(line)
				general.SkipLine(line)
				gotFast, gotGeneral := fast.StateInfo(), general.StateInfo()
				cursorDegraded := fast.Cursor().Degraded()
				if fast.degraded != tc.want || general.degraded != tc.want || gotFast.Degraded != tc.want || gotGeneral.Degraded != tc.want || cursorDegraded != tc.want {
					t.Errorf("line %d: degraded fast/general = %v/%v, StateInfo = %v/%v, cursor = %v, want %v", i+1, fast.degraded, general.degraded, gotFast.Degraded, gotGeneral.Degraded, cursorDegraded, tc.want)
				}
				if !reflect.DeepEqual(gotFast, gotGeneral) {
					t.Errorf("line %d: fast StateInfo = %+v, general = %+v", i+1, gotFast, gotGeneral)
				}
			}
		})
	}
}
