package usage

import (
	"cmp"
	"slices"
	"sort"
	"strings"
	"time"
)

// The usage dashboard reads the message log (tb_window_usage): every
// message with its time, agent, provider, model, tokens and cost. From it
// come the totals of a period, its series by one dimension, the period in
// buckets for the chart, and the last ten minutes.

// DashRange is the dashboard's period.
type DashRange int

const (
	RangeToday DashRange = iota // since midnight, by hour
	Range7d                     // the last 7 days, by 6 hours
	Range30d                    // the last 30 days, by day
	RangeAll                    // since the first message, by day, week or month

	dashRanges // how many there are
)

// ValidRange is r, or today for a period there is not.
func ValidRange(r int) int {
	if r < 0 || r >= int(dashRanges) {
		return int(RangeToday)
	}
	return r
}

// DashDim is what the series split the usage by.
type DashDim int

const (
	DimModel DashDim = iota
	DimModelProvider
	DimProvider
	DimAgent
)

// DashMetric is what the chart and the series' order measure.
type DashMetric int

const (
	DashTokens DashMetric = iota
	DashCost
	DashRequests
)

// DashCell is usage in one bucket, of one series or all.
type DashCell struct {
	Tokens   int64
	Cost     float64
	Requests int
}

// Value is the cell's measure of m.
func (c DashCell) Value(m DashMetric) float64 {
	switch m {
	case DashCost:
		return c.Cost
	case DashRequests:
		return float64(c.Requests)
	}
	return float64(c.Tokens)
}

func (c *DashCell) add(m WindowMessage) {
	c.Tokens = satAdd(c.Tokens, m.Tokens())
	if isFinite(m.Cost) && m.Cost > 0 {
		c.Cost += m.Cost
	}
	c.Requests += m.Requests()
}

// DashSeries is one model, provider or agent over the period.
type DashSeries struct {
	Key    string
	Label  string
	Sub    string // the provider, for a model · provider series
	Client string // the agent's tab, for an agent series (its icon)
	DashCell
	Input, Output, CacheRead, CacheWrite, Reasoning int64
	Unpriced                                        int // messages with tokens and no price
}

func (s *DashSeries) add(m WindowMessage) {
	s.DashCell.add(m)
	s.Input = satAdd(s.Input, m.Input)
	s.Output = satAdd(s.Output, m.Output)
	s.CacheRead = satAdd(s.CacheRead, m.CacheRead)
	s.CacheWrite = satAdd(s.CacheWrite, m.CacheWrite)
	s.Reasoning = satAdd(s.Reasoning, m.Reasoning)
	if m.Rollup {
		if m.Unpriced && m.Tokens() > 0 {
			s.Unpriced += m.Count
		}
	} else if (!isFinite(m.Cost) || m.Cost <= 0) && m.Tokens() > 0 {
		s.Unpriced++
	}
}

// CacheHit is the share of prompt tokens read from the cache; ok is false
// when no prompt tokens were counted.
func (s DashSeries) CacheHit() (hit float64, ok bool) {
	prompt := float64(s.Input) + float64(s.CacheRead) + float64(s.CacheWrite)
	if prompt <= 0 {
		return 0, false
	}
	return float64(s.CacheRead) / prompt, true
}

// DashBucket is one bar of the chart: Cells by series, and their sum.
type DashBucket struct {
	Start time.Time
	Cells []DashCell
	Total DashCell
}

// DashLive is the last ten minutes.
type DashLive struct {
	PerMin float64   // tokens in the last minute
	Last10 int64     // tokens in the last ten minutes
	Spark  []float64 // tokens per 30 seconds, oldest first
	Active int       // agents with a message in the last two minutes
}

// Dash is the dashboard of one period.
type Dash struct {
	Range    DashRange
	From, To time.Time
	Step     time.Duration // a bucket's length; about that for a month
	Series   []DashSeries  // by the metric, most first
	Buckets  []DashBucket
	Total    DashSeries
	Turns    int      // messages that start a turn
	Agents   int      // agents with usage
	Models   int      // models with usage
	Clients  []string // the agents' tabs in the period, whatever the filter
	Live     DashLive

	Estimated bool // some buckets' split into series is a fit, see remoteMessages
}

