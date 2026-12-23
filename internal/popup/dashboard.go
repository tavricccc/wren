package popup

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"wingo/internal/usage"
)

// Dashboard is the expanded popup's usage page: the period's totals in a
// row of tiles, then a chart of it split by model, provider or agent, with
// the series listed beside it. All fields are used on the main thread.
type Dashboard struct {
	Usage         *usage.Snapshot
	OnRefresh     func()
	OnRangeChange func(int)

	rng, dim, metric, mode int
	client                 string
	device                 string // "" for all, thisPC, or a paired device's key
	hovSeries              string // the legend row under the pointer
	icons                  *agentIconCache
	pal                    *palette

	built    usage.Dash
	builtKey dashCacheKey
}

type dashCacheKey struct {
	snap             *usage.Snapshot
	rng, dim, metric int
	client, device   string
	at               int64 // the time, in 10 s steps
	valid            bool
}

func NewDashboard() *Dashboard { return &Dashboard{icons: newAgentIconCache()} }

// SetView chooses the period, the split, the metric and bars or lines.
func (d *Dashboard) SetView(rng, dim, metric, mode int) {
	d.rng, d.dim, d.metric, d.mode = rng, dim, metric, mode
}

// SetRange chooses the period, a usage.DashRange.
func (d *Dashboard) SetRange(rng int) { d.rng = usage.ValidRange(rng) }

// Reset forgets the pointer's place as the window opens.
func (d *Dashboard) Reset() { d.hovSeries = "" }

// data is the dashboard of the snapshot, rebuilt as the snapshot, the
// choices or the time (in 10 s steps) change.
func (d *Dashboard) data(now time.Time) *usage.Dash {
	k := dashCacheKey{snap: d.Usage, rng: d.rng, dim: d.dim, metric: d.metric, client: d.client, device: d.device, at: now.Unix() / 10, valid: true}
	if k != d.builtKey {
		var msgs, live []usage.WindowMessage
		if d.Usage != nil {
			msgs, live = deviceMessages(d.Usage, d.device), liveMessages(d.Usage, d.device, now)
		}
		d.built = usage.BuildDash(msgs, live, usage.DashQuery{
			Range: usage.DashRange(d.rng), Dim: usage.DashDim(d.dim), Metric: usage.DashMetric(d.metric),
			Client: d.client, Now: now,
		})
		d.builtKey = k
	}
	return &d.built
}

// Body draws the page into the column it is called in.
func (d *Dashboard) Body(c *ui.Context, pal *palette) {
	d.pal = pal
	now := time.Now()
	snap := d.Usage
	ready := snap != nil && !snap.MessagesAt.IsZero()
	if d.device != "" && snap != nil && !slices.Contains(deviceKeys(snap.Devices), d.device) {
		d.device = "" // it was unlinked
	}
	dash := d.data(now)
	if d.client != "" && ready && !slices.Contains(dash.Clients, d.client) {
		d.client = ""
		dash = d.data(now)
	}
	d.header(c, dash, now)
	switch {
	case snap != nil && !snap.Available:
		d.notice(c, "無法載入用量核心 (tb_core_ffi.dll)")
	case !ready:
		d.notice(c, "正在讀取 Agent 紀錄…")
	default:
		d.deviceProblems(c)
		d.tiles(c, dash)
		d.chartCard(c, dash)
	}
	c.After(10 * time.Second) // the period's end and the live tile move on
}

func (d *Dashboard) notice(c *ui.Context, s string) {
	ui.Box(c).Grow(1).Center().Children(func() {
		ui.Text(c, s).FontSize(13).TextColor(d.pal.muted)
	})
}

func (d *Dashboard) header(c *ui.Context, dash *usage.Dash, now time.Time) {
	pal := d.pal
	ui.Row(c).Height(34).Gap(10).AlignItems(ui.Center).Children(func() {
		if len(dash.Clients) > 1 {
			d.clientPills(c, dash.Clients)
		}
		ui.Text(c, periodCaption(dash, now)).FontSize(12.5).TextColor(pal.faint).FontFeatures("tnum").SingleLine().Grow(1).Basis(0).MinWidth(0)
		d.devicePicker(c)
		if d.seg(c, "range", []string{"今天", "7 天", "30 天", "全部"}, &d.rng) && d.OnRangeChange != nil {
			d.OnRangeChange(d.rng)
		}
		tip := "重新整理 (Ctrl+R)"
		if s := d.Usage; s != nil && !s.MessagesAt.IsZero() {
			tip = "重新整理 · 更新於 " + s.MessagesAt.Format("15:04:05")
		}
		refreshing := d.Usage != nil && d.Usage.Refreshing
		if d.iconButton(c, "refresh", svgRefresh, tip, refreshing) && !refreshing && d.OnRefresh != nil {
			d.OnRefresh()
		}
	})
}

