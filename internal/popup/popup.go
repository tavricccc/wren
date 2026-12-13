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

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"wingo/internal/monitor"
	"wingo/internal/proc"
	"wingo/internal/sys"
	"wingo/internal/usage"
)

const (
	Width, Height = 900, 560
	sideW         = 320 // the side column: a process's details, or the drives
	armFor        = 2500 * time.Millisecond
	maxRows       = 60
	tabSlide      = 300 * time.Millisecond
)

// Popup is the popup's state. All fields are used on the main thread.
type Popup struct {
	Data           *monitor.Data
	Usage          *usage.Snapshot
	Host           *SettingsHost
	Close          func()
	OnUsageRefresh func()
	OnDashboard    func()
	Look

	sel     proc.Key
	hasSel  bool
	armed   string
	armedAt time.Time
	filter  string
	view    int // index into views
	sort    int // index into sorts
	// the tab pill's slide, in tab widths
	tabPos, tabFrom, tabTo float64
	tabAt                  time.Time
	// main <-> settings page slide, 0 = main, 1 = settings
	inSettings                   bool
	slidePos, slideFrom, slideTo float64
	slideAt                      time.Time
	set                          settingsState
	icons                        map[string]*ui.Bitmap
	agentIcons                   *agentIconCache
	loads                        int // icons decoded this frame
	pal                          *palette
	errMsg                       string
	errAt                        time.Time
	filterIn                     ui.Handle
	portsOthers                  bool     // the system's and other users' ports shown
	cmdOpen                      proc.Key // the process whose whole command shows
}

func New() *Popup { return &Popup{icons: map[string]*ui.Bitmap{}, agentIcons: newAgentIconCache()} }

// HasIcon reports whether path's process icon is already cached.
func (p *Popup) HasIcon(path string) bool {
	_, ok := p.icons[path]
	return ok
}

