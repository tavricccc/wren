// Package popup is the tray popup: a tall card with tabs for the machine's
// resources and the processes coding agents started.
package popup

import (
	"cmp"
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"wingo/internal/monitor"
	"wingo/internal/proc"
	"wingo/internal/sys"
	"wingo/internal/usage"
)

const (
	// Width, Height is the popup's panel; FullWidth, FullHeight the same
	// panel expanded, which the window always has room for.
	Width, Height         = 900, 560
	FullWidth, FullHeight = 1120, 720
	sideW                 = 320 // the side column: a process's details, or the drives
	armFor                = 2500 * time.Millisecond
	maxRows               = 60
	tabSlide              = 300 * time.Millisecond
)

// Popup is the popup's state. All fields are used on the main thread.
type Popup struct {
	Data           *monitor.Data
	Usage          *usage.Snapshot
	Host           *SettingsHost
	Close          func()
	Post           func(func()) // runs fn on the main thread and redraws
	OnUsageRefresh func()
	OnExpand       func(bool)    // the panel expands or collapses
	OnPanel        func(ui.Rect) // where the panel is in the window, past the shell's pad
	Dash           *Dashboard    // the usage page, shown expanded
	// CompactAt is where the collapsed panel sits inside the expanded one's
	// place; the host puts the window so that this corner faces the tray.
	CompactAt ui.Point
	Look

	expanded bool
	grown    bool   // expanded by the usage tab alone, so leaving it collapses
	back     int    // the page the usage tab was opened from
	ew       Spring // the panel's width, between Width and FullWidth
	panelAt  ui.Rect

	sel     proc.Key
	hasSel  bool
	appSel  string // the program whose processes the side card lists; a process selected shows over it
	armed   string
	armedAt time.Time
	filter  string
	view    int // index into views
	sort    int // index into sorts
	// main <-> settings page slide, 0 = main, 1 = settings
	inSettings                   bool
	slidePos, slideFrom, slideTo float64
	slideAt                      time.Time
	set                          settingsState
	icons                        *iconCache
	agentIcons                   *agentIconCache
	pal                          *palette
	errMsg                       string
	errAt                        time.Time
	filterIn                     ui.Handle
	portsOthers                  bool     // the system's and other users' ports shown
	cmdOpen                      proc.Key // the process whose whole command shows
}

func New() *Popup { return &Popup{icons: newIconCache(32), agentIcons: newAgentIconCache()} }

// HasIcon reports whether path's process icon is already cached.
func (p *Popup) HasIcon(path string) bool {
	if path == "" || p.icons == nil {
		return true
	}
	_, ok := p.icons.bmps[path]
	return ok
}

// InstallIcons merges pre-decoded process icons on the main thread.
func (p *Popup) InstallIcons(bmps map[string]*ui.Bitmap) {
	if p.icons == nil {
		p.icons = newIconCache(32)
	}
	p.icons.install(bmps)
}

// PreloadFonts caches the enumerated font family lists for the settings page.
func (p *Popup) PreloadFonts(fonts, monoFonts []string) {
	if p.set.fonts == nil && len(fonts) > 0 {
		p.set.fonts = fonts
	}
	if p.set.monoFonts == nil && len(monoFonts) > 0 {
		p.set.monoFonts = monoFonts
	}
}

// Reset clears transient state as the popup opens.
func (p *Popup) Reset() {
	p.hasSel, p.appSel, p.armed, p.filter, p.errMsg = false, "", "", "", ""
	if p.set.recording {
		p.stopRecordingHotkey()
	}
	p.inSettings = false
	p.slidePos, p.slideFrom, p.slideTo = 0, 0, 0
	if p.Dash != nil {
		p.Dash.Reset()
	}
}

// Expanded reports whether the panel is the full one.
func (p *Popup) Expanded() bool { return p.expanded }

