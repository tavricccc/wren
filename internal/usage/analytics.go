package usage

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"
)

// StackBy chooses how daily stacked bars are segmented.
type StackBy int

const (
	StackByModel StackBy = iota
	StackByAgent
)

// ChartMetric chooses whether bar heights represent tokens or USD cost.
type ChartMetric int

const (
	MetricTokens ChartMetric = iota
	MetricCost
)

// PerDay holds filtered totals for one calendar day.
type PerDay struct {
	Date      string
	Tokens    int64
	Cost      float64
	Messages  int64
	Intensity int
}

// Streaks tracks consecutive active days.
type Streaks struct {
	Longest int
	Current int
}

// Stats holds aggregate usage statistics scoped to the selected clients.
type Stats struct {
	TotalTokens   int64
	TotalCost     float64
	ActiveDays    int
	AveragePerDay float64
	BestDayDate   string
	BestDayCost   float64
	BestDayTokens int64
	TodayTokens   int64
	TodayCost     float64
	DateRange     DateRange
	Streaks       Streaks
	FavoriteModel string
	FavoriteColor string
	PerDay        []PerDay
	PerDayMap     map[string]PerDay
}

func makeClientFilter(selected []string) map[string]bool {
	if len(selected) == 0 {
		return nil
	}
	m := make(map[string]bool, len(selected))
	for _, s := range selected {
		m[CanonicalClient(s)] = true
	}
	return m
}

func clientMatches(filter map[string]bool, raw string) bool {
	if len(filter) == 0 {
		return true
	}
	return filter[CanonicalClient(raw)]
}

// ComputeStats calculates filtered totals, today's numbers, streaks, and best day.
func ComputeStats(graph *UsagePayload, selectedClients []string, colors *ModelColorMap, now time.Time) Stats {
	var st Stats
	st.PerDayMap = map[string]PerDay{}
	if graph == nil {
		return st
	}
	filter := makeClientFilter(selectedClients)
	todayKey := now.Format("2006-01-02")

	modelCost := map[string]float64{}
	modelProv := map[string]string{}

	var minDate, maxDate string
	for _, d := range graph.Contributions {
		var dayTok, dayMsg int64
		var dayCost float64
		for _, cc := range d.Clients {
			if !clientMatches(filter, cc.Client) {
				continue
			}
			t := cc.Tokens.Total()
			dayTok = satAdd(dayTok, t)
			dayMsg = satAdd(dayMsg, int64(cc.Messages))
			if isFinite(cc.Cost) {
				dayCost += cc.Cost
			}
			mod := GroupModelID(cc.ModelID)
			if mod == "" {
				mod = "unknown"
			}
			if isFinite(cc.Cost) {
				modelCost[mod] += cc.Cost
			}
			if modelProv[mod] == "" {
				modelProv[mod] = cc.ProviderID
			}
		}
		if d.Date == todayKey {
			st.TodayTokens = dayTok
			st.TodayCost = dayCost
		}
		if dayTok <= 0 && dayCost <= 0 && dayMsg <= 0 {
			continue
		}
		pd := PerDay{
			Date:      d.Date,
			Tokens:    dayTok,
			Cost:      dayCost,
			Messages:  dayMsg,
			Intensity: d.Intensity,
		}
		st.PerDay = append(st.PerDay, pd)
		st.PerDayMap[d.Date] = pd
		st.TotalTokens = satAdd(st.TotalTokens, dayTok)
		st.TotalCost += dayCost
		if st.BestDayDate == "" || dayCost > st.BestDayCost || (dayCost == st.BestDayCost && dayTok > st.BestDayTokens) {
			st.BestDayDate = d.Date
			st.BestDayCost = dayCost
			st.BestDayTokens = dayTok
		}
		if minDate == "" || d.Date < minDate {
			minDate = d.Date
		}
		if maxDate == "" || d.Date > maxDate {
			maxDate = d.Date
		}
	}

	st.ActiveDays = len(st.PerDay)
	if st.ActiveDays > 0 {
		st.AveragePerDay = st.TotalCost / float64(st.ActiveDays)
	}
	if len(filter) == 0 && graph.Meta.DateRange.Start != "" && graph.Meta.DateRange.End != "" {
		st.DateRange = graph.Meta.DateRange
	} else {
		st.DateRange = DateRange{Start: minDate, End: maxDate}
	}
	st.Streaks = computeStreaks(st.PerDayMap, st.DateRange.Start, st.DateRange.End)

	var bestMod string
	bestCost := -1.0
	for mod, c := range modelCost {
		if c > bestCost || (c == bestCost && mod < bestMod) {
			bestCost, bestMod = c, mod
		}
	}
	st.FavoriteModel = bestMod
	if bestMod != "" {
		st.FavoriteColor = colors.Color(modelProv[bestMod], bestMod)
	}
	return st
}

