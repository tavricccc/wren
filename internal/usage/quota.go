package usage

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

// PaceMode selects how expected quota usage is computed.
type PaceMode string

const (
	PaceHistorical PaceMode = "historical"
	PaceLinear     PaceMode = "linear"
	PaceOff        PaceMode = "off"
)

// PaceResult holds expected usage, deficit/reserve delta, and run-out forecast.
type PaceResult struct {
	Basis               string   // "historical" or "linear"
	DeltaPercent        float64  // actualUsed - expectedUsed (>0 = ahead/deficit)
	ExpectedUsedPercent float64  // 0..100
	EtaSeconds          *float64 // nil if lasts until reset
	WillLastToReset     bool
	RunOutProbability   *float64
	StatusHint          string // e.g. "學習歷史中 · 線性估算"
}

func (p PaceResult) IsDeficit() bool { return p.DeltaPercent > 2 }
func (p PaceResult) IsReserve() bool { return p.DeltaPercent < -2 }

// Label returns short pace status in Traditional Chinese.
func (p PaceResult) Label() string {
	a := math.Abs(p.DeltaPercent)
	if a <= 2 {
		return "依進度"
	}
	d := int(math.Round(a))
	if p.DeltaPercent > 0 {
		return fmt.Sprintf("超前 %d%%", d)
	}
	return fmt.Sprintf("保留 %d%%", d)
}

// ProjectionText returns the run-out forecast string.
func (p PaceResult) ProjectionText() string {
	if p.Basis == "historical" && p.RunOutProbability != nil {
		pct := int(math.Round(clampFloat(*p.RunOutProbability, 0, 1) * 100))
		if pct > 0 && p.WillLastToReset {
			return fmt.Sprintf("≈ %d%% 用盡風險", pct)
		}
	}
	if p.WillLastToReset {
		if p.Basis == "historical" {
			return "歷史：可撐到重置"
		}
		return "均速：可撐到重置"
	}
	if p.EtaSeconds != nil {
		t := FormatCountdownSeconds(*p.EtaSeconds)
		if t == "現在" {
			return "預計即將用盡"
		}
		return fmt.Sprintf("預計 %s後用盡", t)
	}
	return ""
}

// ComputePace calculates linear or historical pace for one quota window.
func ComputePace(w UsageWindow, mode PaceMode, now time.Time) *PaceResult {
	if mode == PaceOff || w.PaceStatus == nil {
		return nil
	}
	state := w.PaceStatus.State
	if mode == PaceHistorical && state == "available" && w.HistoricalPace != nil {
		if _, _, ok := windowTiming(w, now); !ok {
			return nil
		}
		exp := clampFloat(w.HistoricalPace.ExpectedUsedPercent, 0, 100)
		act := clampFloat(w.UsedPercent, 0, 100)
		return &PaceResult{
			Basis:               "historical",
			DeltaPercent:        act - exp,
			ExpectedUsedPercent: exp,
			EtaSeconds:          w.HistoricalPace.EtaSeconds,
			WillLastToReset:     w.HistoricalPace.WillLastToReset,
			RunOutProbability:   w.HistoricalPace.RunOutProbability,
		}
	}
	if state != "learningHistory" && state != "available" {
		return nil
	}
	dur, untilReset, ok := windowTiming(w, now)
	if !ok {
		return nil
	}
	elapsed := clampFloat(dur-untilReset, 0, dur)
	act := clampFloat(w.UsedPercent, 0, 100)
	if elapsed == 0 && act > 0 {
		return nil
	}
	exp := clampFloat(elapsed/dur*100, 0, 100)
	res := &PaceResult{
		Basis:               "linear",
		DeltaPercent:        act - exp,
		ExpectedUsedPercent: exp,
	}
	if mode == PaceHistorical && state == "learningHistory" {
		res.StatusHint = "學習歷史中 · 線性估算"
	} else if mode == PaceLinear {
		res.StatusHint = "線性"
	}
	if elapsed > 0 && act > 0 {
		rate := act / elapsed
		if rate > 0 {
			rem := math.Max(0, 100-act)
			eta := rem / rate
			if eta >= untilReset {
				res.WillLastToReset = true
			} else {
				res.EtaSeconds = &eta
			}
		}
	} else if elapsed > 0 && act == 0 {
		res.WillLastToReset = true
	}
	return res
}