// SetExpanded expands or collapses the panel; jump skips the animation,
// for a panel opening. Collapsing on the usage page, which needs the room,
// goes back to the page before it.
func (p *Popup) SetExpanded(on, jump bool) {
	if on == p.expanded && !jump {
		return
	}
	p.expanded, p.grown = on, false
	if !on && p.view == viewUsage {
		p.view = p.back
	}
	w := float64(Width)
	if on {
		w = FullWidth
	}
	p.ew.To(w, jump)
	if p.OnExpand != nil {
		p.OnExpand(on)
	}
}

// panelRect is the panel's place in the expanded one's, as it animates.
func (p *Popup) panelRect() ui.Rect {
	p.ew.To(map[bool]float64{true: FullWidth, false: Width}[p.expanded], false)
	t := float32((p.ew.X - Width) / (FullWidth - Width))
	return ui.Rect{
		X: p.CompactAt.X * (1 - t),
		Y: p.CompactAt.Y * (1 - t),
		W: Width + (FullWidth-Width)*t,
		H: Height + (FullHeight-Height)*t,
	}
}

// ResetToSettings opens the popup straight on the settings page (no stale flash).
func (p *Popup) ResetToSettings() {
	p.Reset()
	p.initSettingsState()
	p.syncDirDrafts()
	p.inSettings = true
	p.slidePos, p.slideFrom, p.slideTo = 1, 1, 1
}

