package diff_test

import (
	"reflect"
	"testing"

	"samouly.fun/crayon"
	"samouly.fun/crayon/diff"
)

func TestMovedBlocksSkipsSamePositionCandidates(t *testing.T) {
	tests := []struct {
		name               string
		oldLines, newLines []string
		want               []diff.MovedBlock
	}{
		{
			name:     "duplicate lines do not hide a same-position exact match",
			oldLines: []string{"x()", "a", "a", "b"},
			newLines: []string{"u0", "u1", "a", "x()", "a", "c"},
		},
		{
			name:     "same-position similar line is not a move",
			oldLines: []string{"x()", "a := 1"},
			newLines: []string{"uniqueD", "c := 1", "x()"},
		},
		{
			name:     "genuine renamed move survives same-position candidate",
			oldLines: []string{"x()", "a := 1"},
			newLines: []string{"u1", "b := 1", "u2", "c := 1", "x()"},
			want: []diff.MovedBlock{{
				Old: diff.LineRange{Start: 1, End: 2}, New: diff.LineRange{Start: 3, End: 4},
				Renamed: true, Similarity: 0.8125,
			}},
		},
		{
			name:     "genuine exact move control",
			oldLines: []string{"one", "move", "two", "three"},
			newLines: []string{"one", "two", "three", "move"},
			want: []diff.MovedBlock{{
				Old: diff.LineRange{Start: 1, End: 2}, New: diff.LineRange{Start: 3, End: 4},
				Similarity: 1,
			}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := diff.MovedBlocks(crayon.Lookup("go"), tt.oldLines, tt.newLines)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("MovedBlocks() = %#v, want %#v", got, tt.want)
			}
		})
	}
}
