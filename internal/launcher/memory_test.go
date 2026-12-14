package launcher

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testMemory(t *testing.T) (*Memory, *time.Time) {
	t.Helper()
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	m := loadMemory(filepath.Join(t.TempDir(), "memory.json"))
	m.now = func() time.Time { now = now.Add(time.Second); return now }
	return m, &now
}

func first(ids []string) string {
	if len(ids) == 0 {
		return ""
	}
	return ids[0]
}

func TestMemoryVotes(t *testing.T) {
	m, _ := testMemory(t)
	m.Record(" DY ", "app:a")
	m.Record("dy", "app:a")
	m.Record("dy", "app:b")
	if got := first(m.Ranked("dy")); got != "app:a" {
		t.Fatalf("two to one: got %q", got)
	}
	m.Record("dy", "app:b")
	if got := m.Ranked("Dy"); len(got) != 2 || got[0] != "app:b" {
		t.Fatalf("tie goes to the latest: got %v", got)
	}
	for range 10 {
		m.Record("dy", "app:c")
	}
	if got := m.Ranked("dy"); len(got) != 1 || got[0] != "app:c" {
		t.Fatalf("only the last ten vote: got %v", got)
	}
}

func TestMemoryPrefix(t *testing.T) {
	m, _ := testMemory(t)
	m.Record("steam", "app:steam")
	m.Record("stea", "app:other")
	if got := first(m.Ranked("st")); got != "app:other" {
		t.Fatalf("prefix takes the latest input: got %q", got)
	}
	if got := first(m.Ranked("steam")); got != "app:steam" {
		t.Fatalf("exact input first: got %q", got)
	}
	if got := m.Ranked("s"); got != nil {
		t.Fatalf("one character is no prefix: got %v", got)
	}
	m.Record("名字", "file:C:\\x.psd")
	if got := m.Ranked("名"); got != nil {
		t.Fatalf("one CJK character is no prefix: got %v", got)
	}
	if got := first(m.Ranked("名字")); got != "file:C:\\x.psd" {
		t.Fatalf("CJK input: got %q", got)
	}
}

func TestMemorySavesAndLimits(t *testing.T) {
	m, now := testMemory(t)
	m.Record("dy", "app:a")
	r := loadMemory(m.path)
	r.now = m.now
	if got := first(r.Ranked("dy")); got != "app:a" {
		t.Fatalf("reloaded: got %q", got)
	}

	// stale and excess inputs in a saved file
	saved := map[string][]Pick{"old": {{ID: "app:x", Time: now.Add(-91 * 24 * time.Hour)}}}
	for i := range memInputs {
		saved[fmt.Sprint("key", i)] = []Pick{{ID: "app:a", Time: now.Add(time.Duration(i-memInputs) * time.Second)}}
	}
	b, _ := json.Marshal(saved)
	if err := os.WriteFile(m.path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	r = loadMemory(m.path)
	r.now = m.now
	if r.Len() != memInputs || r.Ranked("old") != nil {
		t.Fatalf("stale input kept: len %d", r.Len())
	}
	r.Record("new", "app:b")
	if r.Len() != memInputs || r.Ranked("key0") != nil || first(r.Ranked("key1")) != "app:a" {
		t.Fatalf("oldest input not dropped: len %d", r.Len())
	}

	if err := os.WriteFile(m.path, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := loadMemory(m.path); r.Len() != 0 {
		t.Fatal("broken file should read as empty")
	}
}

func TestMemoryNil(t *testing.T) {
	var m *Memory
	m.Record("dy", "app:a")
	if m.Ranked("dy") != nil {
		t.Fatal("nil memory remembers nothing")
	}
}