func (p *Popup) View(c *ui.Context) {
	p.pal = p.Look.palette(c)
	pal := p.pal
	c.Root().Background(ui.Transparent)

	if c.Shortcut(ui.Ctrl, ui.KeyComma) {
		if p.inSettings {
			p.CloseSettings()
		} else {
			p.OpenSettings()
		}
	}
	if !p.inSettings {
		for i, k := range []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5} {
			if c.Shortcut(ui.Ctrl, k) && i < len(tabOrder) {
				p.pickTab(tabOrder[i])
			}
		}
		if (p.view == 1 || p.view == viewUsage) && c.Shortcut(ui.Ctrl, ui.KeyR) && p.OnUsageRefresh != nil {
			p.OnUsageRefresh()
		}
	}
	if c.Shortcut(0, ui.KeyEscape) {
		switch {
		case p.set.recording:
			p.stopRecordingHotkey()
		case p.inSettings:
			p.CloseSettings()
		case p.hasSel:
			p.hasSel = false
		case p.appSel != "":
			p.appSel = ""
		case p.filter != "":
			p.filter = ""
		case p.expanded:
			p.SetExpanded(false, false)
		default:
			if p.Close != nil {
				p.Close()
			}
		}
	}

	targetSlide := 0.0
	if p.inSettings {
		targetSlide = 1.0
	}
	if targetSlide != p.slideTo {
		p.slideFrom, p.slideTo, p.slideAt = p.slidePos, targetSlide, time.Now()
	}
	sk := min(1, float64(time.Since(p.slideAt))/float64(tabSlide))
	p.slidePos = p.slideFrom + (p.slideTo-p.slideFrom)*EaseSpring(sk)
	if sk < 1 {
		c.Invalidate()
	}

	if p.ew.Step() {
		c.Invalidate()
	}
	r := p.panelRect()
	if r != p.panelAt {
		p.panelAt = r
		if p.OnPanel != nil {
			p.OnPanel(r)
		}
	}
	root := frameAt(c, PopupShell, pal, p.Dim, p.Close, r).Clip().FontSize(12)
	root.Children(func() {
		if sk >= 1 {
			if p.inSettings {
				p.settingsColumn(c, ui.Row(c).Fill())
			} else {
				ui.Column(c).Fill().Padding(10).Gap(10).Children(func() { p.mainPage(c) })
			}
			return
		}
		dxMain := -float32(p.slidePos) * r.W
		dxSet := float32(1-p.slidePos) * r.W
		ui.Column(c.Key("slideMain")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Padding(10).Gap(10).Translate(dxMain, 0).Children(func() {
			p.mainPage(c)
		})
		p.settingsColumn(c, ui.Row(c.Key("slideSet")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Translate(dxSet, 0))
	})
	if p.icons != nil {
		p.icons.flush(p.Post)
	}
}

// settingsColumn puts the settings page in a column of reading width,
// centered in row.
func (p *Popup) settingsColumn(c *ui.Context, row ui.Element) {
	row.Justify(ui.Center).AlignItems(ui.Stretch).Children(func() {
		ui.Column(c).Width(560).Padding(10).Gap(8).Children(func() { p.settingsPage(c) })
	})
}

func (p *Popup) mainPage(c *ui.Context) {
	pal := p.pal
	if p.Data == nil && p.view != 1 && p.view != viewUsage {
		ui.Text(c, "…").TextColor(pal.muted).Padding(16)
		return
	}
	p.header(c)
	if p.hasSel && (p.Data == nil || p.selected() == nil) {
		p.hasSel = false
	}
	if p.view == 1 {
		p.usageCard(c)
		return
	}
	if p.view == viewUsage && p.Dash != nil {
		p.Dash.Usage = p.Usage
		ui.Column(c.Key("dashpage")).Grow(1).Basis(0).MinHeight(0).Gap(10).Children(func() { p.Dash.Body(c, pal) })
		return
	}
	switch p.view {
	case 0:
		p.monitorTiles(c)
	case 2:
		p.agentStrip(c, p.agentGroups())
	}
	ui.Row(c).Grow(1).Basis(0).MinHeight(0).Gap(10).AlignItems(ui.Stretch).Children(func() {
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(10).Children(func() {
			switch p.view {
			case 0:
				p.procCard(c)
			case 2:
				p.agentsCard(c)
			case 3:
				p.card(c, 1).Children(func() { p.ports(c) })
			}
		})
		ui.Column(c).Width(sideW).Gap(10).Children(func() { p.side(c) })
	})
}

// side is the right column: the selected process, or what the tab keeps
// there when none is.
func (p *Popup) side(c *ui.Context) {
	pal := p.pal
	if p.hasSel {
		if pr := p.selected(); pr != nil {
			p.card(c, 1).Children(func() { p.details(c, pr) })
			return
		}
	}
	if p.view == 0 {
		if a := p.openApp(); a != nil {
			p.card(c, 1).Children(func() { p.appDetails(c, a) })
			return
		}
		p.appSel = ""
	}
	if p.view == 0 {
		ui.Column(c.Key("drives")).Grow(1).Basis(0).MinHeight(0).Gap(12).Padding(14, 16).Radius(cardRadius).
			Background(pal.card).Border(1, pal.cardBorder).Children(func() {
			p.label(c, "磁碟機")
			ui.Scroll(c.Key("drivelist")).Grow(1).Basis(0).MinHeight(0).Scrollbars(false).Gap(14).Children(func() {
				for _, d := range p.Data.Sys.Drives {
					p.drive(c, d)
				}
			})
		})
		return
	}
	if p.view == 2 {
		p.agentPorts(c)
		return
	}
	p.card(c, 1).Center().Gap(8).Children(func() {
		ui.Icon(c, svgMonitor).Size(22, 22).TextColor(pal.faint)
		ui.Text(c, "點選程序查看細節").FontSize(12.5).TextColor(pal.muted)
	})
}

// card is the common box of every card.
func (p *Popup) card(c *ui.Context, grow float32) ui.Element {
	pal := p.pal
	return ui.Column(c).Grow(grow).Basis(0).MinWidth(0).Gap(8).Padding(12, 12, 8, 14).
		Radius(cardRadius).Background(pal.card).Border(1, pal.cardBorder)
}

func (p *Popup) label(c *ui.Context, s string) {
	ui.Text(c, s).FontSize(11.5).FontWeight(500).TextColor(p.pal.muted)
}

func (p *Popup) chip(c *ui.Context, s string, fg, bg ui.Color) {
	ui.Text(c, s).FontFeatures("tnum").FontSize(11).TextColor(fg).Background(bg).Radius(6).Padding(2, 7).SingleLine()
}

// procRow is one process in a resource list: icon, name, bar, value; on
// hover a kill button takes the value's place; a click selects it.
func (p *Popup) procRow(c *ui.Context, scope string, pr *proc.Process, frac float64, col ui.Color, val string) {
	pal := p.pal
	key := scope + strconv.FormatUint(uint64(pr.PID), 10)
	sel := p.hasSel && p.sel == pr.Key
	row := ui.Row(c.Key(key)).Height(24).PaddingX(6).Gap(7).Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
	hov := row.Hovered()
	if sel {
		row.Background(pal.rowSel).Border(1, pal.cardBorder)
	} else if hov {
		row.Background(pal.row)
	}
	killed := false
	row.Children(func() {
		p.icon(c, pr, 16)
		ui.Text(c, pr.Short()).SingleLine().Grow(1).Basis(0).MinWidth(0)
		ui.Box(c).Size(40, 4).Radius(2).Background(pal.track).Children(func() {
			ui.Box(c).Height(4).Width(float32(40 * max(0, min(frac, 1)))).Radius(2).Background(col)
		})
		ui.Row(c).Width(48).Justify(ui.End).Children(func() {
			if hov {
				killed = p.killButton(c, "k"+key, "✕", func() error { return proc.Kill(pr.Key) })
			} else {
				ui.Text(c, val).FontFeatures("tnum").FontSize(11).TextColor(pal.muted).SingleLine()
			}
		})
	})
	if !killed && row.Clicked() {
		p.sel, p.hasSel = pr.Key, true
	}
}

// killButton needs two clicks within armFor; it reports a click.
func (p *Popup) killButton(c *ui.Context, id, label string, act func() error) bool {
	pal := p.pal
	armed := p.armed == id && time.Since(p.armedAt) < armFor
	text, fg, bg := label, pal.danger, pal.dangerBg
	if armed {
		text, fg, bg = "確定？", ui.RGB(255, 255, 255), pal.dangerSolid
	}
	b := ui.Text(c.Key(id), text).FontSize(11).FontWeight(500).TextColor(fg).Background(bg).
		Radius(7).Padding(2, 8).Cursor(ui.CursorPointer).SingleLine()
	if !b.Clicked() {
		return false
	}
	if armed {
		p.armed = ""
		if err := act(); err != nil {
			p.errMsg, p.errAt = err.Error(), time.Now()
		}
	} else {
		p.armed, p.armedAt = id, time.Now()
		c.After(armFor + 50*time.Millisecond)
	}
	return true
}

// icon shows the program's own icon, or a tile with its initial.
func (p *Popup) icon(c *ui.Context, pr *proc.Process, size float32) {
	if p.icons == nil {
		p.icons = newIconCache(32)
	}
	if bmp := p.icons.get(pr.Path); bmp != nil {
		ui.Image(c, bmp).Size(size, size)
		return
	}
	ini := strings.ToUpper(string([]rune(pr.Name + "?")[0]))
	ui.Box(c).Size(size, size).Radius(size / 4).Background(p.pal.chip).Center().Children(func() {
		ui.Text(c, ini).FontSize(size * 0.6).FontWeight(700).TextColor(p.pal.muted)
	})
}

func (p *Popup) match(pr *proc.Process) bool {
	q := strings.ToLower(strings.TrimSpace(p.filter))
	if q == "" {
		return true
	}
	if strings.HasPrefix(q, ":") {
		for _, port := range pr.Ports {
			if strings.HasPrefix(strconv.Itoa(int(port)), q[1:]) {
				return true
			}
		}
		return false
	}
	for _, w := range strings.Fields(q) {
		if !strings.Contains(strings.ToLower(pr.Short()), w) && !strings.Contains(strings.ToLower(pr.Cmd), w) && strconv.Itoa(int(pr.PID)) != w {
			return false
		}
	}
	return true
}

// monitorTiles are the machine's readings in one card: CPU, RAM and GPU
// with their load, then the network's and the disks' rates.
func (p *Popup) monitorTiles(c *ui.Context) {
	pal, st := p.pal, p.Data.Sys
	ui.Row(c.Key("mtiles")).AlignItems(ui.Stretch).Radius(cardRadius).Background(pal.card).Border(1, pal.cardBorder).Children(func() {
		divider := func() { ui.Box(c).Width(1).MarginY(14).Background(pal.cardBorder) }

		cpuSub := ""
		if st.CPUMHz > 0 {
			cpuSub = fmt.Sprintf("%.1f GHz", st.CPUMHz/1000)
		}
		p.loadTile(c, "cpu", "CPU", st.CPU, st.CPUTemp, pal.cpuTemp(st.CPUTemp), cpuSub)
		divider()
		used := 0.0
		if st.MemTotal > 0 {
			used = 100 * float64(st.MemUsed) / float64(st.MemTotal)
		}
		p.loadTile(c, "ram", "RAM", used, 0, ui.Color{}, fmt.Sprintf("%s / %s", trim(float64(st.MemUsed)/(1<<30)), bytesShort(float64(st.MemTotal))))
		divider()
		gpuSub := ""
		if st.VRAMTotal > 0 {
			gpuSub = fmt.Sprintf("%s / %s", trim(float64(st.VRAMUsed)/(1<<30)), bytesShort(float64(st.VRAMTotal)))
		}
		p.loadTile(c, "gpu", "GPU", st.GPU, st.GPUTemp, pal.gpuTemp(st.GPUTemp), gpuSub)
		divider()
		p.rateTile(c, "net", "網路", "下載", "上傳", st.NetDown, st.NetUp, true, pal.seriesColor(2))
		divider()
		p.rateTile(c, "disk", "磁碟", "寫入", "讀取", st.DiskWrite, st.DiskRead, false, pal.seriesColor(5))
	})
}

// loadTile is one load: its name and temperature, the figure, a bar, a note.
func (p *Popup) loadTile(c *ui.Context, key, name string, v, temp float64, tempCol ui.Color, sub string) {
	pal := p.pal
	barCol := pal.load(v)
	valCol := pal.text
	if v >= 60 {
		valCol = barCol
	}
	ui.Column(c.Key(key)).Grow(1).Basis(0).MinWidth(0).Gap(6).Padding(14, 18, 16).Children(func() {
		ui.Row(c).Height(18).AlignItems(ui.Center).Children(func() {
			p.label(c, name)
			ui.Spacer(c)
			if temp > 0 {
				ui.Text(c, fmt.Sprintf("%.0f°C", temp)).FontFeatures("tnum").FontSize(11).FontWeight(500).
					TextColor(tempCol).Background(tempCol.Alpha(0.14)).Radius(6).Padding(1, 6).SingleLine()
			}
		})
		ui.Row(c).Gap(2).AlignItems(ui.Baseline).Children(func() {
			ui.Text(c, fmt.Sprintf("%.0f", v)).FontSize(26).FontWeight(600).TextColor(valCol).FontFeatures("tnum").SingleLine()
			ui.Text(c, "%").FontSize(13).FontWeight(500).TextColor(pal.muted).SingleLine()
		})
		frac := float32(max(0, min(v, 100)))
		if frac > 0 && frac < 2 {
			frac = 2
		}
		ui.Box(c).Height(5).Radius(2.5).Background(pal.track).Children(func() {
			if frac > 0 {
				ui.Box(c).Height(5).WidthPercent(frac).Radius(2.5).Background(barCol)
			}
		})
		if sub != "" {
			ui.Text(c, sub).FontFeatures("tnum").FontSize(11.5).TextColor(pal.muted).SingleLine()
		}
	})
}

// rateTile is a pair of rates: the one that matters large, the other as a note.
func (p *Popup) rateTile(c *ui.Context, key, name, a, b string, av, bv float64, net bool, col ui.Color) {
	pal := p.pal
	fmtRate := func(v float64) (string, string) {
		if net {
			return netRate(v)
		}
		return rate(v)
	}
	ui.Column(c.Key(key)).Grow(1).Basis(0).MinWidth(0).Gap(6).Padding(14, 18, 16).Children(func() {
		ui.Row(c).Height(18).AlignItems(ui.Center).Children(func() { p.label(c, name) })
		n, u := fmtRate(av)
		if av < 1024 { // idle: no color to draw the eye
			col = pal.text
		}
		ui.Row(c).Gap(3).AlignItems(ui.Baseline).Children(func() {
			ui.Text(c, n).FontSize(26).FontWeight(600).TextColor(col).FontFeatures("tnum").SingleLine()
			ui.Text(c, u+" "+a).FontFeatures("tnum").FontSize(13).FontWeight(500).TextColor(pal.muted).SingleLine()
		})
		n, u = fmtRate(bv)
		ui.Text(c, b+" "+n+" "+u).FontFeatures("tnum").FontSize(11.5).TextColor(pal.muted).SingleLine()
	})
}

var sorts = []string{"CPU", "RAM", "GPU", "Disk", "Net"}

// metric is how the process list ranks and reads: one of sorts.
type metric struct {
	score func(*proc.Process) float64
	min   float64
	text  func(float64) string
	tone  func(*proc.Process) ui.Color // nil keeps the accent
}

// metric is the chosen sort's.
func (p *Popup) metric() metric {
	pal, st := p.pal, p.Data.Sys
	mem := func(x *proc.Process) float64 { return float64(x.Mem) }
	ms := []metric{
		{func(x *proc.Process) float64 { return x.CPU }, 0.05, pct,
			func(x *proc.Process) ui.Color { return pal.procLoad(x.CPU) }},
		{mem, 8 << 20, bytesShort,
			func(x *proc.Process) ui.Color { return pal.procLoad(100 * mem(x) / float64(max(st.MemTotal, 1))) }},
		{func(x *proc.Process) float64 { return x.GPU }, 0.05, pct,
			func(x *proc.Process) ui.Color { return pal.procLoad(x.GPU) }},
		{func(x *proc.Process) float64 { return x.ReadRate + x.WriteRate }, 1024, bytesShort, nil},
		{func(x *proc.Process) float64 { return x.NetRate }, 0, netShort, nil},
	}
	return ms[p.sort]
}

// procCard is every program in one list, its processes added up, sorted by
// the chosen resource.
func (p *Popup) procCard(c *ui.Context) {
	pal := p.pal
	m := p.metric()
	ui.Column(c.Key("procs")).Grow(1).Basis(0).MinHeight(0).Gap(8).Padding(12, 14, 8, 14).
		Radius(cardRadius).Background(pal.card).Border(1, pal.cardBorder).Children(func() {
		ui.Row(c).Gap(2).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Grow(1).PaddingX(2).Children(func() { p.label(c, "程序") })
			if i := segControl(c, "sort", pal, segStyle{H: 28, Pad: 3, Gap: 1, Radius: 9, PadX: 9}, len(sorts), p.sort,
				func(i int, active, hov bool) { segText(c, pal, sorts[i], 11.5, active, hov) }); i >= 0 {
				p.sort = i
			}
		})
		if p.sort == 4 && !p.Data.Svc {
			ui.Text(c, "各程序流量需要 Wren 服務").FontSize(11).TextColor(pal.faint).Padding(4, 6)
			ui.Spacer(c)
			return
		}
		var rows []*app
		for _, a := range p.apps() {
			if m.score(&a.sum) > m.min {
				rows = append(rows, a)
			}
		}
		slices.SortStableFunc(rows, func(a, b *app) int { return cmp.Compare(m.score(&b.sum), m.score(&a.sum)) })
		rows = rows[:min(len(rows), maxRows)]
		top := 1.0
		if len(rows) > 0 {
			top = m.score(&rows[0].sum)
		}
		ui.Scroll(c.Key("p")).Grow(1).Basis(0).MinHeight(0).Scrollbars(false).Children(func() {
			for _, a := range rows {
				v := m.score(&a.sum)
				col := pal.accent
				if m.tone != nil {
					col = m.tone(&a.sum)
				}
				p.appRow(c, a, v/math.Max(top, 1e-9), col, m.text(v))
			}
			if len(rows) == 0 {
				ui.Text(c, "—").TextColor(pal.faint).Padding(4, 6)
			}
		})
	})
}