// periodCaption names the period: today from midnight, or its days, with
// the years once they differ.
func periodCaption(dash *usage.Dash, now time.Time) string {
	md := func(t time.Time) string {
		s := fmt.Sprintf("%d月%d日", t.Month(), t.Day())
		if dash.From.Year() != now.Year() {
			s = fmt.Sprintf("%d年", t.Year()) + s
		}
		return s
	}
	if dash.Range == usage.RangeToday {
		return md(now) + " 00:00 – " + now.Format("15:04")
	}
	return md(dash.From) + " – " + md(now)
}

func (d *Dashboard) clientPills(c *ui.Context, clients []string) {
	pal := d.pal
	ids := append([]string{""}, clients...)
	sel := max(0, slices.Index(ids, d.client))
	i := segControl(c, "dclients", pal, segStyle{H: 34, Pad: 3, Gap: 2, Radius: 12, PadX: 10}, len(ids), sel,
		func(i int, active, hov bool) {
			label := "全部"
			if ids[i] != "" {
				drawAgentBadge(c, d.icons, ids[i], 15)
				label = usage.TabLabel(ids[i])
			}
			segText(c, pal, label, 12.5, active, hov)
		})
	if i >= 0 {
		d.client = ids[i]
	}
}

// seg is a segmented control; it reports a change of the choice.
func (d *Dashboard) seg(c *ui.Context, id string, labels []string, sel *int) bool {
	pal := d.pal
	i := segControl(c, "dseg_"+id, pal, segStyle{H: 34, Pad: 3, Gap: 2, Radius: 12, PadX: 13}, len(labels), *sel,
		func(i int, active, hov bool) { segText(c, pal, labels[i], 13, active, hov) })
	if i < 0 {
		return false
	}
	*sel = i
	return true
}

// iconSeg is a segmented control of icons.
func (d *Dashboard) iconSeg(c *ui.Context, id string, icons []*ui.SVG, tips []string, sel *int) {
	pal := d.pal
	i := segControl(c, "dseg_"+id, pal, segStyle{H: 34, Pad: 3, Gap: 2, Radius: 12, PadX: 10}, len(icons), *sel,
		func(i int, active, hov bool) {
			col := pal.muted
			if active || hov {
				col = pal.text
			}
			ui.Icon(c, icons[i]).Size(15, 15).TextColor(col)
		})
	if i >= 0 {
		*sel = i
	}
}

func (d *Dashboard) iconButton(c *ui.Context, id string, ic *ui.SVG, tip string, busy bool) bool {
	pal := d.pal
	b := ui.Box(c.Key("db_"+id)).Size(34, 34).Radius(11).Background(pal.chip).Center().Cursor(ui.CursorPointer).Tooltip(tip)
	if b.Hovered() {
		b.Background(pal.rowSel)
	}
	b.Children(func() {
		col := pal.muted
		if busy {
			col = pal.accent
		}
		ui.Icon(c, ic).Size(15, 15).TextColor(col)
	})
	return b.Clicked()
}

// --- the tiles ---

