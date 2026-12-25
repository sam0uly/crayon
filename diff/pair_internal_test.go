package diff

import (
	"fmt"
	"maps"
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

type scoredPairKey struct{ old, new int }

func referencePairGapGreedy(olo, ohi, nlo, nhi int, out *[]Pair, score func(old, new int) float64) {
	i, j := olo, nlo
	for i < ohi && j < nhi {
		bestA, bestB := -1, -1
		bestScore := 0.0
		limitA := min(ohi, i+pairWindow)
		limitB := min(nhi, j+pairWindow)
		for a := i; a < limitA; a++ {
			for b := j; b < limitB; b++ {
				s := score(a, b)
				if s < pairThreshold {
					continue
				}
				if bestA < 0 || s > bestScore {
					bestA, bestB, bestScore = a, b, s
				}
			}
		}
		if bestA < 0 {
			*out = append(*out, Pair{Old: i, New: -1})
			i++
			continue
		}
		for k := i; k < bestA; k++ {
			*out = append(*out, Pair{Old: k, New: -1})
		}
		for k := j; k < bestB; k++ {
			*out = append(*out, Pair{Old: -1, New: k})
		}
		*out = append(*out, Pair{Old: bestA, New: bestB})
		i, j = bestA+1, bestB+1
	}
	for ; i < ohi; i++ {
		*out = append(*out, Pair{Old: i, New: -1})
	}
	for ; j < nhi; j++ {
		*out = append(*out, Pair{Old: -1, New: j})
	}
}

func wordTokensPerLine(lines []string) [][]lexicalToken {
	out := make([][]lexicalToken, len(lines))
	for i, line := range lines {
		out[i] = tokenizeWords(line)
	}
	return out
}

func greedyPairCases() []struct {
	name     string
	old, new [][]lexicalToken
} {
	oldDissimilar := make([]string, 40)
	newDissimilar := make([]string, 35)
	for i := range oldDissimilar {
		oldDissimilar[i] = fmt.Sprintf("old%d alpha", i)
	}
	for i := range newDissimilar {
		newDissimilar[i] = fmt.Sprintf("new%d omega", i)
	}

	oldModified := make([]string, 70)
	newModified := make([]string, 65)
	for i := range oldModified {
		oldModified[i] = fmt.Sprintf("name%d := value%d", i, i)
	}
	for i := range newModified {
		if i%7 == 0 {
			newModified[i] = oldModified[(i*3)%len(oldModified)]
		} else {
			newModified[i] = fmt.Sprintf("name%d := changed%d", i, i)
		}
	}

	oldTies := make([][]lexicalToken, 40)
	newTies := make([][]lexicalToken, 35)
	for i := range oldTies {
		oldTies[i] = []lexicalToken{
			{text: "shared", class: 1, word: true},
			{text: fmt.Sprintf("old%d", i), class: 1, word: true},
		}
	}
	for i := range newTies {
		newTies[i] = []lexicalToken{
			{text: "shared", class: 1, word: true},
			{text: fmt.Sprintf("new%d", i), class: 2, word: true},
		}
	}
	return []struct {
		name     string
		old, new [][]lexicalToken
	}{
		{name: "dissimilar", old: wordTokensPerLine(oldDissimilar), new: wordTokensPerLine(newDissimilar)},
		{name: "modified", old: wordTokensPerLine(oldModified), new: wordTokensPerLine(newModified)},
		{name: "threshold-ties", old: oldTies, new: newTies},
	}
}

func TestPairGapGreedyParityAndMemoization(t *testing.T) {
	for _, tc := range greedyPairCases() {
		for _, transposed := range []bool{false, true} {
			name := tc.name
			oldTok, newTok := tc.old, tc.new
			if transposed {
				name += "/transposed"
				oldTok, newTok = newTok, oldTok
			}
			t.Run(name, func(t *testing.T) {
				olo, nlo := 3, 2
				oldPadded := append(make([][]lexicalToken, olo), oldTok...)
				newPadded := append(make([][]lexicalToken, nlo), newTok...)
				ohi, nhi := len(oldPadded), len(newPadded)
				score := func(a, b int) float64 { return lineSimilarity(oldPadded[a], newPadded[b]) }

				referenceCalls := make(map[scoredPairKey]int)
				var want []Pair
				referencePairGapGreedy(olo, ohi, nlo, nhi, &want, func(a, b int) float64 {
					referenceCalls[scoredPairKey{a, b}]++
					return score(a, b)
				})
				var got []Pair
				pairGapGreedy(oldPadded, newPadded, olo, ohi, nlo, nhi, &got)
				if !slices.Equal(got, want) {
					t.Fatalf("pairs differ from unmemoized reference\ngot:  %v\nwant: %v", got, want)
				}

				plainCalls := make(map[scoredPairKey]int)
				var plain []Pair
				pairGapGreedyUsing(olo, ohi, nlo, nhi, &plain, false, func(a, b int) float64 {
					plainCalls[scoredPairKey{a, b}]++
					return score(a, b)
				})
				if !slices.Equal(plain, want) || !maps.Equal(plainCalls, referenceCalls) {
					t.Fatal("explicit unmemoized path differs from the reference loop")
				}

				memoCalls := make(map[scoredPairKey]int)
				var instrumented []Pair
				pairGapGreedyUsing(olo, ohi, nlo, nhi, &instrumented, true, func(a, b int) float64 {
					memoCalls[scoredPairKey{a, b}]++
					return score(a, b)
				})
				if !slices.Equal(instrumented, want) {
					t.Fatalf("instrumented pairs differ from reference\ngot:  %v\nwant: %v", instrumented, want)
				}
				if len(memoCalls) != len(referenceCalls) {
					t.Fatalf("memo computed %d distinct pairs, reference visited %d", len(memoCalls), len(referenceCalls))
				}
				totalReferenceCalls := 0
				for pair, count := range referenceCalls {
					totalReferenceCalls += count
					if memoCalls[pair] != 1 {
						t.Fatalf("pair %v computed %d times, want exactly once", pair, memoCalls[pair])
					}
				}
				if totalReferenceCalls <= len(referenceCalls) {
					t.Fatalf("case has no repeated reference pairs: %d calls for %d pairs", totalReferenceCalls, len(referenceCalls))
				}
			})
		}
	}
}

func TestPairGapGreedyFastPathBoundaries(t *testing.T) {
	for _, tc := range []struct{ n, m int }{{1, 1}, {16, 16}, {16, 17}, {1, 5000}, {2, 2500}} {
		t.Run(fmt.Sprintf("%dx%d", tc.n, tc.m), func(t *testing.T) {
			oldLines := make([]string, tc.n)
			newLines := make([]string, tc.m)
			for i := range oldLines {
				oldLines[i] = fmt.Sprintf("old%d alpha", i)
			}
			for i := range newLines {
				newLines[i] = fmt.Sprintf("new%d omega", i)
			}
			oldTok, newTok := wordTokensPerLine(oldLines), wordTokensPerLine(newLines)
			score := func(a, b int) float64 { return lineSimilarity(oldTok[a], newTok[b]) }
			referenceCalls := make(map[scoredPairKey]int)
			var want, got []Pair
			referencePairGapGreedy(0, tc.n, 0, tc.m, &want, func(a, b int) float64 {
				referenceCalls[scoredPairKey{a, b}]++
				return score(a, b)
			})
			pairGapGreedy(oldTok, newTok, 0, tc.n, 0, tc.m, &got)
			if !slices.Equal(got, want) {
				t.Fatalf("pairs differ at cell boundary\ngot:  %v\nwant: %v", got, want)
			}

			memoize := tc.n > 1 && tc.m > 0 && tc.n > pairWindow*pairWindow/tc.m
			calls := make(map[scoredPairKey]int)
			var instrumented []Pair
			pairGapGreedyUsing(0, tc.n, 0, tc.m, &instrumented, memoize, func(a, b int) float64 {
				calls[scoredPairKey{a, b}]++
				return score(a, b)
			})
			if !slices.Equal(instrumented, want) {
				t.Fatal("instrumented boundary path changed pairs")
			}
			if !memoize && !maps.Equal(calls, referenceCalls) {
				t.Fatal("small-gap path is not the original unmemoized loop")
			}
			if memoize {
				if len(calls) != len(referenceCalls) {
					t.Fatalf("memo visited %d distinct pairs, want %d", len(calls), len(referenceCalls))
				}
				for pair, count := range calls {
					if count != 1 {
						t.Fatalf("memoized pair %v computed %d times", pair, count)
					}
				}
			}
		})
	}
}