func (p *Popup) drive(c *ui.Context, d sys.Drive) {
	pal := p.pal
	ui.Column(c).Gap(5).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Baseline).Children(func() {
			ui.Text(c, d.Root).FontWeight(700)
			name := d.Kind
			if d.Label != "" {
				name = d.Label + " · " + d.Kind
			}
			ui.Text(c, name).TextColor(pal.muted).SingleLine().Grow(1).MinWidth(0)
			ui.Text(c, bytesShort(float64(d.Used))+" / "+bytesShort(float64(d.Total))).FontFeatures("tnum").FontSize(11).TextColor(pal.muted)
		})
		frac := float32(d.Used) / float32(max(d.Total, 1))
		ui.Box(c).Height(6).Radius(3).Background(pal.track).Children(func() {
			ui.Box(c).Height(6).WidthPercent(100 * frac).Radius(3).Background(pal.fill(100 * float64(frac)))
		})
	})
}

// views are the pages by number; picking viewUsage expands the panel.
var views = []string{"監控", "額度", "Agents", "Ports", "用量"}

const viewUsage = 4

// tabOrder is the pages in the tabs, by number.
var tabOrder = []int{0, 1, viewUsage, 2, 3}

// header is the tabs, the filter and the settings button.
func (p *Popup) header(c *ui.Context) {
	pal := p.pal
	ui.Row(c).Height(40).Gap(10).AlignItems(ui.Center).Children(func() {
		p.tabs(c)
		ui.Spacer(c)
		switch p.view {
		case 1:
			p.usageTools(c)
		case viewUsage:
		default:
			p.filterBox(c)
		}
		tip, icon := "展開", svgExpand
		if p.expanded {
			tip, icon = "縮小 (Esc)", svgCollapse
		}
		ex := ui.Box(c.Key("expand")).Size(40, 40).Radius(12).Background(pal.card).Border(1, pal.cardBorder).Center().Cursor(ui.CursorPointer).Tooltip(tip)
		if ex.Hovered() {
			ex.Background(pal.rowSel)
		}
		ex.Children(func() { ui.Icon(c, icon).Size(15, 15).TextColor(pal.muted) })
		if ex.Clicked() {
			p.SetExpanded(!p.expanded, false)
		}
		gear := ui.Box(c.Key("openSettings")).Size(40, 40).Radius(12).Background(pal.card).Border(1, pal.cardBorder).Center().Cursor(ui.CursorPointer).Tooltip("設定 (Ctrl+,)")
		if gear.Hovered() {
			gear.Background(pal.rowSel)
		}
		gear.Children(func() { ui.Icon(c, svgGear).Size(16, 16).TextColor(pal.muted) })
		if gear.Clicked() {
			p.OpenSettings()
		}
	})
}

