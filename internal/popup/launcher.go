package popup

import (
	"fmt"
	"net/url"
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
	LauncherWidth = 640
	gridCols      = 7
	maxApps       = 6
	maxFiles      = 5
	maxProcs      = 8
)

// Launcher is the search window's state. All fields are used on the main
// thread.
type Launcher struct {
	Index  *launcher.Index
	Usage  *launcher.Usage
	Data   func() *monitor.Data // the monitor's latest sample
	Hide   func()
	Post   func(func()) // runs fn on the main thread and redraws
	Resize func(h int)  // asks the window for a content height
	Look

	query   string
	built   string // query the rows are for
	dirty   bool   // rows need building
	data    *monitor.Data
	rows    []entry
	sel     int
	moved   bool // the selection changed: scroll it into view
	armed   string
	armedAt time.Time
	files   []everything.Hit
	filesQ  string // query files are for
	fileErr error
	errMsg  string
	icons   *iconCache
	pal     *palette
	input   ui.Handle
	height  int
}

// entry is one result row.
type entry struct {
	id      string // usage key; also the danger arming key
	section string
	title   string
	spans   []launcher.Span
	sub     string
	icon    string // path for Shell.FileIcon
	glyph   string // shown when there is no icon
	danger  bool   // a second Enter confirms
	verb    string // what Enter does, for the footer
	open    func() error
	reveal  func()
}

func NewLauncher() *Launcher { return &Launcher{icons: newIconCache()} }

// Reset clears the query as the window opens.
func (l *Launcher) Reset() {
	l.query, l.built, l.sel, l.armed, l.errMsg, l.dirty = "", "\x00", 0, "", "", true
	l.files, l.filesQ = nil, ""
	l.height = 0 // report the height again, so the first resize after opening jumps and the next springs
}

func (l *Launcher) View(c *ui.Context) {
	l.pal = l.Look.palette(c)
	l.icons.frame()
	pal := l.pal
	win := c.Root().Background(ui.Transparent).Padding(Pad[1], Pad[2], Pad[3], Pad[0]) // the shadow's room
	l.refresh()
	l.keys(c)

	root := ui.Column(c).Background(pal.panel).Radius(Radius).Border(1, pal.edge).Font(sans).TextColor(pal.text).FontSize(13)
	root.Opacity(1 - l.Dim)
	// a click on the shadow is a click outside
	if win.Clicked() && !root.Hovered() && l.Hide != nil {
		l.Hide()
	}
	root.Draw(func(_ *ui.Painter, r ui.Rect) {
		if h := int(r.H + 0.5); h != l.height && l.Resize != nil {
			l.height = h
			l.Resize(h)
		}
	})
	root.Children(func() {
		l.searchBar(c)
		body := ui.Scroll(c.Key("results")).MaxHeight(440).Scrollbars(false).Padding(0, 8, 8)
		body.Children(func() {
			if strings.TrimSpace(l.query) == "" {
				l.recent(c)
			} else {
				l.results(c)
			}
		})
		if len(l.rows) > 0 {
			l.footer(c)
		}
	})
}

func (l *Launcher) searchBar(c *ui.Context) {
	pal := l.pal
	ui.Row(c).Gap(12).AlignItems(ui.Center).Padding(10, 18).Children(func() {
		ui.Text(c, "⌕").FontSize(20).TextColor(pal.muted)
		in := ui.TextInputBase(c.Key("q"), &l.query).Bind(&l.input).Grow(1).FontSize(18).
			Placeholder("搜尋").PlaceholderColor(pal.faint).AutoFocus()
		_ = in
	})
	if len(l.rows) > 0 {
		ui.Box(c).Height(1).Background(pal.cardBorder)
	}
}