func windowTiming(w UsageWindow, now time.Time) (durSec, untilResetSec float64, ok bool) {
	dur := w.DurationSeconds()
	if dur <= 0 || w.ResetsAt == "" {
		return 0, 0, false
	}
	resetAt, err := time.Parse(time.RFC3339Nano, w.ResetsAt)
	if err != nil {
		return 0, 0, false
	}
	until := resetAt.Sub(now).Seconds()
	if until <= 0 || until > float64(dur) {
		return 0, 0, false
	}
	return float64(dur), until, true
}

// FormatResetCountdown formats resetsAt (or fallback text) in Traditional Chinese.
func FormatResetCountdown(resetsAt, fallback string, now time.Time) string {
	if resetsAt != "" {
		if t, err := time.Parse(time.RFC3339Nano, resetsAt); err == nil {
			sec := math.Floor(t.Sub(now).Seconds())
			if sec <= 0 {
				return "現在重置"
			}
			mins := math.Ceil(sec / 60)
			return FormatCountdownSeconds(mins*60) + "後重置"
		}
	}
	return fallback
}

// FormatCountdownSeconds formats a duration cleanly: 3小時8分, 4天10小時, 45分.
func FormatCountdownSeconds(seconds float64) string {
	m := int(math.Round(seconds / 60))
	if m < 1 {
		return "現在"
	}
	if m < 60 {
		return fmt.Sprintf("%d 分", m)
	}
	h := m / 60
	rem := m % 60
	if h < 24 {
		if rem > 0 {
			return fmt.Sprintf("%d 小時 %d 分", h, rem)
		}
		return fmt.Sprintf("%d 小時", h)
	}
	days := h / 24
	hr := h % 24
	if hr > 0 {
		return fmt.Sprintf("%d 天 %d 小時", days, hr)
	}
	return fmt.Sprintf("%d 天", days)
}

// LocalizeWindowLabel translates common English quota window labels to zh-TW.
func LocalizeWindowLabel(label string) string {
	switch label {
	case "Session":
		return "工作階段"
	case "Weekly":
		return "每週"
	case "Monthly":
		return "每月"
	case "Daily":
		return "每日"
	case "Primary":
		return "主要"
	case "Secondary":
		return "次要"
	case "Sonnet":
		return "Sonnet"
	case "Opus":
		return "Opus"
	default:
		return label
	}
}

// BurnWarning names the window furthest ahead of expected pace.
type BurnWarning struct {
	ClientID     string
	AccountKey   string
	Label        string
	AheadPercent float64
	EtaText      string
}

// QuotaSummary powers the top summary card in Overview.
type QuotaSummary struct {
	TightestClient     string
	TightestAccountKey string
	TightestLabel      string
	RemainingPercent   float64
	ResetText          string
	OtherWindows       int
	OthersComfortable  int
	Burning            *BurnWarning
	PaceChecked        int
}

// BuildQuotaSummary identifies the tightest window and fastest-burning window.
func BuildQuotaSummary(payload *AgentUsagePayload, selectedClients []string, mode PaceMode, now time.Time) *QuotaSummary {
	if payload == nil {
		return nil
	}
	filter := makeClientFilter(selectedClients)
	type cand struct {
		agent AgentUsageSnapshot
		win   UsageWindow
	}
	var all []cand
	for _, a := range payload.Agents {
		if a.Error != "" || a.IsSetupPlaceholder() {
			continue
		}
		if len(filter) > 0 && !filter[CanonicalClient(a.ClientID)] && !filter[FoldToTab(a.ClientID)] {
			continue
		}
		for _, w := range a.UniqueWindows() {
			if !isFinite(w.RemainingPercent) {
				continue
			}
			all = append(all, cand{a, w})
		}
	}
	if len(all) == 0 {
		return nil
	}
	tight := all[0]
	for _, c := range all[1:] {
		if c.win.RemainingPercent < tight.win.RemainingPercent {
			tight = c
		}
	}
	s := &QuotaSummary{
		TightestClient:     tight.agent.ClientID,
		TightestAccountKey: tight.agent.AccountKey,
		TightestLabel:      LocalizeWindowLabel(tight.win.Label),
		RemainingPercent:   clampFloat(tight.win.RemainingPercent, 0, 100),
		ResetText:          FormatResetCountdown(tight.win.ResetsAt, tight.win.ResetText, now),
	}
	for _, c := range all {
		if p := ComputePace(c.win, mode, now); p != nil {
			s.PaceChecked++
			if p.IsDeficit() && (s.Burning == nil || p.DeltaPercent > s.Burning.AheadPercent) {
				s.Burning = &BurnWarning{
					ClientID:     c.agent.ClientID,
					AccountKey:   c.agent.AccountKey,
					Label:        LocalizeWindowLabel(c.win.Label),
					AheadPercent: p.DeltaPercent,
					EtaText:      p.ProjectionText(),
				}
			}
		}
		if c.agent.ClientID == tight.agent.ClientID && c.agent.AccountKey == tight.agent.AccountKey && c.win.CardID == tight.win.CardID {
			continue
		}
		s.OtherWindows++
		if c.win.RemainingPercent >= 60 {
			s.OthersComfortable++
		}
	}
	return s
}

