package popup

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"wingo/internal/usage"
)

var usageLenses = []string{"總覽", "配額", "模型", "每日", "每小時"}

type usageUIState struct {
	clientTab string // "" = all, or client tab id (claude, codex, antigravity, ...)
	year      string // "" = all years, or "2026", ...
	lens      int    // 0 總覽, 1 配額, 2 模型, 3 每日, 4 每小時

	// Lens pill slide animation
	lensPos, lensFrom, lensTo float64
	lensAt                    time.Time

	// Overview Token Usage toggles
	chartMode int // 0 長條圖, 1 熱點圖
	stackBy   int // 0 模型, 1 Agent
	metric    int // 0 Token, 1 費用

	// Quota lens toggles
	quotaMetric int // 0 費用, 1 Token
	heatmapIdx  int

	// Models lens toggle
	modelSubTab int // 0 模型, 1 子 Agent

	// Daily lens toggle + expansion
	dailyMode      int // 0 每日, 1 每月
	expandedPeriod map[string]bool
	defaultExpDone bool

	// Hourly lens toggle
	hourlyMode int // 0 分布, 1 時間軸
}

func (p *Popup) initUsageUI() {
	if p.uui.expandedPeriod == nil {
		p.uui.expandedPeriod = map[string]bool{}
	}
}

func (p *Popup) selectedClients() []string {
	if p.uui.clientTab == "" {
		return nil
	}
	return usage.TabMembers(p.uui.clientTab)
}

func (p *Popup) notifyUsageScope() {
	if p.OnUsageScope != nil {
		p.OnUsageScope(p.uui.year, p.selectedClients())
	}
}

func (p *Popup) paceMode() usage.PaceMode {
	if p.Host != nil && p.Host.Prefs != nil {
		switch p.Host.Prefs.PaceMode {
		case "linear":
			return usage.PaceLinear
		case "off":
			return usage.PaceOff
		}
	}
	return usage.PaceHistorical
}

func (p *Popup) quotaShowUsed() bool {
	return p.Host != nil && p.Host.Prefs != nil && p.Host.Prefs.QuotaUsed
}

// SetUsageLens switches the active usage lens (0=總覽, 1=配額, 2=模型, 3=每日, 4=每小時).
func (p *Popup) SetUsageLens(i int) {
	p.uui.lens = max(0, min(i, len(usageLenses)-1))
	p.uui.lensPos, p.uui.lensFrom, p.uui.lensTo = float64(p.uui.lens), float64(p.uui.lens), float64(p.uui.lens)
}

func (p *Popup) usageCard(c *ui.Context) {
	p.initUsageUI()
	pal := p.pal
	snap := p.Usage

	if snap == nil {
		p.card(c, 1).Center().Children(func() {
			ui.Text(c, "正在載入用量資料…").TextColor(pal.muted)
		})
		return
	}
	if !snap.Available {
		p.card(c, 1).Center().Gap(6).Children(func() {
			ui.Text(c, "無法載入用量核心 (tb_core_ffi.dll)").FontSize(13).FontWeight(500)
			if snap.Err != "" {
				ui.Text(c, snap.Err).FontSize(11).TextColor(pal.muted)
			}
		})
		return
	}

	// Keep active client tab valid if client list changes.
	if p.uui.clientTab != "" && len(snap.ClientTabs) > 0 && !slices.Contains(snap.ClientTabs, p.uui.clientTab) {
		p.uui.clientTab = ""
		p.notifyUsageScope()
	}

	// 1. Lens pills, then the live rate, the year, the dashboard and refresh
	p.usageHeader(c, snap)

	// 2. Client tabs (only when at least one client has data/quota)
	if len(snap.ClientTabs) > 0 {
		p.usageClientTabs(c, snap)
	}

	// 4. Active lens body
	if snap.Loading && snap.Graph == nil {
		p.card(c, 1).Center().Children(func() {
			ui.Text(c, "正在掃描本機 Agent 紀錄…").TextColor(pal.muted)
		})
		return
	}

	switch p.uui.lens {
	case 0:
		p.usageOverviewLens(c, snap)
	case 1:
		p.usageQuotaLens(c, snap)
	case 2:
		p.usageModelsLens(c, snap)
	case 3:
		p.usageDailyLens(c, snap)
	case 4:
		p.usageHourlyLens(c, snap)
	}
}

func (p *Popup) usageHeader(c *ui.Context, snap *usage.Snapshot) {
	pal := p.pal
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Width(460).Children(func() { p.usageLensBar(c) })
		ui.Spacer(c)

		// Live rate indicator
		dotCol := pal.faint
		if snap.TokensPerMin > 0.5 {
			dotCol = pal.ok
		}
		ui.Box(c).Size(7, 7).Radius(4).Background(dotCol)
		rateText := usage.FormatRate(snap.TokensPerMin)
		ui.Text(c, rateText).FontFeatures("tnum").FontSize(12.5).FontWeight(500).TextColor(pal.text).SingleLine().MarginRight(4)

		// Year filter pill (cycles "" -> available years)
		var years []string
		if snap.Graph != nil {
			for _, y := range snap.Graph.Years {
				if y.Year != "" {
					years = append(years, y.Year)
				}
			}
			slices.SortFunc(years, func(a, b string) int { return strings.Compare(b, a) })
		}
		if len(years) > 0 {
			yrLabel := "全部"
			if p.uui.year != "" {
				yrLabel = p.uui.year
			}
			yrBtn := ui.Row(c.Key("uyear")).Height(34).Gap(4).PaddingX(12).Radius(11).Background(pal.card).Border(1, pal.cardBorder).AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip("切換年份篩選")
			if yrBtn.Hovered() {
				yrBtn.Background(pal.rowSel)
			}
			yrBtn.Children(func() {
				ui.Text(c, yrLabel).FontSize(12.5).FontWeight(500).TextColor(pal.text).SingleLine()
				ui.Text(c, "▾").FontSize(10).TextColor(pal.muted)
			})
			if yrBtn.Clicked() {
				opts := append([]string{""}, years...)
				idx := slices.Index(opts, p.uui.year)
				p.uui.year = opts[(idx+1)%len(opts)]
				p.notifyUsageScope()
			}
		}

		if p.OnDashboard != nil {
			dash := ui.Row(c.Key("udash")).Height(34).Gap(6).PaddingX(12).Radius(11).Background(pal.card).Border(1, pal.cardBorder).
				AlignItems(ui.Center).Cursor(ui.CursorPointer)
			if dash.Hovered() {
				dash.Background(pal.rowSel)
			}
			dash.Children(func() {
				ui.Icon(c, svgChart).Size(14, 14).TextColor(pal.muted)
				ui.Text(c, "儀表板").FontSize(12.5).FontWeight(500).SingleLine()
			})
			if dash.Clicked() {
				p.OnDashboard()
			}
		}

		// Refresh button
		tip := "重新整理 (Ctrl+R)"
		if !snap.ReportsAt.IsZero() {
			tip = fmt.Sprintf("重新整理 · 更新於 %s", snap.ReportsAt.Format("15:04:05"))
		}
		ref := ui.Box(c.Key("uref")).Size(34, 34).Radius(11).Background(pal.card).Border(1, pal.cardBorder).Center().Cursor(ui.CursorPointer).Tooltip(tip)
		if ref.Hovered() {
			ref.Background(pal.rowSel)
		}
		if snap.Refreshing {
			ref.Opacity(0.55)
		}
		ref.Children(func() {
			ic := ui.Icon(c, svgRefresh).Size(14, 14).TextColor(pal.muted)
			if snap.Refreshing {
				ic.TextColor(pal.accent)
			}
		})
		if ref.Clicked() && !snap.Refreshing && p.OnUsageRefresh != nil {
			p.OnUsageRefresh()
		}
	})
}

