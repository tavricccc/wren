package popup

import (
	"fmt"
	"log"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"wingo/internal/everything"
	"wingo/internal/launcher"
	"wingo/internal/monitor"
	"wingo/internal/proc"
)

const (
	LauncherWidth = 680
	// LauncherMaxHeight is the panel's tallest: the search bar over the
	// results at their tallest. The window keeps this height.
	LauncherMaxHeight = 64 + 1 + 4 + 468 + 10
	gridCols          = 7
	maxApps           = 6
	maxFiles          = 5
	maxProcs          = 8
)

// Launcher is the search window's state. All fields are used on the main
// thread.
type Launcher struct {
	Index   *launcher.Index
	Usage   *launcher.Usage
	Memory  *launcher.Memory     // what was opened for what was typed
	Data    func() *monitor.Data // the monitor's latest sample
	Hide    func()
	HideNow func()       // immediate hide without fade-out, used on launch
	Post    func(func()) // runs fn on the main thread and redraws
	Resize  func(h int)  // tells the window the panel's height, which takes the mouse
	Look

	query     string
	compose   string // what an input method composes, not yet in query
	built     string // query the rows are for
	dirty     bool   // rows need building
	data      *monitor.Data
	rows      []entry
	recentN   int // with no query, rows[:recentN] are recent, the rest all apps
	sel       int
	moved     bool // the selection changed: scroll it into view
	armed     string
	armedAt   time.Time
	files     []everything.Hit
	filesQ    string // query files are for
	fileErr   error
	errMsg    string
	icons     *iconCache
	pal       *palette
	input     ui.Handle
	wantFocus bool
	launched  bool            // prevents duplicate launches while dismissing
	height    int             // the panel's height last told to Resize
	natural   float64         // the content's own height
	hs        Spring          // the panel's height, following natural
	stat      map[string]bool // remembered files found, this opening
	ptrX      float32         // last pointer X relative to panel
	ptrY      float32         // last pointer Y relative to panel
	menu      ctxMenu         // right-click context menu state
}

// entry is one result row.
type entry struct {
	id        string // usage key; also the danger arming key
	section   string
	title     string
	spans     []launcher.Span
	sub       string
	icon      string // path for Shell.FileIcon
	glyph     string // shown when there is no icon
	danger    bool   // a second Enter confirms
	verb      string // what Enter does, for the footer
	open      func() error
	openAdmin func() error
	reveal    func()
	copyPath  string
	copyLabel string
	copyText  string
}

type ctxItem struct {
	id      string
	label   string
	hint    string
	icon    *ui.SVG
	danger  bool
	divider bool
	action  func()
}

type ctxMenu struct {
	open  bool
	x, y  float32
	sel   int
	items []ctxItem
}

const (
	ctxMenuWidth = 216
	ctxMenuRowH  = 34
	ctxMenuPad   = 6
	ctxMenuGap   = 2
	ctxMenuDivH  = 7
)

func (m *ctxMenu) height() float32 {
	if len(m.items) == 0 {
		return 0
	}
	h := float32(ctxMenuPad*2) + float32(len(m.items))*ctxMenuRowH + float32(len(m.items)-1)*ctxMenuGap
	for _, it := range m.items {
		if it.divider {
			h += ctxMenuDivH
		}
	}
	return h
}

// LauncherIconSize is the largest an icon shows in the launcher, in DIPs.
const LauncherIconSize = 40

// NewLauncher makes a launcher whose icons load at iconPx pixels.
func NewLauncher(iconPx int) *Launcher { return &Launcher{icons: newIconCache(iconPx)} }

// IconPx is the size in pixels the icons load at.
func (l *Launcher) IconPx() int { return l.icons.px }

// SetIconPx has the icons load again at px pixels, as they show.
func (l *Launcher) SetIconPx(px int) {
	if px != l.icons.px {
		l.icons = newIconCache(px)
	}
}

// Reset clears the query as the window opens.
func (l *Launcher) Reset() {
	l.query, l.built, l.sel, l.armed, l.errMsg, l.dirty = "", "\x00", 0, "", "", true
	l.files, l.filesQ, l.compose, l.stat = nil, "", "", nil
	l.wantFocus = true
	l.launched = false
	l.height, l.natural = 0, 0
	l.menu = ctxMenu{}
	l.hs.Reset() // the first height after opening is taken at once, the next spring
}