// filterBox narrows the processes and ports shown.
func (p *Popup) filterBox(c *ui.Context) {
	pal := p.pal
	ui.Row(c).Grow(10).Basis(0).MaxWidth(300).Height(40).Gap(8).PaddingX(12).Radius(12).Background(pal.card).Border(1, pal.cardBorder).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, svgSearch).Size(14, 14).TextColor(pal.muted)
		ui.TextInputBase(c.Key("filter"), &p.filter).Bind(&p.filterIn).Grow(1).FontSize(12.5).
			Placeholder("過濾 process、指令、port…").PlaceholderColor(pal.faint).Label("過濾")
		if p.errMsg != "" && time.Since(p.errAt) < 5*time.Second {
			ui.Text(c, p.errMsg).FontSize(11).TextColor(pal.danger).SingleLine().MaxWidth(160)
			c.After(5 * time.Second)
		} else if p.filter != "" {
			clr := ui.Text(c.Key("clrFilter"), "Esc").FontSize(10.5).TextColor(pal.muted).Background(pal.chip).Radius(6).Padding(1, 6).Cursor(ui.CursorPointer)
			if clr.Clicked() {
				p.filter = ""
			}
		}
	})
}

// tabs are the pills, the active one a shape sliding under them.
func (p *Popup) tabs(c *ui.Context) {
	pal := p.pal
	n, ports := 0, 0
	if p.Data != nil {
		for _, g := range p.Data.Procs.Groups {
			n += len(g.Procs)
			if g.Root != nil {
				n++ // the agent itself
			}
		}
		for _, pr := range p.Data.Procs.List {
			ports += len(pr.Ports)
		}
	}
	counts := []string{"", "", strconv.Itoa(n), strconv.Itoa(ports), ""}
	if p.Data == nil {
		counts[2], counts[3] = "", ""
	}
	sel := slices.Index(tabOrder, p.view)
	i := segControl(c, "tabs", pal, segStyle{W: float32(105 * len(tabOrder)), H: 40, Pad: 4, Gap: 2, Radius: 13, Equal: true}, len(tabOrder), sel,
		func(i int, active, hov bool) {
			v := tabOrder[i]
			segText(c, pal, views[v], 13, active, hov)
			if counts[v] != "" {
				ui.Text(c, counts[v]).FontFeatures("tnum").FontSize(11.5).TextColor(pal.faint).SingleLine()
			}
		})
	if i >= 0 {
		p.pickTab(tabOrder[i])
	}
}