func computeStreaks(perDay map[string]PerDay, startStr, endStr string) Streaks {
	start, err1 := time.Parse("2006-01-02", startStr)
	end, err2 := time.Parse("2006-01-02", endStr)
	if err1 != nil || err2 != nil || end.Before(start) {
		return Streaks{}
	}
	var longest, run int
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		if pd, ok := perDay[d.Format("2006-01-02")]; ok && (pd.Tokens > 0 || pd.Cost > 0 || pd.Messages > 0) {
			run++
			if run > longest {
				longest = run
			}
		} else {
			run = 0
		}
	}
	current := 0
	for d := end; !d.Before(start); d = d.AddDate(0, 0, -1) {
		if pd, ok := perDay[d.Format("2006-01-02")]; ok && (pd.Tokens > 0 || pd.Cost > 0 || pd.Messages > 0) {
			current++
		} else {
			break
		}
	}
	return Streaks{Longest: longest, Current: current}
}

// DaySegment is one colored slice inside a daily stacked bar.
type DaySegment struct {
	Key    string
	Label  string
	Color  string
	Tokens int64
	Cost   float64
}

// DayBar is one day in the 30-day Token Usage stacked bar chart.
type DayBar struct {
	Date        string
	Segments    []DaySegment
	TotalTokens int64
	TotalCost   float64
}

