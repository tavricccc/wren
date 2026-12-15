package launcher

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Memory remembers which result was opened for what was typed, so the same
// input finds it first next time. Each input keeps its last few choices; the
// one chosen most among them wins, the latest on a tie. Ported from Pane's
// SearchMemory (https://github.com/LBEILC/Pane, GPL-3.0).
type Memory struct {
	mu   sync.Mutex
	hist map[string][]Pick // newest first
	path string
	now  func() time.Time
}

// Pick is one choice made for an input.
type Pick struct {
	ID   string    `json:"id"`
	Time time.Time `json:"t"`
}

const (
	memPicks  = 10                  // choices kept per input
	memInputs = 2000                // inputs kept
	memKeep   = 90 * 24 * time.Hour // an input not used for this long is forgotten
)

// LoadMemory reads the memory saved under the user's config folder.
func LoadMemory() *Memory {
	dir, _ := os.UserConfigDir()
	return loadMemory(filepath.Join(dir, "Wren", "memory.json"))
}

func loadMemory(path string) *Memory {
	m := &Memory{hist: map[string][]Pick{}, path: path, now: time.Now}
	b, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Print("memory: ", err)
		}
		return m
	}
	var saved map[string][]Pick
	if err := json.Unmarshal(b, &saved); err != nil {
		log.Print("memory: ", err)
		return m
	}
	for k, ps := range saved {
		ps = slices.DeleteFunc(ps, func(p Pick) bool { return p.ID == "" || p.Time.IsZero() })
		if k == "" || len(ps) == 0 {
			continue
		}
		slices.SortStableFunc(ps, func(a, b Pick) int { return b.Time.Compare(a.Time) })
		m.hist[k] = ps[:min(len(ps), memPicks)]
	}
	m.prune()
	return m
}

// MemoryKey is how an input is remembered: trimmed, case ignored.
func MemoryKey(q string) string { return strings.ToLower(strings.TrimSpace(q)) }

// Record remembers id was opened for q, and saves.
func (m *Memory) Record(q, id string) {
	k := MemoryKey(q)
	if m == nil || k == "" || id == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	ps := m.hist[k]
	m.hist[k] = append([]Pick{{ID: id, Time: m.now()}}, ps[:min(len(ps), memPicks-1)]...)
	m.prune()
	b, _ := json.Marshal(m.hist)
	m.save(b) // under the lock, so saves land in order
}

// Ranked lists the ids chosen for q, the most chosen first. Without an
// exact match, an input of two or more characters takes the latest input
// it begins.
func (m *Memory) Ranked(q string) []string {
	k := MemoryKey(q)
	if m == nil || k == "" {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	ps, ok := m.hist[k]
	if !ok && utf8.RuneCountInString(k) >= 2 {
		for key, h := range m.hist {
			if strings.HasPrefix(key, k) && (ps == nil || h[0].Time.After(ps[0].Time)) {
				ps = h
			}
		}
	}
	if len(ps) == 0 || m.now().Sub(ps[0].Time) >= memKeep {
		return nil
	}
	votes := map[string]int{}
	var ids []string // first seen = latest
	for _, p := range ps {
		if votes[p.ID] == 0 {
			ids = append(ids, p.ID)
		}
		votes[p.ID]++
	}
	slices.SortStableFunc(ids, func(a, b string) int { return votes[b] - votes[a] })
	return ids
}

// Len is how many inputs are remembered.
func (m *Memory) Len() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.hist)
}

// prune forgets stale inputs and the oldest past the limit. m.mu is held.
func (m *Memory) prune() {
	now := m.now()
	for k, ps := range m.hist {
		if now.Sub(ps[0].Time) >= memKeep {
			delete(m.hist, k)
		}
	}
	if over := len(m.hist) - memInputs; over > 0 {
		keys := make([]string, 0, len(m.hist))
		for k := range m.hist {
			keys = append(keys, k)
		}
		slices.SortFunc(keys, func(a, b string) int { return m.hist[a][0].Time.Compare(m.hist[b][0].Time) })
		for _, k := range keys[:over] {
			delete(m.hist, k)
		}
	}
}

// save writes b beside the file and moves it over, so a crash never leaves
// half a file.
func (m *Memory) save(b []byte) {
	if err := os.MkdirAll(filepath.Dir(m.path), 0o755); err != nil {
		log.Print("memory: ", err)
		return
	}
	tmp := m.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		log.Print("memory: ", err)
		return
	}
	if err := os.Rename(tmp, m.path); err != nil {
		log.Print("memory: ", err)
	}
}
