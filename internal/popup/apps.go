package popup

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"wingo/internal/proc"
)

// app is the processes one program runs, as one row: Spotify's helpers sit
// under Spotify. Interpreters split by what they run (node · next dev).
type app struct {
	key   string
	lead  *proc.Process // the one that started the others
	procs []*proc.Process
	sum   proc.Process // the members' load added up
}

// appKey says which program a process belongs to.
func appKey(pr *proc.Process) string {
	id := strings.ToLower(pr.Path)
	if id == "" {
		id = strings.ToLower(pr.Name)
	}
	return id + "|" + pr.Short()
}

// apps groups the processes by program, keeping a program when any of its
// processes passes the filter.
func (p *Popup) apps() []*app {
	by := map[string]*app{}
	var out []*app
	for _, pr := range p.Data.Procs.List {
		if pr.PID <= 4 || strings.EqualFold(pr.Name, "Idle") {
			continue
		}
		k := appKey(pr)
		a := by[k]
		if a == nil {
			a = &app{key: k}
			by[k] = a
			out = append(out, a)
		}
		a.procs = append(a.procs, pr)
	}
	kept := out[:0]
	for _, a := range out {
		if slices.ContainsFunc(a.procs, p.match) {
			a.total()
			kept = append(kept, a)
		}
	}
	return kept
}

// total adds up the members' load and picks the lead: the one whose parent
// is not of the program, the oldest if several.
func (a *app) total() {
	s := &a.sum
	s.NetRate, s.GPU = -1, -1
	in := map[*proc.Process]bool{}
	for _, pr := range a.procs {
		in[pr] = true
	}
	for _, pr := range a.procs {
		s.CPU += pr.CPU
		s.Mem += pr.Mem
		s.ReadRate += pr.ReadRate
		s.WriteRate += pr.WriteRate
		if pr.NetRate >= 0 {
			s.NetRate = max(s.NetRate, 0) + pr.NetRate
		}
		if pr.GPU >= 0 {
			s.GPU = max(s.GPU, 0) + pr.GPU
		}
		root := pr.Parent == nil || !in[pr.Parent]
		if a.lead == nil || root && (a.lead.Parent != nil && in[a.lead.Parent] || pr.Created < a.lead.Created) {
			a.lead = pr
		}
	}
	s.Key, s.Name, s.Path, s.Cmd = a.lead.Key, a.lead.Name, a.lead.Path, a.lead.Cmd
}

// has reports whether k is one of the program's processes.
func (a *app) has(k proc.Key) bool {
	return slices.ContainsFunc(a.procs, func(pr *proc.Process) bool { return pr.Key == k })
}

// killAll ends every process of the program.
func (a *app) killAll() error {
	var errs []error
	for _, pr := range a.procs {
		if err := proc.Kill(pr.Key); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// openApp is the program whose processes the side card lists, or nil.
func (p *Popup) openApp() *app {
	if p.appSel == "" || p.Data == nil {
		return nil
	}
	for _, a := range p.apps() {
		if a.key == p.appSel {
			return a
		}
	}
	return nil
}

// appRow is one program in the process list; a program of one process is
// that process's row.
func (p *Popup) appRow(c *ui.Context, a *app, frac float64, col ui.Color, val string) {
	if len(a.procs) == 1 {
		p.procRow(c, "p", a.procs[0], frac, col, val)
		return
	}
	pal := p.pal
	key := "a" + a.key
	sel := p.appSel == a.key && !p.hasSel || p.hasSel && a.has(p.sel)
	row := ui.Row(c.Key(key)).Height(24).PaddingX(6).Gap(7).Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
	hov := row.Hovered()
	if sel {
		row.Background(pal.rowSel).Border(1, pal.cardBorder)
	} else if hov {
		row.Background(pal.row)
	}
	killed := false
	row.Children(func() {
		p.icon(c, a.lead, 16)
		ui.Row(c).Grow(1).Basis(0).MinWidth(0).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, a.lead.Short()).SingleLine().MinWidth(0)
			ui.Text(c, strconv.Itoa(len(a.procs))).FontFeatures("tnum").FontSize(10.5).TextColor(pal.muted).
				Background(pal.chip).Radius(6).Padding(0, 6).SingleLine()
		})
		ui.Box(c).Size(40, 4).Radius(2).Background(pal.track).Children(func() {
			ui.Box(c).Height(4).Width(float32(40 * max(0, min(frac, 1)))).Radius(2).Background(col)
		})
		ui.Row(c).Width(48).Justify(ui.End).Children(func() {
			if hov {
				killed = p.killButton(c, "k"+key, "✕", a.killAll)
			} else {
				ui.Text(c, val).FontFeatures("tnum").FontSize(11).TextColor(pal.muted).SingleLine()
			}
		})
	})
	if !killed && row.Clicked() {
		p.appSel, p.hasSel = a.key, false
	}
}

