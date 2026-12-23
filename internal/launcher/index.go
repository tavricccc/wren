// Package launcher finds apps, system items and files for the launcher
// window, by name, English name, exe name, alias and zhuyin.
package launcher

import (
	"cmp"
	"encoding/json"
	"errors"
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
	ID     string
	Kind   Kind
	Title  string
	Sub    string
	Icon   string // path for Shell.FileIcon
	App    *mygo.InstalledApp
	Run    string  // system command / file path / URL
	Danger bool    // needs a second Enter (shutdown…)
	names  []*Name // names[0] is the title
	// A Control Panel task: one of hundreds, so it ranks under the rest.
	task     bool
	keywords []string // lower case; matched when no name does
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
	aliasesOf := map[string][]string{} // of the system items, by title
	for _, s := range systemItems {
		if !strings.HasPrefix(s.run, "power:") {
			aliasesOf[strings.ToLower(s.name)] = s.aliases
		}
	}
	var items []*Item
	seen := map[string]bool{} // titles, lower case: the first source wins
	byAlias := map[string]bool{}
	cplItems := map[string]*Item{} // by title; their files' icons are blank
	for i := range apps {
		a := apps[i]
		key := strings.ToLower(a.Name)
		if seen[key] || strings.HasPrefix(strings.ToLower(a.Name), "uninstall") || strings.Contains(a.Name, "解除安裝") {
			continue
		}
		seen[key] = true
		it := &Item{ID: "app:" + a.ID, Kind: KindApp, Title: a.Name, App: &a, Icon: a.Path}
		aliases := slices.Clone(aliasesOf[key])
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
	add := func(it *Item, aliases []string) {
		key := strings.ToLower(it.Title)
		if seen[key] {
			return
		}
		seen[key] = true
		for _, a := range aliases {
			byAlias[strings.ToLower(a)] = true
		}
		if strings.HasSuffix(it.Icon, ".cpl") {
			cplItems[key] = it
		}
		it.ID, it.Kind = "sys:"+it.Run, KindSystem
		it.setNames(aliases)
		items = append(items, it)
	}
	for _, s := range systemItems {
		add(&Item{Title: s.name, Run: s.run, Icon: iconPath(s.icon), Sub: s.aliases[0],
			Danger: s.run == "power:shutdown" || s.run == "power:restart" || s.run == "power:logoff"}, s.aliases)
	}
	for _, p := range settingsPages {
		add(&Item{Title: p.name, Run: "ms-settings:" + p.page, Icon: settingsIcon, Sub: p.aliases[0]}, p.aliases)
	}
	control, controlErr := controlItems()
	pageIcons := map[string]string{} // tasks have no icon of their own
	for _, c := range control {
		it := &Item{Title: c.name, Run: c.path, Icon: c.path, Sub: "控制台", task: c.task, keywords: c.keywords}
		var aliases []string
		if c.task {
			if byAlias[strings.ToLower(c.name)] {
				continue
			}
			it.Icon = cmp.Or(pageIcons[c.group], iconPath("control.exe"))
			it.Sub = cmp.Or(c.group, it.Sub)
		} else {
			pageIcons[c.name] = c.path
			if cpl := cplItems[strings.ToLower(c.name)]; cpl != nil {
				cpl.Icon = c.path
			}
			// the page's canonical name, Microsoft.PowerOptions
			aliases = append(aliases, c.group[strings.LastIndexByte(c.group, '.')+1:])
		}
		add(it, aliases)
	}
	x.mu.Lock()
	x.items = items
	x.mu.Unlock()
	return errors.Join(err, controlErr)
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
	root := os.Getenv("SystemRoot")
	p := filepath.Join(root, "System32", name)
	if _, err := os.Stat(p); err != nil {
		return filepath.Join(root, name) // explorer.exe, regedit.exe
	}
	return p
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

const (
	// keywordScore is a loose match's: it shows when no name matches well.
	keywordScore = 25
	// minTaskQuery is the shortest query, in bytes, that finds tasks: one
	// Han or zhuyin character, or three letters. Two letters, read as
	// zhuyin keys, would match dozens of them.
	minTaskQuery = 3
)

// matchKeywords reports whether each word of q starts a keyword.
func matchKeywords(keywords []string, q string) bool {
	if len(keywords) == 0 || len(q) < minTaskQuery {
		return false
	}
	for _, w := range strings.Fields(strings.ToLower(q)) {
		if !slices.ContainsFunc(keywords, func(k string) bool { return strings.HasPrefix(k, w) }) {
			return false
		}
	}
	return true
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
		if it.task && len(q) < minTaskQuery {
			best = 0
		}
		if best < keywordScore && matchKeywords(it.keywords, q) {
			best, spans = keywordScore, nil
		}
		if best > 0 {
			if it.task {
				best = max(best-10, 1)
			}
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
	u := &Usage{counts: map[string]int{}, path: filepath.Join(dir, "Wren", "usage.json")}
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