// BuildDayBars builds the trailing `days` (typically 30) stacked bar chart and its legend.
func BuildDayBars(graph *UsagePayload, selectedClients []string, stackBy StackBy, metric ChartMetric, colors *ModelColorMap, days int, now time.Time) ([]DayBar, []DaySegment) {
	if graph == nil || days <= 0 {
		return nil, nil
	}
	filter := makeClientFilter(selectedClients)
	byDate := map[string]DayBar{}
	var metricEnd, rangeEnd string

	for _, d := range graph.Contributions {
		segMap := map[string]*DaySegment{}
		var totalTok int64
		var totalCost float64
		hasMetric := false
		for _, cc := range d.Clients {
			if !clientMatches(filter, cc.Client) {
				continue
			}
			tok := cc.Tokens.Total()
			cost := cc.Cost
			if !isFinite(cost) {
				cost = 0
			}
			if tok <= 0 && cost <= 0 {
				continue
			}
			if (metric == MetricCost && cost > 0) || (metric == MetricTokens && tok > 0) {
				hasMetric = true
			}
			var key, label, col string
			if stackBy == StackByModel {
				mod := cc.ModelID
				if mod == "" {
					mod = "unknown"
				} else {
					mod = GroupModelID(mod)
				}
				key, label, col = mod, mod, colors.Color(cc.ProviderID, mod)
			} else {
				cid := CanonicalClient(cc.Client)
				info := ClientInfo(cid)
				key, label, col = cid, info.ShortName, info.Color
			}
			s := segMap[key]
			if s == nil {
				s = &DaySegment{Key: key, Label: label, Color: col}
				segMap[key] = s
			}
			s.Tokens = satAdd(s.Tokens, tok)
			s.Cost += cost
			totalTok = satAdd(totalTok, tok)
			totalCost += cost
		}
		if len(segMap) == 0 {
			continue
		}
		segs := make([]DaySegment, 0, len(segMap))
		for _, s := range segMap {
			segs = append(segs, *s)
		}
		slices.SortFunc(segs, func(a, b DaySegment) int { return strings.Compare(a.Key, b.Key) })
		byDate[d.Date] = DayBar{
			Date:        d.Date,
			Segments:    segs,
			TotalTokens: totalTok,
			TotalCost:   totalCost,
		}
		if d.Date > rangeEnd {
			rangeEnd = d.Date
		}
		if hasMetric && d.Date > metricEnd {
			metricEnd = d.Date
		}
	}

	endStr := metricEnd
	if endStr == "" {
		endStr = rangeEnd
	}
	if endStr == "" {
		endStr = graph.Meta.DateRange.End
	}
	if endStr == "" {
		endStr = now.Format("2006-01-02")
	}
	endTime, err := time.Parse("2006-01-02", endStr)
	if err != nil {
		endTime = now
	}

	bars := make([]DayBar, days)
	legendMap := map[string]*DaySegment{}
	for i := range days {
		dateStr := endTime.AddDate(0, 0, -(days-1)+i).Format("2006-01-02")
		if b, ok := byDate[dateStr]; ok {
			bars[i] = b
			for _, s := range b.Segments {
				l := legendMap[s.Key]
				if l == nil {
					l = &DaySegment{Key: s.Key, Label: s.Label, Color: s.Color}
					legendMap[s.Key] = l
				}
				l.Tokens = satAdd(l.Tokens, s.Tokens)
				l.Cost += s.Cost
			}
		} else {
			bars[i] = DayBar{Date: dateStr}
		}
	}

	legend := make([]DaySegment, 0, len(legendMap))
	for _, l := range legendMap {
		legend = append(legend, *l)
	}
	slices.SortFunc(legend, func(a, b DaySegment) int {
		if metric == MetricCost {
			if a.Cost != b.Cost {
				return cmp.Compare(b.Cost, a.Cost)
			}
		} else {
			if a.Tokens != b.Tokens {
				return cmp.Compare(b.Tokens, a.Tokens)
			}
		}
		return strings.Compare(a.Key, b.Key)
	})

	// Order segments inside each bar consistently by legend rank (heaviest on bottom).
	rank := make(map[string]int, len(legend))
	for i, l := range legend {
		rank[l.Key] = i
	}
	for i := range bars {
		if len(bars[i].Segments) > 1 {
			slices.SortFunc(bars[i].Segments, func(a, b DaySegment) int {
				return cmp.Compare(rank[a.Key], rank[b.Key])
			})
		}
	}
	return bars, legend
}

// HeatmapCell is one day tile in the 2D contribution heatmap.
type HeatmapCell struct {
	Date   string
	Tokens int64
	Cost   float64
	Level  int // 0..4
	Future bool
}

// HeatmapGrid is a 7-row (Mon..Sun) by W-column contribution heatmap.
type HeatmapGrid struct {
	Weeks     int
	Cells     [][]HeatmapCell // [week][weekday 0=Mon..6=Sun]
	StartDate string
	EndDate   string
}