func (p *Popup) usageClientTabs(c *ui.Context, snap *usage.Snapshot) {
	pal := p.pal
	ui.ScrollHorizontal(c.Key("uclients")).Scrollbars(false).Children(func() {
		ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
			allActive := p.uui.clientTab == ""
			allPill := ui.Row(c.Key("uc_all")).Padding(4, 10).Radius(99).AlignItems(ui.Center).Cursor(ui.CursorPointer)
			switch {
			case allActive:
				allPill.Background(pal.rowSel).Border(1, pal.cardBorder)
			case allPill.Hovered():
				allPill.Background(pal.row)
			}
			allPill.Children(func() {
				t := ui.Text(c, "全部").FontSize(11.5).FontWeight(500).SingleLine()
				if !allActive {
					t.TextColor(pal.muted)
				}
			})
			if allPill.Clicked() && !allActive {
				p.uui.clientTab = ""
				p.notifyUsageScope()
			}

			for _, cid := range snap.ClientTabs {
				active := p.uui.clientTab == cid
				pill := ui.Row(c.Key("uc_"+cid)).Gap(5).Padding(3.5, 9, 3.5, 6).Radius(99).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				switch {
				case active:
					pill.Background(pal.rowSel).Border(1, pal.cardBorder)
				case pill.Hovered():
					pill.Background(pal.row)
				}
				pill.Children(func() {
					p.agentBadge(c, cid, 15)
					t := ui.Text(c, usage.TabLabel(cid)).FontSize(11.5).FontWeight(500).SingleLine()
					if !active {
						t.TextColor(pal.muted)
					}
				})
				if pill.Clicked() && !active {
					p.uui.clientTab = cid
					p.notifyUsageScope()
				}
			}
		})
	})
}

func (p *Popup) usageLensBar(c *ui.Context) {
	pal := p.pal
	target := float64(p.uui.lens)
	if target != p.uui.lensTo {
		p.uui.lensFrom, p.uui.lensTo, p.uui.lensAt = p.uui.lensPos, target, time.Now()
	}
	k := min(1, float64(time.Since(p.uui.lensAt))/float64(tabSlide))
	p.uui.lensPos = p.uui.lensFrom + (p.uui.lensTo-p.uui.lensFrom)*EaseSpring(k)
	if k < 1 {
		c.Invalidate()
	}
	const pad, gap = 3, 2
	bar := ui.Row(c.Key("ulensbar")).Height(34).Gap(gap).Padding(pad).Radius(11).Background(pal.chip)
	pos := float32(p.uui.lensPos)
	bar.Draw(func(pt *ui.Painter, r ui.Rect) {
		w := (r.W - 2*pad - gap*float32(len(usageLenses)-1)) / float32(len(usageLenses))
		pt.Fill(ui.Rect{X: r.X + pad + pos*(w+gap), Y: r.Y + pad, W: w, H: r.H - 2*pad}, pal.segOn, 8)
	})
	bar.Children(func() {
		for i, name := range usageLenses {
			pill := ui.Row(c.Key("ulens_"+name)).Grow(1).Basis(0).Justify(ui.Center).AlignItems(ui.Center).Radius(8).Cursor(ui.CursorPointer)
			active := p.uui.lens == i
			if !active && pill.Hovered() {
				pill.Background(pal.row)
			}
			pill.Children(func() {
				t := ui.Text(c, name).FontSize(12.5).FontWeight(500).SingleLine()
				if !active {
					t.TextColor(pal.muted)
				}
			})
			if pill.Clicked() {
				p.uui.lens = i
			}
		}
	})
}

// --- Lens 0: 總覽 (Overview) ---

func (p *Popup) usageOverviewLens(c *ui.Context, snap *usage.Snapshot) {
	pal := p.pal
	now := time.Now()
	sel := p.selectedClients()
	stats := usage.ComputeStats(snap.Graph, sel, snap.Colors, now)
	qsum := usage.BuildQuotaSummary(snap.Quota, sel, p.paceMode(), now)

	ui.Row(c).Grow(1).Basis(0).MinHeight(0).Gap(10).AlignItems(ui.Stretch).Children(func() {
		ui.Scroll(c.Key("u_overview")).Grow(1).Basis(0).MinWidth(0).Scrollbars(false).Gap(10).Children(func() {
			// 1. Summary card: tightest window, pace, today's tokens & cost
			p.overviewSummaryCard(c, stats, qsum)

			// 2. Token Usage chart card (Bars / Heatmap + Model/Agent + Tokens/Price)
			p.overviewChartCard(c, snap, stats, sel, now)
		})
		// 3. Agent limits (OAuth quota cards), beside them
		ui.Scroll(c.Key("u_limits")).Width(sideW).Scrollbars(false).Children(func() {
			p.overviewLimitsCard(c, snap, sel, now)
		})
	})
	_ = pal
}

