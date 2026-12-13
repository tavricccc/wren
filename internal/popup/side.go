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

// ports lists the processes listening on TCP, each with its ports, lowest
// port first; other users' and the system's fold away under one row.
func (p *Popup) ports(c *ui.Context) {
	pal := p.pal
	var mine, others []*proc.Process
	for _, pr := range p.Data.Procs.List {
		if len(pr.Ports) == 0 || !p.match(pr) {
			continue
		}
		if pr.User != "" && strings.EqualFold(proc.ShortUser(pr.User), proc.ShortUser(p.Data.User)) {
			mine = append(mine, pr)
		} else {
			others = append(others, pr)
		}
	}
	low := func(pr *proc.Process) uint16 { return slices.Min(pr.Ports) }
	byPort := func(a, b *proc.Process) int { return int(low(a)) - int(low(b)) }
	slices.SortFunc(mine, byPort)
	slices.SortFunc(others, byPort)

	row := func(pr *proc.Process, dim bool) {
		sel := p.hasSel && p.sel == pr.Key
		r := ui.Row(c.Key(fmt.Sprintf("pp%d", pr.PID))).MinHeight(44).Gap(10).Padding(6, 10).Radius(10).AlignItems(ui.Center).Cursor(ui.CursorPointer)
		switch {
		case sel:
			r.Background(pal.rowSel)
		case r.Hovered():
			r.Background(pal.row)
		}
		r.Children(func() {
			p.icon(c, pr, 20)
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(1).Children(func() {
				t := ui.Text(c, pr.Short()).FontSize(12.5).FontWeight(500).SingleLine()
				if dim {
					t.TextColor(pal.muted)
				}
				sub := p.uptime(pr)
				if dim && pr.User != "" {
					sub = proc.ShortUser(pr.User) + " · " + sub
				}
				ui.Text(c, sub).FontFeatures("tnum").FontSize(11).TextColor(pal.faint).SingleLine()
			})
			ports := slices.Clone(pr.Ports)
			slices.Sort(ports)
			ui.Row(c).Gap(4).Justify(ui.End).MaxWidth(320).Wrap().Children(func() {
				for _, port := range ports {
					fg := pal.text
					if dim {
						fg = pal.muted
					}
					ui.Text(c, strconv.Itoa(int(port))).FontFeatures("tnum").FontSize(12).FontWeight(500).
						TextColor(fg).Background(pal.chip).Radius(7).Padding(3, 8).SingleLine()
				}
			})
		})
		if r.Clicked() {
			p.sel, p.hasSel = pr.Key, true
		}
	}

	ui.Scroll(c.Key("ports")).Grow(1).Basis(0).MinHeight(0).Scrollbars(false).Gap(2).Children(func() {
		for _, pr := range mine {
			row(pr, false)
		}
		if len(others) > 0 {
			open := p.portsOthers || p.filter != ""
			h := ui.Row(c.Key("portsOthers")).Height(32).Gap(6).PaddingX(10).MarginTop(6).Radius(10).AlignItems(ui.Center).Cursor(ui.CursorPointer)
			if h.Hovered() {
				h.Background(pal.row)
			}
			h.Children(func() {
				ui.Text(c, "系統與其他使用者").FontSize(11.5).FontWeight(500).TextColor(pal.muted)
				ui.Text(c, strconv.Itoa(len(others))).FontFeatures("tnum").FontSize(11.5).TextColor(pal.faint)
				ui.Spacer(c)
				arrow := "▸"
				if open {
					arrow = "▾"
				}
				ui.Text(c, arrow).FontSize(13).TextColor(pal.muted)
			})
			if h.Clicked() {
				p.portsOthers = !p.portsOthers
			}
			if open {
				for _, pr := range others {
					row(pr, true)
				}
			}
		}
		if len(mine)+len(others) == 0 {
			ui.Text(c, "—").TextColor(pal.faint).Padding(8, 10)
		}
	})
}