// keys handles arrows, Enter and Escape before the input sees them.
func (l *Launcher) keys(c *ui.Context) {
	n := len(l.rows)
	step := func(d int) {
		if n == 0 {
			return
		}
		l.sel = (l.sel + d + n) % n
		l.moved, l.armed = true, ""
	}
	empty := strings.TrimSpace(l.query) == ""
	if c.Shortcut(0, ui.KeyDown) {
		step(map[bool]int{true: gridCols, false: 1}[empty])
	}
	if c.Shortcut(0, ui.KeyUp) {
		step(-map[bool]int{true: gridCols, false: 1}[empty])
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
	if c.Shortcut(ui.Ctrl, ui.KeyEnter) && l.sel < n && l.rows[l.sel].reveal != nil {
		l.Hide()
		l.rows[l.sel].reveal()
	} else if c.Shortcut(0, ui.KeyEnter) && l.sel < n {
		l.activate(l.rows[l.sel])
	}
}

func (l *Launcher) activate(e entry) {
	if e.danger && !(l.armed == e.id && time.Since(l.armedAt) < armFor) {
		l.armed, l.armedAt = e.id, time.Now()
		return
	}
	l.armed = ""
	if e.open == nil {
		return
	}
	if err := e.open(); err != nil {
		l.errMsg = err.Error()
		return
	}
	if l.Usage != nil && e.id != "" && !strings.HasPrefix(e.id, "kill:") {
		l.Usage.Add(e.id)
	}
	l.Hide()
}

// refresh rebuilds the rows when the query, the files or the sample
// changed.
func (l *Launcher) refresh() {
	var d *monitor.Data
	if l.Data != nil {
		d = l.Data()
	}
	q := strings.TrimSpace(l.query)
	procMode := strings.HasPrefix(q, ":") || strings.HasPrefix(strings.ToLower(q), "kill ")
	if q != l.built {
		l.sel, l.armed, l.errMsg = 0, "", ""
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
	switch {
	case q == "":
		l.rows = l.recentRows()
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
	if it.Kind == launcher.KindApp && strings.Contains(it.App.ID, `\`) {
		e.reveal = func() { launcher.Reveal(it) }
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

func (l *Launcher) searchRows(q string) []entry {
	var out []entry
	if v, ok := launcher.Calc(q); ok {
		s := launcher.FormatNumber(v)
		out = append(out, entry{id: "calc", section: "計算", title: "= " + s, sub: q, glyph: "=", verb: "複製結果",
			open: func() error { mygo.Clipboard.WriteText(s); return nil }})
	}
	if l.Index != nil {
		rs := l.Index.Search(q, maxApps)
		for _, r := range rs {
			// loose subsequence hits only fill in when nothing matched well
			if rs[0].Score >= 60 && r.Score < 30 {
				break
			}
			out = append(out, l.itemEntry(r))
		}
	}
	for _, h := range l.files {
		h := h
		name := filepath.Base(h.Path)
		e := entry{id: "file:" + h.Path, section: "檔案", title: name, sub: filepath.Dir(h.Path), icon: h.Path, verb: "開啟",
			spans: substring(name, q)}
		e.open = func() error { return mygo.Shell.OpenPath(h.Path) }
		e.reveal = func() { mygo.Shell.ShowItemInFolder(h.Path) }
		out = append(out, e)
	}
	out = append(out, entry{id: "web", section: "網路", title: "搜尋「" + q + "」", sub: "Google", glyph: "↗", verb: "搜尋",
		open: func() error { return mygo.Shell.OpenExternal("https://www.google.com/search?q=" + url.QueryEscape(q)) }})
	return out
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
		e := entry{id: "kill:" + strconv.Itoa(int(p.PID)), section: "結束", title: p.Short(), sub: sub, icon: p.Path, danger: true, verb: "結束"}
		e.open = func() error { return proc.Kill(p.Key) }
		if p.Path != "" {
			e.reveal = func() { mygo.Shell.ShowItemInFolder(p.Path) }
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

func killAll(ps []*proc.Process) error {
	var errs []string
	for _, p := range ps {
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
		l.Post(func() { still = strings.TrimSpace(l.query) == q; close(done) })
		<-done
		if !still {
			return
		}
		hits, err := everything.Search(q+launcher.FileFilter, 60)
		hits = launcher.RankFiles(q, hits, maxFiles)
		l.Post(func() {
			if strings.TrimSpace(l.query) != q {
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
	ui.Text(c, s).FontSize(11).FontWeight(600).TextColor(l.pal.muted).Padding(10, 12, 4)
}

// recent is a grid of the most opened items.
func (l *Launcher) recent(c *ui.Context) {
	pal := l.pal
	if len(l.rows) == 0 {
		return
	}
	l.sectionLabel(c, "最近使用")
	for start := 0; start < len(l.rows); start += gridCols {
		ui.Row(c).Children(func() {
			for i := start; i < start+gridCols; i++ {
				if i >= len(l.rows) {
					ui.Box(c).Grow(1).Basis(0)
					continue
				}
				e := l.rows[i]
				tile := ui.Column(c.Key("t"+e.id)).Grow(1).Basis(0).MinWidth(0).Gap(6).Padding(10, 4).AlignItems(ui.Center).Radius(12).Cursor(ui.CursorPointer)
				if i == l.sel {
					tile.Background(pal.rowSel)
					if l.moved {
						tile.ScrollIntoView()
					}
				} else if tile.Hovered() {
					tile.Background(pal.row)
				}
				tile.Children(func() {
					l.icon(c, e, 36)
					ui.Text(c, e.title).FontSize(12).MaxLines(2).TextAlign(ui.Center)
				})
				if tile.Clicked() {
					l.sel = i
					l.activate(e)
				}
			}
		})
	}
	l.moved = false
}

func (l *Launcher) results(c *ui.Context) {
	pal := l.pal
	section := ""
	for i, e := range l.rows {
		if e.section != section {
			section = e.section
			l.sectionLabel(c, section)
		}
		row := ui.Row(c.Key("r"+e.id+strconv.Itoa(i))).Gap(12).Padding(7, 12).Radius(10).AlignItems(ui.Center).Cursor(ui.CursorPointer)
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
			l.icon(c, e, 28)
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(1).Children(func() {
				l.title(c, e)
				if e.sub != "" {
					ui.Text(c, e.sub).FontSize(11).Font(mono).TextColor(pal.muted).SingleLine()
				}
			})
			if armed {
				ui.Text(c, "再按 Enter "+e.verb).FontSize(11).FontWeight(600).TextColor(ui.RGB(255, 255, 255)).
					Background(pal.dangerSolid).Radius(7).Padding(3, 8)
			}
		})
		if row.Clicked() {
			l.sel = i
			l.activate(e)
		}
	}
	if l.fileErr != nil && l.filesQ == l.built {
		msg := "Everything：" + l.fileErr.Error()
		if l.fileErr == everything.ErrNotRunning {
			msg = "Everything 沒有在執行，檔案搜尋暫停"
		}
		ui.Text(c, msg).FontSize(11).TextColor(pal.faint).Padding(8, 12)
	}
	l.moved = false
}

// title draws the title with the matched runes in the accent.
func (l *Launcher) title(c *ui.Context, e entry) {
	pal := l.pal
	if len(e.spans) == 0 {
		ui.Text(c, e.title).SingleLine()
		return
	}
	rs := []rune(e.title)
	ui.Row(c).MinWidth(0).Children(func() {
		at := 0
		for _, sp := range e.spans {
			if sp.Start < at || sp.Start+sp.Len > len(rs) {
				continue
			}
			if sp.Start > at {
				ui.Text(c, string(rs[at:sp.Start])).SingleLine()
			}
			ui.Text(c, string(rs[sp.Start:sp.Start+sp.Len])).FontWeight(700).TextColor(pal.accent).SingleLine()
			at = sp.Start + sp.Len
		}
		if at < len(rs) {
			ui.Text(c, string(rs[at:])).SingleLine().MinWidth(0)
		}
	})
}

func (l *Launcher) icon(c *ui.Context, e entry, size float32) {
	pal := l.pal
	if bmp := l.icons.get(c, e.icon, size); bmp != nil {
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
	ui.Box(c).Size(size, size).Radius(size / 4).Background(pal.chip).Center().Children(func() {
		ui.Text(c, g).FontSize(size * 0.5).FontWeight(600).TextColor(fg)
	})
}

func (l *Launcher) footer(c *ui.Context) {
	pal := l.pal
	ui.Box(c).Height(1).Background(pal.cardBorder)
	ui.Row(c).Gap(6).AlignItems(ui.Center).Padding(8, 16).Children(func() {
		var cur *entry
		if l.sel < len(l.rows) {
			cur = &l.rows[l.sel]
		}
		switch {
		case l.errMsg != "":
			ui.Text(c, l.errMsg).FontSize(11).TextColor(pal.danger).SingleLine().Grow(1).MinWidth(0)
		case cur != nil && cur.open != nil:
			ui.Text(c, cur.verb+" "+strings.TrimPrefix(cur.title, "= ")).FontSize(11).TextColor(pal.muted).SingleLine().Grow(1).MinWidth(0)
		default:
			ui.Spacer(c)
		}
		key := func(k string) {
			ui.Text(c, k).Font(mono).FontSize(10).TextColor(pal.muted).Background(pal.chip).Radius(5).Padding(1, 6)
		}
		hint := func(s string) { ui.Text(c, s).FontSize(11).TextColor(pal.faint).PaddingRight(6) }
		if cur != nil && cur.open != nil {
			key("Enter")
			hint(cur.verb)
		}
		if cur != nil && cur.reveal != nil {
			key("Ctrl")
			key("Enter")
			hint("開啟資料夾")
		}
		key("Esc")
		hint("關閉")
	})
}

// iconCache decodes file icons a few per frame.
type iconCache struct {
	bmps  map[string]*ui.Bitmap
	loads int
}

func newIconCache() *iconCache { return &iconCache{bmps: map[string]*ui.Bitmap{}} }

func (ic *iconCache) frame() { ic.loads = 0 }

func (ic *iconCache) get(c *ui.Context, path string, size float32) *ui.Bitmap {
	if path == "" {
		return nil
	}
	key := path + "@" + strconv.Itoa(int(size))
	bmp, ok := ic.bmps[key]
	if ok {
		return bmp
	}
	if ic.loads >= 6 {
		c.Invalidate()
		return nil
	}
	ic.loads++
	if data, err := mygo.Shell.FileIcon(path, int(size*2)); err == nil {
		bmp, _ = ui.DecodeBitmap(data)
	}
	ic.bmps[key] = bmp
	return bmp
}

// SetQuery types q, as if the user had.
func (l *Launcher) SetQuery(q string) { l.query = q }
