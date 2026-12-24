package diff

import (
	"math"
	"math/rand"
	"slices"
	"testing"

	"samouly.fun/crayon"
)

type similarityParityCase struct {
	name             string
	oldText, newText string
	a, b             []lexicalToken
}

func sampleLexicalTokens(n int) []lexicalToken {
	toks := make([]lexicalToken, n)
	for i := range toks {
		toks[i] = lexicalToken{text: string(rune('a' + i%26)), class: crayon.Class(i%5 + 1), word: true}
	}
	return toks
}

func similarityParityCases() []similarityParityCase {
	identical := tokenizeWords("alpha := 12")
	below := sampleLexicalTokens(5)
	below[3] = lexicalToken{text: "x", class: 20, word: true}
	below[4] = lexicalToken{text: "y", class: 20, word: true}
	at := slices.Clone(below)
	at[3].class = 4
	above := slices.Clone(at)
	above[4].class = 5
	return []similarityParityCase{
		{name: "empty", oldText: "", newText: ""},
		{name: "left empty", oldText: "old", newText: "new", b: sampleLexicalTokens(1)},
		{name: "right empty", oldText: "old", newText: "new", a: sampleLexicalTokens(1)},
		{name: "whitespace only", oldText: " \t", newText: "\n", a: tokenizeWords(" \t"), b: tokenizeWords("\n")},
		{name: "identical", oldText: "alpha := 12", newText: "alpha := 12", a: identical, b: identical},
		{name: "identical text uses token similarity", oldText: "same", newText: "same", a: sampleLexicalTokens(1), b: sampleLexicalTokens(2)},
		{name: "role change", oldText: "old", newText: "new", a: []lexicalToken{{text: "name", class: 1, word: true}}, b: []lexicalToken{{text: "name", class: 2, word: true}}},
		{name: "same class replacement", oldText: "old", newText: "new", a: []lexicalToken{{text: "old", class: 1, word: true}}, b: []lexicalToken{{text: "new", class: 1, word: true}}},
		{name: "below move threshold", oldText: "old", newText: "new", a: sampleLexicalTokens(5), b: below},
		{name: "at move threshold", oldText: "old", newText: "new", a: sampleLexicalTokens(5), b: at},
		{name: "above move threshold", oldText: "old", newText: "new", a: sampleLexicalTokens(5), b: above},
		{name: "length ratio left shorter", oldText: "old", newText: "new", a: sampleLexicalTokens(1), b: sampleLexicalTokens(2)},
		{name: "length ratio right shorter", oldText: "old", newText: "new", a: sampleLexicalTokens(2), b: sampleLexicalTokens(1)},
		{name: "length ratio near max", oldText: "old", newText: "new", a: sampleLexicalTokens(maxSimTokens), b: sampleLexicalTokens(maxSimTokens - 1)},
		{name: "max tokens", oldText: "old", newText: "new", a: sampleLexicalTokens(maxSimTokens), b: sampleLexicalTokens(maxSimTokens)},
		{name: "max tokens plus one", oldText: "old", newText: "new", a: sampleLexicalTokens(maxSimTokens + 1), b: sampleLexicalTokens(maxSimTokens + 1)},
		{name: "token bag on either side", oldText: "old", newText: "new", a: sampleLexicalTokens(maxSimTokens), b: sampleLexicalTokens(maxSimTokens + 1)},
	}
}

func referenceLineSimilarity(a, b []lexicalToken) float64 {
	fa := nonSpaceTokens(a)
	fb := nonSpaceTokens(b)
	if len(fa) == 0 && len(fb) == 0 {
		return 1
	}
	if len(fa) == 0 || len(fb) == 0 {
		return 0
	}
	if len(fa) > maxSimTokens || len(fb) > maxSimTokens {
		return tokenBagSimilarity(fa, fb)
	}
	n, m := len(fa), len(fb)
	w := m + 1
	dp := make([]uint16, (n+1)*w)
	for i := n - 1; i >= 0; i-- {
		row := i * w
		next := (i + 1) * w
		for j := m - 1; j >= 0; j-- {
			best := max(dp[next+j], dp[row+j+1])
			if wt := tokenMatchWeight(fa[i], fb[j]); wt > 0 {
				if v := dp[next+j+1] + wt; v > best {
					best = v
				}
			}
			dp[row+j] = best
		}
	}
	maxWeight := maxSimCellSize * max(n, m)
	return float64(dp[0]) / float64(maxWeight)
}