func (p *Popup) overviewSummaryCard(c *ui.Context, stats usage.Stats, qsum *usage.QuotaSummary) {
	pal := p.pal
	ui.Column(c.Key("usum")).Gap(7).Padding(11, 14).Radius(cardRadius).Background(pal.card).Border(1, pal.cardBorder).Children(func() {
		if qsum != nil {
			// Tightest window row
			ui.Row(c).Gap(10).AlignItems(ui.Start).Children(func() {
				ui.Text(c, "最吃緊").Width(44).FontSize(11).TextColor(pal.muted).PaddingTop(2)
				ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
					title := usage.ClientInfo(qsum.TightestClient).DisplayName + " · " + qsum.TightestLabel
					ui.Text(c, title).FontSize(13).FontWeight(600).SingleLine()
					sub := fmt.Sprintf("剩餘 %.0f%%", qsum.RemainingPercent)
					if qsum.ResetText != "" {
						sub += " · " + qsum.ResetText
					}
					ui.Text(c, sub).FontSize(11.5).TextColor(pal.quotaLeft(qsum.RemainingPercent)).SingleLine()
					if qsum.OtherWindows > 0 {
						var note string
						if qsum.OthersComfortable == qsum.OtherWindows {
							note = fmt.Sprintf("另外 %d 個時間窗都在 60%% 以上", qsum.OtherWindows)
						} else {
							below := qsum.OtherWindows - qsum.OthersComfortable
							note = fmt.Sprintf("另外 %d 個時間窗有 %d 個低於 60%%", qsum.OtherWindows, below)
						}
						ui.Text(c, note).FontSize(10.5).TextColor(pal.muted).SingleLine()
					}
				})
			})
			// Pace / burning row
			if qsum.Burning != nil {
				ui.Row(c).Gap(10).AlignItems(ui.Start).Children(func() {
					ui.Text(c, "燒最快").Width(44).FontSize(11).TextColor(pal.muted).PaddingTop(1)
					ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(1).Children(func() {
						ui.Text(c, usage.ClientInfo(qsum.Burning.ClientID).DisplayName+" · "+qsum.Burning.Label).FontSize(11.5).FontWeight(500).SingleLine()
						msg := fmt.Sprintf("超前步調 %.0f%%", qsum.Burning.AheadPercent)
						if qsum.Burning.EtaText != "" {
							msg += " · " + qsum.Burning.EtaText
						}
						ui.Text(c, msg).FontSize(11).TextColor(pal.warn).SingleLine()
					})
				})
			} else if qsum.PaceChecked > 0 {
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "步調").Width(44).FontSize(11).TextColor(pal.muted)
					ui.Text(c, "已測量的時間窗都在預期步調之內").FontSize(11).TextColor(pal.muted).SingleLine()
				})
			}
			// Today row
			ui.Row(c).Gap(10).AlignItems(ui.Baseline).Children(func() {
				ui.Text(c, "今天").Width(44).FontSize(11).TextColor(pal.muted)
				ui.Text(c, usage.FormatTokens(stats.TodayTokens)+" tokens").FontFeatures("tnum").FontSize(12).FontWeight(600)
				ui.Text(c, "·").TextColor(pal.faint)
				ui.Text(c, usage.FormatUSD(stats.TodayCost)).FontFeatures("tnum").FontSize(12).FontWeight(600).TextColor(pal.ok)
				ui.Text(c, "API 等值").FontSize(10).TextColor(pal.faint)
			})
		} else {
			// Compact 3-stat banner when no OAuth quota is currently active
			ui.Row(c).Gap(8).Children(func() {
				kpi := func(k, v, sub string, col ui.Color) {
					ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
						ui.Text(c, k).FontSize(10.5).TextColor(pal.muted)
						t := ui.Text(c, v).FontFeatures("tnum").FontSize(14).FontWeight(600).SingleLine()
						if col.A > 0 {
							t.TextColor(col)
						}
						if sub != "" {
							ui.Text(c, sub).FontSize(10.5).TextColor(pal.faint).SingleLine()
						}
					})
				}
				kpi("今日用量", usage.FormatTokens(stats.TodayTokens), usage.FormatUSD(stats.TodayCost)+" API 等值", ui.Color{})
				kpi("累計花費", usage.FormatUSD(stats.TotalCost), fmt.Sprintf("%d 天有用量", stats.ActiveDays), pal.ok)
				kpi("目前連續", fmt.Sprintf("%d 天", stats.Streaks.Current), fmt.Sprintf("最長 %d 天", stats.Streaks.Longest), pal.accent)
			})
		}
	})
}

func (p *Popup) overviewChartCard(c *ui.Context, snap *usage.Snapshot, stats usage.Stats, sel []string, now time.Time) {
	pal := p.pal
	metric := usage.ChartMetric(p.uui.metric)
	stackBy := usage.StackBy(p.uui.stackBy)

	ui.Column(c.Key("uchart")).Gap(8).Padding(12, 14).Radius(cardRadius).Background(pal.card).Border(1, pal.cardBorder).Children(func() {
		// Title row + Bars/Heatmap toggle
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Column(c).Grow(1).Gap(1).Children(func() {
				ui.Text(c, "Token 用量").FontSize(13).FontWeight(600)
				sub := "依模型堆疊 · 最近 30 天"
				if p.uui.chartMode == 1 {
					sub = "活動熱點圖 · 最近 20 週"
				} else if stackBy == usage.StackByAgent {
					sub = "依 Agent 堆疊 · 最近 30 天"
				}
				ui.Text(c, sub).FontSize(10.5).TextColor(pal.muted)
			})
			p.pillSegment(c, "cmode", []string{"長條圖", "熱點圖"}, &p.uui.chartMode)
		})

		// Sub-toggles: Model/Agent + Tokens/Price
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Spacer(c)
			if p.uui.chartMode == 0 {
				p.pillSegment(c, "stack", []string{"模型", "Agent"}, &p.uui.stackBy)
			}
			p.pillSegment(c, "metric", []string{"Token", "費用"}, &p.uui.metric)
		})

		// 3-column Totals row
		ui.Row(c).Gap(8).Children(func() {
			col := func(val, label, sub string) {
				ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(1).Children(func() {
					ui.Text(c, val).FontFeatures("tnum").FontSize(15).FontWeight(700).SingleLine()
					ui.Text(c, label).FontSize(10.5).TextColor(pal.muted).SingleLine()
					if sub != "" {
						ui.Text(c, sub).FontSize(10).TextColor(pal.faint).SingleLine()
					}
				})
			}
			col(usage.FormatUSD(stats.TotalCost), "總計 (API 等值)", formatDateSpan(stats.DateRange))
			col(usage.FormatTokens(stats.TotalTokens), "Token", fmt.Sprintf("%d 天有用量", stats.ActiveDays))
			bestVal := "—"
			bestSub := ""
			if stats.BestDayDate != "" {
				bestVal = usage.FormatUSD(stats.BestDayCost)
				bestSub = formatShortDate(stats.BestDayDate)
			}
			col(bestVal, "最高單日", bestSub)
		})

		if p.uui.chartMode == 0 {
			bars, legend := usage.BuildDayBars(snap.Graph, sel, stackBy, metric, snap.Colors, 30, now)
			// Legend (top 8 + overflow pill)
			if len(legend) > 0 {
				ui.Row(c).Wrap().Gap(6).AlignItems(ui.Center).Children(func() {
					limit := min(len(legend), 8)
					for i := range limit {
						seg := legend[i]
						ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
							ui.Box(c).Size(6.5, 6.5).Radius(3.5).Background(ui.Hex(seg.Color))
							ui.Text(c, seg.Label).FontSize(10.5).TextColor(pal.muted).SingleLine()
						})
					}
					if len(legend) > limit {
						ui.Text(c, fmt.Sprintf("+%d", len(legend)-limit)).FontFeatures("tnum").FontSize(10).TextColor(pal.faint)
					}
				})
			}

			hovBar, hovSeg := -1, -1
			p.stackedBarChart(c, "daybars", bars, metric, 108, &hovBar, &hovSeg)

			// Axis / hover readout line
			ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
				if hovBar >= 0 && hovBar < len(bars) {
					b := bars[hovBar]
					if hovSeg >= 0 && hovSeg < len(b.Segments) {
						seg := b.Segments[hovSeg]
						ui.Box(c).Size(6.5, 6.5).Radius(3.5).Background(ui.Hex(seg.Color))
						info := formatShortDate(b.Date) + " · " + seg.Label + " · " + usage.FormatTokens(seg.Tokens) + " · " + usage.FormatUSD(seg.Cost)
						ui.Text(c, info).FontFeatures("tnum").FontSize(10.5).TextColor(pal.accent).SingleLine().Grow(1).MinWidth(0)
					} else {
						info := formatShortDate(b.Date) + " · "
						if b.TotalTokens > 0 || b.TotalCost > 0 {
							info += "合計 " + usage.FormatTokens(b.TotalTokens) + " · " + usage.FormatUSD(b.TotalCost)
						} else {
							info += "無用量"
						}
						ui.Text(c, info).FontFeatures("tnum").FontSize(10.5).TextColor(pal.accent).SingleLine()
					}
				} else if len(bars) > 0 {
					ui.Text(c, formatShortDate(bars[0].Date)).FontSize(10.5).TextColor(pal.faint)
					ui.Spacer(c)
					ui.Text(c, formatShortDate(bars[len(bars)-1].Date)).FontSize(10.5).TextColor(pal.faint)
				}
			})
		} else {
			grid := usage.BuildHeatmap(snap.Graph, sel, metric, 20, now)
			var hovCell *usage.HeatmapCell
			p.contributionHeatmap(c, "contrib_hm", grid, &hovCell)
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				if hovCell != nil {
					txt := formatShortDate(hovCell.Date) + " · "
					if hovCell.Tokens > 0 || hovCell.Cost > 0 {
						txt += usage.FormatTokens(hovCell.Tokens) + " · " + usage.FormatUSD(hovCell.Cost)
					} else {
						txt += "無用量"
					}
					ui.Text(c, txt).FontFeatures("tnum").FontSize(10.5).TextColor(pal.accent).SingleLine()
				} else {
					ui.Text(c, fmt.Sprintf("連續 %d 天 · 最長 %d 天", stats.Streaks.Current, stats.Streaks.Longest)).FontSize(10.5).TextColor(pal.muted)
					ui.Spacer(c)
					ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "少").FontSize(9.5).TextColor(pal.faint)
						for _, a := range []float32{0.12, 0.30, 0.55, 0.78, 1.0} {
							col := pal.accent.Alpha(a)
							if a < 0.2 {
								col = pal.track
							}
							ui.Box(c).Size(8, 8).Radius(2).Background(col)
						}
						ui.Text(c, "多").FontSize(9.5).TextColor(pal.faint)
					})
				}
			})
		}
	})
}