func (l *Launcher) View(c *ui.Context) {
	l.pal = l.Look.palette(c)
	pal := l.pal
	l.refresh()
	l.keys(c)

	// The window keeps its largest size; the panel's height springs to its
	// content's inside it, so the window itself never resizes.
	if l.natural > 0 {
		l.hs.To(l.natural, false)
	} else {
		l.hs.To(64, false) // the search bar, until the content is measured
	}
	if l.hs.Step() {
		c.Invalidate()
	}
	h := int(l.hs.X + 0.5)
	if l.menu.open {
		if bottom := int(l.menu.y + l.menu.height() + 8); bottom > h {
			h = bottom
		}
	}
	if h != l.height && l.Resize != nil {
		l.height = h
		l.Resize(h)
	}
	root := frame(c, LauncherShell, pal, l.Dim, l.Hide).Grow(0).Height(float32(l.hs.X)).MinHeight(float32(l.hs.X)).Clip().FontSize(13)
	if px, py, ok := root.PointerPosition(); ok {
		l.ptrX, l.ptrY = px, py
	}
	root.Children(func() {
		content := ui.Column(c.Key("lcontent")).Absolute().Top(0).Left(0).Right(0)
		content.Draw(func(_ *ui.Painter, r ui.Rect) {
			if n := float64(r.H); math.Abs(n-l.natural) > 0.25 {
				l.natural = n
				l.hs.To(n, false)
				c.Invalidate()
			}
		})
		content.Children(func() {
			l.searchBar(c)
			if len(l.rows) == 0 {
				return
			}
			body := ui.Scroll(c.Key("results")).MaxHeight(468).Scrollbars(false).Padding(4, 10, 0).MarginBottom(10)
			body.Children(func() {
				if l.text() == "" {
					l.recent(c)
				} else {
					l.results(c)
				}
			})
		})
	})
	if l.menu.open {
		l.contextMenuView(c)
	}
	l.icons.flush(l.Post)
}

func (l *Launcher) searchBar(c *ui.Context) {
	pal := l.pal
	var submitted bool
	ui.Row(c).Height(64).Gap(14).AlignItems(ui.Center).PaddingX(24).Children(func() {
		ui.Icon(c, svgSearch).Size(19, 19).TextColor(pal.muted)
		in := ui.TextInputBase(c.Key("q"), &l.query).Bind(&l.input).Grow(1).FontSize(19).
			Placeholder("搜尋").PlaceholderColor(pal.faint).AutoFocus()
		if l.wantFocus {
			in.Focus()
			l.wantFocus = false
		}
		submitted = in.Submitted()
		compose := ""
		if in.Composing() {
			compose = imeComposition()
		}
		if compose != l.compose {
			l.compose = compose
			l.refresh()
		}
	})
	if submitted {
		l.refresh()
		if l.sel < len(l.rows) {
			l.activate(l.rows[l.sel])
		}
	}
	if len(l.rows) > 0 {
		ui.Box(c).Height(1).MarginX(16).Background(pal.cardBorder)
	}
}

// keys handles arrows, Enter and Escape before the input sees them.
func (l *Launcher) keys(c *ui.Context) {
	if l.menu.open {
		l.menuKeys(c)
		return
	}
	n := len(l.rows)
	step := func(d int) {
		if n == 0 {
			return
		}
		l.sel = (l.sel + d + n) % n
		l.moved, l.armed = true, ""
	}
	empty := l.text() == ""
	vert := func(d int) {
		if empty {
			if n > 0 {
				l.sel = gridMove(l.sel, d, l.recentN, n)
				l.moved, l.armed = true, ""
			}
		} else {
			step(d)
		}
	}
	if c.Shortcut(0, ui.KeyDown) {
		vert(1)
	}
	if c.Shortcut(0, ui.KeyUp) {
		vert(-1)
	}
	if empty && c.Shortcut(0, ui.KeyRight) {
		step(1)
	}
	if empty && c.Shortcut(0, ui.KeyLeft) {
		step(-1)
	}
	if c.Shortcut(0, ui.KeyTab) {
		step(1)
	}
	if c.Shortcut(ui.Shift, ui.KeyTab) {
		step(-1)
	}
	if c.Shortcut(0, ui.KeyEscape) {
		if l.query != "" {
			l.query = ""
		} else if l.Hide != nil {
			l.Hide()
		}
	}
	ctrlEnter := c.Shortcut(ui.Ctrl, ui.KeyEnter)
	enter := c.Shortcut(0, ui.KeyEnter)
	if ctrlEnter && l.sel < n && l.rows[l.sel].reveal != nil && !l.launched {
		l.launched = true
		reveal := l.rows[l.sel].reveal
		l.dismissNow()
		go reveal()
	} else if enter && l.sel < n {
		l.activate(l.rows[l.sel])
	}
}

func (l *Launcher) dismissNow() {
	if l.HideNow != nil {
		l.HideNow()
	} else if l.Hide != nil {
		l.Hide()
	}
}

func (l *Launcher) activate(e entry) {
	if l.launched {
		return
	}
	if e.danger && !(l.armed == e.id && time.Since(l.armedAt) < armFor) {
		l.armed, l.armedAt = e.id, time.Now()
		return
	}
	l.armed = ""
	if e.open == nil {
		return
	}
	l.launched = true
	l.dismissNow()
	open := e.open
	usage, memory := l.Usage, l.Memory
	id := e.id
	q := l.text() // the input is cleared only on the next opening
	if q == "" || !remembered(id) {
		memory = nil
	}
	go func() {
		if err := open(); err != nil {
			log.Print("launcher open: ", err)
			return
		}
		if usage != nil && id != "" && !strings.HasPrefix(id, "kill:") {
			usage.Add(id)
		}
		memory.Record(q, id)
	}()
}