// TrendInfo is the recent-slope indicator shown beside a quota window label.
type TrendInfo struct {
	Direction    string // "rising", "falling", "flat"
	RunsOutEarly bool
	DeltaRemain  float64 // projected remaining % change relative to now (negative = dropping)
	Label        string
}

// ComputeTrend derives recent quota burn direction from persisted active samples.
func ComputeTrend(w UsageWindow, samples []QuotaHistorySample, now time.Time) *TrendInfo {
	durSec := w.DurationSeconds()
	if durSec <= 0 || w.ResetsAt == "" || len(samples) < 2 {
		return nil
	}
	resetAt, err := time.Parse(time.RFC3339Nano, w.ResetsAt)
	if err != nil {
		return nil
	}
	endMs := resetAt.UnixMilli()
	durMs := durSec * 1000
	startMs := endMs - durMs
	nowMs := now.UnixMilli()
	if nowMs <= startMs {
		return nil
	}
	var inside []QuotaHistorySample
	for _, s := range samples {
		tMs := s.SampledAt * 1000
		if tMs >= startMs && tMs <= nowMs {
			inside = append(inside, s)
		}
	}
	if len(inside) < 2 {
		return nil
	}
	slices.SortFunc(inside, func(a, b QuotaHistorySample) int { return cmp.Compare(a.SampledAt, b.SampledAt) })
	newest := inside[len(inside)-1]
	lookbackMs := int64(math.Round(float64(durMs) * 0.25))
	spanStart := newest.SampledAt*1000 - lookbackMs
	var span []QuotaHistorySample
	for _, s := range inside {
		if s.SampledAt*1000 >= spanStart {
			span = append(span, s)
		}
	}
	if len(span) < 2 || span[len(span)-1].SampledAt <= span[0].SampledAt {
		return nil
	}
	elapsedFrac := float64((span[len(span)-1].SampledAt-span[0].SampledAt)*1000) / float64(durMs)
	if elapsedFrac <= 0 {
		return nil
	}
	slope := (span[len(span)-1].UsedPercent - span[0].UsedPercent) / (elapsedFrac * 100)
	winElapsedFrac := clampFloat(float64(nowMs-startMs)/float64(durMs), 0, 1)
	rawDelta := slope * (1 - winElapsedFrac) * 100
	projected := math.Max(0, w.UsedPercent+rawDelta)

	ti := &TrendInfo{}
	switch {
	case math.Abs(slope) <= 0.05:
		ti.Direction = "flat"
		ti.Label = "→"
	case slope > 0:
		ti.Direction = "rising"
		if projected > 100 {
			ti.RunsOutEarly = true
			ti.Label = "↘ 近期：會用完"
		} else {
			drop := int(math.Round(projected - w.UsedPercent))
			if drop > 0 {
				ti.DeltaRemain = -float64(drop)
				ti.Label = fmt.Sprintf("↘ 剩餘少 %d%%", drop)
			} else {
				ti.Label = "→"
			}
		}
	default:
		ti.Direction = "falling"
		gain := int(math.Round(w.UsedPercent - projected))
		if gain > 0 {
			ti.DeltaRemain = float64(gain)
			ti.Label = fmt.Sprintf("↗ 剩餘多 %d%%", gain)
		} else {
			ti.Label = "→"
		}
	}
	return ti
}