func (p *Popup) overviewLimitsCard(c *ui.Context, snap *usage.Snapshot, sel []string, now time.Time) {
	pal := p.pal
	mode := p.paceMode()
	asUsed := p.quotaShowUsed()

	ui.Column(c.Key("ulimits")).Gap(10).Padding(12, 14).Radius(cardRadius).Background(pal.card).Border(1, pal.cardBorder).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Agent 額度").FontSize(13).FontWeight(600)
			ui.Spacer(c)
			sub := "OAuth 額度"
			if snap.QuotaLoading && snap.Quota == nil {
				sub = "查詢中…"
			}
			ui.Text(c, sub).FontSize(10.5).TextColor(pal.muted)
		})

		if snap.Quota == nil {
			if snap.QuotaLoading {
				ui.Text(c, "正在取得訂閱額度…").FontSize(11.5).TextColor(pal.muted)
			} else {
				ui.Text(c, "目前沒有可顯示的 OAuth 額度").FontSize(11.5).TextColor(pal.faint)
			}
			return
		}

		if len(snap.Quota.OpencodeSubscriptions) > 0 && (len(sel) == 0 || slices.Contains(sel, "opencode")) {
			ui.Text(c, "opencode 另外接上："+strings.Join(snap.Quota.OpencodeSubscriptions, " · ")).FontSize(11).TextColor(pal.muted)
		}

		shown := 0
		for ai, agent := range snap.Quota.Agents {
			if agent.IsSetupPlaceholder() {
				continue
			}
			if len(sel) > 0 && !slices.Contains(sel, usage.CanonicalClient(agent.ClientID)) && !slices.Contains(sel, usage.FoldToTab(agent.ClientID)) {
				continue
			}
			if len(agent.Windows) == 0 && agent.Error == "" {
				continue
			}
			if shown > 0 {
				ui.Box(c).Height(1).Background(pal.cardBorder)
			}
			shown++
			p.agentQuotaBlock(c, ai, agent, snap.QuotaHistory, mode, asUsed, now)
		}

		if shown == 0 {
			ui.Text(c, "未偵測到已登入的額度來源（Claude / Codex / Antigravity / Grok / Cursor）").FontSize(11.5).TextColor(pal.faint)
		}
	})
}

func (p *Popup) agentQuotaBlock(c *ui.Context, idx int, agent usage.AgentUsageSnapshot, history []usage.QuotaHistorySeries, mode usage.PaceMode, asUsed bool, now time.Time) {
	pal := p.pal
	info := usage.ClientInfo(agent.ClientID)
	key := fmt.Sprintf("aq_%d_%s", idx, agent.ClientID)

	ui.Column(c.Key(key)).Gap(6).Children(func() {
		// Agent header row
		ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
			p.agentBadge(c, agent.ClientID, 18)
			title := info.DisplayName
			if agent.AccountKey != "" {
				if agent.AccountKey == "claude-desktop" {
					title += " (Desktop)"
				} else if !opaqueAccountKey(agent.AccountKey) {
					title += " (" + filepath.Base(agent.AccountKey) + ")"
				}
			}
			ui.Text(c, title).FontSize(12.5).FontWeight(600).SingleLine().Grow(1).MinWidth(0)
			badge := strings.ToUpper(agent.Source)
			if agent.Source == "cursor-needs-key" {
				badge = "CURSOR"
			}
			if agent.Identity != nil && agent.Identity.Plan != "" {
				badge = agent.Identity.Plan
			}
			ui.Text(c, badge).FontFeatures("tnum").FontSize(10).TextColor(pal.muted).Background(pal.chip).Radius(6).Padding(1, 6).SingleLine()
		})

		if agent.Identity != nil && agent.Identity.Email != "" {
			ui.Text(c, agent.Identity.Email).FontSize(10.5).TextColor(pal.muted).SingleLine()
		}

		if agent.Error != "" && len(agent.Windows) == 0 {
			msg := localizeQuotaError(agent.Error)
			ui.Text(c, msg).FontSize(11).TextColor(pal.muted)
			return
		}

		for wi, w := range agent.UniqueWindows() {
			wkey := fmt.Sprintf("%s_w%d", key, wi)
			pace := usage.ComputePace(w, mode, now)
			samples := usage.FindHistorySamples(history, agent, w)
			trend := usage.ComputeTrend(w, samples, now)

			rem := max(0, min(w.RemainingPercent, 100))
			used := max(0, min(w.UsedPercent, 100))
			fill := rem
			amountText := fmt.Sprintf("剩餘 %.0f%%", rem)
			if asUsed {
				fill = used
				amountText = fmt.Sprintf("已用 %.0f%%", used)
			}
			var marker *float64
			deficit := false
			if pace != nil {
				m := 100 - pace.ExpectedUsedPercent
				if asUsed {
					m = pace.ExpectedUsedPercent
				}
				marker = &m
				deficit = pace.IsDeficit()
			}
			resetTxt := usage.FormatResetCountdown(w.ResetsAt, w.ResetText, now)

			ui.Column(c.Key(wkey)).Gap(3).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Baseline).Children(func() {
					ui.Text(c, usage.LocalizeWindowLabel(w.Label)).FontSize(12).FontWeight(500).SingleLine()
					if trend != nil && trend.Label != "" {
						tc := pal.muted
						if trend.RunsOutEarly {
							tc = pal.hot
						} else if trend.DeltaRemain < 0 {
							tc = pal.warn
						} else if trend.DeltaRemain > 0 {
							tc = pal.ok
						}
						ui.Text(c, trend.Label).FontSize(10.5).FontWeight(500).TextColor(tc).SingleLine()
					}
					ui.Spacer(c)
					if resetTxt != "" {
						ui.Text(c, resetTxt).FontSize(10.5).TextColor(pal.muted).SingleLine()
					}
				})

				p.quotaProgressBar(c, wkey+"_bar", fill, rem, marker, deficit)

				ui.Row(c).Gap(6).AlignItems(ui.Baseline).Children(func() {
					ui.Text(c, amountText).FontFeatures("tnum").FontSize(11).TextColor(pal.quotaLeft(rem)).SingleLine()
					ui.Spacer(c)
					if pace != nil {
						var parts []string
						if pace.StatusHint != "" {
							parts = append(parts, pace.StatusHint)
						}
						parts = append(parts, pace.Label())
						pc := pal.muted
						if deficit {
							pc = pal.warn
						}
						ui.Text(c, strings.Join(parts, " · ")).FontSize(10.5).TextColor(pc).SingleLine()
					}
				})

				if pace != nil {
					if proj := pace.ProjectionText(); proj != "" {
						ui.Row(c).Justify(ui.End).Children(func() {
							pc := pal.faint
							if deficit && !pace.WillLastToReset {
								pc = pal.warn
							}
							ui.Text(c, proj).FontSize(10).TextColor(pc).SingleLine()
						})
					}
				}
			})
		}
		if agent.Error != "" {
			ui.Text(c, "上次更新失敗，顯示快取讀數："+localizeQuotaError(agent.Error)).FontSize(10).TextColor(pal.faint)
		}
	})
}