// refresh rebuilds the rows when the query, the files or the sample
// changed.
func (l *Launcher) refresh() {
	var d *monitor.Data
	if l.Data != nil {
		d = l.Data()
	}
	q := l.text()
	procMode := strings.HasPrefix(q, ":") || strings.HasPrefix(strings.ToLower(q), "kill ")
	if q != l.built {
		l.sel, l.armed, l.errMsg = 0, "", ""
		l.menu = ctxMenu{}
		l.searchFiles(q)
		l.dirty = true
	}
	if procMode && d != l.data {
		l.dirty = true
	}
	if !l.dirty {
		return
	}
	l.dirty = false
	l.built, l.data = q, d
	l.rows = l.rows[:0]
	l.recentN = 0
	switch {
	case q == "":
		l.rows = l.recentRows()
		l.recentN = len(l.rows)
		l.rows = append(l.rows, l.appRows()...)
	case procMode:
		l.rows = l.procRows(q, d)
	default:
		l.rows = l.searchRows(q)
	}
	l.sel = min(l.sel, max(len(l.rows)-1, 0))
}

func (l *Launcher) itemEntry(r launcher.Result) entry {
	it := r.Item
	e := entry{id: it.ID, section: "應用程式", title: it.Title, spans: r.Spans, sub: it.Sub, icon: it.Icon, danger: it.Danger, verb: "開啟"}
	if it.Kind == launcher.KindSystem {
		e.section = "系統"
		if it.Danger {
			e.verb = it.Title
		}
	}
	e.open = func() error { return launcher.Open(it) }
	if p := launcher.Path(it); p != "" {
		e.copyPath = p
		e.reveal = func() { launcher.Reveal(it) }
		if it.Kind == launcher.KindApp {
			e.openAdmin = func() error { return launcher.OpenAsAdmin(it) }
		}
	}
	return e
}

func (l *Launcher) recentRows() []entry {
	if l.Index == nil {
		return nil
	}
	var out []entry
	for _, r := range l.Index.Search("", gridCols*2) {
		out = append(out, l.itemEntry(r))
	}
	return out
}

// appRows are all apps, by name.
func (l *Launcher) appRows() []entry {
	if l.Index == nil {
		return nil
	}
	var out []entry
	for _, it := range l.Index.Apps() {
		out = append(out, l.itemEntry(launcher.Result{Item: it}))
	}
	return out
}

// gridLines is how many grid lines n tiles take.
func gridLines(n int) int { return (n + gridCols - 1) / gridCols }

// gridMove moves sel d lines up or down across two stacked grids, the first
// holding rows[:split] and the second the rest of n, keeping the column
// where the target line is long enough. It wraps at the ends.
func gridMove(sel, d, split, n int) int {
	top := gridLines(split)
	total := top + gridLines(n-split)
	line, col := 0, 0
	if sel < split {
		line, col = sel/gridCols, sel%gridCols
	} else {
		line, col = top+(sel-split)/gridCols, (sel-split)%gridCols
	}
	line = (line + d%total + total) % total
	start, end := line*gridCols, split
	if line >= top {
		start, end = split+(line-top)*gridCols, n
	}
	return start + min(col, min(gridCols, end-start)-1)
}

