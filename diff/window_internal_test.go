package diff

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"samouly.fun/crayon"
)

func loadInternalFixture(t *testing.T) ([]string, *crayon.Language) {
	t.Helper()
	path := filepath.Join("..", "testdata", "sample.go")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	return lines, crayon.Lookup("go")
}

func fullCursorAt(lang *crayon.Language, lines []string, line int) crayon.Cursor {
	sc := crayon.NewScanner(lang)
	var buf []crayon.Span
	for i := 0; i < line && i < len(lines); i++ {
		buf = sc.ScanLine(buf[:0], lines[i])
	}
	return sc.Cursor()
}

func TestWindowIndexCheckpointsMatchFullScan(t *testing.T) {
	lines, lang := loadInternalFixture(t)
	w := NewWindowIndex(lang, lines, 4)
	defer w.Close()
	for _, line := range []int{1, 21, 15, 9, 29} {
		_ = w.Line(line)
	}
	if len(w.checkpoints.entries) == 0 {
		t.Fatal("no checkpoints recorded")
	}
	for key, saved := range w.checkpoints.entries {
		if !saved.Equal(fullCursorAt(lang, lines, key)) {
			t.Fatalf("checkpoint at line %d differs from full scan", key)
		}
	}

	w.SetMaxWindows(2)
	for line := 1; line <= len(lines); line += 4 {
		_ = w.Line(line)
	}
	if len(w.cache.entries) > 2 {
		t.Fatalf("cache holds %d windows, want <= 2", len(w.cache.entries))
	}
	w.Close()
	if len(w.cache.entries) != 0 || len(w.checkpoints.entries) != 0 || w.lines != nil {
		t.Fatal("Close did not release caches or lines")
	}
}

func TestHunkIndexSeedsCheckpointAtHunkStart(t *testing.T) {
	lines, lang := loadInternalFixture(t)
	h := NewHunkIndex(lang, lines, []LineRange{{Start: 2, End: 15}}, 3)
	defer h.Close()

	// 1-based line 12 is 0-based 11: a later window in hunk [2,15).
	if got := h.Line(12); len(got) == 0 {
		t.Fatalf("line 12 returned no tokens")
	}
	if got := h.TokenizedLines(); got != 3 {
		t.Fatalf("TokenizedLines = %d, want 3 (one window)", got)
	}
	cp, ok := h.checkpoints.get(2)
	if !ok {
		t.Fatal("hunk start checkpoint was not seeded")
	}
	if !cp.Equal(fullCursorAt(lang, lines, 2)) {
		t.Fatal("hunk start checkpoint differs from full scan")
	}
}

func statefulWindowSource(language string) []string {
	lines := make([]string, 216)
	for i := range lines {
		switch language {
		case "go":
			switch i % 24 {
			case 1:
				lines[i] = "/* comment opener"
			case 2:
				lines[i] = "comment body"
			case 3:
				lines[i] = "comment closer */"
			case 7:
				lines[i] = "raw := `string opener"
			case 8:
				lines[i] = "raw string body"
			case 9:
				lines[i] = "raw string closer`"
			default:
				lines[i] = fmt.Sprintf("value%d := %d // line", i, i)
			}
		case "shell":
			switch i % 24 {
			case 1:
				lines[i] = "cat <<EOF"
			case 2:
				lines[i] = "heredoc body $value"
			case 3:
				lines[i] = "EOF"
			case 7:
				lines[i] = "printf 'string opener"
			case 8:
				lines[i] = "string body"
			case 9:
				lines[i] = "string closer'"
			default:
				lines[i] = fmt.Sprintf("value%d=%d # line", i, i)
			}
		}
	}
	return lines
}

func fullScanTokens(lang *crayon.Language, lines []string) [][]crayon.Token {
	out := make([][]crayon.Token, len(lines))
	sc := crayon.NewScanner(lang)
	var buf []crayon.Span
	for i, line := range lines {
		buf = sc.ScanLine(buf[:0], line)
		out[i] = packSpansTokens(line, buf)
	}
	return out
}