// DashQuery asks for a dashboard.
type DashQuery struct {
	Range  DashRange
	Dim    DashDim
	Metric DashMetric
	Client string // a client tab, or "" for all
	Now    time.Time
}

// The buckets' lengths from a day up.
const (
	StepDay   = 24 * time.Hour
	StepWeek  = 7 * StepDay
	StepMonth = 30 * StepDay // stands for a calendar month
)

// firstMessage is when the oldest message until now was.
func firstMessage(msgs []WindowMessage, now time.Time) time.Time {
	first := now.UnixMilli()
	for _, m := range msgs {
		if m.Timestamp > 0 {
			first = min(first, m.Timestamp)
		}
	}
	return time.UnixMilli(first).In(now.Location())
}

// allBuckets cover from first's day to now's: by day for two months, by week
// for a year and by month beyond, and at least a week of days.
func allBuckets(first, now time.Time) ([]time.Time, time.Duration) {
	day := func(t time.Time, d int) time.Time {
		return time.Date(t.Year(), t.Month(), t.Day()+d, 0, 0, 0, 0, now.Location())
	}
	start, step := day(first, 0), StepDay
	next := func(t time.Time) time.Time { return day(t, 1) }
	switch {
	case start.After(day(now, -6)):
		start = day(now, -6)
	case start.Before(day(now, -366)):
		start, step = time.Date(first.Year(), first.Month(), 1, 0, 0, 0, 0, now.Location()), StepMonth
		next = func(t time.Time) time.Time { return t.AddDate(0, 1, 0) }
	case start.Before(day(now, -61)):
		start, step = day(start, -(int(start.Weekday())+6)%7), StepWeek // from a Monday
		next = func(t time.Time) time.Time { return day(t, 7) }
	}
	var starts []time.Time
	for t := start; !t.After(now); t = next(t) {
		starts = append(starts, t)
	}
	return starts, step
}

// dashBuckets are the starts of a period's buckets, and their length. first
// is when the usage began, for RangeAll.
func dashBuckets(r DashRange, first, now time.Time) ([]time.Time, time.Duration) {
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	var starts []time.Time
	switch r {
	case RangeAll:
		return allBuckets(first, now)
	case Range7d:
		for d := -6; d <= 0; d++ {
			day := midnight.AddDate(0, 0, d)
			for h := 0; h < 24; h += 6 {
				starts = append(starts, day.Add(time.Duration(h)*time.Hour))
			}
		}
		return starts, 6 * time.Hour
	case Range30d:
		for d := -29; d <= 0; d++ {
			starts = append(starts, midnight.AddDate(0, 0, d))
		}
		return starts, StepDay
	}
	for h := range 24 {
		starts = append(starts, midnight.Add(time.Duration(h)*time.Hour))
	}
	return starts, time.Hour
}

// dashKey is a message's series under dim.
func dashKey(m WindowMessage, dim DashDim) (key, label, sub, client string) {
	model := GroupModelID(m.ModelID)
	if model == "" {
		model = "unknown"
	}
	prov := m.ProviderID
	if prov == "" {
		prov = "unknown"
	}
	switch dim {
	case DimModelProvider:
		return model + "\x00" + prov, model, prov, ""
	case DimProvider:
		return prov, prov, "", ""
	case DimAgent:
		tab := FoldToTab(m.Client)
		return tab, TabLabel(tab), "", tab
	}
	return model, model, "", ""
}