func (l *Launcher) searchRows(q string) []entry {
	var out []entry
	var ranked []string // what was opened for q before, most chosen first
	if v, ok := launcher.Calc(q); ok {
		s := launcher.FormatNumber(v)
		out = append(out, entry{id: "calc", section: "計算", title: "= " + s, sub: q, glyph: "=", verb: "複製結果",
			open: func() error { mygo.Clipboard.WriteText(s); return nil }})
	} else {
		ranked = l.Memory.Ranked(q)
	}
	rank := func(id string) int {
		if i := slices.Index(ranked, id); i >= 0 {
			return i
		}
		return len(ranked)
	}
	if l.Index != nil {
		// past the shown few, so a remembered app further down still shows
		rs := l.Index.Search(q, 64)
		if len(rs) > 0 {
			top := rs[0].Score
			slices.SortStableFunc(rs, func(a, b launcher.Result) int { return rank(a.ID) - rank(b.ID) })
			for i, r := range rs {
				// loose subsequence hits only fill in when nothing matched well
				if i == maxApps || rank(r.ID) == len(ranked) && top >= 60 && r.Score < 30 {
					break
				}
				out = append(out, l.itemEntry(r))
			}
		}
	}
	files := slices.Clone(l.files)
	if len(ranked) > 0 {
		if p, ok := strings.CutPrefix(ranked[0], "file:"); ok && !slices.ContainsFunc(files, func(h everything.Hit) bool { return h.Path == p }) &&
			strings.Contains(strings.ToLower(filepath.Base(p)), launcher.MemoryKey(q)) && l.exists(p) {
			files = append(files, everything.Hit{Path: p})
		}
		slices.SortStableFunc(files, func(a, b everything.Hit) int { return rank("file:"+a.Path) - rank("file:"+b.Path) })
	}
	for _, h := range files {
		h := h
		name := filepath.Base(h.Path)
		e := entry{id: "file:" + h.Path, section: "檔案", title: name, sub: filepath.Dir(h.Path), icon: h.Path, verb: "開啟",
			spans: substring(name, q)}
		e.open = func() error { return mygo.Shell.OpenPath(h.Path) }
		e.reveal = func() { mygo.Shell.ShowItemInFolder(h.Path) }
		e.copyPath = h.Path
		out = append(out, e)
	}
	if len(ranked) > 0 {
		if i := slices.IndexFunc(out, func(e entry) bool { return e.id == ranked[0] }); i >= 0 {
			best := out[i]
			best.section = "最佳結果"
			out = append([]entry{best}, slices.Delete(out, i, i+1)...)
		}
	}
	webURL := "https://www.google.com/search?q=" + url.QueryEscape(q)
	out = append(out, entry{id: "web", section: "網路", title: "搜尋「" + q + "」", sub: "Google", glyph: "↗", verb: "搜尋",
		copyLabel: "複製連結", copyText: webURL,
		open: func() error { return mygo.Shell.OpenExternal(webURL) }})
	return out
}

// exists reports whether a remembered local file is still there, once per
// opening; network paths are skipped, as they can stall.
func (l *Launcher) exists(p string) bool {
	if strings.HasPrefix(p, `\\`) || !filepath.IsAbs(p) {
		return false
	}
	ok, seen := l.stat[p]
	if !seen {
		_, err := os.Stat(p)
		ok = err == nil
		if l.stat == nil {
			l.stat = map[string]bool{}
		}
		l.stat[p] = ok
	}
	return ok
}

// remembered: what opening id from a search teaches the memory.
func remembered(id string) bool {
	return strings.HasPrefix(id, "app:") || strings.HasPrefix(id, "sys:") || strings.HasPrefix(id, "file:")
}

// procRows: "kill name" lists processes to end, ":port" those listening
// on a port and the page they serve.
func (l *Launcher) procRows(q string, d *monitor.Data) []entry {
	if d == nil || d.Procs == nil {
		return []entry{{section: "程序", title: "正在讀取程序…", glyph: "…"}}
	}
	var out []entry
	var hits []*proc.Process
	if port, ok := strings.CutPrefix(q, ":"); ok {
		port = strings.TrimSpace(port)
		for _, p := range d.Procs.List {
			for _, pt := range p.Ports {
				if port == "" || strings.HasPrefix(strconv.Itoa(int(pt)), port) {
					hits = append(hits, p)
					break
				}
			}
		}
		if n, err := strconv.Atoi(port); err == nil && listening(hits, n) {
			u := "http://localhost:" + strconv.Itoa(n)
			out = append(out, entry{id: "url:" + u, section: "Port", title: u, sub: "在瀏覽器開啟", glyph: "↗", verb: "開啟",
				copyLabel: "複製連結", copyText: u,
				open: func() error { return mygo.Shell.OpenExternal(u) }})
		}
	} else {
		name := strings.ToLower(strings.TrimSpace(q[len("kill "):]))
		if name == "" {
			return []entry{{section: "程序", title: "輸入程序名稱、指令或 PID", glyph: "✕"}}
		}
		for _, p := range d.Procs.List {
			if p.PID <= 4 {
				continue
			}
			if strings.Contains(strings.ToLower(p.Short()), name) || strings.Contains(strings.ToLower(p.Name), name) || strconv.Itoa(int(p.PID)) == name {
				hits = append(hits, p)
			}
		}
		// the current user's first, then by memory
		slices.SortStableFunc(hits, func(a, b *proc.Process) int {
			if (a.User == d.User) != (b.User == d.User) {
				if a.User == d.User {
					return -1
				}
				return 1
			}
			return int(b.Mem>>20) - int(a.Mem>>20)
		})
		if len(hits) > 1 {
			all := slices.Clone(hits)
			out = append(out, entry{id: "kill:all:" + name, section: "結束", title: fmt.Sprintf("結束全部 %d 個「%s」", len(all), name),
				glyph: "✕", danger: true, verb: "全部結束", open: func() error { return killAll(all) }})
		}
	}
	for i, p := range hits {
		if i == maxProcs {
			break
		}
		p := p
		sub := fmt.Sprintf("PID %d · %s", p.PID, bytesShort(float64(p.Mem)))
		if len(p.Ports) > 0 {
			var ps []string
			for _, pt := range p.Ports {
				ps = append(ps, ":"+strconv.Itoa(int(pt)))
			}
			sub += " · " + strings.Join(ps, " ")
		}
		if p.Cwd != "" {
			sub += " · " + p.Cwd
		}
		e := entry{id: "kill:" + strconv.Itoa(int(p.PID)), section: "結束", title: p.Short(), sub: sub, icon: p.Path, danger: true, verb: "結束",
			copyLabel: "複製 PID", copyText: strconv.Itoa(int(p.PID))}
		e.open = func() error { return proc.Kill(p.Key) }
		if p.Path != "" {
			e.reveal = func() { mygo.Shell.ShowItemInFolder(p.Path) }
			e.copyPath = p.Path
		}
		out = append(out, e)
	}
	if len(out) == 0 {
		out = append(out, entry{section: "程序", title: "沒有符合的程序", glyph: "—"})
	}
	return out
}