func (d *Dashboard) tiles(c *ui.Context, dash *usage.Dash) {
	pal := d.pal
	t := dash.Total
	ui.Row(c.Key("dtiles")).AlignItems(ui.Stretch).Radius(18).Background(pal.card).Border(1, pal.cardBorder).Children(func() {
		tile := func(key, label string, body func()) {
			ui.Column(c.Key(key)).Grow(1).Basis(0).MinWidth(0).Gap(6).Padding(18, 20).Justify(ui.Start).Children(func() {
				ui.Text(c, label).FontSize(13).TextColor(pal.muted).SingleLine()
				body()
			})
		}
		divider := func() { ui.Box(c).Width(1).MarginY(16).Background(pal.cardBorder) }
		sub := func(s string, col ui.Color) {
			ui.Text(c, s).FontSize(12.5).TextColor(col).FontFeatures("tnum").SingleLine()
		}

		tile("tk", "Token", func() {
			d.bigValue(c, usage.FormatTokens(t.Tokens), "", pal.text)
			sub("輸入 "+usage.FormatTokens(t.Input)+" · 輸出 "+usage.FormatTokens(t.Output+t.Reasoning), pal.muted)
			sub("快取 "+usage.FormatTokens(t.CacheRead+t.CacheWrite), pal.muted)
		})
		divider()
		tile("rq", "請求", func() {
			d.bigValue(c, formatCount(t.Requests), "", pal.text)
			sub(formatCount(dash.Turns)+" 輪對話", pal.muted)
			sub(fmt.Sprintf("%d 個 Agent · %d 個模型", dash.Agents, dash.Models), pal.muted)
		})
		divider()
		tile("cost", "費用", func() {
			v := usage.FormatUSD(t.Cost)
			partial := d.costIncomplete()
			if t.Unpriced > 0 || partial {
				v += "+"
			}
			d.bigValue(c, v, "", pal.ok)
			if t.Requests > 0 {
				sub("每則平均 "+usage.FormatUSD(t.Cost/float64(t.Requests)), pal.muted)
			}
			if t.Unpriced > 0 {
				sub(formatCount(t.Unpriced)+" 則未計價", pal.warn)
			} else if partial {
				sub("其他裝置的價格不完整", pal.warn)
			}
		})
		divider()
		tile("cache", "快取命中率", func() {
			hit, ok := t.CacheHit()
			if !ok {
				d.bigValue(c, "—", "", pal.faint)
				sub("沒有提示 token", pal.muted)
				return
			}
			d.bigValue(c, fmt.Sprintf("%.1f%%", hit*100), "", pal.text)
			sub("讀取 "+usage.FormatTokens(t.CacheRead)+" · 寫入 "+usage.FormatTokens(t.CacheWrite), pal.muted)
			ui.Box(c).Height(6).MarginTop(6).Radius(3).Background(pal.track).Children(func() {
				ui.Box(c).Height(6).WidthPercent(float32(hit * 100)).Radius(3).Background(pal.ok)
			})
		})
		divider()
		ui.Column(c.Key("live")).Grow(1.25).Basis(0).MinWidth(0).Padding(12).Children(func() {
			d.liveTile(c, dash.Live)
		})
	})
}

func (d *Dashboard) bigValue(c *ui.Context, v, unit string, col ui.Color) {
	ui.Row(c).Gap(4).AlignItems(ui.Baseline).Children(func() {
		ui.Text(c, v).FontSize(30).FontWeight(600).TextColor(col).FontFeatures("tnum").SingleLine()
		if unit != "" {
			ui.Text(c, unit).FontSize(14).FontWeight(500).TextColor(d.pal.muted).SingleLine()
		}
	})
}

// liveTile is the last ten minutes: the rate, a sparkline and the agents replying.
func (d *Dashboard) liveTile(c *ui.Context, l usage.DashLive) {
	p := d.pal
	on := l.Active > 0
	ui.Column(c).Grow(1).Gap(6).Padding(10, 14, 12).Radius(14).Background(p.okBg).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			dot := p.faint
			if on {
				dot = p.ok
			}
			ui.Box(c).Size(8, 8).Radius(4).Background(dot)
			ui.Text(c, d.liveTitle()).FontSize(13).TextColor(p.muted).SingleLine()
			ui.Spacer(c)
			ui.Text(c, "近 10 分鐘 "+usage.FormatTokens(l.Last10)).FontSize(12).TextColor(p.muted).FontFeatures("tnum").SingleLine()
		})
		ui.Row(c).Gap(5).AlignItems(ui.Baseline).Children(func() {
			col := p.text
			if on {
				col = p.ok
			}
			ui.Text(c, usage.FormatTokens(int64(l.PerMin))).FontSize(28).FontWeight(600).TextColor(col).FontFeatures("tnum").SingleLine()
			ui.Text(c, "token/分鐘").FontSize(13).TextColor(p.muted).SingleLine()
		})
		spark := slices.Clone(l.Spark)
		ui.Box(c).Height(30).FillWidth().Draw(func(pt *ui.Painter, r ui.Rect) {
			drawSpark(pt, r, spark, p.ok)
		})
		msg := "目前沒有 Agent 在回覆"
		if on {
			msg = fmt.Sprintf("%d 個 Agent 正在回覆", l.Active)
		}
		ui.Text(c, msg).FontSize(12).TextColor(p.muted).SingleLine()
	})
}

