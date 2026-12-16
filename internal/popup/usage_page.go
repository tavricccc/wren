package popup

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"wingo/internal/usage"
)

// The usage tab shows the subscriptions' limits; the dashboard window holds
// the rest of the usage.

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

// usageTools take the filter's place in the header on the usage tab: the
// live rate, the dashboard and refresh.
func (p *Popup) usageTools(c *ui.Context) {
	pal := p.pal
	snap := p.Usage
	if snap == nil || !snap.Available {
		return
	}
	rate := snap.TokensPerMin + usage.DevicesPerMin(snap.Devices, time.Now())
	dot := pal.faint
	if rate > 0.5 {
		dot = pal.ok
	}
	ui.Box(c).Size(7, 7).Radius(4).Background(dot)
	ui.Text(c, usage.FormatRate(rate)).FontFeatures("tnum").FontSize(12.5).FontWeight(500).SingleLine().MarginRight(4)

	if !p.expanded {
		dash := ui.Row(c.Key("udash")).Height(40).Gap(7).PaddingX(14).Radius(12).Background(pal.card).Border(1, pal.cardBorder).
			AlignItems(ui.Center).Cursor(ui.CursorPointer)
		if dash.Hovered() {
			dash.Background(pal.rowSel)
		}
		dash.Children(func() {
			ui.Icon(c, svgChart).Size(15, 15).TextColor(pal.muted)
			ui.Text(c, "用量分析").FontSize(12.5).FontWeight(500).SingleLine()
		})
		if dash.Clicked() {
			p.SetExpanded(true, false)
			p.view = viewUsage
		}
	}

	tip := "重新整理 (Ctrl+R)"
	if !snap.ReportsAt.IsZero() {
		tip = fmt.Sprintf("重新整理 · 更新於 %s", snap.ReportsAt.Format("15:04:05"))
	}
	ref := ui.Box(c.Key("uref")).Size(40, 40).Radius(12).Background(pal.card).Border(1, pal.cardBorder).Center().Cursor(ui.CursorPointer).Tooltip(tip)
	if ref.Hovered() {
		ref.Background(pal.rowSel)
	}
	if snap.Refreshing {
		ref.Opacity(0.55)
	}
	ref.Children(func() {
		ic := ui.Icon(c, svgRefresh).Size(15, 15).TextColor(pal.muted)
		if snap.Refreshing {
			ic.TextColor(pal.accent)
		}
	})
	if ref.Clicked() && !snap.Refreshing && p.OnUsageRefresh != nil {
		p.OnUsageRefresh()
	}
}

func (p *Popup) usageCard(c *ui.Context) {
	pal := p.pal
	snap := p.Usage
	notice := func(title, sub string) {
		p.card(c, 1).Center().Gap(6).Children(func() {
			ui.Text(c, title).FontSize(13).TextColor(pal.muted)
			if sub != "" {
				ui.Text(c, sub).FontSize(11).TextColor(pal.faint)
			}
		})
	}
	switch {
	case snap == nil:
		notice("正在載入用量資料…", "")
		return
	case !snap.Available:
		notice("無法載入用量核心 (tb_core_ffi.dll)", snap.Err)
		return
	case snap.Quota == nil && snap.QuotaLoading:
		notice("正在取得訂閱額度…", "")
		return
	case snap.Quota == nil:
		notice("目前沒有可顯示的 OAuth 額度", "")
		return
	}

	now := time.Now()
	mode, asUsed := p.paceMode(), p.quotaShowUsed()
	st, others := usage.ComputeStats(snap.Graph, nil, snap.Colors, now), usage.DevicesToday(snap.Devices, now)
	st.TodayTokens += others.Tokens
	st.TodayCost += others.Cost
	p.quotaStrip(c, usage.BuildQuotaSummary(snap.Quota, nil, mode, now), st)

	// Each signed-in source is a card; the cards fill two columns, each
	// going to the shorter one.
	type item struct {
		idx   int
		agent usage.AgentUsageSnapshot
	}
	var cols [2][]item
	var heights [2]int
	for i, a := range snap.Quota.Agents {
		if a.IsSetupPlaceholder() || (len(a.Windows) == 0 && a.Error == "") {
			continue
		}
		h := 3 + 4*len(a.UniqueWindows())
		if a.Error != "" {
			h++
		}
		col := 0
		if heights[1] < heights[0] {
			col = 1
		}
		cols[col] = append(cols[col], item{i, a})
		heights[col] += h
	}
	if len(cols[0]) == 0 {
		notice("未偵測到已登入的額度來源", "Claude / ChatGPT / Antigravity / Grok / Cursor")
		return
	}
	piCol := -1
	if len(snap.PiSubscriptions) > 0 {
		piCol = 0
		if heights[1] < heights[0] {
			piCol = 1
		}
	}
	ui.Scroll(c.Key("u_limits")).Grow(1).Basis(0).MinHeight(0).Scrollbars(false).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Start).Children(func() {
			for ci, list := range cols {
				ui.Column(c.Key(fmt.Sprintf("qcol%d", ci))).Grow(1).Basis(0).MinWidth(0).Gap(10).Children(func() {
					for _, it := range list {
						ui.Column(c.Key(fmt.Sprintf("qcard%d", it.idx))).Padding(14, 16).Radius(cardRadius).
							Background(pal.card).Border(1, pal.cardBorder).Children(func() {
							p.agentQuotaBlock(c, it.idx, it.agent, snap.QuotaHistory, mode, asUsed, now)
						})
					}
					if ci == piCol {
						p.piCard(c, snap.PiSubscriptions)
					}
				})
			}
		})
		if len(snap.Quota.OpencodeSubscriptions) > 0 {
			ui.Text(c, "opencode 另外接上："+strings.Join(snap.Quota.OpencodeSubscriptions, " · ")).FontSize(11).TextColor(pal.muted).Padding(10, 6, 0)
		}
	})
}