func referenceMoveLineMatch(oldLines, newLines []string, oldTok, newTok [][]lexicalToken, i, j int) (float64, bool) {
	if oldLines[i] == newLines[j] {
		return referenceLineSimilarity(oldTok[i], newTok[j]), true
	}
	sim := referenceLineSimilarity(oldTok[i], newTok[j])
	return sim, sim >= moveLineThreshold
}

func TestLineSimilarityParity(t *testing.T) {
	for _, tc := range similarityParityCases() {
		t.Run(tc.name, func(t *testing.T) {
			got := lineSimilarity(tc.a, tc.b)
			want := referenceLineSimilarity(tc.a, tc.b)
			if math.Float64bits(got) != math.Float64bits(want) {
				t.Fatalf("lineSimilarity = %x (%v), want %x (%v)", math.Float64bits(got), got, math.Float64bits(want), want)
			}
		})
	}
}

func TestMoveLineMatchParity(t *testing.T) {
	for _, tc := range similarityParityCases() {
		t.Run(tc.name, func(t *testing.T) {
			oldLines, newLines := []string{tc.oldText}, []string{tc.newText}
			oldTok, newTok := [][]lexicalToken{tc.a}, [][]lexicalToken{tc.b}
			gotSim, gotOK := moveLineMatch(oldLines, newLines, oldTok, newTok, 0, 0)
			wantSim, wantOK := referenceMoveLineMatch(oldLines, newLines, oldTok, newTok, 0, 0)
			if math.Float64bits(gotSim) != math.Float64bits(wantSim) || gotOK != wantOK {
				t.Fatalf("moveLineMatch = (%x, %v), want (%x, %v)", math.Float64bits(gotSim), gotOK, math.Float64bits(wantSim), wantOK)
			}
		})
	}
}

func TestPairGapBoundaryParity(t *testing.T) {
	for _, tc := range []struct {
		name string
		n, m int
	}{
		{name: "optimal at 4096", n: 64, m: 64},
		{name: "greedy at 4097", n: 64, m: 65},
		{name: "greedy transposed at 4097", n: 65, m: 64},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rng := rand.New(rand.NewSource(1))
			makeTokens := func(n int) [][]lexicalToken {
				toks := make([][]lexicalToken, n)
				for i := range toks {
					toks[i] = make([]lexicalToken, 4)
					for j := range toks[i] {
						toks[i][j] = lexicalToken{text: string(rune('a' + rng.Intn(4))), class: crayon.Class(rng.Intn(3)), word: true}
					}
				}
				return toks
			}
			oldTok, newTok := makeTokens(tc.n), makeTokens(tc.m)
			var optimal, greedy []Pair
			pairGapOptimal(oldTok, newTok, 0, tc.n, 0, tc.m, &optimal)
			pairGapGreedy(oldTok, newTok, 0, tc.n, 0, tc.m, &greedy)
			if slices.Equal(optimal, greedy) {
				t.Fatal("test inputs do not distinguish optimal from greedy pairing")
			}
			want := greedy
			if tc.n*tc.m <= maxPairCells {
				want = optimal
			}
			var got []Pair
			pairGap(oldTok, newTok, 0, tc.n, 0, tc.m, &got)
			if !slices.Equal(got, want) {
				t.Fatalf("pairGap selected a different boundary path\ngot:  %v\nwant: %v", got, want)
			}
		})
	}
}