// InstallIcons merges pre-decoded process icons on the main thread.
func (p *Popup) InstallIcons(bmps map[string]*ui.Bitmap) {
	for path, bmp := range bmps {
		if _, ok := p.icons[path]; !ok {
			p.icons[path] = bmp
		}
	}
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
	p.hasSel, p.armed, p.filter, p.errMsg = false, "", "", ""
	if p.set.recording {
		p.stopRecordingHotkey()
	}
	p.inSettings = false
	p.slidePos, p.slideFrom, p.slideTo = 0, 0, 0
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
	p.loads = 0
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
		for i, k := range []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4} {
			if c.Shortcut(ui.Ctrl, k) && i < len(views) {
				p.view, p.hasSel = i, false
			}
		}
		if p.view == 1 && c.Shortcut(ui.Ctrl, ui.KeyR) && p.OnUsageRefresh != nil {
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
		case p.filter != "":
			p.filter = ""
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

	root := frame(c, PopupShell, pal, p.Dim, p.Close).Clip().FontSize(12)
	root.Children(func() {
		if sk >= 1 {
			if p.inSettings {
				p.settingsColumn(c, ui.Row(c).Fill())
			} else {
				ui.Column(c).Fill().Padding(10).Gap(10).Children(func() { p.mainPage(c) })
			}
			return
		}
		dxMain := -float32(p.slidePos) * Width
		dxSet := float32(1-p.slidePos) * Width
		ui.Column(c.Key("slideMain")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Padding(10).Gap(10).Translate(dxMain, 0).Children(func() {
			p.mainPage(c)
		})
		p.settingsColumn(c, ui.Row(c.Key("slideSet")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Translate(dxSet, 0))
	})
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
	if p.Data == nil && p.view != 1 {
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
	if p.view == 0 {
		p.monitorTiles(c)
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
	path := pr.Path
	bmp, ok := p.icons[path]
	if !ok && path != "" && p.loads < 6 {
		p.loads++
		if data, err := mygo.Shell.FileIcon(path, int(size*2)); err == nil {
			bmp, _ = ui.DecodeBitmap(data)
		}
		p.icons[path] = bmp
		ok = true
	} else if !ok && path != "" {
		c.Invalidate() // more next frame
	}
	if bmp != nil {
		ui.Image(c, bmp).Size(size, size)
		return
	}
	ini := strings.ToUpper(string([]rune(pr.Name + "?")[0]))
	ui.Box(c).Size(size, size).Radius(size / 4).Background(p.pal.chip).Center().Children(func() {
		ui.Text(c, ini).FontSize(size * 0.6).FontWeight(700).TextColor(p.pal.muted)
	})
}

// visible returns the processes passing the filter, sorted by score, at
// most maxRows, dropping those under min.
func (p *Popup) visible(score func(*proc.Process) float64, min float64) []*proc.Process {
	var out []*proc.Process
	for _, pr := range p.Data.Procs.List {
		if pr.PID <= 4 || strings.EqualFold(pr.Name, "Idle") || !p.match(pr) {
			continue
		}
		if score(pr) > min {
			out = append(out, pr)
		}
	}
	slices.SortStableFunc(out, func(a, b *proc.Process) int { return cmp.Compare(score(b), score(a)) })
	return out[:min2(len(out), maxRows)]
}

func min2(a, b int) int { return min(a, b) }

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

// list is a scrolling column of process rows.
// tone colors each row by its own reading; nil keeps the accent.
func (p *Popup) list(c *ui.Context, key string, rows []*proc.Process, value func(*proc.Process) (float64, string), max float64, tone func(*proc.Process) ui.Color) {
	ui.Scroll(c.Key(key)).Grow(1).Basis(0).MinHeight(0).Scrollbars(false).Children(func() {
		for _, pr := range rows {
			v, s := value(pr)
			col := p.pal.accent
			if tone != nil {
				col = tone(pr)
			}
			p.procRow(c, key, pr, v/math.Max(max, 1e-9), col, s)
		}
		if len(rows) == 0 {
			ui.Text(c, "—").TextColor(p.pal.faint).Padding(4, 6)
		}
	})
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
		p.rateTile(c, "net", "網路", "↓", "↑", st.NetDown, st.NetUp, true)
		divider()
		p.rateTile(c, "disk", "磁碟", "讀", "寫", st.DiskRead, st.DiskWrite, false)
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

// rateTile is a pair of rates, in and out.
func (p *Popup) rateTile(c *ui.Context, key, name, a, b string, av, bv float64, net bool) {
	pal := p.pal
	ui.Column(c.Key(key)).Grow(1).Basis(0).MinWidth(0).Gap(8).Padding(14, 18, 16).Children(func() {
		ui.Row(c).Height(18).AlignItems(ui.Center).Children(func() { p.label(c, name) })
		for _, x := range []struct {
			l string
			v float64
		}{{a, av}, {b, bv}} {
			n, u := rate(x.v)
			if net {
				n, u = netRate(x.v)
			}
			ui.Row(c).Gap(4).AlignItems(ui.Baseline).Children(func() {
				ui.Text(c, x.l).Width(16).FontSize(12).TextColor(pal.faint).SingleLine()
				ui.Text(c, n).FontFeatures("tnum").FontSize(18).FontWeight(600).SingleLine()
				ui.Text(c, u).FontFeatures("tnum").FontSize(11.5).TextColor(pal.muted).SingleLine()
			})
		}
	})
}

var sorts = []string{"CPU", "RAM", "GPU", "Disk", "Net"}

// procCard is every process in one list, sorted by the chosen resource.
func (p *Popup) procCard(c *ui.Context) {
	pal, st := p.pal, p.Data.Sys
	mem := func(x *proc.Process) float64 { return float64(x.Mem) }
	type metric struct {
		score func(*proc.Process) float64
		min   float64
		text  func(float64) string
		tone  func(*proc.Process) ui.Color // nil keeps the accent
	}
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
	m := ms[p.sort]
	ui.Column(c.Key("procs")).Grow(1).Basis(0).MinHeight(0).Gap(8).Padding(12, 14, 8, 14).
		Radius(cardRadius).Background(pal.card).Border(1, pal.cardBorder).Children(func() {
		ui.Row(c).Gap(2).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Grow(1).PaddingX(2).Children(func() { p.label(c, "程序") })
			for i, name := range sorts {
				pill := ui.Text(c.Key("sort"+name), name).FontSize(11).FontWeight(500).Padding(3, 8).Radius(6).Cursor(ui.CursorPointer)
				switch {
				case p.sort == i:
					pill.Background(pal.rowSel)
				case pill.Hovered():
					pill.Background(pal.row).TextColor(pal.muted)
				default:
					pill.TextColor(pal.muted)
				}
				if pill.Clicked() {
					p.sort = i
				}
			}
		})
		rows := p.visible(m.score, m.min)
		if p.sort == 4 && !p.Data.Svc {
			ui.Text(c, "各程序流量需要 wingo 服務").FontSize(11).TextColor(pal.faint).Padding(4, 6)
			ui.Spacer(c)
			return
		}
		top := 1.0
		if len(rows) > 0 {
			top = m.score(rows[0])
		}
		p.list(c, "p", rows, func(x *proc.Process) (float64, string) { v := m.score(x); return v, m.text(v) }, top, m.tone)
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

var views = []string{"監控", "額度", "Agents", "Ports"}

// header is the tabs, the filter and the settings button.
func (p *Popup) header(c *ui.Context) {
	pal := p.pal
	ui.Row(c).Height(40).Gap(10).AlignItems(ui.Center).Children(func() {
		p.tabs(c)
		ui.Spacer(c)
		if p.view == 1 {
			p.usageTools(c)
		} else {
			p.filterBox(c)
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
	ui.Row(c).Width(300).Height(40).Gap(8).PaddingX(12).Radius(12).Background(pal.card).Border(1, pal.cardBorder).AlignItems(ui.Center).Children(func() {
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

// tabs are the four pills, the active one a shape sliding under them.
func (p *Popup) tabs(c *ui.Context) {
	pal := p.pal
	n, ports := 0, 0
	if p.Data != nil {
		for _, g := range p.Data.Procs.Groups {
			n += len(g.Procs)
		}
		for _, pr := range p.Data.Procs.List {
			ports += len(pr.Ports)
		}
	}
	counts := []string{"", "", strconv.Itoa(n), strconv.Itoa(ports)}
	if p.Data == nil {
		counts[2], counts[3] = "", ""
	}
	target := float64(p.view)
	if target != p.tabTo {
		p.tabFrom, p.tabTo, p.tabAt = p.tabPos, target, time.Now()
	}
	k := min(1, float64(time.Since(p.tabAt))/float64(tabSlide))
	p.tabPos = p.tabFrom + (p.tabTo-p.tabFrom)*EaseSpring(k)
	if k < 1 {
		c.Invalidate()
	}
	const pad, gap = 4, 2
	bar := ui.Row(c).Width(420).Height(40).Gap(gap).Padding(pad).Radius(12).Background(pal.chip)
	pos := float32(p.tabPos)
	bar.Draw(func(pt *ui.Painter, r ui.Rect) {
		w := (r.W - 2*pad - gap*float32(len(views)-1)) / float32(len(views))
		pt.Fill(ui.Rect{X: r.X + pad + pos*(w+gap), Y: r.Y + pad, W: w, H: r.H - 2*pad}, pal.segOn, 9)
	})
	bar.Children(func() {
		for i, name := range views {
			pill := ui.Row(c.Key("view" + name)).Grow(1).Basis(0).Gap(5).Justify(ui.Center).AlignItems(ui.Center).Radius(9).Cursor(ui.CursorPointer)
			active := p.view == i
			if !active && pill.Hovered() {
				pill.Background(pal.row)
			}
			pill.Children(func() {
				t := ui.Text(c, name).FontSize(13).FontWeight(500).SingleLine()
				if !active {
					t.TextColor(pal.muted)
				}
				if counts[i] != "" {
					ui.Text(c, counts[i]).FontFeatures("tnum").FontSize(11.5).TextColor(pal.faint).SingleLine()
				}
			})
			if pill.Clicked() && p.view != i {
				p.view, p.hasSel = i, false
			}
		}
	})
}

// openFolder shows a path in Explorer.
func openFolder(dir string) {
	if dir == "" {
		return
	}
	_ = exec.Command("explorer.exe", filepath.Clean(dir)).Start()
}

// SetView picks the tab: 0 monitor, 1 usage, 2 agents, 3 ports.
func (p *Popup) SetView(view int) {
	p.view = max(0, min(view, len(views)-1))
	p.tabPos, p.tabFrom, p.tabTo = float64(p.view), float64(p.view), float64(p.view)
}

// SelectName selects the first process whose short name is name, for
// screenshots.
func (p *Popup) SelectName(name string) {
	if p.Data == nil {
		return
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