// PastCycle is one completed historical quota cycle.
type PastCycle struct {
	ResetAtMs        int64
	StartMs          int64
	FirstSampleMs    int64
	LastSampleMs     int64
	UsedPercent      float64 // observed rises summed
	PeakUsedPercent  float64
	ObservedFraction float64
	SpanTokens       int64
	SpanCost         float64
}

// PastWindowStrip summarizes completed cycles for one (provider, window).
type PastWindowStrip struct {
	Key          string // provider|scope|windowKey
	ProviderID   string
	WindowKey    string
	DisplayTitle string // e.g. "Claude Code · 工作階段"
	TotalCycles  int
	Cycles       []PastCycle // up to 16 newest, ordered oldest->newest for strip drawing
	PeakPercent  float64
	EverRanOut   bool
	EquivText    string // e.g. "額度 10% ≈ 15M〜130M token · $10.87〜$80.46（API 等值）"
}

// AllowanceHeatmap is the 7x24 weekday-by-hour grid of actual quota burn.
type AllowanceHeatmap struct {
	Key             string
	Title           string
	Cells           [7][24]float64 // 0=Mon..6=Sun, 0..23
	Peak            float64
	Total           float64
	UnplacedPercent float64
	ObservedDays    int
}

// QuotaLensData aggregates everything rendered in the Quota (額度) lens.
type QuotaLensData struct {
	DailyBySub  []DayBar
	DailyLegend []DaySegment
	Strips      []PastWindowStrip
	Heatmaps    []AllowanceHeatmap
}

// BuildQuotaLens computes the Quota lens data from graph, live quota, history, and window messages.
func BuildQuotaLens(
	graph *UsagePayload,
	quota *AgentUsagePayload,
	history []QuotaHistorySeries,
	windowMsgs *WindowUsage,
	selectedClients []string,
	metric ChartMetric,
	now time.Time,
) QuotaLensData {
	var out QuotaLensData
	out.DailyBySub, out.DailyLegend = buildDailyBySubscription(graph, selectedClients, metric, 14, now)

	// Map (providerId, accountScope, windowKey) -> display label from live quota payload.
	labelByKey := map[string]string{}
	labelByProvWin := map[string]string{}
	if quota != nil {
		for _, a := range quota.Agents {
			scope := ""
			if a.HistoryScope != nil {
				scope = a.HistoryScope.Scope
			}
			for _, w := range a.UniqueWindows() {
				wk := ""
				if w.PaceStatus != nil {
					wk = w.PaceStatus.WindowKey
				}
				if wk == "" {
					wk = w.CardID
				}
				lbl := LocalizeWindowLabel(w.Label)
				if scope != "" {
					labelByKey[a.ClientID+"|"+scope+"|"+wk] = lbl
				}
				labelByProvWin[a.ClientID+"|"+wk] = lbl
			}
		}
	}

	filter := makeClientFilter(selectedClients)
	var msgs []WindowMessage
	if windowMsgs != nil {
		msgs = windowMsgs.Messages
	}

	for _, ser := range history {
		if len(filter) > 0 && !filter[CanonicalClient(ser.ProviderID)] && !filter[FoldToTab(ser.ProviderID)] {
			continue
		}
		k := ser.ProviderID + "|" + ser.AccountScope + "|" + ser.WindowKey
		winLabel := labelByKey[k]
		if winLabel == "" {
			winLabel = labelByProvWin[ser.ProviderID+"|"+ser.WindowKey]
		}
		if winLabel == "" {
			winLabel = fallbackWindowKeyLabel(ser.WindowKey)
		}
		title := ClientInfo(ser.ProviderID).DisplayName + " · " + winLabel

		cycles := foldCycles(ser.Samples)
		if len(cycles) > 0 {
			strip := PastWindowStrip{
				Key:          k,
				ProviderID:   ser.ProviderID,
				WindowKey:    ser.WindowKey,
				DisplayTitle: title,
				TotalCycles:  len(cycles),
			}
			for _, cy := range cycles {
				if cy.PeakUsedPercent > strip.PeakPercent {
					strip.PeakPercent = cy.PeakUsedPercent
				}
				if cy.PeakUsedPercent >= 99.5 {
					strip.EverRanOut = true
				}
			}
			// Enrich up to 32 newest cycles with window messages attributed to this subscription.
			considered := cycles
			if len(considered) > 32 {
				considered = considered[:32]
			}
			if len(msgs) > 0 {
				attachSpanUsage(considered, msgs, ser.ProviderID)
				strip.EquivText = computeEquivalenceText(considered)
			}
			// Strip displays up to 16 newest cycles, left=oldest -> right=newest.
			n := min(len(considered), 16)
			strip.Cycles = make([]PastCycle, n)
			for i := range n {
				strip.Cycles[n-1-i] = considered[i]
			}
			out.Strips = append(out.Strips, strip)
		}

		hm := buildAllowanceHeatmap(k, title, ser.Samples)
		if hm.Total > 0 || hm.UnplacedPercent > 0 {
			out.Heatmaps = append(out.Heatmaps, hm)
		}
	}
	slices.SortStableFunc(out.Strips, func(a, b PastWindowStrip) int {
		if a.TotalCycles != b.TotalCycles {
			return cmp.Compare(b.TotalCycles, a.TotalCycles)
		}
		return strings.Compare(a.DisplayTitle, b.DisplayTitle)
	})
	return out
}