func drawSpark(pt *ui.Painter, r ui.Rect, vals []float64, col ui.Color) {
	if len(vals) < 2 || r.W <= 0 {
		return
	}
	hi := slices.Max(vals)
	base := r.Y + r.H - 1
	if hi <= 0 {
		pt.Line(r.X, base, r.X+r.W, base, 1.5, col.Alpha(0.35))
		return
	}
	pts := make([][2]float32, len(vals))
	var area ui.Path
	for i, v := range vals {
		x := r.X + r.W*float32(i)/float32(len(vals)-1)
		y := base - (r.H-3)*float32(v/hi)
		pts[i] = [2]float32{x, y}
		if i == 0 {
			area.MoveTo(x, base)
		}
		area.LineTo(x, y)
	}
	area.LineTo(r.X+r.W, base)
	area.Close()
	pt.FillPathGradient(&area, ui.LinearGradient{From: col.Alpha(0.28), To: col.Alpha(0), Angle: 180})
	pt.StrokePolyline(pts, 1.6, col)
}

// --- the chart ---

var dimLabels = []string{"模型", "模型 · 供應商", "供應商", "Agent"}

func (d *Dashboard) chartCard(c *ui.Context, dash *usage.Dash) {
	pal := d.pal
	ui.Column(c.Key("dchart")).Grow(1).Basis(0).MinHeight(0).Gap(14).Padding(14, 16, 16, 16).Radius(18).
		Background(pal.card).Border(1, pal.cardBorder).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			d.seg(c, "metric", []string{"Token", "費用", "請求"}, &d.metric)
			d.iconSeg(c, "mode", []*ui.SVG{svgBars, svgLine}, []string{"長條圖", "折線圖"}, &d.mode)
			ui.Spacer(c)
			if dash.Estimated {
				ui.Text(c, "分時拆分含估算").FontSize(12).TextColor(pal.faint).SingleLine().
					Tooltip("不在群組裡的裝置只提供每小時總量，同一小時內各項目的占比是推估值；期間總計不受影響")
			}
			ui.Text(c, "拆分維度").FontSize(13).TextColor(pal.muted).SingleLine()
			d.seg(c, "dim", dimLabels, &d.dim)
		})
		ui.Row(c).Grow(1).Basis(0).MinHeight(0).Gap(18).Children(func() {
			if len(dash.Series) == 0 {
				ui.Box(c).Grow(1).Center().Children(func() {
					ui.Text(c, "這段期間沒有用量").FontSize(13).TextColor(pal.muted)
				})
				return
			}
			d.chart(c, dash)
			d.legend(c, dash)
		})
	})
}

const (
	axisW  = 52 // the y axis' labels
	axisH  = 24 // the x axis' labels
	chartT = 8  // room above the highest tick
)