// piCard names the plans pi spends; it has no limits of its own.
func (p *Popup) piCard(c *ui.Context, plans []string) {
	pal := p.pal
	ui.Row(c.Key("qcard_pi")).Gap(7).AlignItems(ui.Center).Padding(14, 16).Radius(cardRadius).
		Background(pal.card).Border(1, pal.cardBorder).Children(func() {
		p.agentBadge(c, "pi", 18)
		ui.Text(c, usage.ClientInfo("pi").DisplayName).FontSize(12.5).FontWeight(600).SingleLine()
		ui.Text(c, "共用 "+strings.Join(plans, " · ")).FontSize(11).TextColor(pal.muted).TextAlign(ui.End).
			SingleLine().Grow(1).Basis(0).MinWidth(0)
	})
}

// quotaStrip sums the limits up in one card: the tightest window, the one
// burning fastest, and today's use.
func (p *Popup) quotaStrip(c *ui.Context, q *usage.QuotaSummary, st usage.Stats) {
	pal := p.pal
	cell := func(key, name string, body func()) {
		ui.Column(c.Key(key)).Grow(1).Basis(0).MinWidth(0).Gap(5).Padding(14, 18, 16).Children(func() {
			ui.Row(c).Height(18).AlignItems(ui.Center).Children(func() { p.label(c, name) })
			body()
		})
	}
	big := func(v, unit string, col ui.Color) {
		ui.Row(c).Gap(3).AlignItems(ui.Baseline).Children(func() {
			ui.Text(c, v).FontSize(24).FontWeight(600).TextColor(col).FontFeatures("tnum").SingleLine()
			if unit != "" {
				ui.Text(c, unit).FontSize(12.5).FontWeight(500).TextColor(pal.muted).SingleLine()
			}
		})
	}
	sub := func(s string, col ui.Color) {
		ui.Text(c, s).FontSize(11.5).TextColor(col).SingleLine()
	}
	ui.Row(c.Key("qstrip")).AlignItems(ui.Stretch).Radius(cardRadius).Background(pal.card).Border(1, pal.cardBorder).Children(func() {
		divider := func() { ui.Box(c).Width(1).MarginY(14).Background(pal.cardBorder) }
		cell("tight", "最吃緊", func() {
			if q == nil {
				big("—", "", pal.faint)
				return
			}
			big(fmt.Sprintf("%.0f", q.RemainingPercent), "% 剩餘", pal.quotaLeft(q.RemainingPercent))
			sub(usage.ClientInfo(q.TightestClient).DisplayName+" · "+usage.LocalizeWindowLabel(q.TightestLabel), pal.text)
			if q.ResetText != "" {
				sub(q.ResetText, pal.muted)
			}
		})
		divider()
		cell("burn", "步調", func() {
			switch {
			case q != nil && q.Burning != nil:
				big(fmt.Sprintf("+%.0f", q.Burning.AheadPercent), "% 超前", pal.warn)
				sub(usage.ClientInfo(q.Burning.ClientID).DisplayName+" · "+usage.LocalizeWindowLabel(q.Burning.Label), pal.text)
				if q.Burning.EtaText != "" {
					sub(q.Burning.EtaText, pal.warn)
				}
			case q != nil && q.PaceChecked > 0:
				big("正常", "", pal.ok)
				sub(fmt.Sprintf("%d 個時間窗都在步調之內", q.PaceChecked), pal.muted)
			default:
				big("—", "", pal.faint)
				sub("歷史讀數還不夠", pal.muted)
			}
		})
		divider()
		cell("today", "今天", func() {
			big(usage.FormatTokens(st.TodayTokens), "tokens", pal.text)
			sub(usage.FormatUSD(st.TodayCost)+" API 等值", pal.ok)
		})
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