// BuildDash folds the messages (msgs) into the dashboard q asks for. live, the newest messages, gives the last ten
// minutes when it has any; msgs does otherwise.
func BuildDash(msgs, live []WindowMessage, q DashQuery) Dash {
	first := q.Now
	if q.Range == RangeAll {
		first = firstMessage(msgs, q.Now)
	}
	starts, step := dashBuckets(q.Range, first, q.Now)
	d := Dash{Range: q.Range, From: starts[0], To: q.Now, Step: step}
	if q.Range == RangeAll {
		d.From = first // the first bucket may begin before
	}
	fromMs, toMs := d.From.UnixMilli(), q.Now.UnixMilli()

	tabs := map[string]bool{}
	agents, models := map[string]bool{}, map[string]bool{}
	index := map[string]int{}
	type hit struct {
		series, bucket int
		m              WindowMessage
	}
	var hits []hit
	for _, m := range msgs {
		if m.Timestamp < fromMs || m.Timestamp > toMs {
			continue
		}
		tab := FoldToTab(m.Client)
		tabs[tab] = true
		if q.Client != "" && tab != q.Client {
			continue
		}
		t := time.UnixMilli(m.Timestamp).In(q.Now.Location())
		b := sort.Search(len(starts), func(i int) bool { return starts[i].After(t) }) - 1
		if b < 0 {
			continue
		}
		key, label, sub, client := dashKey(m, q.Dim)
		i, ok := index[key]
		if !ok {
			i = len(d.Series)
			index[key] = i
			d.Series = append(d.Series, DashSeries{Key: key, Label: label, Sub: sub, Client: client})
		}
		d.Series[i].add(m)
		d.Total.add(m)
		if m.IsTurnStart {
			d.Turns++
		}
		d.Turns += m.Turns
		// buckets of a day or more hold whole days, whose split is exact
		d.Estimated = d.Estimated || m.Estimated && step < StepDay
		agents[tab] = true
		models[GroupModelID(m.ModelID)] = true
		hits = append(hits, hit{i, b, m})
	}
	d.Agents, d.Models = len(agents), len(models)

	// the series by the metric, most first; the buckets' cells in that order
	order := make([]int, len(d.Series))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		va, vb := d.Series[a].Value(q.Metric), d.Series[b].Value(q.Metric)
		if va != vb {
			return cmp.Compare(vb, va)
		}
		return strings.Compare(d.Series[a].Key, d.Series[b].Key)
	})
	rank := make([]int, len(order))
	sorted := make([]DashSeries, len(order))
	for r, i := range order {
		rank[i] = r
		sorted[r] = d.Series[i]
	}
	d.Series = sorted

	d.Buckets = make([]DashBucket, len(starts))
	for i, s := range starts {
		d.Buckets[i] = DashBucket{Start: s, Cells: make([]DashCell, len(d.Series))}
	}
	for _, h := range hits {
		b := &d.Buckets[h.bucket]
		b.Cells[rank[h.series]].add(h.m)
		b.Total.add(h.m)
	}

	for t := range tabs {
		d.Clients = append(d.Clients, t)
	}
	sortTabs(d.Clients)

	src := live
	if len(src) == 0 {
		src = msgs
	}
	d.Live = buildLive(src, q.Client, q.Now)
	return d
}

func buildLive(msgs []WindowMessage, client string, now time.Time) DashLive {
	const slots, slot = 20, 30 * time.Second
	l := DashLive{Spark: make([]float64, slots)}
	nowMs := now.UnixMilli()
	active := map[string]bool{}
	for _, m := range msgs {
		age := time.Duration(nowMs-m.Timestamp) * time.Millisecond
		if m.Rollup || age < 0 || age >= slots*slot {
			continue
		}
		tab := FoldToTab(m.Client)
		if client != "" && tab != client {
			continue
		}
		tok := m.Tokens()
		l.Last10 = satAdd(l.Last10, tok)
		l.Spark[slots-1-int(age/slot)] += float64(tok)
		if age < time.Minute {
			l.PerMin += float64(tok)
		}
		if age < 2*time.Minute {
			active[tab] = true
		}
	}
	l.Active = len(active)
	return l
}

// sortTabs orders client tabs as the popup's are.
func sortTabs(tabs []string) {
	pos := func(id string) int {
		if i := slices.Index(clientOrder, id); i >= 0 {
			return i
		}
		return len(clientOrder)
	}
	slices.SortStableFunc(tabs, func(a, b string) int {
		if pa, pb := pos(a), pos(b); pa != pb {
			return pa - pb
		}
		return strings.Compare(a, b)
	})
}