// pickTab goes to a page from the tabs, dropping what was selected.
func (p *Popup) pickTab(view int) {
	p.hasSel, p.appSel = false, ""
	p.SetView(view, false)
}

// openFolder shows a path in Explorer.
func openFolder(dir string) {
	if dir == "" {
		return
	}
	_ = exec.Command("explorer.exe", filepath.Clean(dir)).Start()
}

// SetView picks the page: 0 monitor, 1 limits, 2 agents, 3 ports, 4 usage.
// The usage page expands a collapsed panel, and leaving it collapses the
// panel again unless the user expanded it; jump skips the animation.
func (p *Popup) SetView(view int, jump bool) {
	view = max(0, min(view, len(views)-1))
	if view == p.view {
		return
	}
	was := p.view
	p.view = view
	switch {
	case view == viewUsage:
		p.back = was
		if !p.expanded {
			p.SetExpanded(true, jump)
			p.grown = true
		}
	case was == viewUsage && p.grown:
		p.SetExpanded(false, jump)
	}
}

// SelectName selects the first process whose short name is name, for
// screenshots.
func (p *Popup) SelectName(name string) {
	if p.Data == nil {
		return
	}
	if p.view == 0 { // the monitor lists programs: open the one of that name
		for _, a := range p.apps() {
			if len(a.procs) > 1 && strings.EqualFold(a.lead.Short(), name) {
				p.appSel, p.hasSel = a.key, false
				return
			}
		}
	}
	for _, pr := range p.Data.Procs.List {
		if strings.EqualFold(pr.Short(), name) {
			p.sel, p.hasSel = pr.Key, true
			return
		}
	}
}

// SetSort picks the process list's order, an index into sorts.
func (p *Popup) SetSort(i int) { p.sort = max(0, min(i, len(sorts)-1)) }
