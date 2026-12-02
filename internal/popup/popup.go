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
)

const (
	Width, Height = 400, 660
	armFor        = 2500 * time.Millisecond
	maxRows       = 60
)

// Popup is the popup's state. All fields are used on the main thread.
type Popup struct {
	Data   *monitor.Data
	Close  func()
	Accent string // id of one of Accents

	sel      proc.Key
	hasSel   bool
	armed    string
	armedAt  time.Time
	filter   string
	view     int // index into views
	icons    map[string]*ui.Bitmap
	loads    int // icons decoded this frame
	pal      *palette
	errMsg   string
	errAt    time.Time
	filterIn ui.Handle
}

func New() *Popup { return &Popup{icons: map[string]*ui.Bitmap{}} }

// Reset clears transient state as the popup opens.
func (p *Popup) Reset() {
	p.hasSel, p.armed, p.filter, p.errMsg = false, "", "", ""
}

func (p *Popup) View(c *ui.Context) {
	t := c.Theme()
	p.pal = paletteFor(t.Dark, c.Vibrancy(), p.Accent)
	p.loads = 0
	pal := p.pal
	c.Root().Background(ui.Transparent)

	if c.Shortcut(0, ui.KeyEscape) {
		switch {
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

	root := ui.Column(c).Fill().Padding(8).Gap(8).Background(pal.panel).Font(sans).TextColor(pal.text).FontSize(12)
	root.Children(func() {
		if p.Data == nil {
			ui.Text(c, "…").TextColor(pal.muted).Padding(16)
			return
		}
		p.tabs(c)
		if p.hasSel {
			if pr := p.selected(); pr != nil {
				p.card(c, 1).Children(func() { p.details(c, pr) })
				p.filterBar(c)
				return
			}
			p.hasSel = false
		}
		switch p.view {
		case 0:
			p.monitorCard(c)
		case 1:
			p.agentsCard(c)
		case 2:
			p.card(c, 1).Children(func() { p.ports(c) })
		}
		p.filterBar(c)
	})
}

// card is the common box of every card.
func (p *Popup) card(c *ui.Context, grow float32) ui.Element {
	pal := p.pal
	return ui.Column(c).Grow(grow).Basis(0).MinWidth(0).Gap(8).Padding(12, 12, 8, 14).
		Radius(18).Background(pal.card).Border(1, pal.cardBorder)
}

func (p *Popup) label(c *ui.Context, s string) {
	ui.Text(c, strings.ToUpper(s)).FontSize(11).FontWeight(600).TextColor(p.pal.muted)
}

func (p *Popup) chip(c *ui.Context, s string, fg, bg ui.Color) {
	ui.Text(c, s).Font(mono).FontSize(11).TextColor(fg).Background(bg).Radius(99).Padding(2, 7).SingleLine()
}

// ring draws a percentage as an arc, with the figure in it.
func (p *Popup) ring(c *ui.Context, v float64, col ui.Color) {
	pal := p.pal
	frac := float32(max(0, min(v, 100)) / 100)
	ui.Box(c).Size(52, 52).Center().Draw(func(pt *ui.Painter, r ui.Rect) {
		cx, cy, rad := r.X+r.W/2, r.Y+r.H/2, float32(21)
		var track ui.Path
		track.Circle(cx, cy, rad)
		pt.StrokePath(&track, 6, pal.track)
		if frac > 0.005 {
			var arc ui.Path
			n := max(2, int(64*frac))
			for i := 0; i <= n; i++ {
				a := -math.Pi/2 + 2*math.Pi*float64(frac)*float64(i)/float64(n)
				x, y := cx+rad*float32(math.Cos(a)), cy+rad*float32(math.Sin(a))
				if i == 0 {
					arc.MoveTo(x, y)
				} else {
					arc.LineTo(x, y)
				}
			}
			pt.StrokePath(&arc, 6, col)
		}
	}).Children(func() {
		ui.Text(c, fmt.Sprintf("%.0f%%", v)).FontSize(13).FontWeight(600)
	})
}

func (p *Popup) head(c *ui.Context, v float64, col ui.Color, name string, chips func()) {
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		p.ring(c, v, col)
		ui.Column(c).Gap(5).Children(func() {
			p.label(c, name)
			ui.Row(c).Gap(5).Children(chips)
		})
	})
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
				ui.Text(c, val).Font(mono).FontSize(11).TextColor(pal.muted).SingleLine()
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
	ui.Scroll(c.Key(key)).Grow(1).Basis(0).MinHeight(0).Children(func() {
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

func (p *Popup) cpuCard(c *ui.Context) {
	pal, st := p.pal, p.Data.Sys
	ui.Column(c).Grow(1).Basis(0).MinHeight(0).Gap(8).Children(func() {
		p.head(c, st.CPU, pal.load(st.CPU), "CPU", func() {
			if st.CPUTemp > 0 {
				t := pal.cpuTemp(st.CPUTemp)
				p.chip(c, fmt.Sprintf("%.0f°C", st.CPUTemp), t, t.Alpha(0.14))
			}
			if st.CPUMHz > 0 {
				p.chip(c, fmt.Sprintf("%.1fGHz", st.CPUMHz/1000), pal.text, pal.chip)
			}
		})
		rows := p.visible(func(x *proc.Process) float64 { return x.CPU }, 0.05)
		top := 1.0
		if len(rows) > 0 {
			top = rows[0].CPU
		}
		p.list(c, "cpu", rows, func(x *proc.Process) (float64, string) { return x.CPU, pct(x.CPU) }, top,
			func(x *proc.Process) ui.Color { return pal.procLoad(x.CPU) })
	})
}

func (p *Popup) ramCard(c *ui.Context) {
	pal, st := p.pal, p.Data.Sys
	ui.Column(c).Grow(1).Basis(0).MinHeight(0).Gap(8).Children(func() {
		used := 0.0
		if st.MemTotal > 0 {
			used = 100 * float64(st.MemUsed) / float64(st.MemTotal)
		}
		p.head(c, used, pal.load(used), "RAM", func() {
			p.chip(c, fmt.Sprintf("%s/%s", trim(float64(st.MemUsed)/(1<<30)), bytesShort(float64(st.MemTotal))), pal.text, pal.chip)
		})
		rows := p.visible(func(x *proc.Process) float64 { return float64(x.Mem) }, 8<<20)
		top := 1.0
		if len(rows) > 0 {
			top = float64(rows[0].Mem)
		}
		p.list(c, "ram", rows, func(x *proc.Process) (float64, string) { return float64(x.Mem), bytesShort(float64(x.Mem)) }, top,
			func(x *proc.Process) ui.Color {
				return pal.procLoad(100 * float64(x.Mem) / float64(max(st.MemTotal, 1)))
			})
	})
}

func (p *Popup) gpuCard(c *ui.Context) {
	pal, st := p.pal, p.Data.Sys
	ui.Column(c).Grow(1).Basis(0).MinHeight(0).Gap(8).Children(func() {
		p.head(c, st.GPU, pal.load(st.GPU), "GPU", func() {
			if st.GPUTemp > 0 {
				t := pal.gpuTemp(st.GPUTemp)
				p.chip(c, fmt.Sprintf("%.0f°C", st.GPUTemp), t, t.Alpha(0.14))
			}
			if st.GPUPowerW > 0 {
				p.chip(c, fmt.Sprintf("%.0fW", st.GPUPowerW), pal.text, pal.chip)
			}
			if st.VRAMTotal > 0 {
				p.chip(c, fmt.Sprintf("%s/%s", trim(float64(st.VRAMUsed)/(1<<30)), bytesShort(float64(st.VRAMTotal))), pal.text, pal.chip)
			}
		})
		rows := p.visible(func(x *proc.Process) float64 { return x.GPU }, 0.05)
		top := 1.0
		if len(rows) > 0 {
			top = rows[0].GPU
		}
		p.list(c, "gpu", rows, func(x *proc.Process) (float64, string) { return x.GPU, pct(x.GPU) }, top,
			func(x *proc.Process) ui.Color { return pal.procLoad(x.GPU) })
	})
}

// pair shows two rates side by side: ↓ 2.1 MB/s   ↑ 140 KB/s.
func (p *Popup) pair(c *ui.Context, a, b string, av, bv float64) {
	pal := p.pal
	ui.Row(c).Gap(6).Children(func() {
		for _, x := range []struct {
			l string
			v float64
		}{{a, av}, {b, bv}} {
			n, u := rate(x.v)
			ui.Row(c).Grow(1).Basis(0).Gap(4).AlignItems(ui.Baseline).Radius(10).Background(pal.chip).Padding(5, 8).Font(mono).Children(func() {
				ui.Text(c, x.l).TextColor(pal.muted)
				ui.Text(c, n).FontSize(14).FontWeight(600)
				ui.Text(c, u).FontSize(11).TextColor(pal.muted)
			})
		}
	})
}

func (p *Popup) netCard(c *ui.Context) {
	pal, st := p.pal, p.Data.Sys
	ui.Column(c).Grow(1).Basis(0).MinHeight(0).Gap(8).Children(func() {
		p.label(c, "Network")
		p.pair(c, "↓", "↑", st.NetDown, st.NetUp)
		rows := p.visible(func(x *proc.Process) float64 { return x.NetRate }, 0)
		if len(rows) == 0 && p.filter == "" {
			ui.Text(c, "各程序流量需要 wingo 服務").FontSize(11).TextColor(pal.faint).Padding(4, 6)
			ui.Spacer(c)
			return
		}
		top := 1.0
		if len(rows) > 0 {
			top = rows[0].NetRate
		}
		p.list(c, "net", rows, func(x *proc.Process) (float64, string) { return x.NetRate, bytesShort(x.NetRate) }, top, nil)
	})
}

func (p *Popup) diskCard(c *ui.Context) {
	st := p.Data.Sys
	ui.Column(c).Grow(1).Basis(0).MinHeight(0).Gap(8).Children(func() {
		p.label(c, "Disk")
		p.pair(c, "R", "W", st.DiskRead, st.DiskWrite)
		io := func(x *proc.Process) float64 { return x.ReadRate + x.WriteRate }
		rows := p.visible(io, 1024)
		top := 1.0
		if len(rows) > 0 {
			top = io(rows[0])
		}
		p.list(c, "disk", rows, func(x *proc.Process) (float64, string) { return io(x), bytesShort(io(x)) }, top, nil)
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
			ui.Text(c, bytesShort(float64(d.Used))+" / "+bytesShort(float64(d.Total))).Font(mono).FontSize(11).TextColor(pal.muted)
		})
		frac := float32(d.Used) / float32(max(d.Total, 1))
		ui.Box(c).Height(6).Radius(3).Background(pal.track).Children(func() {
			ui.Box(c).Height(6).WidthPercent(100 * frac).Radius(3).Background(pal.fill(100 * float64(frac)))
		})
	})
}

var views = []string{"Monitor", "Agents", "Ports"}

// tabs are the three pills at the top.
func (p *Popup) tabs(c *ui.Context) {
	pal := p.pal
	n, ports := 0, 0
	for _, g := range p.Data.Procs.Groups {
		n += len(g.Procs)
	}
	for _, pr := range p.Data.Procs.List {
		ports += len(pr.Ports)
	}
	counts := []string{"", strconv.Itoa(n), strconv.Itoa(ports)}
	ui.Row(c).Gap(4).Padding(4).Radius(99).Background(pal.card).Border(1, pal.cardBorder).Children(func() {
		for i, name := range views {
			pill := ui.Row(c.Key("view"+name)).Grow(1).Basis(0).Gap(6).Justify(ui.Center).AlignItems(ui.Center).Padding(6, 10).Radius(99).Cursor(ui.CursorPointer)
			active := p.view == i && !p.hasSel
			if active {
				pill.Background(pal.rowSel)
			} else if pill.Hovered() {
				pill.Background(pal.row)
			}
			pill.Children(func() {
				t := ui.Text(c, name).FontSize(13).FontWeight(500)
				if !active {
					t.TextColor(pal.muted)
				}
				if counts[i] != "" {
					ui.Text(c, counts[i]).Font(mono).FontSize(11).TextColor(pal.muted)
				}
			})
			if pill.Clicked() {
				p.view, p.hasSel = i, false
			}
		}
	})
}

// monitorCard: a card per resource, one under another, scrolling.
func (p *Popup) monitorCard(c *ui.Context) {
	pal := p.pal
	cell := func(key string, body func(*ui.Context)) {
		ui.Column(c.Key(key)).Height(cardH).Gap(8).Padding(12, 12, 8, 14).
			Radius(18).Background(pal.card).Border(1, pal.cardBorder).Children(func() { body(c) })
	}
	ui.Scroll(c.Key("monitor")).Grow(1).Basis(0).MinHeight(0).Gap(8).Children(func() {
		cell("cpu", p.cpuCard)
		cell("ram", p.ramCard)
		cell("gpu", p.gpuCard)
		cell("net", p.netCard)
		cell("disk", p.diskCard)
		ui.Column(c.Key("drives")).Gap(10).Padding(12, 14).Radius(18).Background(pal.card).Border(1, pal.cardBorder).Children(func() {
			p.label(c, "Drives")
			for _, d := range p.Data.Sys.Drives {
				p.drive(c, d)
			}
		})
	})
}

const cardH = 200

func (p *Popup) filterBar(c *ui.Context) {
	pal := p.pal
	ui.Row(c).Gap(10).Padding(8, 14).Radius(16).Background(pal.card).Border(1, pal.cardBorder).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "⌕").TextColor(pal.muted).FontSize(14)
		in := ui.TextInputBase(c.Key("filter"), &p.filter).Bind(&p.filterIn).Grow(1).FontSize(13).
			Placeholder("過濾 process、指令、port…").Label("過濾")
		_ = in
		if p.errMsg != "" && time.Since(p.errAt) < 5*time.Second {
			ui.Text(c, p.errMsg).FontSize(11).TextColor(pal.danger).SingleLine().MaxWidth(360)
			c.After(5 * time.Second)
		}
		ui.Text(c, "Esc").Font(mono).FontSize(11).TextColor(pal.muted).Background(pal.chip).Radius(6).Padding(1, 6)
	})
}

// openFolder shows a path in Explorer.
func openFolder(dir string) {
	if dir == "" {
		return
	}
	_ = exec.Command("explorer.exe", filepath.Clean(dir)).Start()
}

// SetView picks the tab: 0 monitor, 1 agents, 2 ports.
func (p *Popup) SetView(view int) { p.view = view }