// chart draws the period's buckets as stacked bars or as a line per series,
// with a tooltip of the bucket under the pointer.
func (d *Dashboard) chart(c *ui.Context, dash *usage.Dash) {
	pal := d.pal
	metric := usage.DashMetric(d.metric)
	lines := d.mode == 1
	n := len(dash.Buckets)
	hi := 0.0
	for _, b := range dash.Buckets {
		if lines {
			for _, cell := range b.Cells {
				hi = max(hi, cell.Value(metric))
			}
		} else {
			hi = max(hi, b.Total.Value(metric))
		}
	}
	step, ticks := niceTicks(hi)
	top := step * float64(ticks)

	box := ui.Box(c.Key("dplot")).Grow(1).Basis(0).MinWidth(0).FillHeight()
	px, _, over := box.PointerPosition()
	bounds := box.Bounds()
	plotW := bounds.W - axisW
	hov := -1
	if over && plotW > 0 && px >= axisW {
		hov = min(n-1, int((px-axisW)/plotW*float32(n)))
	}
	hovKey := d.hovSeries
	buckets := dash.Buckets
	box.Draw(func(pt *ui.Painter, r ui.Rect) {
		plot := ui.Rect{X: r.X + axisW, Y: r.Y + chartT, W: r.W - axisW, H: r.H - axisH - chartT}
		if plot.W <= 0 || plot.H <= 0 {
			return
		}
		yOf := func(v float64) float32 { return plot.Y + plot.H*float32(1-v/top) }
		for i := 0; i <= ticks; i++ {
			v := step * float64(i)
			y := yOf(v)
			col := pal.track.Alpha(0.55)
			if i == 0 {
				col = pal.track
			}
			pt.Line(plot.X, y, plot.X+plot.W, y, 1, col)
			lbl := ui.Span{Text: axisLabel(v, metric), Font: sans, Size: 11.5, Color: pal.faint}
			w, h := pt.MeasureText(0, lbl)
			pt.RichText(plot.X-10-w, y-h/2, 0, lbl)
		}
		slot := plot.W / float32(n)
		for i := range buckets {
			sx := plot.X + float32(i)*slot
			if i == hov {
				pt.Fill(ui.Rect{X: sx + 1, Y: plot.Y - chartT, W: slot - 2, H: plot.H + chartT}, pal.row, 8)
			}
			if lbl := bucketTick(dash, i); lbl != "" {
				s := ui.Span{Text: lbl, Font: sans, Size: 11.5, Color: pal.faint}
				w, _ := pt.MeasureText(0, s)
				pt.RichText(sx+slot/2-w/2, plot.Y+plot.H+7, 0, s)
			}
		}
		if lines {
			// the lines end at the bucket now is in
			upTo := 0
			for upTo < n && !buckets[upTo].Start.After(dash.To) {
				upTo++
			}
			drawLines(pt, plot, buckets[:max(upTo, 1)], n, dash.Series, metric, yOf, pal, hovKey, hov)
			return
		}
		barW := min(slot*0.68, 46)
		for i, b := range buckets {
			bx := plot.X + float32(i)*slot + (slot-barW)/2
			y := plot.Y + plot.H
			last := -1
			for k, cell := range b.Cells {
				if cell.Value(metric) > 0 {
					last = k
				}
			}
			for k, cell := range b.Cells {
				v := cell.Value(metric)
				if v <= 0 {
					continue
				}
				h := plot.H * float32(v/top)
				col := pal.seriesColor(k)
				if hovKey != "" && dash.Series[k].Key != hovKey {
					col = col.Alpha(0.22)
				}
				var radii [4]float32
				if k == last {
					rad := min(float32(4), barW/2)
					radii = [4]float32{rad, rad, 0, 0}
				}
				pt.FillRadii(ui.Rect{X: bx, Y: y - h, W: barW, H: max(h, 0.5)}, radii, col)
				y -= h
			}
		}
	})
	box.Children(func() {
		if hov < 0 || hov >= n || buckets[hov].Total.Requests == 0 {
			return
		}
		slot := plotW / float32(n)
		cx := axisW + slot*(float32(hov)+0.5)
		const tipW = 260
		x := cx + slot/2 + 6
		if x+tipW > bounds.W {
			x = cx - slot/2 - 6 - tipW
		}
		d.tooltip(c, dash, hov, max(0, x), tipW)
	})
}

// drawLines draws a line per series, with the area under it faintly filled.
// buckets are the first of slots buckets across the plot.
func drawLines(pt *ui.Painter, plot ui.Rect, buckets []usage.DashBucket, slots int, series []usage.DashSeries, metric usage.DashMetric,
	yOf func(float64) float32, pal *palette, hovKey string, hov int) {
	n := len(buckets)
	slot := plot.W / float32(slots)
	for k := len(series) - 1; k >= 0; k-- {
		col := pal.seriesColor(k)
		if hovKey != "" && series[k].Key != hovKey {
			col = col.Alpha(0.2)
		}
		pts := make([][2]float32, n)
		var area ui.Path
		for i, b := range buckets {
			x := plot.X + slot*(float32(i)+0.5)
			y := yOf(b.Cells[k].Value(metric))
			pts[i] = [2]float32{x, y}
			if i == 0 {
				area.MoveTo(x, plot.Y+plot.H)
			}
			area.LineTo(x, y)
		}
		area.LineTo(pts[n-1][0], plot.Y+plot.H)
		area.Close()
		if k < 3 || series[k].Key == hovKey {
			pt.FillPathGradient(&area, ui.LinearGradient{From: col.Alpha(0.16), To: col.Alpha(0), Angle: 180})
		}
		pt.StrokePolyline(pts, 2, col)
		if hov >= 0 && hov < n && buckets[hov].Cells[k].Value(metric) > 0 {
			var dot ui.Path
			dot.Circle(pts[hov][0], pts[hov][1], 3.5)
			pt.FillPath(&dot, col)
		}
	}
}