// BuildHeatmap builds a trailing `weeks` 2D contribution heatmap.
func BuildHeatmap(graph *UsagePayload, selectedClients []string, metric ChartMetric, weeks int, now time.Time) HeatmapGrid {
	if weeks <= 0 {
		weeks = 20
	}
	stats := ComputeStats(graph, selectedClients, nil, now)
	endStr := stats.DateRange.End
	todayStr := now.Format("2006-01-02")
	if endStr == "" || endStr < todayStr {
		endStr = todayStr
	}
	endDate, err := time.Parse("2006-01-02", endStr)
	if err != nil {
		endDate = now
	}
	// Align end column to Sunday (weekday 6, where Mon=0).
	wd := (int(endDate.Weekday()) + 6) % 7 // Mon=0..Sun=6
	colEnd := endDate.AddDate(0, 0, 6-wd)
	colStart := colEnd.AddDate(0, 0, -(weeks*7 - 1))

	var maxVal float64
	for d := colStart; !d.After(endDate); d = d.AddDate(0, 0, 1) {
		if pd, ok := stats.PerDayMap[d.Format("2006-01-02")]; ok {
			v := float64(pd.Tokens)
			if metric == MetricCost {
				v = pd.Cost
			}
			if v > maxVal {
				maxVal = v
			}
		}
	}

	cells := make([][]HeatmapCell, weeks)
	for w := range weeks {
		col := make([]HeatmapCell, 7)
		for r := range 7 {
			day := colStart.AddDate(0, 0, w*7+r)
			ds := day.Format("2006-01-02")
			cell := HeatmapCell{Date: ds, Future: day.After(endDate)}
			if !cell.Future {
				if pd, ok := stats.PerDayMap[ds]; ok {
					cell.Tokens = pd.Tokens
					cell.Cost = pd.Cost
					v := float64(pd.Tokens)
					if metric == MetricCost {
						v = pd.Cost
					}
					if v > 0 && maxVal > 0 {
						ratio := v / maxVal
						switch {
						case ratio >= 0.72:
							cell.Level = 4
						case ratio >= 0.42:
							cell.Level = 3
						case ratio >= 0.16:
							cell.Level = 2
						default:
							cell.Level = 1
						}
					}
				}
			}
			col[r] = cell
		}
		cells[w] = col
	}
	return HeatmapGrid{
		Weeks:     weeks,
		Cells:     cells,
		StartDate: colStart.Format("2006-01-02"),
		EndDate:   endDate.Format("2006-01-02"),
	}
}

// PeriodModelLine is one model row inside an expanded Daily or Monthly entry.
type PeriodModelLine struct {
	Model  string
	Color  string
	Tokens int64
	Cost   float64
}

// PeriodRow is one active day or month row with expandable model breakdown.
type PeriodRow struct {
	Key      string // "YYYY-MM-DD" or "YYYY-MM"
	Tokens   int64
	Cost     float64
	Messages int64
	Turns    int64
	Models   []PeriodModelLine
}

// BuildDailyRows returns active days newest-first with per-model breakdowns.
func BuildDailyRows(graph *UsagePayload, selectedClients []string, colors *ModelColorMap) []PeriodRow {
	if graph == nil {
		return nil
	}
	filter := makeClientFilter(selectedClients)
	var rows []PeriodRow
	for _, d := range graph.Contributions {
		var tok, msg int64
		var cost float64
		mods := map[string]*PeriodModelLine{}
		for _, cc := range d.Clients {
			if !clientMatches(filter, cc.Client) {
				continue
			}
			t := cc.Tokens.Total()
			c := cc.Cost
			if !isFinite(c) {
				c = 0
			}
			tok = satAdd(tok, t)
			msg = satAdd(msg, int64(cc.Messages))
			cost += c
			if t <= 0 && c <= 0 {
				continue
			}
			mname := GroupModelID(cc.ModelID)
			if mname == "" {
				mname = "unknown"
			}
			ml := mods[mname]
			if ml == nil {
				ml = &PeriodModelLine{Model: mname, Color: colors.Color(cc.ProviderID, mname)}
				mods[mname] = ml
			}
			ml.Tokens = satAdd(ml.Tokens, t)
			ml.Cost += c
		}
		if tok <= 0 && cost <= 0 && msg <= 0 {
			continue
		}
		var turns int64
		for cl, tr := range d.TurnsByClient {
			if clientMatches(filter, cl) {
				turns += tr
			}
		}
		lines := make([]PeriodModelLine, 0, len(mods))
		for _, ml := range mods {
			lines = append(lines, *ml)
		}
		slices.SortFunc(lines, func(a, b PeriodModelLine) int {
			if a.Cost != b.Cost {
				return cmp.Compare(b.Cost, a.Cost)
			}
			if a.Tokens != b.Tokens {
				return cmp.Compare(b.Tokens, a.Tokens)
			}
			return strings.Compare(a.Model, b.Model)
		})
		rows = append(rows, PeriodRow{
			Key:      d.Date,
			Tokens:   tok,
			Cost:     cost,
			Messages: msg,
			Turns:    turns,
			Models:   lines,
		})
	}
	slices.SortFunc(rows, func(a, b PeriodRow) int { return strings.Compare(b.Key, a.Key) })
	return rows
}

