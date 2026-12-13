package popup

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"wingo/internal/proc"
)

// agentsCard lists the processes agents started, by agent.
func (p *Popup) agentsCard(c *ui.Context) {
	p.agents(c)
}

func (p *Popup) selected() *proc.Process {
	pr := p.Data.Procs.ByPID[p.sel.PID]
	if pr == nil || pr.Key != p.sel {
		return nil
	}
	return pr
}

func (p *Popup) agents(c *ui.Context) {
	pal := p.pal
	now := p.Data.Procs.At
	ui.Scroll(c.Key("agents")).Grow(1).Basis(0).MinHeight(0).MarginX(-8).PaddingX(8).ScrollbarInsets(0, 2).Gap(8).Children(func() {
		shown := 0
		for _, g := range p.Data.Procs.Groups {
			var rows []*proc.Process
			for _, pr := range g.Procs {
				if p.match(pr) {
					rows = append(rows, pr)
				}
			}
			if len(rows) == 0 {
				continue
			}
			shown++
			gid := "g" + g.Label()
			if g.Root != nil {
				gid += strconv.FormatInt(g.Root.Created, 36)
			}
			box := ui.Column(c.Key(gid)).Gap(2).Padding(10, 12, 8, 14).Radius(cardRadius).Background(pal.card).Border(1, pal.cardBorder)
			if g.Orphan {
				box.Background(ui.Transparent).Border(1, pal.faint).BorderStyle(ui.BorderDashed)
			}
			box.Children(func() {
				ui.Row(c).Gap(7).AlignItems(ui.Center).PaddingBottom(2).Children(func() {
					if g.Root != nil && g.Agent != nil {
						p.icon(c, g.Root, 18)
					} else {
						ui.Box(c).Size(7, 7).Radius(4).Background(pal.faint)
					}
					name := "orphans"
					if g.Agent != nil {
						name = g.Agent.Label
					}
					ui.Text(c, name).FontSize(13).FontWeight(600)
					if g.Host != nil && g.Host != g.Agent {
						ui.Text(c, "· "+g.Host.Label).TextColor(pal.muted)
					}
					ui.Spacer(c)
					p.killButton(c, "kg"+gid, fmt.Sprintf("kill %d", len(rows)), func() error {
						var errs []string
						for i := len(rows) - 1; i >= 0; i-- {
							if err := proc.Kill(rows[i].Key); err != nil && err != proc.ErrChanged {
								errs = append(errs, rows[i].Short()+": "+err.Error())
							}
						}
						if len(errs) > 0 {
							return fmt.Errorf("%s", strings.Join(errs, "; "))
						}
						return nil
					})
				})
				for _, pr := range rows {
					p.agentRow(c, pr, now)
				}
			})
		}
		if shown == 0 {
			ui.Text(c, "沒有 agent 啟動的程序").TextColor(pal.faint).Padding(16).Radius(cardRadius).Background(pal.card).Border(1, pal.cardBorder)
		}
	})
}

// agentRow: command, port chip, uptime; hover shows kill; click selects.
func (p *Popup) agentRow(c *ui.Context, pr *proc.Process, now time.Time) {
	pal := p.pal
	key := "a" + strconv.FormatUint(uint64(pr.PID), 10)
	row := ui.Row(c.Key(key)).Height(24).Gap(8).PaddingX(6).MarginX(-6).Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
	hov := row.Hovered()
	if hov {
		row.Background(pal.row)
	}
	killed := false
	row.Children(func() {
		p.icon(c, pr, 14)
		ui.Text(c, pr.Short()).FontFeatures("tnum").SingleLine().Grow(1).Basis(0).MinWidth(0)
		for i, port := range pr.Ports {
			if i == 2 {
				break
			}
			p.port(c, port)
		}
		ui.Row(c).Width(40).Justify(ui.End).Children(func() {
			if hov {
				killed = p.killButton(c, "k"+key, "✕", func() error { return proc.Kill(pr.Key) })
			} else {
				ui.Text(c, p.uptime(pr)).FontFeatures("tnum").FontSize(11).TextColor(pal.muted)
			}
		})
	})
	if !killed && row.Clicked() {
		p.sel, p.hasSel = pr.Key, true
	}
}

func (p *Popup) port(c *ui.Context, port uint16) {
	ui.Text(c, ":"+strconv.Itoa(int(port))).FontFeatures("tnum").FontSize(11).TextColor(p.pal.accent).Background(p.pal.accentBg).Radius(6).Padding(1, 6)
}