func listening(ps []*proc.Process, port int) bool {
	for _, p := range ps {
		if slices.Contains(p.Ports, uint16(port)) {
			return true
		}
	}
	return false
}

// killAll ends the processes, last first: children before their parents.
func killAll(ps []*proc.Process) error {
	var errs []string
	for _, p := range slices.Backward(ps) {
		if err := proc.Kill(p.Key); err != nil && err != proc.ErrChanged {
			errs = append(errs, p.Short()+": "+err.Error())
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}

// searchFiles asks Everything after a pause in typing.
func (l *Launcher) searchFiles(q string) {
	l.files, l.filesQ, l.fileErr = nil, q, nil
	if len([]rune(q)) < 2 || strings.HasPrefix(q, ":") || strings.HasPrefix(strings.ToLower(q), "kill ") {
		return
	}
	go func() {
		time.Sleep(120 * time.Millisecond)
		var still bool
		done := make(chan struct{})
		l.Post(func() { still = l.text() == q; close(done) })
		<-done
		if !still {
			return
		}
		hits, err := everything.Search(q+launcher.FileFilter, 60)
		hits = launcher.RankFiles(q, hits, maxFiles)
		l.Post(func() {
			if l.text() != q {
				return
			}
			l.files, l.fileErr, l.filesQ = hits, err, q
			l.dirty = true
		})
	}()
}

// substring highlights the first case-insensitive occurrence of q.
func substring(name, q string) []launcher.Span {
	rn, rq := []rune(strings.ToLower(name)), []rune(strings.ToLower(q))
	for i := 0; i+len(rq) <= len(rn); i++ {
		if string(rn[i:i+len(rq)]) == string(rq) {
			return []launcher.Span{{Start: i, Len: len(rq)}}
		}
	}
	return nil
}

func (l *Launcher) sectionLabel(c *ui.Context, s string) {
	ui.Text(c, s).FontSize(11.5).FontWeight(500).TextColor(l.pal.faint).Padding(12, 14, 6)
}

// recent is a grid of the most opened items over a grid of all apps.
func (l *Launcher) recent(c *ui.Context) {
	if l.recentN > 0 {
		l.sectionLabel(c, "最近使用")
		l.grid(c, "t", 0, l.recentN)
	}
	if l.recentN < len(l.rows) {
		l.sectionLabel(c, "所有應用程式")
		l.grid(c, "a", l.recentN, len(l.rows))
	}
	l.moved = false
}

// grid lays rows[from:to] out as tiles; key keeps the two grids' tiles of
// one app apart.
func (l *Launcher) grid(c *ui.Context, key string, from, to int) {
	pal := l.pal
	for start := from; start < to; start += gridCols {
		ui.Row(c).Children(func() {
			for i := start; i < start+gridCols; i++ {
				if i >= to {
					ui.Box(c).Grow(1).Basis(0)
					continue
				}
				e := l.rows[i]
				tile := ui.Column(c.Key(key+e.id)).Grow(1).Basis(0).MinWidth(0).Gap(8).Padding(14, 4, 12).AlignItems(ui.Center).Radius(16).Cursor(ui.CursorPointer)
				if i == l.sel {
					tile.Background(pal.rowSel)
					if l.moved {
						tile.ScrollIntoView()
					}
				} else if tile.Hovered() {
					tile.Background(pal.row)
				}
				tile.Children(func() {
					l.icon(c, e, LauncherIconSize)
					t := ui.Text(c, e.title).FontSize(11.5).MaxLines(2).TextAlign(ui.Center)
					if i != l.sel {
						t.TextColor(pal.muted)
					}
				})
				if tile.Clicked() {
					l.sel = i
					l.activate(e)
				}
				if tile.RightClicked() {
					l.sel = i
					l.openMenu(e)
				}
			}
		})
	}
}

func (l *Launcher) results(c *ui.Context) {
	pal := l.pal
	section := ""
	for i, e := range l.rows {
		if e.section != section {
			section = e.section
			l.sectionLabel(c, section)
		}
		row := ui.Row(c.Key("r"+e.id+strconv.Itoa(i))).MinHeight(50).Gap(14).Padding(8, 14).Radius(14).AlignItems(ui.Center).Cursor(ui.CursorPointer)
		armed := l.armed == e.id && time.Since(l.armedAt) < armFor
		switch {
		case i == l.sel && armed:
			row.Background(pal.dangerBg)
		case i == l.sel:
			row.Background(pal.rowSel)
			if l.moved {
				row.ScrollIntoView()
			}
		case row.Hovered():
			row.Background(pal.row)
		}
		row.Children(func() {
			l.icon(c, e, 30)
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
				l.title(c, e)
				if e.sub != "" {
					ui.Text(c, e.sub).FontSize(11.5).TextColor(pal.faint).SingleLine().TruncateMiddle()
				}
			})
			switch {
			case armed:
				ui.Text(c, "再按 Enter "+e.verb).FontSize(11.5).FontWeight(600).TextColor(ui.RGB(255, 255, 255)).
					Background(pal.dangerSolid).Radius(8).Padding(4, 10).SingleLine()
			case i == l.sel && e.open != nil:
				l.hints(c, e)
			}
		})
		if row.Clicked() {
			l.sel = i
			l.activate(e)
		}
		if row.RightClicked() {
			l.sel = i
			l.openMenu(e)
		}
	}
	if l.fileErr != nil && l.filesQ == l.built {
		msg := "Everything：" + l.fileErr.Error()
		if l.fileErr == everything.ErrNotRunning {
			msg = "Everything 沒有在執行，檔案搜尋暫停"
		}
		ui.Text(c, msg).FontSize(11.5).TextColor(pal.faint).Padding(10, 14)
	}
	l.moved = false
}

