// Package launcher finds apps, system items and files for the launcher
// window, by name, English name, exe name, alias and zhuyin.
package launcher

import (
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo"
)

type Kind int

const (
	KindApp Kind = iota
	KindSystem
	KindFile
	KindFolder
	KindProcess
	KindCalc
	KindWeb
)

// Item is one entry the launcher can show and open.
type Item struct {
	ID      string
	Kind    Kind
	Title   string
	Sub     string
	Icon    string // path for Shell.FileIcon
	App     *mygo.InstalledApp
	Run     string // system command / file path / URL
	Danger  bool   // needs a second Enter (shutdown…)
	names   []*Name
	primary int // names[0] is the title
}

// Result is a matched item.
type Result struct {
	*Item
	Score int
	Spans []Span // highlights in Title
}

// Index holds the searchable items. Build it off the main thread.
type Index struct {
	mu    sync.RWMutex
	items []*Item
	usage *Usage
}

func NewIndex(u *Usage) *Index { return &Index{usage: u} }

// Build lists apps and system items. It reads the disk.
func (x *Index) Build() error {
	apps, err := mygo.Shell.InstalledApps()
	lnks := startMenuShortcuts()
	byDisplay := map[string][]shortcut{}
	for _, s := range lnks {
		d := s.display
		if d == "" {
			d = s.stem
		}
		byDisplay[strings.ToLower(d)] = append(byDisplay[strings.ToLower(d)], s)
	}
	var items []*Item
	seen := map[string]bool{}
	for i := range apps {
		a := apps[i]
		key := strings.ToLower(a.Name)
		if seen[key] || strings.HasPrefix(strings.ToLower(a.Name), "uninstall") || strings.Contains(a.Name, "解除安裝") {
			continue
		}
		seen[key] = true
		it := &Item{ID: "app:" + a.ID, Kind: KindApp, Title: a.Name, App: &a, Icon: a.Path}
		aliases := []string{}
		// the exe of a desktop app: its ID is a path under a known folder
		if strings.Contains(a.ID, `\`) {
			base := filepath.Base(a.ID)
			aliases = append(aliases, strings.TrimSuffix(base, filepath.Ext(base)))
		}
		for _, s := range byDisplay[key] {
			if s.stem != "" && !strings.EqualFold(s.stem, a.Name) {
				aliases = append(aliases, s.stem)
			}
			if s.target != "" {
				base := filepath.Base(s.target)
				aliases = append(aliases, strings.TrimSuffix(base, filepath.Ext(base)))
			}
		}
		if fam, _, ok := strings.Cut(a.ID, "!"); ok {
			// packaged app: Microsoft.WindowsNotepad_8wekyb3d8bbwe → Notepad
			fam, _, _ = strings.Cut(fam, "_")
			fam = fam[strings.LastIndexByte(fam, '.')+1:]
			fam = strings.TrimPrefix(fam, "Windows")
			aliases = append(aliases, fam)
		}
		it.setNames(aliases)
		items = append(items, it)
	}
	for _, s := range systemItems {
		it := &Item{ID: "sys:" + s.run, Kind: KindSystem, Title: s.name, Run: s.run, Icon: iconPath(s.icon),
			Sub: s.aliases[0], Danger: s.run == "power:shutdown" || s.run == "power:restart" || s.run == "power:logoff"}
		it.setNames(s.aliases)
		items = append(items, it)
	}
	x.mu.Lock()
	x.items = items
	x.mu.Unlock()
	return err
}

func (it *Item) setNames(aliases []string) {
	it.names = []*Name{NewName(it.Title)}
	seen := map[string]bool{strings.ToLower(it.Title): true}
	for _, a := range aliases {
		if a == "" || seen[strings.ToLower(a)] {
			continue
		}
		seen[strings.ToLower(a)] = true
		it.names = append(it.names, NewName(a))
	}
}

func iconPath(name string) string {
	if strings.ContainsAny(name, `\/`) {
		return name
	}
	return filepath.Join(os.Getenv("SystemRoot"), "System32", name)
}

// Len is the number of indexed items.
func (x *Index) Len() int {
	x.mu.RLock()
	defer x.mu.RUnlock()
	return len(x.items)
}

// Apps lists every app by title, case ignored.
func (x *Index) Apps() []*Item {
	x.mu.RLock()
	defer x.mu.RUnlock()
	var out []*Item
	for _, it := range x.items {
		if it.Kind == KindApp {
			out = append(out, it)
		}
	}
	slices.SortStableFunc(out, func(a, b *Item) int {
		return cmp.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
	})
	return out
}

// Search ranks items for q; with an empty q, the most used ones.
func (x *Index) Search(q string, limit int) []Result {
	x.mu.RLock()
	defer x.mu.RUnlock()
	var out []Result
	q = strings.TrimSpace(q)
	for _, it := range x.items {
		if q == "" {
			if n := x.usage.Count(it.ID); n > 0 {
				out = append(out, Result{Item: it, Score: n})
			}
			continue
		}
		best, spans := 0, []Span(nil)
		for i, n := range it.names {
			s, sp := n.Match(q)
			if i > 0 {
				s -= 3 // aliases rank just under the shown name
				sp = nil
			}
			if s > best {
				best, spans = s, sp
			}
		}
		if best > 0 {
			if it.Kind == KindApp {
				best += 2
			}
			best += min(x.usage.Count(it.ID)*3, 24)
			out = append(out, Result{Item: it, Score: best, Spans: spans})
		}
	}
	slices.SortStableFunc(out, func(a, b Result) int {
		if c := cmp.Compare(b.Score, a.Score); c != 0 {
			return c
		}
		return cmp.Compare(len(a.Title), len(b.Title))
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// Usage counts how often each item was opened, to rank them.
type Usage struct {
	mu     sync.Mutex
	counts map[string]int
	path   string
}

func LoadUsage() *Usage {
	dir, _ := os.UserConfigDir()
	u := &Usage{counts: map[string]int{}, path: filepath.Join(dir, "wingo", "usage.json")}
	if b, err := os.ReadFile(u.path); err == nil {
		_ = json.Unmarshal(b, &u.counts)
	}
	return u
}

func (u *Usage) Count(id string) int {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.counts[id]
}

// Add records an open and saves.
func (u *Usage) Add(id string) {
	u.mu.Lock()
	u.counts[id]++
	b, _ := json.Marshal(u.counts)
	u.mu.Unlock()
	_ = os.MkdirAll(filepath.Dir(u.path), 0o755)
	_ = os.WriteFile(u.path, b, 0o644)
}
