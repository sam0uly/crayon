package crayon

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestJSXGenericCRBoundary(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
		modes []int
	}{
		{"CRLF multiline", []string{"const el = <List<Item>\r", "  items={rows}\r", "/>;\r", "const after = 1;\r"}, []int{modeTag, modeTag, modeJS, modeJS}},
		{"bare CR attributes", []string{"const el = <List<Item>\r  items={rows}\r", "/>;\r", "const after = 1;\r"}, []int{modeTag, modeJS, modeJS}},
		{"LF control", []string{"const el = <List<Item>", "  items={rows}", "/>;", "const after = 1;"}, []int{modeTag, modeTag, modeJS, modeJS}},
	}
	oldFS := typescriptJSX.fastScan
	defer func() { typescriptJSX.fastScan = oldFS }()
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			typescriptJSX.fastScan = fsNone
			general := NewScanner(typescriptJSX)
			typescriptJSX.fastScan = fsJS
			fast := NewScanner(typescriptJSX)
			for i, line := range tc.lines {
				reference := strings.ReplaceAll(line, "\r", " ")
				wantSpans := general.ScanLine(nil, reference)
				wantState, wantInfo := general.st, general.StateInfo()
				gotSpans := fast.ScanLine(nil, line)
				gotInfo := fast.StateInfo()
				if !slices.Equal(gotSpans, wantSpans) || fast.st != wantState || !reflect.DeepEqual(gotInfo, wantInfo) {
					t.Errorf("line %d: got spans %v st %d info %+v; want spans %v st %d info %+v", i+1, gotSpans, fast.st, gotInfo, wantSpans, wantState, wantInfo)
				}
				if gotInfo.JSXMode != tc.modes[i] {
					t.Errorf("line %d: JSX mode = %d, want %d", i+1, gotInfo.JSXMode, tc.modes[i])
				}
				for _, sp := range gotSpans {
					text := line[sp.Start:sp.End]
					want := Operator
					switch text {
					case "<", ">":
					case "Item":
						want = Type
					case "items":
						want = Key
					default:
						continue
					}
					if sp.Class != want {
						t.Errorf("line %d: %q class = %v, want %v", i+1, text, sp.Class, want)
					}
				}
				if i == len(tc.lines)-1 {
					want := []tok{{Keyword, "const"}, {Operator, "="}, {Number, "1"}, {Punct, ";"}}
					if got := tokens(line, gotSpans); !equalTokens(got, want) {
						t.Errorf("following JS tokens = %v, want %v", got, want)
					}
				}
			}
		})
	}
}