// title draws the title with the matched runes in the accent.
func (l *Launcher) title(c *ui.Context, e entry) {
	pal := l.pal
	if len(e.spans) == 0 {
		ui.Text(c, e.title).FontSize(14).SingleLine()
		return
	}
	rs := []rune(e.title)
	ui.Row(c).MinWidth(0).FontSize(14).Children(func() {
		at := 0
		for _, sp := range e.spans {
			if sp.Start < at || sp.Start+sp.Len > len(rs) {
				continue
			}
			if sp.Start > at {
				ui.Text(c, string(rs[at:sp.Start])).SingleLine()
			}
			ui.Text(c, string(rs[sp.Start:sp.Start+sp.Len])).FontWeight(600).TextColor(pal.accent).SingleLine()
			at = sp.Start + sp.Len
		}
		if at < len(rs) {
			ui.Text(c, string(rs[at:])).SingleLine().MinWidth(0)
		}
	})
}

// powerIcons are the glyphs of the power commands, by item id.
var powerIcons = map[string]*ui.SVG{
	"sys:power:lock":     svgLock,
	"sys:power:sleep":    svgMoon,
	"sys:power:shutdown": svgPower,
	"sys:power:restart":  svgRestart,
	"sys:power:logoff":   svgLogout,
}

func (l *Launcher) icon(c *ui.Context, e entry, size float32) {
	pal := l.pal
	if svg := powerIcons[e.id]; svg != nil {
		fg, bg := pal.accent, pal.accentBg
		if e.danger {
			fg, bg = pal.danger, pal.dangerBg
		}
		ui.Box(c).Size(size, size).Radius(size * 0.3).Background(bg).Center().Children(func() {
			ui.Icon(c, svg).Size(size*0.52, size*0.52).TextColor(fg)
		})
		return
	}
	if bmp := l.icons.get(e.icon); bmp != nil {
		ui.Image(c, bmp).Size(size, size)
		return
	}
	g := e.glyph
	if g == "" {
		g = strings.ToUpper(string([]rune(e.title + "?")[0]))
	}
	fg := pal.muted
	if e.glyph == "✕" {
		fg = pal.danger
	}
	ui.Box(c).Size(size, size).Radius(size * 0.3).Background(pal.chip).Center().Children(func() {
		ui.Text(c, g).FontSize(size * 0.46).FontWeight(600).TextColor(fg)
	})
}

// hints are the keys of the selected row's actions, at its end.
func (l *Launcher) hints(c *ui.Context, e entry) {
	pal := l.pal
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		key := func(k string) {
			ui.Text(c, k).FontSize(11).FontWeight(500).TextColor(pal.muted).Background(pal.chip).Radius(6).Padding(2, 7).SingleLine()
		}
		hint := func(s string) { ui.Text(c, s).FontSize(11.5).TextColor(pal.faint).SingleLine() }
		if e.reveal != nil {
			key("Ctrl ↵")
			hint("資料夾")
			ui.Box(c).Width(4)
		}
		key("↵")
		hint(e.verb)
	})
}

// iconCache caches decoded file icons by path and loads missing ones off the
// main thread so View never stalls on Windows shell I/O.
type iconCache struct {
	px      int
	bmps    map[string]*ui.Bitmap
	pending map[string]bool
	queued  []string
}