// tooltip lists the bucket's series under the pointer.
func (d *Dashboard) tooltip(c *ui.Context, dash *usage.Dash, i int, x, w float32) {
	pal := d.pal
	b := dash.Buckets[i]
	metric := usage.DashMetric(d.metric)
	type row struct {
		k int
		v float64
	}
	var rows []row
	for k, cell := range b.Cells {
		if v := cell.Value(metric); v > 0 {
			rows = append(rows, row{k, v})
		}
	}
	slices.SortStableFunc(rows, func(a, b row) int {
		switch {
		case a.v > b.v:
			return -1
		case a.v < b.v:
			return 1
		}
		return 0
	})
	more := 0
	if len(rows) > 8 {
		more, rows = len(rows)-8, rows[:8]
	}
	bg := pal.card
	if c.Theme().Dark {
		bg = ui.Hex("#2a2a2f")
	}
	ui.Column(c.Key("dtip")).Absolute().Left(x).Top(0).Width(w).Gap(6).Padding(10, 12).Radius(12).IgnoreInput(true).
		Background(bg).Border(1, pal.edge).Shadow(0, 8, 24, 0, pal.shadow.Alpha(0.3)).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Baseline).Children(func() {
			ui.Text(c, bucketTitle(dash, i)).FontSize(12.5).FontWeight(600).SingleLine()
			ui.Spacer(c)
			ui.Text(c, metricValue(b.Total, metric)).FontSize(12.5).FontWeight(600).FontFeatures("tnum").SingleLine()
		})
		ui.Box(c).Height(1).Background(pal.cardBorder)
		for _, r := range rows {
			s := dash.Series[r.k]
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(8, 8).Radius(2.5).Background(pal.seriesColor(r.k))
				ui.Text(c, s.Label).FontSize(12).TextColor(pal.muted).SingleLine().Grow(1).Basis(0).MinWidth(0)
				ui.Text(c, metricValue(b.Cells[r.k], metric)).FontSize(12).FontFeatures("tnum").SingleLine()
			})
		}
		if more > 0 {
			ui.Text(c, fmt.Sprintf("還有 %d 項", more)).FontSize(11.5).TextColor(pal.faint)
		}
	})
}

// legend lists the series, most first, with their share and figures.
func (d *Dashboard) legend(c *ui.Context, dash *usage.Dash) {
	pal := d.pal
	metric := usage.DashMetric(d.metric)
	total := dash.Total.Value(metric)
	first := dash.Series[0].Value(metric)
	hovered := ""
	ui.Scroll(c.Key("dlegend")).Width(348).FillHeight().MarginRight(-8).PaddingRight(8).Gap(2).Children(func() {
		for k, s := range dash.Series {
			v := s.Value(metric)
			row := ui.Column(c.Key("dl_"+s.Key)).Gap(7).Padding(10, 12).Radius(12)
			if row.Hovered() {
				row.Background(pal.row)
				hovered = s.Key
			}
			row.Children(func() {
				ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(10, 10).Radius(3).Background(pal.seriesColor(k))
					if s.Client != "" {
						drawAgentBadge(c, d.icons, s.Client, 16)
					}
					ui.Row(c).Grow(1).Basis(0).MinWidth(0).Gap(5).AlignItems(ui.Baseline).Children(func() {
						ui.Text(c, s.Label).FontSize(13.5).FontWeight(500).SingleLine().MinWidth(0)
						if s.Sub != "" {
							ui.Text(c, s.Sub).FontSize(12).TextColor(pal.faint).SingleLine()
						}
					})
					ui.Text(c, metricValue(s.DashCell, metric)).FontSize(13.5).FontWeight(600).FontFeatures("tnum").SingleLine()
				})
				frac := 0.0
				if first > 0 {
					frac = v / first
				}
				ui.Box(c).Height(4).Radius(2).Background(pal.track).Children(func() {
					ui.Box(c).Height(4).WidthPercent(float32(max(frac*100, 1))).Radius(2).Background(pal.seriesColor(k))
				})
				ui.Text(c, seriesDetail(s, metric, v, total)).FontSize(12).TextColor(pal.muted).FontFeatures("tnum").MaxLines(2)
				if s.Unpriced > 0 && metric == usage.DashCost {
					ui.Text(c, formatCount(s.Unpriced)+" 則未計價").FontSize(12).TextColor(pal.warn)
				}
			})
		}
	})
	if hovered != d.hovSeries {
		d.hovSeries = hovered
		c.Invalidate()
	}
}

