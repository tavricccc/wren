package usage

import (
	"testing"
	"time"
)

func TestBuildDash(t *testing.T) {
	loc := time.FixedZone("TW", 8*3600)
	now := time.Date(2026, 12, 13, 15, 30, 0, 0, loc)
	at := func(d time.Duration) int64 { return now.Add(-d).UnixMilli() }
	msgs := []WindowMessage{
		{Timestamp: at(20 * time.Second), Client: "claude", ProviderID: "anthropic", ModelID: "claude-opus-5-5", Input: 10, Output: 90, CacheRead: 900, Cost: 0.5, IsTurnStart: true},
		{Timestamp: at(5 * time.Minute), Client: "codex", ProviderID: "openai", ModelID: "gpt-6.2-sol", Input: 100, Output: 100, Cost: 0},
		{Timestamp: at(3 * time.Hour), Client: "claude-code", ProviderID: "anthropic", ModelID: "claude-opus-5-5", Input: 1000, Output: 1000, CacheWrite: 1000, Cost: 1},
		{Timestamp: at(20 * time.Hour), Client: "codex", ProviderID: "openai", ModelID: "gpt-6.2-sol", Input: 7, Output: 7, Cost: 0.1}, // yesterday
		{Timestamp: at(-time.Minute), Client: "codex", ProviderID: "openai", ModelID: "gpt-6.2-sol", Input: 1, Cost: 0.1},              // future
	}

	d := BuildDash(msgs, nil, DashQuery{Range: RangeToday, Dim: DimModel, Metric: DashTokens, Now: now})
	if len(d.Buckets) != 24 || d.Step != time.Hour || !d.From.Equal(time.Date(2026, 12, 13, 0, 0, 0, 0, loc)) {
		t.Fatalf("today buckets: %d from %v step %v", len(d.Buckets), d.From, d.Step)
	}
	if d.Total.Requests != 3 || d.Total.Tokens != 1000+200+3000 || d.Turns != 1 {
		t.Fatalf("today totals: %+v turns %d", d.Total, d.Turns)
	}
	if len(d.Series) != 2 || d.Series[0].Label != "claude-opus-5-5" || d.Series[0].Tokens != 4000 || d.Series[1].Unpriced != 1 {
		t.Fatalf("series: %+v", d.Series)
	}
	if hit, ok := d.Series[0].CacheHit(); !ok || hit != 900.0/(1010+1000+900) {
		t.Fatalf("cache hit %v %v", hit, ok)
	}
	if got := d.Buckets[15].Cells[0].Tokens; got != 1000 { // 15:00, opus
		t.Fatalf("15:00 opus: %d", got)
	}
	if got := d.Buckets[12].Total.Tokens; got != 3000 { // 12:30
		t.Fatalf("12:00 total: %d", got)
	}
	if d.Live.Last10 != 1200 || d.Live.PerMin != 1000 || d.Live.Active != 1 || d.Live.Spark[19] != 1000 {
		t.Fatalf("live: %+v", d.Live)
	}
	if len(d.Clients) != 2 || d.Clients[0] != "claude" || d.Clients[1] != "codex" {
		t.Fatalf("clients: %v", d.Clients)
	}

	// by agent, cost first, codex only: the filter keeps the tabs
	d = BuildDash(msgs, nil, DashQuery{Range: Range7d, Dim: DimAgent, Metric: DashCost, Client: "codex", Now: now})
	if len(d.Buckets) != 28 || d.Total.Requests != 2 || len(d.Series) != 1 || d.Series[0].Client != "codex" || len(d.Clients) != 2 {
		t.Fatalf("7d codex: %+v", d)
	}

	// model · provider keeps the provider apart
	d = BuildDash(msgs, nil, DashQuery{Range: Range30d, Dim: DimModelProvider, Now: now})
	if len(d.Buckets) != 30 || d.Series[0].Sub != "anthropic" {
		t.Fatalf("30d model·provider: %+v", d.Series)
	}
}

// All time reaches back to the first message, in buckets that suit its length.
func TestBuildDashAll(t *testing.T) {
	loc := time.FixedZone("TW", 8*3600)
	now := time.Date(2026, 12, 13, 15, 30, 0, 0, loc)
	for _, c := range []struct {
		days, buckets int
		step          time.Duration
		start         time.Time
	}{
		{0, 7, StepDay, time.Date(2026, 12, 7, 0, 0, 0, 0, loc)},
		{40, 41, StepDay, time.Date(2026, 11, 3, 0, 0, 0, 0, loc)},
		{100, 15, StepWeek, time.Date(2026, 8, 31, 0, 0, 0, 0, loc)},
		{800, 27, StepMonth, time.Date(2024, 10, 1, 0, 0, 0, 0, loc)},
	} {
		first := now.AddDate(0, 0, -c.days)
		msgs := []WindowMessage{
			{Timestamp: now.UnixMilli(), Client: "claude", ModelID: "m", Input: 1},
			{Timestamp: first.UnixMilli(), Client: "claude", ModelID: "m", Input: 10},
			{Timestamp: 0, Client: "claude", ModelID: "m", Input: 100}, // no time
		}
		d := BuildDash(msgs, nil, DashQuery{Range: RangeAll, Now: now})
		if len(d.Buckets) != c.buckets || d.Step != c.step || !d.Buckets[0].Start.Equal(c.start) || !d.From.Equal(first) {
			t.Errorf("%d days: %d buckets of %v from %v, usage from %v", c.days, len(d.Buckets), d.Step, d.Buckets[0].Start, d.From)
		}
		sum := int64(0)
		for _, b := range d.Buckets {
			sum += b.Total.Tokens
		}
		if d.Total.Tokens != 11 || sum != 11 {
			t.Errorf("%d days: total %d, buckets %d", c.days, d.Total.Tokens, sum)
		}
	}
	if d := BuildDash(nil, nil, DashQuery{Range: RangeAll, Now: now}); len(d.Buckets) != 7 || len(d.Series) != 0 {
		t.Errorf("without usage: %+v", d)
	}
}