func checkCheckpointInvariants(t *testing.T, table *checkpointTable, lang *crayon.Language, lines []string) {
	t.Helper()
	if len(table.ordered) > maxCheckpointEntries || len(table.entries) != len(table.ordered) {
		t.Fatalf("checkpoint counts = %d sorted, %d mirror; want equal and <= %d", len(table.ordered), len(table.entries), maxCheckpointEntries)
	}
	for i, entry := range table.ordered {
		if i > 0 && table.ordered[i-1].key >= entry.key {
			t.Fatalf("checkpoint keys not strictly sorted at %d: %v", i, table.ordered)
		}
		if mirror, ok := table.entries[entry.key]; !ok || mirror != entry.cursor || !mirror.Equal(*entry.cursor) {
			t.Fatalf("checkpoint mirror differs at key %d", entry.key)
		}
		if want := fullCursorAt(lang, lines, entry.key); !entry.cursor.Equal(want) {
			t.Fatalf("checkpoint at boundary %d differs from full scan", entry.key)
		}
	}
}

func checkCheckpointsCleared(t *testing.T, table *checkpointTable) {
	t.Helper()
	if len(table.entries) != 0 || len(table.ordered) != 0 {
		t.Fatal("clear left live checkpoint entries")
	}
	storage := table.ordered[:cap(table.ordered)]
	for i := range storage {
		if storage[i].cursor != nil {
			t.Fatalf("clear retained cursor pointer in backing slot %d", i)
		}
	}
}

func TestWindowIndexAccessParity(t *testing.T) {
	for _, language := range []string{"go", "shell"} {
		lang := crayon.Lookup(language)
		lines := statefulWindowSource(language)
		want := fullScanTokens(lang, lines)
		for _, kind := range []string{"window", "hunk"} {
			for _, access := range []string{"descending", "forward-backward", "random"} {
				t.Run(language+"/"+kind+"/"+access, func(t *testing.T) {
					var index interface {
						Line(int) []crayon.Token
						Close()
					}
					var table *checkpointTable
					if kind == "window" {
						w := NewWindowIndex(lang, lines, 3)
						index, table = w, &w.checkpoints
					} else {
						h := NewHunkIndex(lang, lines, []LineRange{{Start: 0, End: len(lines)}}, 3)
						index, table = h, &h.checkpoints
					}
					defer index.Close()

					var order []int
					switch access {
					case "descending":
						for line := len(lines); line >= 1; line-- {
							order = append(order, line)
						}
					case "forward-backward":
						for line := 1; line <= len(lines); line++ {
							order = append(order, line)
						}
						for line := len(lines); line >= 1; line-- {
							order = append(order, line)
						}
					case "random":
						for _, i := range rand.New(rand.NewSource(73)).Perm(len(lines)) {
							order = append(order, i+1)
						}
					}
					for _, line := range order {
						if got := index.Line(line); !slices.Equal(got, want[line-1]) {
							t.Fatalf("line %d tokens = %v, want full scan %v", line, got, want[line-1])
						}
					}
					checkCheckpointInvariants(t, table, lang, lines)
				})
			}
		}
	}
}

func TestCheckpointTableOrderAndEviction(t *testing.T) {
	var table checkpointTable
	if _, ok := table.get(0); ok {
		t.Fatal("zero table get succeeded")
	}
	if _, _, ok := table.nearest(0); ok {
		t.Fatal("zero table nearest succeeded")
	}
	table.clear()
	for i := 0; i < maxCheckpointEntries; i++ {
		table.set(i*10, crayon.Cursor{})
	}
	table.set(325, crayon.Cursor{})
	if len(table.ordered) != maxCheckpointEntries {
		t.Fatalf("checkpoint count = %d, want %d", len(table.ordered), maxCheckpointEntries)
	}
	if _, ok := table.get(320); ok {
		t.Fatal("smallest-gap tie did not evict the lowest interior key 320")
	}
	for _, key := range []int{0, 325, 630} {
		if _, ok := table.get(key); !ok {
			t.Fatalf("protected checkpoint %d was evicted", key)
		}
	}
	for i, entry := range table.ordered {
		if i > 0 && table.ordered[i-1].key >= entry.key {
			t.Fatalf("keys not sorted after eviction: %v", table.ordered)
		}
	}

	goCursor := crayon.NewScanner(crayon.Lookup("go")).Cursor()
	shellCursor := crayon.NewScanner(crayon.Lookup("shell")).Cursor()
	table.set(325, goCursor)
	table.set(325, shellCursor)
	if got, ok := table.get(325); !ok || got.Language() != crayon.Lookup("shell") {
		t.Fatal("setting an existing key did not update its cursor")
	}
	if _, _, ok := table.nearest(-1); ok {
		t.Fatal("nearest returned a predecessor for a target before all keys")
	}
	if _, key, ok := table.nearest(324); !ok || key != 310 {
		t.Fatalf("nearest(324) key = %d, %v; want 310, true", key, ok)
	}

	for _, key := range rand.New(rand.NewSource(91)).Perm(500) {
		table.set(key*7, crayon.Cursor{})
		if len(table.ordered) > maxCheckpointEntries {
			t.Fatalf("checkpoint cap exceeded after key %d", key)
		}
		for i := 1; i < len(table.ordered); i++ {
			if table.ordered[i-1].key >= table.ordered[i].key {
				t.Fatalf("keys not sorted after random key %d", key)
			}
		}
	}
	table.init()
	if table.entries != nil {
		t.Fatal("init retained the checkpoint map")
	}
	checkCheckpointsCleared(t, &table)
}