// BuildMonthlyRows folds active days into active months newest-first.
func BuildMonthlyRows(graph *UsagePayload, selectedClients []string, colors *ModelColorMap) []PeriodRow {
	daily := BuildDailyRows(graph, selectedClients, colors)
	if len(daily) == 0 {
		return nil
	}
	byMonth := map[string]*PeriodRow{}
	modMaps := map[string]map[string]*PeriodModelLine{}
	for _, d := range daily {
		mk := d.Key
		if len(mk) >= 7 {
			mk = mk[:7]
		}
		mr := byMonth[mk]
		if mr == nil {
			mr = &PeriodRow{Key: mk}
			byMonth[mk] = mr
			modMaps[mk] = map[string]*PeriodModelLine{}
		}
		mr.Tokens = satAdd(mr.Tokens, d.Tokens)
		mr.Cost += d.Cost
		mr.Messages = satAdd(mr.Messages, d.Messages)
		mr.Turns += d.Turns
		mm := modMaps[mk]
		for _, ml := range d.Models {
			cur := mm[ml.Model]
			if cur == nil {
				cp := ml
				mm[ml.Model] = &cp
			} else {
				cur.Tokens = satAdd(cur.Tokens, ml.Tokens)
				cur.Cost += ml.Cost
			}
		}
	}
	out := make([]PeriodRow, 0, len(byMonth))
	for mk, mr := range byMonth {
		mm := modMaps[mk]
		lines := make([]PeriodModelLine, 0, len(mm))
		for _, ml := range mm {
			lines = append(lines, *ml)
		}
		slices.SortFunc(lines, func(a, b PeriodModelLine) int {
			if a.Cost != b.Cost {
				return cmp.Compare(b.Cost, a.Cost)
			}
			return cmp.Compare(b.Tokens, a.Tokens)
		})
		mr.Models = lines
		out = append(out, *mr)
	}
	slices.SortFunc(out, func(a, b PeriodRow) int { return strings.Compare(b.Key, a.Key) })
	return out
}

// ModelRow is one folded model row for the Models lens.
type ModelRow struct {
	Model      string
	Color      string
	Clients    []string
	Input      int64
	Output     int64
	CacheRead  int64
	CacheWrite int64
	Reasoning  int64
	Total      int64
	Messages   int
	Cost       float64
	Share      float64 // 0..100
}

