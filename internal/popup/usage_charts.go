package popup

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"wingo/internal/usage"
)

// stackedBarChart draws a multi-day vertical stacked bar chart with hover column highlight
// and returns the hovered bar index (-1 when none).
func (p *Popup) stackedBarChart(c *ui.Context, key string, bars []usage.DayBar, metric usage.ChartMetric, height float32, hovered *int) {
	pal := p.pal
	if len(bars) == 0 {
		ui.Box(c).Height(height).Center().Children(func() {
			ui.Text(c, "尚無資料").FontSize(11).TextColor(pal.faint)
		})
		return
	}

	var maxVal float64
	for _, b := range bars {
		v := float64(b.TotalTokens)
		if metric == usage.MetricCost {
			v = b.TotalCost
		}
		if v > maxVal {
			maxVal = v
		}
	}

	box := ui.Box(c.Key(key)).Height(height).FillWidth()
	px, _, over := box.PointerPosition()
	bounds := box.Bounds()
	hovIdx := -1
	if over && bounds.W > 0 {
		idx := int(px / bounds.W * float32(len(bars)))
		if idx >= 0 && idx < len(bars) {
			hovIdx = idx
		}
	}
	if hovered != nil {
		*hovered = hovIdx
	}

	barsCopy := bars
	box.Draw(func(pt *ui.Painter, r ui.Rect) {
		n := len(barsCopy)
		if n == 0 || r.W <= 0 || r.H <= 0 {
			return
		}
		// Subtle horizontal gridlines (25%, 50%, 75%) and baseline.
		gridCol := pal.track.Alpha(0.45)
		for _, f := range []float32{0.25, 0.5, 0.75} {
			gy := r.Y + r.H*(1-f)
			pt.Line(r.X, gy, r.X+r.W, gy, 1, gridCol)
		}
		pt.Line(r.X, r.Y+r.H-0.5, r.X+r.W, r.Y+r.H-0.5, 1, pal.track)

		slotW := r.W / float32(n)
		gap := float32(2.5)
		if slotW < 9 {
			gap = 1.5
		}
		barW := max(float32(2), slotW-gap)
		rad := min(float32(3), barW/2)
		usableH := r.H - 4

		for i, b := range barsCopy {
			sx := r.X + float32(i)*slotW
			bx := sx + (slotW-barW)/2
			if i == hovIdx {
				pt.Fill(ui.Rect{X: sx, Y: r.Y, W: slotW, H: r.H}, pal.row, 4)
			}
			total := float64(b.TotalTokens)
			if metric == usage.MetricCost {
				total = b.TotalCost
			}
			if total <= 0 || maxVal <= 0 {
				// Tiny quiet baseline pill for zero days so the 30-day rhythm reads clearly.
				pt.Fill(ui.Rect{X: bx, Y: r.Y + r.H - 2.5, W: barW, H: 2}, pal.track.Alpha(0.6), 1)
				continue
			}

			totalH := max(float32(3), float32(total/maxVal)*usableH)
			curY := r.Y + r.H - 1
			segGap := float32(0.8)

			for si, seg := range b.Segments {
				sv := float64(seg.Tokens)
				if metric == usage.MetricCost {
					sv = seg.Cost
				}
				if sv <= 0 {
					continue
				}
				sh := float32(sv/total) * totalH
				if sh < 1.2 {
					sh = 1.2
				}
				top := curY - sh
				if top < r.Y+2 {
					sh = curY - (r.Y + 2)
					top = r.Y + 2
				}
				if sh <= 0 {
					continue
				}
				col := ui.Hex(seg.Color)
				if hovIdx >= 0 && i != hovIdx {
					col = col.Alpha(0.62)
				}
				isTop := si == len(b.Segments)-1
				isBot := si == 0
				var radii [4]float32
				if isTop {
					radii[0], radii[1] = rad, rad
				}
				if isBot {
					radii[2], radii[3] = min(rad, 1.5), min(rad, 1.5)
				}
				pt.FillRadii(ui.Rect{X: bx, Y: top, W: barW, H: max(1, sh-segGap)}, radii, col)
				curY = top
			}
		}
	})
}