func newIconCache(px int) *iconCache {
	return &iconCache{
		px:      px,
		bmps:    map[string]*ui.Bitmap{},
		pending: map[string]bool{},
	}
}

func (ic *iconCache) get(path string) *ui.Bitmap {
	if path == "" {
		return nil
	}
	if bmp, ok := ic.bmps[path]; ok {
		return bmp
	}
	if !ic.pending[path] {
		ic.pending[path] = true
		ic.queued = append(ic.queued, path)
	}
	return nil
}

func (ic *iconCache) flush(post func(func())) {
	if len(ic.queued) == 0 || post == nil {
		return
	}
	batch := ic.queued
	ic.queued = nil
	px := ic.px
	go func() {
		bmps := LoadFileIcons(batch, px)
		post(func() { ic.install(bmps) })
	}()
}

func (ic *iconCache) install(bmps map[string]*ui.Bitmap) {
	for path, bmp := range bmps {
		delete(ic.pending, path)
		if _, ok := ic.bmps[path]; !ok {
			ic.bmps[path] = bmp
		}
	}
}

// text is the query searched for: what is typed, and what an input method
// composes after it, so results follow the composition before it commits.
func (l *Launcher) text() string { return strings.TrimSpace(l.query + l.compose) }

// SetQuery types q, as if the user had.
func (l *Launcher) SetQuery(q string) { l.query = q }

// AllIconPaths returns unique icon paths for the launcher's opening view in
// priority order: recent items first, then all installed apps.
func (l *Launcher) AllIconPaths() []string {
	if l.Index == nil {
		return nil
	}
	seen := map[string]bool{}
	var paths []string
	add := func(p string) {
		if p != "" && !seen[p] {
			seen[p] = true
			paths = append(paths, p)
		}
	}
	for _, r := range l.Index.Search("", gridCols*2) {
		add(r.Item.Icon)
	}
	for _, it := range l.Index.Apps() {
		add(it.Icon)
	}
	return paths
}

// HasIcon reports whether path's icon is already cached.
func (l *Launcher) HasIcon(path string) bool {
	if path == "" || l.icons == nil {
		return true
	}
	_, ok := l.icons.bmps[path]
	return ok
}

// InstallIcons merges pre-decoded launcher icons on the main thread.
func (l *Launcher) InstallIcons(bmps map[string]*ui.Bitmap) {
	l.icons.install(bmps)
}

func (l *Launcher) openMenu(e entry) {
	items := l.contextItems(e)
	if len(items) == 0 {
		return
	}
	m := ctxMenu{
		open:  true,
		x:     l.ptrX,
		y:     l.ptrY,
		sel:   -1,
		items: items,
	}
	if maxX := float32(LauncherWidth - ctxMenuWidth - 8); m.x > maxX {
		m.x = maxX
	}
	if m.x < 8 {
		m.x = 8
	}
	if maxY := float32(LauncherMaxHeight) - m.height() - 8; m.y > maxY {
		m.y = maxY
	}
	if m.y < 8 {
		m.y = 8
	}
	l.menu = m
}

func (l *Launcher) closeMenu() {
	l.menu = ctxMenu{}
}

func (l *Launcher) contextItems(e entry) []ctxItem {
	var items []ctxItem
	if e.open != nil {
		label := e.verb
		if label == "" {
			label = "開啟"
		}
		icon := svgExpand
		switch {
		case e.id == "calc":
			icon = svgCopy
		case e.id == "web":
			icon = svgSearch
		case e.danger && strings.HasPrefix(e.id, "kill:"):
			icon = svgClose
		case e.danger:
			icon = svgPower
		}
		items = append(items, ctxItem{
			id:     "open",
			label:  label,
			hint:   "↵",
			icon:   icon,
			danger: e.danger,
			action: func() { l.runEntry(e) },
		})
	}
	if e.openAdmin != nil {
		openAdmin := e.openAdmin
		items = append(items, ctxItem{
			id:    "admin",
			label: "以系統管理員身分執行",
			icon:  svgLock,
			action: func() {
				if l.launched {
					return
				}
				l.launched = true
				l.dismissNow()
				go func() {
					if err := openAdmin(); err != nil {
						log.Print("launcher open admin: ", err)
					}
				}()
			},
		})
	}
	needDiv := len(items) > 0
	if e.reveal != nil {
		reveal := e.reveal
		items = append(items, ctxItem{
			id:      "reveal",
			label:   "開啟檔案位置",
			hint:    "Ctrl ↵",
			icon:    svgFolder,
			divider: needDiv,
			action: func() {
				if l.launched {
					return
				}
				l.launched = true
				l.dismissNow()
				go reveal()
			},
		})
		needDiv = false
	}
	if e.copyPath != "" {
		p := e.copyPath
		items = append(items, ctxItem{
			id:      "copy_path",
			label:   "複製路徑",
			icon:    svgCopy,
			divider: needDiv,
			action: func() {
				mygo.Clipboard.WriteText(p)
				l.dismissNow()
			},
		})
		needDiv = false
	}
	if e.copyText != "" {
		label := e.copyLabel
		if label == "" {
			label = "複製"
		}
		txt := e.copyText
		items = append(items, ctxItem{
			id:      "copy_text",
			label:   label,
			icon:    svgCopy,
			divider: needDiv,
			action: func() {
				mygo.Clipboard.WriteText(txt)
				l.dismissNow()
			},
		})
	}
	return items
}