// opaqueAccountKey reports whether key is an engine digest (64 hex), which
// says nothing to the user; the card's email tells such accounts apart.
func opaqueAccountKey(key string) bool {
	if len(key) != 64 {
		return false
	}
	for _, r := range key {
		if !strings.ContainsRune("0123456789abcdef", r) {
			return false
		}
	}
	return true
}

func localizeQuotaError(msg string) string {
	l := strings.ToLower(msg)
	switch {
	case strings.Contains(l, "antigravity isn't running"):
		return "Antigravity 未執行；開啟後自動讀取，或安裝 agy CLI。"
	case strings.Contains(l, "antigravity cli (agy) was not found"):
		return "找不到 agy CLI。安裝並登入 agy，或到「設定 → 額度來源」開啟讀取執行中的 IDE。"
	case strings.Contains(l, "antigravity cli is not signed in"):
		return "agy CLI 尚未登入。登入 agy，或到「設定 → 額度來源」開啟讀取執行中的 IDE。"
	case strings.Contains(l, "cursor sign-in is encrypted"):
		return "Cursor 的登入已加密儲存，目前無法讀取。"
	case strings.Contains(l, "rate limited"):
		return "OAuth 額度查詢暫時受限（429），稍後會自動重試。"
	case strings.Contains(l, "usage request failed"):
		return "額度查詢暫時失敗，稍後會自動重試。"
	default:
		return msg
	}
}

// --- Lens 1: 配額 (Quota) ---

func (p *Popup) usageQuotaLens(c *ui.Context, snap *usage.Snapshot) {
	pal := p.pal
	now := time.Now()
	sel := p.selectedClients()
	qMetric := usage.MetricCost
	if p.uui.quotaMetric == 1 {
		qMetric = usage.MetricTokens
	}
	ql := usage.BuildQuotaLens(snap.Graph, snap.Quota, snap.QuotaHistory, snap.WindowUsage, sel, qMetric, now)

	ui.Scroll(c.Key("u_quota")).Grow(1).Basis(0).MinHeight(0).MarginX(-8).PaddingX(8).ScrollbarInsets(0, 2).Gap(8).Children(func() {
		// Card 1: Daily by subscription (14 days)
		ui.Column(c.Key("q_daily")).Gap(8).Padding(12, 14).Radius(cardRadius).Background(pal.card).Border(1, pal.cardBorder).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).Gap(1).Children(func() {
					ui.Text(c, "每日・依訂閱").FontSize(13).FontWeight(600)
					sub := "最近 14 天 · API 等值"
					if len(ql.DailyBySub) > 0 {
						sub = "自 " + formatShortDate(ql.DailyBySub[0].Date) + " · API 等值"
					}
					ui.Text(c, sub).FontSize(10.5).TextColor(pal.muted)
				})
				p.pillSegment(c, "qmet", []string{"費用", "Token"}, &p.uui.quotaMetric)
			})

			hovBar, hovSeg := -1, -1
			p.stackedBarChart(c, "qsubbars", ql.DailyBySub, qMetric, 96, &hovBar, &hovSeg)

			ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
				if hovBar >= 0 && hovBar < len(ql.DailyBySub) {
					b := ql.DailyBySub[hovBar]
					if hovSeg >= 0 && hovSeg < len(b.Segments) {
						seg := b.Segments[hovSeg]
						ui.Box(c).Size(6.5, 6.5).Radius(3.5).Background(ui.Hex(seg.Color))
						txt := formatShortDate(b.Date) + " · " + seg.Label + " · " + usage.FormatTokens(seg.Tokens) + " · " + usage.FormatUSD(seg.Cost)
						ui.Text(c, txt).FontFeatures("tnum").FontSize(10.5).TextColor(pal.accent).SingleLine().Grow(1).MinWidth(0)
					} else {
						txt := formatShortDate(b.Date) + " · "
						if b.TotalTokens > 0 || b.TotalCost > 0 {
							txt += usage.FormatTokens(b.TotalTokens) + " · " + usage.FormatUSD(b.TotalCost) + " (API 等值)"
						} else {
							txt += "無用量"
						}
						ui.Text(c, txt).FontFeatures("tnum").FontSize(10.5).TextColor(pal.accent).SingleLine()
					}
				} else if len(ql.DailyBySub) > 0 {
					ui.Text(c, formatShortDate(ql.DailyBySub[0].Date)).FontSize(10.5).TextColor(pal.faint)
					ui.Spacer(c)
					ui.Text(c, formatShortDate(ql.DailyBySub[len(ql.DailyBySub)-1].Date)).FontSize(10.5).TextColor(pal.faint)
				}
			})

			if len(ql.DailyLegend) > 0 {
				ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
					for _, seg := range ql.DailyLegend {
						ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
							ui.Box(c).Size(7, 7).Radius(3.5).Background(ui.Hex(seg.Color))
							ui.Text(c, seg.Label).FontSize(10.5).TextColor(pal.muted).SingleLine()
						})
					}
				})
			}
		})

		// Card 2: Past windows strips
		ui.Column(c.Key("q_past")).Gap(10).Padding(12, 14).Radius(cardRadius).Background(pal.card).Border(1, pal.cardBorder).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "過去的時間窗").FontSize(13).FontWeight(600)
				ui.Spacer(c)
				ui.Text(c, "API 等值").FontSize(10.5).TextColor(pal.faint)
			})
			if len(ql.Strips) == 0 {
				ui.Text(c, "尚未記錄到完整的歷史時間窗。wingo 執行期間會隨額度輪詢自動累積。").FontSize(11.5).TextColor(pal.muted)
			} else {
				for si, st := range ql.Strips {
					if si > 0 {
						ui.Box(c).Height(1).Background(pal.cardBorder)
					}
					ui.Column(c.Key("strip_" + strconv.Itoa(si))).Gap(4).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							p.agentBadge(c, st.ProviderID, 15)
							ui.Text(c, st.DisplayTitle).FontSize(12).FontWeight(600).SingleLine().Grow(1).MinWidth(0)
							ui.Text(c, fmt.Sprintf("%d 個窗", st.TotalCycles)).FontFeatures("tnum").FontSize(10.5).TextColor(pal.muted)
						})
						hov := -1
						p.pastWindowStripChart(c, "sc_"+strconv.Itoa(si), st.Cycles, &hov)
						if hov >= 0 && hov < len(st.Cycles) {
							cy := st.Cycles[hov]
							end := time.UnixMilli(cy.ResetAtMs).Local().Format("01/02 15:04")
							txt := fmt.Sprintf("重置 %s · 峰值 %.0f%%", end, cy.PeakUsedPercent)
							if cy.SpanTokens > 0 || cy.SpanCost > 0 {
								txt += fmt.Sprintf(" · %s · %s (API 等值)", usage.FormatTokens(cy.SpanTokens), usage.FormatUSD(cy.SpanCost))
							}
							ui.Text(c, txt).FontFeatures("tnum").FontSize(10.5).TextColor(pal.accent).SingleLine()
						} else {
							status := "從未用完"
							if st.EverRanOut {
								status = "至少用完過一次"
							}
							ui.Text(c, fmt.Sprintf("最高讀數 %.0f%% · %s", st.PeakPercent, status)).FontSize(10.5).TextColor(pal.muted)
						}
						if st.EquivText != "" {
							ui.Text(c, st.EquivText).FontSize(10.5).TextColor(pal.muted)
						}
					})
				}
			}
		})

		// Card 3: When the allowance goes (7x24 heatmap)
		if len(ql.Heatmaps) > 0 {
			if p.uui.heatmapIdx >= len(ql.Heatmaps) {
				p.uui.heatmapIdx = 0
			}
			hm := ql.Heatmaps[p.uui.heatmapIdx]
			ui.Column(c.Key("q_hm")).Gap(8).Padding(12, 14).Radius(cardRadius).Background(pal.card).Border(1, pal.cardBorder).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Column(c).Grow(1).Gap(1).Children(func() {
						ui.Text(c, "額度花在什麼時候").FontSize(13).FontWeight(600)
						ui.Text(c, fmt.Sprintf("觀察到 %d 天", hm.ObservedDays)).FontSize(10.5).TextColor(pal.muted)
					})
					if len(ql.Heatmaps) > 1 {
						sw := ui.Row(c.Key("hm_sw")).Gap(4).Padding(3, 8).Radius(99).Background(pal.chip).AlignItems(ui.Center).Cursor(ui.CursorPointer)
						if sw.Hovered() {
							sw.Background(pal.rowSel)
						}
						sw.Children(func() {
							ui.Text(c, hm.Title).FontSize(10.5).SingleLine().MaxWidth(155)
							ui.Text(c, "▾").FontSize(10).TextColor(pal.muted)
						})
						if sw.Clicked() {
							p.uui.heatmapIdx = (p.uui.heatmapIdx + 1) % len(ql.Heatmaps)
						}
					} else {
						ui.Text(c, hm.Title).FontSize(10.5).TextColor(pal.muted).SingleLine()
					}
				})
				hd, hh := -1, -1
				p.allowanceHeatmapChart(c, "allow_hm", hm, &hd, &hh)
				if hd >= 0 && hh >= 0 {
					days := [7]string{"週一", "週二", "週三", "週四", "週五", "週六", "週日"}
					v := hm.Cells[hd][hh]
					msg := fmt.Sprintf("%s %02d:00 · 沒有額度消耗", days[hd], hh)
					if v > 0 {
						msg = fmt.Sprintf("%s %02d:00 · 累計消耗 %.1f 個額度百分點", days[hd], hh, v)
					}
					ui.Text(c, msg).FontFeatures("tnum").FontSize(10.5).TextColor(pal.accent).SingleLine()
				}
			})
		}
	})
}