func buildDailyBySubscription(graph *UsagePayload, selectedClients []string, metric ChartMetric, days int, now time.Time) ([]DayBar, []DaySegment) {
	if graph == nil {
		return nil, nil
	}
	filter := makeClientFilter(selectedClients)
	byDate := map[string]DayBar{}
	var latest string

	for _, d := range graph.Contributions {
		segMap := map[string]*DaySegment{}
		var totalTok int64
		var totalCost float64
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
			owner := QuotaOwner(cc.Client)
			info := ClientInfo(owner)
			s := segMap[owner]
			if s == nil {
				s = &DaySegment{Key: owner, Label: info.DisplayName, Color: info.Color}
				segMap[owner] = s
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
		byDate[d.Date] = DayBar{Date: d.Date, Segments: segs, TotalTokens: totalTok, TotalCost: totalCost}
		if d.Date > latest {
			latest = d.Date
		}
	}
	if latest == "" {
		latest = now.Format("2006-01-02")
	}
	endDate, err := time.Parse("2006-01-02", latest)
	if err != nil {
		endDate = now
	}
	bars := make([]DayBar, days)
	legendMap := map[string]*DaySegment{}
	for i := range days {
		ds := endDate.AddDate(0, 0, -(days-1)+i).Format("2006-01-02")
		if b, ok := byDate[ds]; ok {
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
			bars[i] = DayBar{Date: ds}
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
		} else if a.Tokens != b.Tokens {
			return cmp.Compare(b.Tokens, a.Tokens)
		}
		return strings.Compare(a.Key, b.Key)
	})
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

func foldCycles(samples []QuotaHistorySample) []PastCycle {
	grouped := map[int64][]QuotaHistorySample{}
	for _, s := range samples {
		if s.IsActiveGroup {
			continue
		}
		grouped[s.ResetAt] = append(grouped[s.ResetAt], s)
	}
	cycles := make([]PastCycle, 0, len(grouped))
	for resetAt, grp := range grouped {
		slices.SortFunc(grp, func(a, b QuotaHistorySample) int { return cmp.Compare(a.SampledAt, b.SampledAt) })
		first, last := grp[0], grp[len(grp)-1]
		if last.DurationSeconds <= 0 {
			continue
		}
		var consumed, peak float64
		for i, s := range grp {
			if s.UsedPercent > peak {
				peak = s.UsedPercent
			}
			if i > 0 && s.UsedPercent > grp[i-1].UsedPercent {
				consumed += s.UsedPercent - grp[i-1].UsedPercent
			}
		}
		obs := clampFloat(float64(last.SampledAt-first.SampledAt)/float64(last.DurationSeconds), 0, 1)
		cycles = append(cycles, PastCycle{
			ResetAtMs:        resetAt * 1000,
			StartMs:          (resetAt - last.DurationSeconds) * 1000,
			FirstSampleMs:    first.SampledAt * 1000,
			LastSampleMs:     last.SampledAt * 1000,
			UsedPercent:      consumed,
			PeakUsedPercent:  peak,
			ObservedFraction: obs,
		})
	}
	slices.SortFunc(cycles, func(a, b PastCycle) int { return cmp.Compare(b.ResetAtMs, a.ResetAtMs) })
	return cycles
}

func attachSpanUsage(cycles []PastCycle, msgs []WindowMessage, providerID string) {
	ownerTarget := QuotaOwner(providerID)
	for i := range cycles {
		cy := &cycles[i]
		if cy.LastSampleMs <= cy.FirstSampleMs {
			continue
		}
		var tok int64
		var cost float64
		for _, m := range msgs {
			if m.Timestamp <= cy.FirstSampleMs || m.Timestamp > cy.LastSampleMs {
				continue
			}
			if QuotaOwner(m.Client) != ownerTarget {
				continue
			}
			tok = satAdd(tok, m.Tokens())
			if isFinite(m.Cost) {
				cost += m.Cost
			}
		}
		cy.SpanTokens = tok
		cy.SpanCost = cost
	}
}

func computeEquivalenceText(cycles []PastCycle) string {
	var admitted []PastCycle
	for _, cy := range cycles {
		if cy.UsedPercent >= 5 && cy.ObservedFraction >= 0.5 && (cy.SpanTokens > 0 || cy.SpanCost > 0) {
			admitted = append(admitted, cy)
		}
	}
	if len(admitted) < 3 {
		if len(admitted) == 0 {
			return ""
		}
		return fmt.Sprintf("已記錄 %d / 3 個有效時間窗，累積後顯示 API 等值估算", len(admitted))
	}
	var sumDelta, sumCost float64
	var sumTok int64
	lowTok, highTok := math.MaxFloat64, 0.0
	lowCost, highCost := math.MaxFloat64, 0.0
	priced, tokCount := 0, 0
	for _, cy := range admitted {
		sumDelta += cy.UsedPercent
		if cy.SpanCost > 0 {
			priced++
			sumCost += cy.SpanCost
			r := cy.SpanCost / cy.UsedPercent * 10
			lowCost = math.Min(lowCost, r)
			highCost = math.Max(highCost, r)
		}
		if cy.SpanTokens > 0 {
			tokCount++
			sumTok = satAdd(sumTok, cy.SpanTokens)
			r := float64(cy.SpanTokens) / cy.UsedPercent * 10
			lowTok = math.Min(lowTok, r)
			highTok = math.Max(highTok, r)
		}
	}
	if sumDelta <= 0 {
		return ""
	}
	if priced >= 3 && tokCount >= 3 {
		// If spread > 25% of pooled ratio, show range (like Syrtis Spread row).
		pooledCost := sumCost / sumDelta * 10
		pooledTok := float64(sumTok) / sumDelta * 10
		if highCost > lowCost*1.45 {
			return fmt.Sprintf("額度 10%% ≈ %s〜%s token · %s〜%s（API 等值）",
				FormatTokens(int64(math.Round(lowTok))),
				FormatTokens(int64(math.Round(highTok))),
				FormatUSD(lowCost), FormatUSD(highCost))
		}
		return fmt.Sprintf("額度 10%% ≈ %s token · %s（API 等值）",
			FormatTokens(int64(math.Round(pooledTok))), FormatUSD(pooledCost))
	}
	if tokCount >= 3 {
		return fmt.Sprintf("額度 10%% ≈ %s token", FormatTokens(int64(math.Round(float64(sumTok)/sumDelta*10))))
	}
	return ""
}

func buildAllowanceHeatmap(key, title string, samples []QuotaHistorySample) AllowanceHeatmap {
	hm := AllowanceHeatmap{Key: key, Title: title}
	const maxGapSec = 6 * 3600
	byReset := map[int64][]QuotaHistorySample{}
	days := map[string]bool{}
	for _, s := range samples {
		byReset[s.ResetAt] = append(byReset[s.ResetAt], s)
		days[time.Unix(s.SampledAt, 0).Local().Format("2006-01-02")] = true
	}
	hm.ObservedDays = len(days)

	for _, grp := range byReset {
		slices.SortFunc(grp, func(a, b QuotaHistorySample) int { return cmp.Compare(a.SampledAt, b.SampledAt) })
		for i := 1; i < len(grp); i++ {
			prev, cur := grp[i-1], grp[i]
			delta := cur.UsedPercent - prev.UsedPercent
			if delta <= 0 {
				continue
			}
			span := cur.SampledAt - prev.SampledAt
			if span <= 0 {
				continue
			}
			if span > maxGapSec {
				hm.UnplacedPercent += delta
				continue
			}
			cursor := prev.SampledAt
			for cursor < cur.SampledAt {
				lt := time.Unix(cursor, 0).Local()
				nextHour := time.Date(lt.Year(), lt.Month(), lt.Day(), lt.Hour()+1, 0, 0, 0, lt.Location()).Unix()
				if nextHour <= cursor {
					nextHour = cursor + 1
				}
				segEnd := min(nextHour, cur.SampledAt)
				wd := (int(lt.Weekday()) + 6) % 7 // Mon=0..Sun=6
				hr := lt.Hour()
				val := delta * float64(segEnd-cursor) / float64(span)
				hm.Cells[wd][hr] += val
				hm.Total += val
				if hm.Cells[wd][hr] > hm.Peak {
					hm.Peak = hm.Cells[wd][hr]
				}
				cursor = segEnd
			}
		}
	}
	return hm
}

func fallbackWindowKeyLabel(wk string) string {
	l := strings.ToLower(wk)
	switch {
	case strings.Contains(l, "session") || strings.Contains(l, "5h"):
		return "工作階段"
	case strings.Contains(l, "weekly") || strings.Contains(l, "7d"):
		return "每週"
	case strings.Contains(l, "monthly") || strings.Contains(l, "30d"):
		return "每月"
	case strings.Contains(l, "daily"):
		return "每日"
	default:
		return wk
	}
}

// FindHistorySamples matches a live quota window to its stored history samples.
func FindHistorySamples(history []QuotaHistorySeries, agent AgentUsageSnapshot, win UsageWindow) []QuotaHistorySample {
	if len(history) == 0 {
		return nil
	}
	wk := ""
	if win.PaceStatus != nil {
		wk = win.PaceStatus.WindowKey
	}
	scope := ""
	if agent.HistoryScope != nil {
		scope = agent.HistoryScope.Scope
	}
	// Exact (provider, scope, windowKey) match first.
	for _, s := range history {
		if s.ProviderID == agent.ClientID && (scope == "" || s.AccountScope == scope) && (wk != "" && s.WindowKey == wk) {
			return s.Samples
		}
	}
	return nil
}

// FormatTokens formats token counts compactly: 29.1B, 1.2M, 45.3K, 820.
func FormatTokens(n int64) string {
	if n < 0 {
		return "0"
	}
	f := float64(n)
	switch {
	case f >= 1e9:
		return trimUsage(f/1e9) + "B"
	case f >= 1e6:
		return trimUsage(f/1e6) + "M"
	case f >= 1e3:
		return trimUsage(f/1e3) + "K"
	default:
		return fmt.Sprintf("%d", n)
	}
}

// FormatRate formats tokens/min: 2.3M tok/min, 42K tok/min, 0 tok/min.
func FormatRate(v float64) string {
	if !isFinite(v) || v < 0.5 {
		return "0 tok/min"
	}
	return FormatTokens(int64(math.Round(v))) + " tok/min"
}

// FormatUSD formats a USD cost: $1,234.56, $12.34, <$0.01, $0.00.
func FormatUSD(v float64) string {
	if !isFinite(v) || v <= 0 {
		return "$0.00"
	}
	if v < 0.01 {
		return "<$0.01"
	}
	return fmt.Sprintf("$%.2f", v)
}

func trimUsage(v float64) string {
	if v >= 100 {
		return fmt.Sprintf("%.0f", v)
	}
	s := fmt.Sprintf("%.1f", v)
	return strings.TrimSuffix(s, ".0")
}
