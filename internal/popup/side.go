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

// sideCard is the tall right column: agents or ports, or the details of
// the selected process in their place.
func (p *Popup) sideCard(c *ui.Context) {
	box := p.card(c, 1.35)
	if p.hasSel {
		if pr := p.selected(); pr != nil {
			box.Children(func() { p.details(c, pr) })
			return
		}
		p.hasSel = false
	}
	box.Children(func() {
		pal := p.pal
		ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
			for i, name := range []string{"Agents", "Ports"} {
				tab := ui.Text(c.Key("tab"+name), name).Padding(3, 10).Radius(99).Cursor(ui.CursorPointer)
				if p.tab == i {
					tab.Background(pal.rowSel)
				} else {
					tab.TextColor(pal.muted)
				}
				if tab.Clicked() {
					p.tab = i
				}
			}
			ui.Spacer(c)
			n := 0
			for _, g := range p.Data.Procs.Groups {
				n += len(g.Procs)
			}
			ui.Text(c, fmt.Sprintf("%d procs", n)).Font(mono).FontSize(11).TextColor(pal.muted)
		})
		if p.tab == 0 {
			p.agents(c)
		} else {
			p.ports(c)
		}
	})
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
	ui.Scroll(c.Key("agents")).Grow(1).Basis(0).MinHeight(0).Gap(6).Children(func() {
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
			box := ui.Column(c.Key(gid)).Gap(2).Padding(8, 10).Radius(14).Background(pal.chip)
			if g.Orphan {
				box.Background(pal.orphanBg).Border(1, pal.orphanBorder).BorderStyle(ui.BorderDashed)
			}
			box.Children(func() {
				ui.Row(c).Gap(7).AlignItems(ui.Center).PaddingBottom(2).Children(func() {
					col := ui.Hex("#ffbe50")
					if g.Agent != nil {
						col = rgb(g.Agent.Color)
					}
					ui.Box(c).Size(7, 7).Radius(4).Background(col)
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
			ui.Text(c, "沒有 agent 啟動的程序").TextColor(pal.faint).Padding(8, 4)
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
		ui.Text(c, pr.Short()).Font(mono).SingleLine().Grow(1).Basis(0).MinWidth(0)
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
				ui.Text(c, dur(now.Sub(pr.Started))).Font(mono).FontSize(11).TextColor(pal.muted)
			}
		})
	})
	if !killed && row.Clicked() {
		p.sel, p.hasSel = pr.Key, true
	}
}

func (p *Popup) port(c *ui.Context, port uint16) {
	ui.Text(c, ":"+strconv.Itoa(int(port))).Font(mono).FontSize(11).TextColor(p.pal.port).Background(p.pal.portBg).Radius(6).Padding(1, 6)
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
	ui.Scroll(c.Key("ports")).Grow(1).Basis(0).MinHeight(0).Children(func() {
		for _, e := range list {
			key := fmt.Sprintf("p%d-%d", e.port, e.pr.PID)
			row := ui.Row(c.Key(key)).Height(24).Gap(8).PaddingX(6).Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
			if row.Hovered() {
				row.Background(pal.row)
			}
			row.Children(func() {
				ui.Box(c).Width(58).Children(func() { p.port(c, e.port) })
				p.icon(c, e.pr, 16)
				ui.Text(c, e.pr.Short()).SingleLine().Grow(1).Basis(0).MinWidth(0)
				ui.Text(c, strconv.Itoa(int(e.pr.PID))).Font(mono).FontSize(11).TextColor(pal.muted)
			})
			if row.Clicked() {
				p.sel, p.hasSel = e.pr.Key, true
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
			ui.Text(c, sub).Font(mono).FontSize(11).TextColor(pal.muted)
		})
		if ui.Text(c.Key("close"), "✕").Padding(2, 8).Radius(7).Background(pal.chip).Cursor(ui.CursorPointer).Clicked() {
			p.hasSel = false
		}
	})
	ui.Scroll(c.Key("detail")).Grow(1).Basis(0).MinHeight(0).Gap(10).Children(func() {
		cmd := pr.Cmd
		if cmd == "" {
			cmd = pr.Path
		}
		if cmd == "" {
			cmd = "（需要系統管理員權限才能讀取）"
		}
		ui.Text(c, cmd).Font(mono).FontSize(11.5).Padding(8, 10).Radius(10).Background(ui.RGBA(0, 0, 0, 0.22)).MaxLines(6)
		kv := func(k string, v func()) {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, k).Width(44).TextColor(pal.muted)
				ui.Row(c).Grow(1).Basis(0).MinWidth(0).Gap(4).Children(v)
			})
		}
		if pr.Cwd != "" {
			kv("目錄", func() { ui.Text(c, pr.Cwd).Font(mono).SingleLine().Grow(1).MinWidth(0) })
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
					if a := proc.AgentOf(q); a != nil {
						node.TextColor(rgb(a.Color))
					}
					if q == pr {
						node.Background(pal.cpu.Alpha(0.25))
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
					ui.Text(c, v).Font(mono).FontSize(13).FontWeight(600)
				})
			}
			stat("CPU", pct(pr.CPU))
			stat("RAM", bytesShort(float64(pr.Mem)))
			stat("Disk", bytesShort(pr.ReadRate+pr.WriteRate)+"/s")
			if pr.NetRate >= 0 {
				stat("Net", bytesShort(pr.NetRate)+"/s")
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