// --- Lens 2: 模型 / 子 Agent (Models) ---

func (p *Popup) usageModelsLens(c *ui.Context, snap *usage.Snapshot) {
	pal := p.pal
	sel := p.selectedClients()
	q := strings.ToLower(strings.TrimSpace(p.filter))

	p.card(c, 1).Children(func() {
		// Header row with Models / Sub-agents toggle
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			title := "模型費用排行"
			if p.uui.modelSubTab == 1 {
				title = "子 Agent 費用排行"
			}
			ui.Text(c, title).FontSize(13).FontWeight(600).Grow(1)
			p.pillSegment(c, "msub", []string{"模型", "子 Agent"}, &p.uui.modelSubTab)
		})

		if p.uui.modelSubTab == 0 {
			rows, sumTok, sumCost := usage.BuildModelRows(snap.Models, sel, snap.Colors)
			var filtered []usage.ModelRow
			for _, r := range rows {
				if q == "" || strings.Contains(strings.ToLower(r.Model), q) {
					filtered = append(filtered, r)
				}
			}
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, fmt.Sprintf("%d 個模型 · %s · %s (API 等值)", len(filtered), usage.FormatTokens(sumTok), usage.FormatUSD(sumCost))).
					FontFeatures("tnum").FontSize(10.5).TextColor(pal.muted).SingleLine()
				ui.Spacer(c)
				if snap.Models != nil && snap.Models.PricingUpdatedAt != nil && *snap.Models.PricingUpdatedAt > 0 {
					age := time.Since(time.Unix(int64(*snap.Models.PricingUpdatedAt), 0))
					ui.Text(c, "定價 "+dur(max(0, age))+"前").FontSize(10).TextColor(pal.faint).SingleLine()
				}
			})

			maxCost := 0.0
			if len(filtered) > 0 {
				maxCost = filtered[0].Cost
			}
			ui.Scroll(c.Key("umodels_scroll")).Grow(1).Basis(0).MinHeight(0).Scrollbars(false).Gap(6).Children(func() {
				for i, r := range filtered {
					frac := 0.0
					if maxCost > 0 {
						frac = r.Cost / maxCost
					}
					ui.Column(c.Key("mr_"+strconv.Itoa(i))).Gap(3).Padding(5, 6).Radius(10).Background(pal.chip.Alpha(0.42)).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Box(c).Size(7, 7).Radius(3.5).Background(ui.Hex(r.Color))
							ui.Text(c, r.Model).FontSize(12).FontWeight(600).SingleLine().Grow(1).Basis(0).MinWidth(0)
							ui.Text(c, fmt.Sprintf("%.1f%%", r.Share)).FontFeatures("tnum").FontSize(10.5).TextColor(pal.muted)
							ui.Text(c, usage.FormatTokens(r.Total)).FontFeatures("tnum").FontSize(11).TextColor(pal.text)
							ui.Text(c, usage.FormatUSD(r.Cost)).FontFeatures("tnum").FontSize(11.5).FontWeight(600).TextColor(pal.ok)
						})
						ui.Box(c).Height(3).Radius(1.5).Background(pal.track).Children(func() {
							if frac > 0 {
								ui.Box(c).Height(3).WidthPercent(float32(max(1.2, min(100, frac*100)))).Radius(1.5).Background(ui.Hex(r.Color))
							}
						})
						detail := fmt.Sprintf("In %s · Out %s · CR %s · CW %s",
							usage.FormatTokens(r.Input), usage.FormatTokens(r.Output),
							usage.FormatTokens(r.CacheRead), usage.FormatTokens(r.CacheWrite))
						if r.Reasoning > 0 {
							detail += " · Rea " + usage.FormatTokens(r.Reasoning)
						}
						ui.Text(c, detail).FontFeatures("tnum").FontSize(10).TextColor(pal.muted).SingleLine()
					})
				}
				if len(filtered) == 0 {
					ui.Text(c, "尚無符合的模型紀錄").FontSize(11.5).TextColor(pal.faint).Padding(8, 2)
				}
			})
		} else {
			rep := snap.Agents
			var entries []usage.AgentEntry
			totalCost := 0.0
			if rep != nil {
				totalCost = rep.TotalCost
				for _, e := range rep.Entries {
					if q == "" || strings.Contains(strings.ToLower(e.Agent), q) {
						entries = append(entries, e)
					}
				}
			}
			ui.Text(c, fmt.Sprintf("%d 個 Agent · %s (API 等值)", len(entries), usage.FormatUSD(totalCost))).
				FontFeatures("tnum").FontSize(10.5).TextColor(pal.muted).SingleLine()

			ui.Scroll(c.Key("uagents_scroll")).Grow(1).Basis(0).MinHeight(0).Scrollbars(false).Gap(6).Children(func() {
				for i, e := range entries {
					share := 0.0
					if totalCost > 0 {
						share = 100 * e.Cost / totalCost
					}
					ui.Column(c.Key("ar_"+strconv.Itoa(i))).Gap(3).Padding(5, 6).Radius(10).Background(pal.chip.Alpha(0.42)).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Baseline).Children(func() {
							ui.Text(c, e.Agent).FontSize(12).FontWeight(600).SingleLine().Grow(1).Basis(0).MinWidth(0)
							ui.Text(c, fmt.Sprintf("%.1f%%", share)).FontFeatures("tnum").FontSize(11).TextColor(pal.muted)
						})
						ui.Box(c).Height(4).Radius(2).Background(pal.track).Children(func() {
							ui.Box(c).Height(4).WidthPercent(float32(max(1.5, min(100, share)))).Radius(2).Background(pal.accent)
						})
						var clientLabels []string
						for _, cl := range e.Clients {
							clientLabels = append(clientLabels, usage.ClientInfo(cl).ShortName)
						}
						ui.Row(c).Gap(6).AlignItems(ui.Baseline).Children(func() {
							ui.Text(c, strings.Join(clientLabels, " · ")).FontSize(10).TextColor(pal.muted).SingleLine().Grow(1).Basis(0).MinWidth(0)
							ui.Text(c, fmt.Sprintf("%s 則 · %s · %s", formatIntComma(int64(e.Messages)), usage.FormatTokens(e.Total), usage.FormatUSD(e.Cost))).
								FontFeatures("tnum").FontSize(10.5).TextColor(pal.text).SingleLine()
						})
					})
				}
				if len(entries) == 0 {
					ui.Text(c, "尚無子 Agent 用量紀錄").FontSize(11.5).TextColor(pal.faint).Padding(8, 2)
				}
			})
		}
	})
}