// runEntry launches e immediately (bypassing danger arming, used when the user
// explicitly confirms via the context menu).
func (l *Launcher) runEntry(e entry) {
	if l.launched || e.open == nil {
		return
	}
	l.armed = ""
	l.launched = true
	l.dismissNow()
	open := e.open
	usage, memory := l.Usage, l.Memory
	id := e.id
	q := l.text()
	if q == "" || !remembered(id) {
		memory = nil
	}
	go func() {
		if err := open(); err != nil {
			log.Print("launcher open: ", err)
			return
		}
		if usage != nil && id != "" && !strings.HasPrefix(id, "kill:") {
			usage.Add(id)
		}
		memory.Record(q, id)
	}()
}

func (l *Launcher) menuKeys(c *ui.Context) {
	n := len(l.menu.items)
	if c.Shortcut(0, ui.KeyEscape) {
		l.closeMenu()
		return
	}
	if c.Shortcut(0, ui.KeyDown) && n > 0 {
		if l.menu.sel < 0 {
			l.menu.sel = 0
		} else {
			l.menu.sel = (l.menu.sel + 1) % n
		}
	}
	if c.Shortcut(0, ui.KeyUp) && n > 0 {
		if l.menu.sel < 0 {
			l.menu.sel = n - 1
		} else {
			l.menu.sel = (l.menu.sel - 1 + n) % n
		}
	}
	if c.Shortcut(0, ui.KeyHome) && n > 0 {
		l.menu.sel = 0
	}
	if c.Shortcut(0, ui.KeyEnd) && n > 0 {
		l.menu.sel = n - 1
	}
	if (c.Shortcut(0, ui.KeyEnter) || c.Shortcut(0, ui.KeySpace)) && l.menu.sel >= 0 && l.menu.sel < n {
		act := l.menu.items[l.menu.sel].action
		l.closeMenu()
		if act != nil {
			act()
		}
	}
}

func (l *Launcher) contextMenuView(c *ui.Context) {
	pal := l.pal
	bg := ui.Box(c.Key("lctx_bg")).Absolute().Top(0).Left(0).Right(0).Bottom(0)
	if bg.Clicked() || bg.RightClicked() {
		l.closeMenu()
		return
	}
	menu := ui.Column(c.Key("lctx_menu")).Absolute().
		Left(LauncherShell.Pad[0]+l.menu.x).
		Top(LauncherShell.Pad[1]+l.menu.y).
		Width(ctxMenuWidth).
		Background(pal.panel).Radius(12).Border(1, pal.edge).
		Shadow(0, 10, 28, 0, pal.shadow).Shadow(0, 1, 3, 0, pal.shadow.Alpha(0.25)).
		Padding(ctxMenuPad).Gap(ctxMenuGap).Font(sans).FontSize(13).TextColor(pal.text)
	menu.Children(func() {
		for i, it := range l.menu.items {
			if it.divider {
				ui.Box(c).Height(1).Margin(3, 8).Background(pal.cardBorder)
			}
			row := ui.Row(c.Key("lctx_" + strconv.Itoa(i) + "_" + it.id)).Height(ctxMenuRowH).PaddingX(10).Gap(9).Radius(8).
				AlignItems(ui.Center).Cursor(ui.CursorPointer)
			if row.Hovered() {
				l.menu.sel = i
			}
			active := l.menu.sel == i
			if active {
				if it.danger {
					row.Background(pal.dangerBg)
				} else {
					row.Background(pal.rowSel)
				}
			}
			row.Children(func() {
				icCol := pal.muted
				txtCol := pal.text
				if it.danger {
					if active {
						icCol, txtCol = pal.danger, pal.danger
					} else {
						icCol = pal.danger.Alpha(0.8)
					}
				} else if active {
					icCol = pal.accent
				}
				if it.icon != nil {
					ui.Icon(c, it.icon).Size(15, 15).TextColor(icCol)
				}
				ui.Text(c, it.label).FontSize(13).FontWeight(500).TextColor(txtCol).Grow(1).SingleLine()
				if it.hint != "" {
					ui.Text(c, it.hint).FontFeatures("tnum").FontSize(10.5).TextColor(pal.muted).SingleLine()
				}
			})
			if row.Clicked() {
				act := it.action
				l.closeMenu()
				if act != nil {
					act()
				}
			}
		}
	})
}