func TestScannerGridSurvivesLateJump(t *testing.T) {
	lang := crayon.Lookup("shell")
	lines := statefulWindowSource("shell")
	var table checkpointTable
	const target = 215
	sc := scannerAt(lang, lines, &table, target)
	if got, want := sc.Cursor(), fullCursorAt(lang, lines, target); !got.Equal(want) {
		t.Fatal("scanner state at target differs from full scan")
	}
	if _, ok := table.get(target); !ok {
		t.Fatal("exact target checkpoint was not retained")
	}
	before := len(table.ordered)
	_ = scannerAt(lang, lines, &table, target)
	if len(table.ordered) != before {
		t.Fatal("exact target lookup added duplicate checkpoints")
	}
	checkCheckpointInvariants(t, &table, lang, lines)
	for _, quadrant := range []int{40, 100, 160, 210} {
		_, key, ok := table.nearest(quadrant)
		if !ok || key > quadrant || quadrant-key > 12 {
			t.Fatalf("late jump left poor coverage near %d: nearest key %d, %v; all keys %v", quadrant, key, ok, table.ordered)
		}
	}
}

func TestCheckpointSearchBoundary(t *testing.T) {
	var table checkpointTable
	for size := 0; size <= checkpointLinearMaxLen+1; size++ {
		table.clear()
		checkCheckpointsCleared(t, &table)
		for i := size - 1; i >= 0; i-- {
			table.set(i*2, crayon.Cursor{})
		}
		for target := -1; target <= size*2; target++ {
			_, key, ok := table.nearest(target)
			wantNearest := target >= 0 && size > 0
			if ok != wantNearest {
				t.Fatalf("size %d nearest(%d) ok = %v, want %v", size, target, ok, wantNearest)
			}
			if wantNearest {
				wantKey := min(target/2, size-1) * 2
				if key != wantKey {
					t.Fatalf("size %d nearest(%d) key = %d, want %d", size, target, key, wantKey)
				}
			}

			_, ok = table.get(target)
			wantGet := target >= 0 && target%2 == 0 && target/2 < size
			if ok != wantGet {
				t.Fatalf("size %d get(%d) ok = %v, want %v", size, target, ok, wantGet)
			}
		}
	}
}

func TestCheckpointLazyInitAndStrideFloor(t *testing.T) {
	lang := crayon.Lookup("go")
	lines := statefulWindowSource("go")[:20]
	w := NewWindowIndex(lang, lines, 4)
	if w.checkpoints.entries != nil || len(w.checkpoints.ordered) != 0 || cap(w.checkpoints.ordered) != 0 {
		t.Fatal("NewWindowIndex eagerly allocated checkpoint storage")
	}
	_ = w.Line(20)
	for _, key := range []int{4, 8, 12, 16} {
		if _, ok := w.checkpoints.get(key); !ok {
			t.Fatalf("window-stride checkpoint %d is missing; all: %v", key, w.checkpoints.ordered)
		}
	}
	for _, key := range []int{1, 2, 3, 5} {
		if _, ok := w.checkpoints.get(key); ok {
			t.Fatalf("window stride recorded per-line checkpoint %d", key)
		}
	}
	checkCheckpointInvariants(t, &w.checkpoints, lang, lines)
	w.Close()
	checkCheckpointsCleared(t, &w.checkpoints)

	h := NewHunkIndex(lang, lines, []LineRange{{Start: 0, End: len(lines)}}, 4)
	if h.checkpoints.entries != nil || len(h.checkpoints.ordered) != 0 || cap(h.checkpoints.ordered) != 0 {
		t.Fatal("NewHunkIndex eagerly allocated checkpoint storage")
	}
	h.Close()
	checkCheckpointsCleared(t, &h.checkpoints)

	var direct checkpointTable
	_ = scannerAt(lang, lines, &direct, 5)
	if _, ok := direct.get(1); !ok {
		t.Fatal("direct scannerAt call lost its default stride floor of one")
	}
}