// --- Lens 3: 每日 / 每月 (Daily & Monthly) ---

func (p *Popup) usageDailyLens(c *ui.Context, snap *usage.Snapshot) {
	pal := p.pal
	now := time.Now()
	sel := p.selectedClients()
	stats := usage.ComputeStats(snap.Graph, sel, snap.Colors, now)

	// Compact streak + average highlights strip
	ui.Row(c.Key("dstats")).Gap(6).Children(func() {
		tile := func(k, v string) {
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(1).Padding(7, 8).Radius(cardRadius).Background(pal.card).Border(1, pal.cardBorder).Children(func() {
				ui.Text(c, k).FontSize(10).TextColor(pal.muted).SingleLine()
				ui.Text(c, v).FontFeatures("tnum").FontSize(12.5).FontWeight(600).SingleLine()
			})
		}
		tile("目前連續", fmt.Sprintf("%d 天", stats.Streaks.Current))
		tile("最長連續", fmt.Sprintf("%d 天", stats.Streaks.Longest))
		tile("每日平均", usage.FormatUSD(stats.AveragePerDay))
		tile("活躍天數", fmt.Sprintf("%d 天", stats.ActiveDays))
	})

	p.card(c, 1).Children(func() {
		var rows []usage.PeriodRow
		if p.uui.dailyMode == 0 {
			rows = usage.BuildDailyRows(snap.Graph, sel, snap.Colors)
		} else {
			rows = usage.BuildMonthlyRows(snap.Graph, sel, snap.Colors)
		}
		// Auto-expand the newest day once so users immediately see the model breakdown.
		if !p.uui.defaultExpDone && len(rows) > 0 && p.uui.dailyMode == 0 {
			p.uui.expandedPeriod[rows[0].Key] = true
			p.uui.defaultExpDone = true
		}

		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			title := "每日用量"
			unit := fmt.Sprintf("%d 天有用量", len(rows))
			if p.uui.dailyMode == 1 {
				title = "每月用量"
				unit = fmt.Sprintf("%d 個月有用量", len(rows))
			}
			ui.Column(c).Grow(1).Gap(1).Children(func() {
				ui.Text(c, title).FontSize(13).FontWeight(600)
				ui.Text(c, unit+" · 點擊展開各模型").FontSize(10.5).TextColor(pal.muted)
			})
			p.pillSegment(c, "dmode", []string{"每日", "每月"}, &p.uui.dailyMode)
		})

		ui.Scroll(c.Key("udaily_scroll")).Grow(1).Basis(0).MinHeight(0).Scrollbars(false).Gap(4).Children(func() {
			q := strings.ToLower(strings.TrimSpace(p.filter))
			shown := 0
			for _, row := range rows {
				if q != "" && !strings.Contains(strings.ToLower(row.Key), q) && !periodMatchesModel(row, q) {
					continue
				}
				shown++
				exp := p.uui.expandedPeriod[row.Key]
				dateLabel := formatShortDate(row.Key)
				if p.uui.dailyMode == 1 {
					dateLabel = formatMonthKey(row.Key)
				}
				ui.Column(c.Key("pr_" + row.Key)).Gap(3).Children(func() {
					hdr := ui.Row(c.Key("prh_"+row.Key)).Gap(6).Padding(5, 6).Radius(9).AlignItems(ui.Center).Cursor(ui.CursorPointer)
					if exp {
						hdr.Background(pal.rowSel)
					} else if hdr.Hovered() {
						hdr.Background(pal.row)
					}
					hdr.Children(func() {
						chev := "▸"
						if exp {
							chev = "▾"
						}
						ui.Text(c, chev).FontSize(11).TextColor(pal.muted).Width(10)
						ui.Text(c, dateLabel).FontSize(12).FontWeight(600).SingleLine()
						meta := formatIntComma(row.Messages) + " 則"
						if row.Turns > 0 {
							meta += " · " + formatIntComma(row.Turns) + " 互動"
						}
						ui.Text(c, meta).FontSize(10.5).TextColor(pal.muted).SingleLine().Grow(1).Basis(0).MinWidth(0)
						ui.Text(c, usage.FormatTokens(row.Tokens)).FontFeatures("tnum").FontSize(11).TextColor(pal.muted).Width(50).TextAlign(ui.End).SingleLine()
						ui.Text(c, usage.FormatUSD(row.Cost)).FontFeatures("tnum").FontSize(11.5).FontWeight(600).TextColor(pal.text).Width(62).TextAlign(ui.End).SingleLine()
					})
					if hdr.Clicked() {
						p.uui.expandedPeriod[row.Key] = !exp
					}

					if exp {
						ui.Column(c).Gap(3).Padding(2, 6, 4, 20).Children(func() {
							for mi, ml := range row.Models {
								ui.Row(c.Key(row.Key + "_m" + strconv.Itoa(mi))).Gap(6).AlignItems(ui.Center).Children(func() {
									ui.Box(c).Size(6.5, 6.5).Radius(3.5).Background(ui.Hex(ml.Color))
									ui.Text(c, ml.Model).FontSize(11).TextColor(pal.text).SingleLine().Grow(1).Basis(0).MinWidth(0)
									ui.Text(c, usage.FormatTokens(ml.Tokens)).FontFeatures("tnum").FontSize(10.5).TextColor(pal.muted).Width(50).TextAlign(ui.End).SingleLine()
									ui.Text(c, usage.FormatUSD(ml.Cost)).FontFeatures("tnum").FontSize(11).TextColor(pal.text).Width(62).TextAlign(ui.End).SingleLine()
								})
							}
						})
					}
				})
			}
			if shown == 0 {
				ui.Text(c, "尚無符合的用量紀錄").FontSize(11.5).TextColor(pal.faint).Padding(8, 2)
			}
		})
	})
}