// ports lists every process listening on TCP, by port.
func (p *Popup) ports(c *ui.Context) {
	pal := p.pal
	type entry struct {
		port uint16
		pr   *proc.Process
	}
	var list []entry
	for _, pr := range p.Data.Procs.List {
		if !p.match(pr) {
			continue
		}
		for _, port := range pr.Ports {
			list = append(list, entry{port, pr})
		}
	}
	slices.SortFunc(list, func(a, b entry) int { return int(a.port) - int(b.port) })
	mine := func(e entry) bool {
		return e.pr.User != "" && strings.EqualFold(proc.ShortUser(e.pr.User), proc.ShortUser(p.Data.User))
	}
	row := func(e entry, dim bool) {
		key := fmt.Sprintf("p%d-%d", e.port, e.pr.PID)
		r := ui.Row(c.Key(key)).Height(26).Gap(8).PaddingX(6).Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
		if r.Hovered() {
			r.Background(pal.row)
		}
		if dim {
			r.Opacity(0.6)
		}
		r.Children(func() {
			ui.Box(c).Width(62).Children(func() { p.port(c, e.port) })
			p.icon(c, e.pr, 16)
			ui.Text(c, e.pr.Short()).SingleLine().Grow(1).Basis(0).MinWidth(0)
			ui.Text(c, p.uptime(e.pr)).FontFeatures("tnum").FontSize(11).TextColor(pal.muted)
		})
		if r.Clicked() {
			p.sel, p.hasSel = e.pr.Key, true
		}
	}
	ui.Scroll(c.Key("ports")).Grow(1).Basis(0).MinHeight(0).Scrollbars(false).Gap(2).Children(func() {
		others := 0
		for _, e := range list {
			if mine(e) {
				row(e, false)
			} else {
				others++
			}
		}
		if others > 0 {
			ui.Text(c, fmt.Sprintf("系統與其他使用者 %d", others)).FontSize(11).TextColor(pal.muted).Padding(10, 6, 4, 6)
			for _, e := range list {
				if !mine(e) {
					row(e, true)
				}
			}
		}
		if len(list) == 0 {
			ui.Text(c, "—").TextColor(pal.faint).Padding(8, 4)
		}
	})
}