// details replaces the side card's content with one process: who it is
// and the actions on it, its load, the facts, the command, its children.
func (p *Popup) details(c *ui.Context, pr *proc.Process) {
	pal := p.pal
	now := p.Data.Procs.At
	iconBtn := func(id string, icon *ui.SVG, tip string, fn func()) {
		b := ui.Box(c.Key(id)).Size(30, 30).Radius(9).Center().Cursor(ui.CursorPointer).Tooltip(tip)
		if b.Hovered() {
			b.Background(pal.row)
		}
		b.Children(func() { ui.Icon(c, icon).Size(15, 15).TextColor(pal.muted) })
		if b.Clicked() {
			fn()
		}
	}
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		p.icon(c, pr, 30)
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(1).Children(func() {
			ui.Text(c, pr.Short()).FontSize(14.5).FontWeight(600).SingleLine()
			sub := fmt.Sprintf("PID %d", pr.PID)
			if pr.User != "" {
				sub += " · " + proc.ShortUser(pr.User)
			}
			ui.Text(c, sub).FontFeatures("tnum").FontSize(11).TextColor(pal.muted).SingleLine()
		})
		iconBtn("open", svgFolder, "開啟資料夾", func() {
			if pr.Cwd != "" {
				openFolder(pr.Cwd)
			} else if pr.Path != "" {
				openFolder(pr.Path[:strings.LastIndexAny(pr.Path, `\/`)+1])
			}
		})
		iconBtn("copy", svgCopy, "複製指令", func() { mygo.Clipboard.WriteText(pr.Cmd) })
		iconBtn("close", svgClose, "關閉 (Esc)", func() { p.hasSel = false })
	})

	ui.Scroll(c.Key("detail")).Grow(1).Basis(0).MinHeight(0).Scrollbars(false).Gap(14).MarginTop(4).Children(func() {
		// load
		ui.Row(c).Children(func() {
			stat := func(k, v string) {
				ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, k).FontSize(11).TextColor(pal.muted).SingleLine()
					ui.Text(c, v).FontFeatures("tnum").FontSize(16).FontWeight(600).SingleLine()
				})
			}
			stat("CPU", pct(pr.CPU))
			stat("RAM", bytesShort(float64(pr.Mem)))
			stat("磁碟", bytesShort(pr.ReadRate+pr.WriteRate)+"/s")
			if pr.NetRate >= 0 {
				stat("網路", netShort(pr.NetRate)+"/s")
			} else {
				stat("GPU", pct(max(pr.GPU, 0)))
			}
		})
		ui.Box(c).Height(1).Background(pal.cardBorder)

		// facts
		ui.Column(c).Gap(9).Children(func() {
			kv := func(k string, v func()) {
				ui.Row(c).Gap(12).AlignItems(ui.Start).Children(func() {
					ui.Text(c, k).Width(40).FontSize(11.5).TextColor(pal.muted).SingleLine()
					ui.Row(c).Grow(1).Basis(0).MinWidth(0).Wrap().Gap(4).AlignItems(ui.Center).Children(v)
				})
			}
			if !pr.Started.IsZero() {
				kv("執行", func() {
					ui.Text(c, durLong(now.Sub(pr.Started))).FontFeatures("tnum")
					ui.Text(c, "· "+pr.Started.Format("01/02 15:04")).FontFeatures("tnum").TextColor(pal.muted)
				})
			}
			if pr.Cwd != "" {
				kv("目錄", func() { ui.Text(c, pr.Cwd).SingleLine().TruncateMiddle().Grow(1).Basis(0).MinWidth(0) })
			}
			if len(pr.Ports) > 0 {
				kv("Port", func() {
					ports := slices.Clone(pr.Ports)
					slices.Sort(ports)
					for _, port := range ports {
						ui.Text(c, strconv.Itoa(int(port))).FontFeatures("tnum").FontSize(11.5).FontWeight(500).
							Background(pal.chip).Radius(6).Padding(1, 7).SingleLine()
					}
				})
			}
			if chain := pr.Chain(); len(chain) > 1 {
				kv("來自", func() {
					for i, q := range chain[:len(chain)-1] {
						if i > 0 {
							ui.Text(c, "›").TextColor(pal.faint)
						}
						t := ui.Text(c.Key("ch"+strconv.Itoa(int(q.PID))), q.Short()).Cursor(ui.CursorPointer).SingleLine()
						if t.Hovered() {
							t.TextColor(pal.accent)
						}
						if t.Clicked() {
							p.sel = q.Key
						}
					}
				})
			}
		})

		// command
		cmd := pr.Cmd
		if cmd == "" {
			cmd = pr.Path
		}
		if cmd == "" {
			cmd = "（需要系統管理員權限才能讀取）"
		}
		open := p.cmdOpen == pr.Key
		cb := ui.Text(c.Key("cmd"), cmd).FontSize(11).TextColor(pal.muted).Padding(8, 10).Radius(10).Background(pal.code).Cursor(ui.CursorPointer)
		if !open {
			cb.MaxLines(2)
		}
		if cb.Hovered() {
			cb.TextColor(pal.text)
		}
		if cb.Clicked() {
			if open {
				p.cmdOpen = proc.Key{}
			} else {
				p.cmdOpen = pr.Key
			}
		}

		// children
		if kids := pr.Descendants(); len(kids) > 0 {
			ui.Column(c).Gap(2).Children(func() {
				ui.Row(c).Height(26).AlignItems(ui.Center).Children(func() {
					p.label(c, fmt.Sprintf("子程序 %d", len(kids)))
					ui.Spacer(c)
					p.killButton(c, "tree", "全部結束", func() error { return proc.KillTree(pr) })
				})
				for i, k := range kids {
					if i == 30 {
						ui.Text(c, fmt.Sprintf("還有 %d 個", len(kids)-30)).FontSize(11).TextColor(pal.faint).Padding(4, 8)
						break
					}
					r := ui.Row(c.Key("kid" + strconv.Itoa(int(k.PID)))).Height(28).Gap(8).PaddingX(8).Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
					if r.Hovered() {
						r.Background(pal.row)
					}
					r.Children(func() {
						p.icon(c, k, 16)
						ui.Text(c, k.Short()).FontSize(12).SingleLine().Grow(1).Basis(0).MinWidth(0)
						ui.Text(c, pct(k.CPU)).FontFeatures("tnum").FontSize(11).TextColor(pal.muted)
						ui.Text(c, bytesShort(float64(k.Mem))).FontFeatures("tnum").FontSize(11).TextColor(pal.muted).Width(48).TextAlign(ui.End)
					})
					if r.Clicked() {
						p.sel = k.Key
					}
				}
			})
		}
	})
	ui.Row(c).Gap(8).AlignItems(ui.Center).PaddingTop(6).Children(func() {
		ui.Spacer(c)
		p.killButton(c, "kill", "結束程序", func() error { return proc.Kill(pr.Key) })
	})
}

// uptime is how long a process has run, or — when it cannot be read.
func (p *Popup) uptime(pr *proc.Process) string {
	if pr.Started.IsZero() {
		return "—"
	}
	return dur(p.Data.Procs.At.Sub(pr.Started))
}