func periodMatchesModel(row usage.PeriodRow, q string) bool {
	for _, m := range row.Models {
		if strings.Contains(strings.ToLower(m.Model), q) {
			return true
		}
	}
	return false
}

// --- Lens 4: 每小時 (Hourly) ---

func (p *Popup) usageHourlyLens(c *ui.Context, snap *usage.Snapshot) {
	pal := p.pal
	dist := usage.BuildHourlyDistribution(snap.Hourly)

	p.card(c, 1).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			title := "每小時節奏"
			sub := fmt.Sprintf("尖峰 %02d:00 · %s (API 等值)", dist.PeakHour, usage.FormatUSD(dist.TotalCost))
			if p.uui.hourlyMode == 1 {
				title = "每小時時間軸"
				n := 0
				if snap.Hourly != nil {
					n = len(snap.Hourly.Entries)
				}
				sub = fmt.Sprintf("%d 個活躍時段 · %s (API 等值)", n, usage.FormatUSD(dist.TotalCost))
			}
			ui.Column(c).Grow(1).Gap(1).Children(func() {
				ui.Text(c, title).FontSize(13).FontWeight(600)
				ui.Text(c, sub).FontSize(10.5).TextColor(pal.muted).SingleLine()
			})
			p.pillSegment(c, "hmode", []string{"分布", "時間軸"}, &p.uui.hourlyMode)
		})

		if p.uui.hourlyMode == 0 {
			ui.Scroll(c.Key("uhour_dist")).Grow(1).Basis(0).MinHeight(0).Scrollbars(false).Gap(2).Children(func() {
				for h := range 24 {
					slot := dist.Slots[h]
					frac := 0.0
					if dist.MaxTokens > 0 {
						frac = float64(slot.Tokens) / float64(dist.MaxTokens)
					}
					isPeak := h == dist.PeakHour && dist.MaxTokens > 0
					empty := slot.Tokens == 0 && slot.Cost == 0
					ui.Row(c.Key("hd_" + strconv.Itoa(h))).Height(17).Gap(7).AlignItems(ui.Center).Children(func() {
						lbl := ui.Text(c, fmt.Sprintf("%02d:00", h)).FontFeatures("tnum").FontSize(10.5).Width(34).SingleLine()
						if isPeak {
							lbl.TextColor(pal.accent).FontWeight(600)
						} else if empty {
							lbl.TextColor(pal.faint)
						} else {
							lbl.TextColor(pal.muted)
						}
						ui.Box(c).Grow(1).Basis(0).MinWidth(0).Height(6).Radius(3).Background(pal.track).Children(func() {
							if frac > 0.005 {
								col := pal.accent.Alpha(0.78)
								if isPeak {
									col = pal.accent
								}
								ui.Box(c).Height(6).WidthPercent(float32(max(2, frac*100))).Radius(3).Background(col)
							}
						})
						tokCol, costCol := pal.muted, pal.text
						if empty {
							tokCol, costCol = pal.faint, pal.faint
						} else if isPeak {
							costCol = pal.accent
						}
						ui.Text(c, usage.FormatTokens(slot.Tokens)).FontFeatures("tnum").FontSize(10.5).TextColor(tokCol).Width(44).TextAlign(ui.End).SingleLine()
						ui.Text(c, usage.FormatUSD(slot.Cost)).FontFeatures("tnum").FontSize(10.5).TextColor(costCol).Width(56).TextAlign(ui.End).SingleLine()
					})
				}
			})
		} else {
			items := usage.BuildHourlyTimeline(snap.Hourly, 120)
			var maxTok int64
			for _, it := range items {
				if it.Total > maxTok {
					maxTok = it.Total
				}
			}
			ui.Scroll(c.Key("uhour_tl")).Grow(1).Basis(0).MinHeight(0).Scrollbars(false).Gap(4).Children(func() {
				for i, it := range items {
					frac := 0.0
					if maxTok > 0 {
						frac = float64(it.Total) / float64(maxTok)
					}
					shortSlot := it.Hour
					if len(shortSlot) >= 16 {
						shortSlot = strings.ReplaceAll(shortSlot[5:16], "-", "/")
					}
					ui.Row(c.Key("ht_" + strconv.Itoa(i))).Height(22).Gap(7).AlignItems(ui.Center).Children(func() {
						ui.Text(c, shortSlot).FontFeatures("tnum").FontSize(10.5).TextColor(pal.muted).Width(74).SingleLine()
						ui.Box(c).Grow(1).Basis(0).MinWidth(0).Height(6).Radius(3).Background(pal.track).Children(func() {
							if frac > 0.005 {
								ui.Box(c).Height(6).WidthPercent(float32(max(2, frac*100))).Radius(3).Background(pal.accent)
							}
						})
						ui.Text(c, usage.FormatTokens(it.Total)).FontFeatures("tnum").FontSize(10.5).TextColor(pal.muted).Width(42).TextAlign(ui.End).SingleLine()
						ui.Text(c, usage.FormatUSD(it.Cost)).FontFeatures("tnum").FontSize(10.5).TextColor(pal.text).Width(54).TextAlign(ui.End).SingleLine()
					})
				}
				if len(items) == 0 {
					ui.Text(c, "尚無每小時用量紀錄").FontSize(11.5).TextColor(pal.faint).Padding(8, 2)
				}
			})
		}
	})
}