// contributionHeatmap draws a flat 2D GitHub-style calendar heatmap with hover inspection.
func (p *Popup) contributionHeatmap(c *ui.Context, key string, grid usage.HeatmapGrid, hovered **usage.HeatmapCell) {
	pal := p.pal
	if grid.Weeks == 0 {
		return
	}
	const rows = 7
	const labelW = float32(16)
	const gap = float32(2.5)
	const cellH = float32(12)
	totalH := float32(rows)*cellH + float32(rows-1)*gap

	box := ui.Box(c.Key(key)).Height(totalH).FillWidth()
	px, py, over := box.PointerPosition()
	bounds := box.Bounds()

	hovW, hovR := -1, -1
	if over && bounds.W > labelW {
		availW := bounds.W - labelW
		cellW := (availW - float32(grid.Weeks-1)*gap) / float32(grid.Weeks)
		if cellW > 0 && px >= labelW {
			w := int((px - labelW) / (cellW + gap))
			r := int(py / (cellH + gap))
			if w >= 0 && w < grid.Weeks && r >= 0 && r < rows && !grid.Cells[w][r].Future {
				hovW, hovR = w, r
				if hovered != nil {
					cell := grid.Cells[w][r]
					*hovered = &cell
				}
			}
		}
	}

	levels := [5]ui.Color{
		pal.track.Alpha(0.7),
		pal.accent.Alpha(0.28),
		pal.accent.Alpha(0.52),
		pal.accent.Alpha(0.76),
		pal.accent,
	}
	dayLabels := [7]string{"一", "", "三", "", "五", "", "日"}

	box.Draw(func(pt *ui.Painter, r ui.Rect) {
		availW := r.W - labelW
		if availW <= 0 {
			return
		}
		cellW := (availW - float32(grid.Weeks-1)*gap) / float32(grid.Weeks)
		if cellW < 2 {
			cellW = 2
		}
		for row := range rows {
			y := r.Y + float32(row)*(cellH+gap)
			if dayLabels[row] != "" {
				pt.Text(r.X, y+1, dayLabels[row], 9.5, pal.faint)
			}
			for w := range grid.Weeks {
				cell := grid.Cells[w][row]
				if cell.Future {
					continue
				}
				x := r.X + labelW + float32(w)*(cellW+gap)
				col := levels[min(max(cell.Level, 0), 4)]
				rect := ui.Rect{X: x, Y: y, W: cellW, H: cellH}
				pt.Fill(rect, col, 3)
				if w == hovW && row == hovR {
					pt.Stroke(rect, pal.text, 3, 1.4)
				}
			}
		}
	})
}

// quotaProgressBar draws a semantic-colored quota bar with an optional expected-pace tick marker.
func (p *Popup) quotaProgressBar(c *ui.Context, key string, fillPct, remainingPct float64, markerPct *float64, deficit bool) {
	pal := p.pal
	fillFrac := float32(max(0, min(fillPct, 100)) / 100)
	barCol := pal.quotaLeft(remainingPct)
	hasMarker := markerPct != nil
	var markFrac float32
	if hasMarker {
		markFrac = float32(max(0, min(*markerPct, 100)) / 100)
	}

	ui.Box(c.Key(key)).Height(12).FillWidth().Draw(func(pt *ui.Painter, r ui.Rect) {
		barH := float32(7)
		barY := r.Y + (r.H-barH)/2
		rad := barH / 2
		pt.Fill(ui.Rect{X: r.X, Y: barY, W: r.W, H: barH}, pal.track, rad)
		if fillFrac > 0.005 {
			fw := max(barH, r.W*fillFrac)
			pt.Fill(ui.Rect{X: r.X, Y: barY, W: min(fw, r.W), H: barH}, barCol, rad)
		}
		if hasMarker {
			mx := r.X + r.W*markFrac
			mx = max(r.X+1.5, min(mx, r.X+r.W-1.5))
			tickCol := pal.text.Alpha(0.75)
			if deficit {
				tickCol = pal.warn
			}
			pt.Fill(ui.Rect{X: mx - 1, Y: r.Y + 0.5, W: 2, H: r.H - 1}, tickCol, 1)
		}
	})
}

// pastWindowStripChart draws up to 16 completed quota cycles as proportional bars
// with a dashed 100% ceiling line and hover inspection.
func (p *Popup) pastWindowStripChart(c *ui.Context, key string, cycles []usage.PastCycle, hovered *int) {
	pal := p.pal
	box := ui.Box(c.Key(key)).Height(30).FillWidth()
	px, _, over := box.PointerPosition()
	bounds := box.Bounds()
	hovIdx := -1
	if over && bounds.W > 0 && len(cycles) > 0 {
		idx := int(px / bounds.W * float32(len(cycles)))
		if idx >= 0 && idx < len(cycles) {
			hovIdx = idx
		}
	}
	if hovered != nil {
		*hovered = hovIdx
	}

	box.Draw(func(pt *ui.Painter, r ui.Rect) {
		n := len(cycles)
		if n == 0 || r.W <= 0 || r.H <= 0 {
			return
		}
		// Dashed ceiling line at 100% and baseline.
		pt.Line(r.X, r.Y+1, r.X+r.W, r.Y+1, 1, pal.track.Alpha(0.55))
		pt.Line(r.X, r.Y+r.H-0.5, r.X+r.W, r.Y+r.H-0.5, 1, pal.track)

		slotW := r.W / float32(n)
		gap := float32(2)
		if slotW < 10 {
			gap = 1.2
		}
		barW := max(float32(3), slotW-gap)
		usableH := r.H - 3

		for i, cy := range cycles {
			x := r.X + float32(i)*slotW + (slotW-barW)/2
			pct := max(0, min(cy.PeakUsedPercent, 100))
			bh := max(float32(2), float32(pct/100)*usableH)
			col := pal.accent.Alpha(0.45)
			if i == n-1 {
				col = pal.accent // newest completed window stands out
			}
			if pct >= 99.5 {
				col = pal.warn.Alpha(0.85)
				if i == n-1 {
					col = pal.warn
				}
			}
			if i == hovIdx {
				col = pal.accent
				pt.Fill(ui.Rect{X: r.X + float32(i)*slotW, Y: r.Y, W: slotW, H: r.H}, pal.row, 3)
			}
			pt.FillRadii(ui.Rect{X: x, Y: r.Y + r.H - 1 - bh, W: barW, H: bh}, [4]float32{2.5, 2.5, 0, 0}, col)
		}
	})
}