// BuildModelRows aggregates ModelReport entries filtered by selectedClients and sorted by cost desc.
func BuildModelRows(report *ModelReport, selectedClients []string, colors *ModelColorMap) ([]ModelRow, int64, float64) {
	if report == nil {
		return nil, 0, 0
	}
	filter := makeClientFilter(selectedClients)
	byModel := map[string]*ModelRow{}
	clientSeen := map[string]map[string]bool{}
	var sumTok int64
	var sumCost float64

	for _, e := range report.Entries {
		if !clientMatches(filter, e.Client) {
			continue
		}
		mname := GroupModelID(e.Model)
		if mname == "" {
			mname = "unknown"
		}
		r := byModel[mname]
		if r == nil {
			r = &ModelRow{
				Model: mname,
				Color: colors.Color(e.Provider, mname),
			}
			byModel[mname] = r
			clientSeen[mname] = map[string]bool{}
		}
		r.Input = satAdd(r.Input, e.Input)
		r.Output = satAdd(r.Output, e.Output)
		r.CacheRead = satAdd(r.CacheRead, e.CacheRead)
		r.CacheWrite = satAdd(r.CacheWrite, e.CacheWrite)
		r.Reasoning = satAdd(r.Reasoning, e.Reasoning)
		r.Total = satAdd(r.Total, e.Total)
		r.Messages += e.MessageCount
		if isFinite(e.Cost) {
			r.Cost += e.Cost
			sumCost += e.Cost
		}
		sumTok = satAdd(sumTok, e.Total)
		cid := CanonicalClient(e.Client)
		if !clientSeen[mname][cid] {
			clientSeen[mname][cid] = true
			r.Clients = append(r.Clients, cid)
		}
	}

	out := make([]ModelRow, 0, len(byModel))
	for _, r := range byModel {
		if sumCost > 0 {
			r.Share = 100 * r.Cost / sumCost
		} else if sumTok > 0 {
			r.Share = 100 * float64(r.Total) / float64(sumTok)
		}
		out = append(out, *r)
	}
	slices.SortFunc(out, func(a, b ModelRow) int {
		if a.Cost != b.Cost {
			return cmp.Compare(b.Cost, a.Cost)
		}
		if a.Total != b.Total {
			return cmp.Compare(b.Total, a.Total)
		}
		return strings.Compare(a.Model, b.Model)
	})
	return out, sumTok, sumCost
}

// HourSlot is one of the 24 clock hours (0..23) in the Hourly distribution view.
type HourSlot struct {
	Hour     int
	Tokens   int64
	Cost     float64
	Messages int
}

// HourlyDistribution summarizes 24-hour clock rhythm.
type HourlyDistribution struct {
	Slots     [24]HourSlot
	PeakHour  int
	MaxTokens int64
	MaxCost   float64
	TotalCost float64
}

// BuildHourlyDistribution folds HourlyReport entries into the 24 hours of the day.
func BuildHourlyDistribution(report *HourlyReport) HourlyDistribution {
	var dist HourlyDistribution
	for i := range 24 {
		dist.Slots[i].Hour = i
	}
	if report == nil {
		return dist
	}
	for _, e := range report.Entries {
		// Format: "YYYY-MM-DD HH:00"
		h := parseHourOfDay(e.Hour)
		if h < 0 || h >= 24 {
			continue
		}
		dist.Slots[h].Tokens = satAdd(dist.Slots[h].Tokens, e.Total)
		if isFinite(e.Cost) {
			dist.Slots[h].Cost += e.Cost
			dist.TotalCost += e.Cost
		}
		dist.Slots[h].Messages += e.MessageCount
	}
	for i := range 24 {
		if dist.Slots[i].Tokens > dist.MaxTokens {
			dist.MaxTokens = dist.Slots[i].Tokens
			dist.PeakHour = i
		}
		if dist.Slots[i].Cost > dist.MaxCost {
			dist.MaxCost = dist.Slots[i].Cost
		}
	}
	return dist
}

func parseHourOfDay(slot string) int {
	if len(slot) < 13 {
		return -1
	}
	h1, h2 := slot[11], slot[12]
	if h1 < '0' || h1 > '9' || h2 < '0' || h2 > '9' {
		return -1
	}
	return int(h1-'0')*10 + int(h2-'0')
}

// BuildHourlyTimeline returns recent active hourly entries newest-first (capped to limit).
func BuildHourlyTimeline(report *HourlyReport, limit int) []HourlyEntry {
	if report == nil || len(report.Entries) == 0 {
		return nil
	}
	out := make([]HourlyEntry, 0, len(report.Entries))
	for _, e := range report.Entries {
		if e.Total > 0 || e.Cost > 0 || e.MessageCount > 0 {
			out = append(out, e)
		}
	}
	slices.SortFunc(out, func(a, b HourlyEntry) int { return strings.Compare(b.Hour, a.Hour) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

func clampFloat(v, lo, hi float64) float64 {
	if !isFinite(v) {
		return lo
	}
	return math.Min(hi, math.Max(lo, v))
}
