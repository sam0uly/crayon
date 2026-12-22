package crayon

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestMarkdownFastPathNonZeroStateParity(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
	}{
		{"carried triple prose/heading", []string{"``` foo `", "plain text", "# heading"}},
		{"mid-line close then Go fence", []string{"``` foo `", "done ```", "```go", "var x = 1", "```"}},
		{"zero-state prose/fence control", []string{"plain text", "```go", "var x = 1", "```"}},
	}
	oldFS := markdownLang.fastScan
	defer func() { markdownLang.fastScan = oldFS }()
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			markdownLang.fastScan = fsNone
			general := NewScanner(markdownLang)
			markdownLang.fastScan = fsMarkdown
			fast := NewScanner(markdownLang)
			for i, line := range tc.lines {
				wantSpans := general.ScanLine(nil, line)
				wantState, wantInfo, wantCursor := general.st, general.StateInfo(), general.Cursor()
				gotSpans := fast.ScanLine(nil, line)
				gotInfo, gotCursor := fast.StateInfo(), fast.Cursor()
				if !slices.Equal(gotSpans, wantSpans) || fast.st != wantState ||
					!reflect.DeepEqual(gotInfo, wantInfo) || !reflect.DeepEqual(gotCursor, wantCursor) {
					t.Errorf("line %d: fast/general mismatch: spans %v/%v state %#x/%#x StateInfo %+v/%+v Cursor %+v/%+v",
						i+1, gotSpans, wantSpans, fast.st, wantState, gotInfo, wantInfo, gotCursor, wantCursor)
				}
			}
		})
	}
}

func TestMarkdownFenceDegradationParity(t *testing.T) {
	tests := []struct {
		name     string
		lines    []string
		degraded []bool
	}{
		{"fenced code saturation", []string{"```rust", strings.Repeat("/*", 8) + "*/", "```", "after prose"}, []bool{false, true, true, true}},
		{"oversized fence", []string{strings.Repeat("`", 65536), strings.Repeat("`", 65535), "prose"}, []bool{true, true, true}},
		{"below-cap fenced code control", []string{"```rust", "/*/*/*/*/*/*" + "*/", "```", "after prose"}, []bool{false, false, false, false}},
	}
	oldFS := markdownLang.fastScan
	defer func() { markdownLang.fastScan = oldFS }()
	oldRustFS := rustLang.fastScan
	defer func() { rustLang.fastScan = oldRustFS }()
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			markdownLang.fastScan = fsNone
			rustLang.fastScan = fsNone
			general := NewScanner(markdownLang)
			markdownLang.fastScan = fsMarkdown
			rustLang.fastScan = fsCode
			fast := NewScanner(markdownLang)
			for i, line := range tc.lines {
				rustLang.fastScan = fsNone
				general.ScanLine(nil, line)
				rustLang.fastScan = fsCode
				fast.ScanLine(nil, line)
				generalInfo, fastInfo := general.StateInfo(), fast.StateInfo()
				generalCursor, fastCursor := general.Cursor(), fast.Cursor()
				want := tc.degraded[i]
				if generalInfo.Degraded != want || fastInfo.Degraded != want ||
					generalCursor.Degraded() != want || fastCursor.Degraded() != want {
					t.Errorf("line %d: degraded general StateInfo/Cursor %v/%v fast %v/%v, want %v",
						i+1, generalInfo.Degraded, generalCursor.Degraded(), fastInfo.Degraded, fastCursor.Degraded(), want)
				}
				if !reflect.DeepEqual(generalInfo, generalCursor.StateInfo()) ||
					!reflect.DeepEqual(fastInfo, fastCursor.StateInfo()) || !reflect.DeepEqual(fastInfo, generalInfo) {
					t.Errorf("line %d: StateInfo mismatch general %+v cursor %+v fast %+v cursor %+v",
						i+1, generalInfo, generalCursor.StateInfo(), fastInfo, fastCursor.StateInfo())
				}
			}
		})
	}
}
