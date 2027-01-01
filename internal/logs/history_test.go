package logs

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHistoryKeepsOneEntryPerSelection(t *testing.T) {
	dir := t.TempDir()
	h := NewHistory(dir)
	at := time.Date(2027, 1, 1, 20, 0, 0, 0, time.UTC)
	h.now = func() time.Time { return at }
	first := []string{filepath.Join(dir, "a.log"), filepath.Join(dir, "b.log")}
	second := []string{filepath.Join(dir, "c.log")}
	if err := h.Record(first); err != nil {
		t.Fatal(err)
	}
	if err := h.Record(second); err != nil {
		t.Fatal(err)
	}
	if err := h.Record(first); err != nil {
		t.Fatal(err)
	}
	entries := h.List()
	if len(entries) != 2 {
		t.Fatalf("want two entries, got %d", len(entries))
	}
	if entries[0].Files[0] != first[0] {
		t.Fatalf("the repeated selection was not moved to the top: %+v", entries)
	}
	// Only paths and times are written.
	b, err := os.ReadFile(filepath.Join(dir, "recent-logs.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(b) == 0 || !containsPath(string(b), "a.log") {
		t.Fatalf("unexpected file: %s", b)
	}
	if err := h.Remove(entries[0].ID); err != nil {
		t.Fatal(err)
	}
	if len(h.List()) != 1 {
		t.Fatalf("removing an entry left %d", len(h.List()))
	}
	if err := h.Clear(); err != nil {
		t.Fatal(err)
	}
	if len(h.List()) != 0 {
		t.Fatalf("clearing left %d entries", len(h.List()))
	}
	if _, ok := h.Find("missing"); ok {
		t.Fatalf("a missing entry was found")
	}
}

func containsPath(text, name string) bool {
	for i := 0; i+len(name) <= len(text); i++ {
		if text[i:i+len(name)] == name {
			return true
		}
	}
	return false
}

func TestSplitLinesAcceptsMixedEndings(t *testing.T) {
	lines, offsets := splitLines("one\r\ntwo\nthree\rfour")
	want := []string{"one", "two", "three", "four"}
	if len(lines) != len(want) {
		t.Fatalf("want %v, got %v", want, lines)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Fatalf("want %v, got %v", want, lines)
		}
	}
	if len(offsets) != len(lines) {
		t.Fatalf("want one offset per line, got %v for %d lines", offsets, len(lines))
	}
}