// allowanceHeatmapChart draws the 7x24 "When the allowance goes" grid with hover readout.
func (p *Popup) allowanceHeatmapChart(c *ui.Context, key string, hm usage.AllowanceHeatmap, hovDay, hovHour *int) {
	pal := p.pal
	const rows = 7
	const cols = 24
	const labelW = float32(16)
	const gap = float32(2)
	const cellH = float32(12)
	const axisH = float32(14)
	gridH := float32(rows)*cellH + float32(rows-1)*gap

	box := ui.Box(c.Key(key)).Height(gridH + axisH).FillWidth()
	px, py, over := box.PointerPosition()
	bounds := box.Bounds()

	hd, hh := -1, -1
	if over && bounds.W > labelW && py < gridH {
		availW := bounds.W - labelW
		cellW := (availW - float32(cols-1)*gap) / float32(cols)
		if cellW > 0 && px >= labelW {
			col := int((px - labelW) / (cellW + gap))
			row := int(py / (cellH + gap))
			if col >= 0 && col < cols && row >= 0 && row < rows {
				hd, hh = row, col
			}
		}
	}
	if hovDay != nil {
		*hovDay = hd
	}
	if hovHour != nil {
		*hovHour = hh
	}

	dayNames := [7]string{"一", "二", "三", "四", "五", "六", "日"}
	box.Draw(func(pt *ui.Painter, r ui.Rect) {
		availW := r.W - labelW
		if availW <= 0 {
			return
		}
		cellW := (availW - float32(cols-1)*gap) / float32(cols)
		for row := range rows {
			y := r.Y + float32(row)*(cellH+gap)
			pt.Text(r.X, y+1, dayNames[row], 9.5, pal.faint)
			for col := range cols {
				x := r.X + labelW + float32(col)*(cellW+gap)
				v := hm.Cells[row][col]
				c := pal.track.Alpha(0.55)
				if v > 0 && hm.Peak > 0 {
					ratio := float32(math.Sqrt(v / hm.Peak))
					c = pal.accent.Alpha(0.20 + 0.80*ratio)
				}
				rect := ui.Rect{X: x, Y: y, W: cellW, H: cellH}
				pt.Fill(rect, c, 2.5)
				if row == hd && col == hh {
					pt.Stroke(rect, pal.text, 2.5, 1.3)
				}
			}
		}
		// Hour axis labels: 0, 6, 12, 18
		ay := r.Y + gridH + 3
		for _, h := range []int{0, 6, 12, 18} {
			x := r.X + labelW + float32(h)*(cellW+gap)
			pt.Text(x, ay, fmt.Sprintf("%d", h), 9.5, pal.faint)
		}
	})
}

// formatShortDate turns "2026-09-26" into "9月26日".
func formatShortDate(iso string) string {
	t, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return iso
	}
	return fmt.Sprintf("%d月%d日", int(t.Month()), t.Day())
}

// formatMonthKey turns "2026-09" into "2026年9月".
func formatMonthKey(ym string) string {
	t, err := time.Parse("2006-01", ym)
	if err != nil {
		return ym
	}
	return fmt.Sprintf("%d年%d月", t.Year(), int(t.Month()))
}

// formatDateSpan turns ("2025-11-16", "2026-09-26") into "11/16 → 09/26".
func formatDateSpan(r usage.DateRange) string {
	if r.Start == "" || r.End == "" {
		return ""
	}
	trim := func(s string) string {
		if len(s) >= 10 {
			return strings.ReplaceAll(s[5:10], "-", "/")
		}
		return s
	}
	if r.Start == r.End {
		return trim(r.Start)
	}
	return trim(r.Start) + " → " + trim(r.End)
}

func formatIntComma(n int64) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	rem := len(s) % 3
	if rem > 0 {
		b.WriteString(s[:rem])
	}
	for i := rem; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}
