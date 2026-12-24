package diff_test

import (
	"fmt"
	"testing"

	"samouly.fun/crayon"
	"samouly.fun/crayon/diff"
	"samouly.fun/crayon/internal/slab"
)

func TestBuilderInvalidLineNumbers(t *testing.T) {
	modes := []struct {
		name     string
		call     func(*diff.Builder, string, int, int)
		unsynced bool
		context  bool
	}{
		{name: "Old", call: func(b *diff.Builder, src string, oldLine, _ int) { b.Old(src, oldLine) }},
		{name: "New", call: func(b *diff.Builder, src string, _, newLine int) { b.New(src, newLine) }},
		{name: "Context/synced", call: func(b *diff.Builder, src string, oldLine, newLine int) { b.Context(src, oldLine, newLine) }, context: true},
		{name: "Context/unsynced", call: func(b *diff.Builder, src string, oldLine, newLine int) { b.Context(src, oldLine, newLine) }, unsynced: true, context: true},
	}
	newBuilder := func(unsynced bool) *diff.Builder {
		b := diff.NewBuilder(crayon.Lookup("go"))
		if unsynced {
			b.SkipOld("/* setup")
		}
		return b
	}

	t.Run("empty_bytes", func(t *testing.T) {
		for _, mode := range modes {
			for _, line := range []int{0, -1, slab.MaxLine + 1} {
				t.Run(fmt.Sprintf("%s/%d", mode.name, line), func(t *testing.T) {
					b := newBuilder(mode.unsynced)
					before := b.Bytes()
					mode.call(b, "x := 1", line, line)
					if after := b.Bytes(); after != before {
						t.Errorf("Bytes grew from %d to %d", before, after)
					}
				})
			}
		}
	})

	t.Run("scanner_continuity", func(t *testing.T) {
		for _, mode := range modes {
			t.Run(mode.name, func(t *testing.T) {
				b := newBuilder(mode.unsynced)
				mode.call(b, "/* invalid", 0, 0)
				mode.call(b, "still */ x := 1", 1, 1)
				idx := b.Build()
				if mode.name != "New" {
					if got := idx.Old(1); len(got) == 0 || got[0].Class() != crayon.Comment {
						t.Errorf("old tokens after invalid opener = %v, want leading comment", got)
					}
				}
				if mode.name != "Old" {
					if got := idx.New(1); len(got) == 0 || got[0].Class() != crayon.Comment {
						t.Errorf("new tokens after invalid opener = %v, want leading comment", got)
					}
				}
			})
		}
	})

	t.Run("mixed_context", func(t *testing.T) {
		for _, mode := range modes {
			if !mode.context {
				continue
			}
			for _, tc := range []struct {
				name             string
				oldLine, newLine int
				wantOld          bool
			}{
				{name: "old_valid", oldLine: 1, newLine: 0, wantOld: true},
				{name: "new_valid", oldLine: 0, newLine: 1},
			} {
				t.Run(mode.name+"/"+tc.name, func(t *testing.T) {
					b := newBuilder(mode.unsynced)
					mode.call(b, "x := 1", tc.oldLine, tc.newLine)
					idx := b.Build()
					oldTokens, newTokens := idx.Old(1), idx.New(1)
					if tc.wantOld {
						if len(oldTokens) == 0 || newTokens != nil {
							t.Errorf("old valid/new invalid stored old=%v new=%v, want only old tokens", oldTokens, newTokens)
						}
					} else if oldTokens != nil || len(newTokens) == 0 {
						t.Errorf("old invalid/new valid stored old=%v new=%v, want only new tokens", oldTokens, newTokens)
					}
				})
			}
		}
	})

	t.Run("no_divergence_clone", func(t *testing.T) {
		for _, mode := range modes {
			t.Run(mode.name, func(t *testing.T) {
				b := newBuilder(false)
				b.Context("package p", 1, 1)
				if mode.unsynced {
					b.SkipOld("/* setup")
				}
				before := b.Bytes()
				mode.call(b, "x := 2", 0, -1)
				if after := b.Bytes(); after != before {
					t.Errorf("Bytes grew from %d to %d after invalid lines", before, after)
				}
				idx := b.Build()
				if len(idx.Old(1)) == 0 || len(idx.New(1)) == 0 {
					t.Error("valid shared context was not preserved")
				}
			})
		}
	})

	t.Run("valid_boundaries", func(t *testing.T) {
		for _, mode := range modes {
			for _, line := range []int{1, slab.MaxLine} {
				t.Run(fmt.Sprintf("%s/%d", mode.name, line), func(t *testing.T) {
					b := newBuilder(mode.unsynced)
					mode.call(b, "x := 1", line, line)
					idx := b.Build()
					oldTokens, newTokens := idx.Old(line), idx.New(line)
					if mode.name != "New" && len(oldTokens) == 0 {
						t.Error("valid old-side line has no tokens")
					}
					if mode.name != "Old" && len(newTokens) == 0 {
						t.Error("valid new-side line has no tokens")
					}
					if mode.name == "Old" && newTokens != nil {
						t.Error("Old unexpectedly stored new-side tokens")
					}
					if mode.name == "New" && oldTokens != nil {
						t.Error("New unexpectedly stored old-side tokens")
					}
				})
			}
		}
	})
}