// details replaces the side card's content with one process.
func (p *Popup) details(c *ui.Context, pr *proc.Process) {
	pal := p.pal
	now := p.Data.Procs.At
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		p.icon(c, pr, 28)
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, pr.Short()).FontSize(14).FontWeight(600).SingleLine()
			sub := fmt.Sprintf("PID %d", pr.PID)
			if pr.User != "" {
				sub += " · " + proc.ShortUser(pr.User)
			}
			ui.Text(c, sub).FontFeatures("tnum").FontSize(11).TextColor(pal.muted)
		})
		if ui.Text(c.Key("close"), "✕").Padding(2, 8).Radius(7).Background(pal.chip).Cursor(ui.CursorPointer).Clicked() {
			p.hasSel = false
		}
	})
	ui.Scroll(c.Key("detail")).Grow(1).Basis(0).MinHeight(0).Scrollbars(false).Gap(10).Children(func() {
		cmd := pr.Cmd
		if cmd == "" {
			cmd = pr.Path
		}
		if cmd == "" {
			cmd = "（需要系統管理員權限才能讀取）"
		}
		ui.Text(c, cmd).FontFeatures("tnum").FontSize(11.5).Padding(8, 10).Radius(10).Background(pal.code).MaxLines(6)
		kv := func(k string, v func()) {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, k).Width(44).TextColor(pal.muted)
				ui.Row(c).Grow(1).Basis(0).MinWidth(0).Gap(4).Children(v)
			})
		}
		if pr.Cwd != "" {
			kv("目錄", func() { ui.Text(c, pr.Cwd).FontFeatures("tnum").SingleLine().Grow(1).MinWidth(0) })
		}
		if !pr.Started.IsZero() {
			kv("啟動", func() {
				ui.Text(c, pr.Started.Format("01/02 15:04")+" · 已執行 "+durLong(now.Sub(pr.Started)))
			})
		}
		if len(pr.Ports) > 0 {
			kv("Port", func() {
				for _, port := range pr.Ports {
					p.port(c, port)
				}
			})
		}
		ui.Column(c).Gap(5).Children(func() {
			ui.Text(c, "啟動鏈").FontSize(11).TextColor(pal.muted)
			ui.Row(c).Wrap().Gap(4).AlignItems(ui.Center).Children(func() {
				chain := pr.Chain()
				for i, q := range chain {
					if i > 0 {
						ui.Text(c, "›").TextColor(pal.faint)
					}
					node := ui.Text(c.Key("ch"+strconv.Itoa(int(q.PID))), strings.TrimSuffix(strings.TrimSuffix(q.Name, ".exe"), ".EXE")).
						FontSize(11).Padding(2, 7).Radius(7).Background(pal.chip).Cursor(ui.CursorPointer)
					if proc.AgentOf(q) != nil {
						node.TextColor(pal.accent)
					}
					if q == pr {
						node.Background(pal.accentBg)
					}
					if node.Clicked() {
						p.sel = q.Key
					}
				}
			})
		})
		ui.Row(c).Gap(6).Children(func() {
			stat := func(k, v string) {
				ui.Column(c).Grow(1).Basis(0).Gap(2).Padding(6, 8).Radius(10).Background(pal.chip).Children(func() {
					ui.Text(c, k).FontSize(11).TextColor(pal.muted)
					ui.Text(c, v).FontFeatures("tnum").FontSize(13).FontWeight(600)
				})
			}
			stat("CPU", pct(pr.CPU))
			stat("RAM", bytesShort(float64(pr.Mem)))
			stat("Disk", bytesShort(pr.ReadRate+pr.WriteRate)+"/s")
			if pr.NetRate >= 0 {
				stat("Net", netShort(pr.NetRate)+"/s")
			} else {
				stat("GPU", pct(max(pr.GPU, 0)))
			}
		})
		if kids := pr.Descendants(); len(kids) > 0 {
			ui.Column(c).Gap(4).Children(func() {
				ui.Text(c, fmt.Sprintf("子程序 %d 個", len(kids))).FontSize(11).TextColor(pal.muted)
				ui.Row(c).Wrap().Gap(4).Children(func() {
					for i, k := range kids {
						if i == 12 {
							ui.Text(c, fmt.Sprintf("+%d", len(kids)-12)).FontSize(11).TextColor(pal.muted)
							break
						}
						n := ui.Text(c.Key("kid"+strconv.Itoa(int(k.PID))), k.Short()).FontSize(11).Padding(2, 7).Radius(7).Background(pal.chip).Cursor(ui.CursorPointer)
						if n.Clicked() {
							p.sel = k.Key
						}
					}
				})
			})
		}
	})
	ui.Grid(c).Columns(2).Gap(6).Children(func() {
		btn := func(id, label string, fn func()) {
			if ui.Text(c.Key(id), label).Center().Padding(7, 10).Radius(8).Background(pal.chip).Cursor(ui.CursorPointer).Clicked() {
				fn()
			}
		}
		btn("open", "開啟資料夾", func() {
			if pr.Cwd != "" {
				openFolder(pr.Cwd)
			} else if pr.Path != "" {
				openFolder(pr.Path[:strings.LastIndexAny(pr.Path, `\/`)+1])
			}
		})
		btn("copy", "複製指令", func() { mygo.Clipboard.WriteText(pr.Cmd) })
		big := func(id, label string, act func() error) {
			ui.Box(c).Children(func() {
				armed := p.armed == id && time.Since(p.armedAt) < armFor
				text, fg, bg := label, pal.danger, pal.dangerBg
				if armed {
					text, fg, bg = "確定？", ui.RGB(255, 255, 255), pal.dangerSolid
				}
				b := ui.Text(c.Key(id), text).Center().Padding(7, 10).Radius(8).TextColor(fg).Background(bg).Cursor(ui.CursorPointer)
				if b.Clicked() {
					if armed {
						p.armed = ""
						if err := act(); err != nil {
							p.errMsg, p.errAt = err.Error(), time.Now()
						}
					} else {
						p.armed, p.armedAt = id, time.Now()
						c.After(armFor + 50*time.Millisecond)
					}
				}
			})
		}
		big("kill", "結束", func() error { return proc.Kill(pr.Key) })
		big("tree", "結束整棵樹", func() error { return proc.KillTree(pr) })
	})
}

// uptime is how long a process has run, or — when it cannot be read.
func (p *Popup) uptime(pr *proc.Process) string {
	if pr.Started.IsZero() {
		return "—"
	}
	return dur(p.Data.Procs.At.Sub(pr.Started))
}
