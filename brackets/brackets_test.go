package brackets

import (
	"testing"

	"samouly.fun/crayon"
)

func TestMatchedNestedAndRainbow(t *testing.T) {
	lang := crayon.Detect("main.go", "")
	src := "func f() {\n\txs := []int{1}\n\t_ = (xs)\n}"
	res := Analyze(lang, src)
	if len(res.Diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", res.Diagnostics)
	}
	if res.Depth != 0 || res.MaxDepth != 2 {
		t.Fatalf("depth = %d, max = %d, want 0 and 2", res.Depth, res.MaxDepth)
	}
	if len(res.Pairs) != 5 {
		t.Fatalf("pairs = %d, want 5: %+v", len(res.Pairs), res.Pairs)
	}
	for _, p := range res.Pairs {
		if p.Open.Line < 0 || p.Close.Line < p.Open.Line {
			t.Fatalf("bad pair positions: %+v", p)
		}
		if p.Rainbow < 0 || p.Rainbow > 5 {
			t.Fatalf("bad rainbow: %+v", p)
		}
	}
}

func TestIgnoresStringsAndComments(t *testing.T) {
	lang := crayon.Detect("main.go", "")
	src := "s := \"( [ {\"\n// ) ] }\nvar _ = `([{`\n"
	res := Analyze(lang, src)
	if len(res.Pairs) != 0 || len(res.Diagnostics) != 0 {
		t.Fatalf("brackets inside string/comment counted: %+v %+v", res.Pairs, res.Diagnostics)
	}
}

func TestUnmatchedAndMismatch(t *testing.T) {
	lang := crayon.Detect("main.go", "")
	res := Analyze(lang, "([)]")
	if len(res.Pairs) != 1 || res.Pairs[0].Kind != Paren {
		t.Fatalf("pairs = %+v, want one paren pair", res.Pairs)
	}
	if len(res.Diagnostics) != 2 {
		t.Fatalf("diagnostics = %+v, want unmatched open [ and close ]", res.Diagnostics)
	}
}

func TestJSONNeutralPunctuationStillMatches(t *testing.T) {
	lang := crayon.Detect("data.json", "")
	res := Analyze(lang, `{"a":[1,2]}`)
	if len(res.Diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", res.Diagnostics)
	}
	if len(res.Pairs) != 2 || res.MaxDepth != 2 {
		t.Fatalf("pairs=%d maxdepth=%d, want 2 and 2", len(res.Pairs), res.MaxDepth)
	}
}

func TestCRLFAndEmpty(t *testing.T) {
	lang := crayon.Detect("main.go", "")
	res := Analyze(lang, "f(\r\n\tx,\r\n)")
	if len(res.Pairs) != 1 || len(res.Diagnostics) != 0 {
		t.Fatalf("CRLF result: %+v", res)
	}
	if got := Analyze(lang, ""); len(got.Pairs) != 0 || len(got.Diagnostics) != 0 {
		t.Fatalf("empty result: %+v", got)
	}
	if got := Analyze(nil, "()"); len(got.Pairs) != 0 {
		t.Fatalf("nil language result: %+v", got)
	}
}

func TestLineEndingOffsets(t *testing.T) {
	tests := []struct {
		name       string
		src        string
		want       []Pos
		wantBytes  string
		diagnostic bool
	}{
		{"CRLF pair", "f(\r\n\tx,\r\n)", []Pos{{0, 1, 1}, {2, 0, 9}}, "()", false},
		{"mixed endings and lone CR", "f(\r\n[\n]\r\n)\r", []Pos{{1, 0, 4}, {2, 0, 6}, {0, 1, 1}, {3, 0, 9}}, "[]()", false},
		{"CRLF diagnostic", "a\r\n)\r\n", []Pos{{1, 0, 3}}, ")", true},
		{"LF control", "f(\n\tx,\n)", []Pos{{0, 1, 1}, {2, 0, 7}}, "()", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := Analyze(crayon.Detect("main.go", ""), tt.src)
			var got []Pos
			if tt.diagnostic {
				if len(res.Diagnostics) != 1 {
					t.Fatalf("diagnostics = %+v, want one", res.Diagnostics)
				}
				got = append(got, res.Diagnostics[0].Pos)
			} else {
				if len(res.Pairs) != len(tt.want)/2 {
					t.Fatalf("pairs = %+v, want %d", res.Pairs, len(tt.want)/2)
				}
				for _, p := range res.Pairs {
					got = append(got, p.Open, p.Close)
				}
			}
			for i, want := range tt.want {
				if got[i] != want {
					t.Errorf("position %d = %+v, want %+v", i, got[i], want)
				}
				offset := got[i].Offset
				if offset < 0 || offset >= len(tt.src) || tt.src[offset] != tt.wantBytes[i] {
					t.Errorf("offset %d does not index %q", offset, tt.wantBytes[i])
				}
			}
		})
	}
}
