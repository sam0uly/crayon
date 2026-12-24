package crayon

import (
	"fmt"
	"slices"
	"testing"
)

func TestCursorHistorySnapshotCache(t *testing.T) {
	s := NewScanner(cppLang)
	s.ScanLine(nil, `auto s = R"tag(`)
	s.ScanLine(nil, `)tag";`)
	first := s.Cursor()
	if first.history == nil {
		t.Fatal("missing delimiter history")
	}
	second := s.Cursor()
	if first.history != second.history {
		t.Fatal("unchanged history was rebuilt")
	}
	s.ScanLine(nil, `auto other = R"other(`)
	s.ScanLine(nil, `)other";`)
	third := s.Cursor()
	if third.history == first.history {
		t.Fatal("appended delimiter did not rebuild history")
	}
	if !slices.Equal(first.history.entries, []string{"tag"}) {
		t.Fatalf("old snapshot changed: %v", first.history.entries)
	}
	if !slices.Equal(third.history.entries, []string{"other", "tag"}) {
		t.Fatalf("new history = %v", third.history.entries)
	}
	restored := NewScanner(cppLang)
	restored.SetCursor(third)
	if restored.history == nil {
		t.Fatal("restore did not initialize history cache")
	}
	if restored.history != third.history {
		t.Fatal("restore copied immutable history")
	}
	if restored.Cursor().history != third.history {
		t.Fatal("restored checkpoint rebuilt history")
	}
	if !third.Equal(restored.Cursor()) {
		t.Fatal("restored cursor differs")
	}
	restored.ScanLine(nil, `auto third = R"third(`)
	restored.ScanLine(nil, `)third";`)
	fourth := restored.Cursor()
	if fourth.history == third.history {
		t.Fatal("post-restore append did not rebuild history")
	}
	if !slices.Equal(third.history.entries, []string{"other", "tag"}) {
		t.Fatalf("restore changed the old snapshot: %v", third.history.entries)
	}
	if !slices.Equal(fourth.history.entries, []string{"other", "tag", "third"}) {
		t.Fatalf("post-restore history = %v", fourth.history.entries)
	}
	restored.Reset()
	if restored.history != nil {
		t.Fatal("reset retained history cache")
	}
}

func TestCursorHistoryCacheOverflow(t *testing.T) {
	s := NewScanner(cppLang)
	for i := range 31 {
		delimiter := fmt.Sprintf("D%d", i)
		s.ScanLine(nil, "auto s = R\""+delimiter+"(")
		s.ScanLine(nil, ")"+delimiter+"\";")
	}
	before := s.Cursor()
	if before.history.overflow || len(before.history.entries) != 31 {
		t.Fatalf("history before overflow = %+v", before.history)
	}
	if before.history != s.Cursor().history {
		t.Fatal("31-delimiter history was rebuilt")
	}
	s.ScanLine(nil, `auto s = R"D31(`)
	s.ScanLine(nil, `)D31";`)
	overflow := s.Cursor()
	if !overflow.history.overflow || len(overflow.history.entries) != 31 {
		t.Fatalf("overflow history = %+v", overflow.history)
	}
	if overflow.history == before.history {
		t.Fatal("overflow did not rebuild history")
	}
	if before.history.overflow || len(before.history.entries) != 31 {
		t.Fatal("overflow changed the old snapshot")
	}
	if !slices.Equal(before.history.entries, overflow.history.entries) {
		t.Fatal("overflow changed the delimiter set")
	}
	s.ScanLine(nil, `auto s = R"D32(`)
	s.ScanLine(nil, `)D32";`)
	if s.Cursor().history != overflow.history {
		t.Fatal("overflowed history was rebuilt")
	}
}

func TestCursorHistoryCacheSetCursorInvalidation(t *testing.T) {
	s := NewScanner(cppLang)
	s.ScanLine(nil, `auto s = R"tag(`)
	s.ScanLine(nil, `)tag";`)
	if s.Cursor().history == nil {
		t.Fatal("missing delimiter history")
	}
	s.SetCursor(Cursor{})
	if s.history != nil {
		t.Fatal("zero cursor retained history")
	}
	s.ScanLine(nil, `auto s = R"tag(`)
	s.ScanLine(nil, `)tag";`)
	if s.Cursor().history == nil {
		t.Fatal("history was not rebuilt after zero cursor")
	}
	other := NewScanner(goLang)
	other.ScanLine(nil, "package p")
	s.SetCursor(other.Cursor())
	if s.history != nil {
		t.Fatal("language mismatch retained history")
	}
}