// seriesDetail is a series' other figures: those the metric does not show,
// its cache hits and its share.
func seriesDetail(s usage.DashSeries, metric usage.DashMetric, v, total float64) string {
	var parts []string
	if metric != usage.DashRequests {
		parts = append(parts, formatCount(s.Requests)+" 則")
	}
	if metric != usage.DashCost {
		c := usage.FormatUSD(s.Cost)
		if s.Unpriced > 0 {
			c += "+"
		}
		parts = append(parts, c)
	}
	if metric != usage.DashTokens {
		parts = append(parts, usage.FormatTokens(s.Tokens)+" token")
	}
	if hit, ok := s.CacheHit(); ok {
		parts = append(parts, fmt.Sprintf("命中率 %.1f%%", hit*100))
	}
	if total > 0 {
		parts = append(parts, fmt.Sprintf("%.0f%%", 100*v/total))
	}
	return strings.Join(parts, " · ")
}

func metricValue(c usage.DashCell, m usage.DashMetric) string {
	switch m {
	case usage.DashCost:
		return usage.FormatUSD(c.Cost)
	case usage.DashRequests:
		return formatCount(c.Requests)
	}
	return usage.FormatTokens(c.Tokens)
}

func axisLabel(v float64, m usage.DashMetric) string {
	switch m {
	case usage.DashCost:
		if v == 0 {
			return "$0"
		}
		if v < 10 {
			return "$" + strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.2f", v), "0"), ".")
		}
		return "$" + usage.FormatTokens(int64(math.Round(v)))
	}
	return usage.FormatTokens(int64(math.Round(v)))
}

// formatCount is a count, compact past ten thousand: 9,876, 57.7K.
func formatCount(n int) string {
	if n >= 10000 {
		return usage.FormatTokens(int64(n))
	}
	return formatIntComma(int64(n))
}

// niceTicks divides 0 to hi into at most five round steps.
func niceTicks(hi float64) (step float64, n int) {
	if hi <= 0 || math.IsNaN(hi) || math.IsInf(hi, 0) {
		return 1, 4
	}
	raw := hi / 4
	mag := math.Pow(10, math.Floor(math.Log10(raw)))
	for _, f := range []float64{1, 2, 2.5, 5, 10} {
		step = f * mag
		if step >= raw {
			break
		}
	}
	return step, int(math.Ceil(hi/step - 1e-9))
}

// allTicks is about how many labels the x axis has room for over all time.
const allTicks = 8

// bucketTick labels some buckets on the x axis: every other hour today,
// each day's start over 7 days, every fifth day over 30, and a few evenly
// apart over all time.
func bucketTick(dash *usage.Dash, i int) string {
	t := dash.Buckets[i].Start
	md := fmt.Sprintf("%d/%d", t.Month(), t.Day())
	switch dash.Range {
	case usage.RangeAll:
		if every := (len(dash.Buckets) + allTicks - 1) / allTicks; i%every != 0 {
			return ""
		}
		if dash.Step == usage.StepMonth {
			return fmt.Sprintf("%d/%d", t.Year(), t.Month())
		}
		return md
	case usage.Range7d:
		if t.Hour() == 0 {
			return md
		}
	case usage.Range30d:
		if i%5 == 0 || i == 29 {
			return md
		}
	default:
		if i%2 == 0 {
			return t.Format("15:04")
		}
	}
	return ""
}

// bucketTitle names a bucket in its tooltip.
func bucketTitle(dash *usage.Dash, i int) string {
	t := dash.Buckets[i].Start
	md := func(t time.Time) string { return fmt.Sprintf("%d月%d日", t.Month(), t.Day()) }
	hours := t.Format("15:04") + " – " + t.Add(dash.Step).Format("15:04")
	switch {
	case dash.Step == usage.StepMonth:
		return fmt.Sprintf("%d年%d月", t.Year(), t.Month())
	case dash.Step == usage.StepWeek:
		return md(t) + " – " + md(t.AddDate(0, 0, 6))
	case dash.Step == usage.StepDay:
		return md(t)
	case dash.Range == usage.Range7d:
		return md(t) + " " + hours
	}
	return hours
}