// appDetails fills the side card with one program: its load added up and
// each of its processes, which open on a click.
func (p *Popup) appDetails(c *ui.Context, a *app) {
	pal := p.pal
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		p.icon(c, a.lead, 30)
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(1).Children(func() {
			ui.Text(c, a.lead.Short()).FontSize(14.5).FontWeight(600).SingleLine()
			ui.Text(c, fmt.Sprintf("%d 個程序", len(a.procs))).FontFeatures("tnum").FontSize(11).TextColor(pal.muted).SingleLine()
		})
		b := ui.Box(c.Key("close")).Size(30, 30).Radius(9).Center().Cursor(ui.CursorPointer).Tooltip("關閉 (Esc)")
		if b.Hovered() {
			b.Background(pal.row)
		}
		b.Children(func() { ui.Icon(c, svgClose).Size(15, 15).TextColor(pal.muted) })
		if b.Clicked() {
			p.appSel = ""
		}
	})

	ui.Scroll(c.Key("appdetail")).Grow(1).Basis(0).MinHeight(0).Scrollbars(false).Gap(14).MarginTop(4).Children(func() {
		s := &a.sum
		ui.Row(c).Children(func() {
			stat := func(k, v string) {
				ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, k).FontSize(11).TextColor(pal.muted).SingleLine()
					ui.Text(c, v).FontFeatures("tnum").FontSize(16).FontWeight(600).SingleLine()
				})
			}
			stat("CPU", pct(s.CPU))
			stat("RAM", bytesShort(float64(s.Mem)))
			stat("磁碟", bytesShort(s.ReadRate+s.WriteRate)+"/s")
			if s.NetRate >= 0 {
				stat("網路", netShort(s.NetRate)+"/s")
			} else {
				stat("GPU", pct(max(s.GPU, 0)))
			}
		})
		ui.Box(c).Height(1).Background(pal.cardBorder)

		score := p.metric().score
		procs := slices.Clone(a.procs)
		slices.SortStableFunc(procs, func(x, y *proc.Process) int { return cmp.Compare(score(y), score(x)) })
		ui.Column(c).Gap(2).Children(func() {
			for _, k := range procs {
				r := ui.Row(c.Key("m" + strconv.Itoa(int(k.PID)))).Height(28).Gap(8).PaddingX(8).Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				if r.Hovered() {
					r.Background(pal.row)
				}
				r.Children(func() {
					ui.Column(c).Grow(1).Basis(0).MinWidth(0).Children(func() {
						ui.Text(c, memberHint(k, a.lead)).FontSize(12).SingleLine()
					})
					ui.Text(c, pct(k.CPU)).FontFeatures("tnum").FontSize(11).TextColor(pal.muted)
					ui.Text(c, bytesShort(float64(k.Mem))).FontFeatures("tnum").FontSize(11).TextColor(pal.muted).Width(48).TextAlign(ui.End)
				})
				if r.Clicked() {
					p.sel, p.hasSel = k.Key, true
				}
			}
		})
	})
	ui.Row(c).Gap(8).AlignItems(ui.Center).PaddingTop(6).Children(func() {
		ui.Spacer(c)
		p.killButton(c, "killapp", "全部結束", a.killAll)
	})
}

// memberHint tells a program's processes apart: the lead by its PID, the
// others by the role their command line gives (--type=renderer), if any.
func memberHint(pr, lead *proc.Process) string {
	id := "PID " + strconv.Itoa(int(pr.PID))
	if pr == lead {
		return id + " · 主程序"
	}
	for _, arg := range proc.SplitArgs(pr.Cmd) {
		if v, ok := strings.CutPrefix(arg, "--type="); ok && v != "" {
			return id + " · " + v
		}
	}
	return id
}
