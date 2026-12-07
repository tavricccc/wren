package usage

import (
	"testing"
	"time"
)

func TestSmokeFFI(t *testing.T) {
	if !Available() {
		t.Skip("tb_core_ffi.dll not available")
	}
	t.Logf("loaded DLL: %s", DLLPath())

	probe, err := Probe()
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	t.Logf("Probe: ok=%v messages=%d", probe.OK, probe.Messages)

	rate, err := TokensPerMin()
	if err != nil {
		t.Fatalf("TokensPerMin: %v", err)
	}
	t.Logf("TokensPerMin: %.1f (%s)", rate, FormatRate(rate))

	graph, err := Graph("", false)
	if err != nil {
		t.Fatalf("Graph: %v", err)
	}
	t.Logf("Graph: days=%d active=%d tokens=%s cost=%s clients=%v years=%d",
		len(graph.Contributions), graph.Summary.ActiveDays,
		FormatTokens(graph.Summary.TotalTokens), FormatUSD(graph.Summary.TotalCost),
		graph.Summary.Clients, len(graph.Years))

	models, err := ModelReportFetch("")
	if err != nil {
		t.Fatalf("ModelReport: %v", err)
	}
	t.Logf("ModelReport: entries=%d totalCost=%s", len(models.Entries), FormatUSD(models.TotalCost))

	agents, err := AgentsReportFetch("", nil)
	if err != nil {
		t.Fatalf("AgentsReport: %v", err)
	}
	t.Logf("AgentsReport: entries=%d totalMessages=%d totalCost=%s", len(agents.Entries), agents.TotalMessages, FormatUSD(agents.TotalCost))

	hourly, err := HourlyReportFetch("", nil)
	if err != nil {
		t.Fatalf("HourlyReport: %v", err)
	}
	dist := BuildHourlyDistribution(hourly)
	t.Logf("HourlyReport: entries=%d peak=%02d:00 totalCost=%s", len(hourly.Entries), dist.PeakHour, FormatUSD(dist.TotalCost))

	hist, err := QuotaHistoryFetch()
	if err != nil {
		t.Fatalf("QuotaHistory: %v", err)
	}
	t.Logf("QuotaHistory: %d series", len(hist))

	reason, err := ValidateClaudeConfigDir(`relative\path`, nil)
	if err != nil {
		t.Fatalf("ValidateClaudeConfigDir: %v", err)
	}
	if reason == "" {
		t.Fatalf("expected rejection for relative path, got accepted")
	}
	t.Logf("ValidateClaudeConfigDir(relative): %s (%s)", reason, ClaudeDirReasonText(reason))
}

func TestAgentUsageTiming(t *testing.T) {
	if !Available() {
		t.Skip("tb_core_ffi.dll not available")
	}
	_ = SetAntigravityRemoteFallback(false)
	start := time.Now()
	q, err := AgentUsageFetch()
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("AgentUsageFetch: %v (%v)", err, elapsed)
	}
	t.Logf("remoteFallback=false elapsed=%v agents=%d", elapsed, len(q.Agents))
	for _, a := range q.Agents {
		t.Logf("  agent=%s source=%s windows=%d err=%q", a.ClientID, a.Source, len(a.Windows), a.Error)
	}

	// Verify last-good preservation on transient error.
	prev := &AgentUsagePayload{
		Agents: []AgentUsageSnapshot{
			{ClientID: "claude", Source: "oauth", Windows: []UsageWindow{{CardID: "session.v1", Label: "Session", RemainingPercent: 70, UsedPercent: 30}}},
		},
	}
	next := &AgentUsagePayload{
		Agents: []AgentUsageSnapshot{
			{ClientID: "claude", Source: "oauth", Error: "rate limited"},
		},
	}
	merged := mergeQuotaLastGood(prev, next)
	if len(merged.Agents) != 1 || len(merged.Agents[0].Windows) != 1 || merged.Agents[0].Windows[0].RemainingPercent != 70 {
		t.Fatalf("expected last-good window preserved, got %+v", merged)
	}
}

func TestAnalyticsAndPace(t *testing.T) {
	now := time.Date(2026, 9, 26, 15, 0, 0, 0, time.UTC)
	graph := &UsagePayload{
		Meta: ExportMeta{DateRange: DateRange{Start: "2026-09-24", End: "2026-09-26"}},
		Summary: DataSummary{
			Clients: []string{"claude", "codex"},
		},
		Contributions: []DailyContribution{
			{
				Date: "2026-09-24",
				Clients: []ClientContribution{
					{Client: "claude", ProviderID: "anthropic", ModelID: "claude-opus-5", Tokens: TokenBreakdown{Input: 1000, Output: 500}, Cost: 12.5, Messages: 5},
				},
			},
			{
				Date: "2026-09-25",
				Clients: []ClientContribution{
					{Client: "codex", ProviderID: "openai", ModelID: "gpt-5.4", Tokens: TokenBreakdown{Input: 2000, Output: 1000}, Cost: 4.0, Messages: 3},
				},
			},
			{
				Date: "2026-09-26",
				Clients: []ClientContribution{
					{Client: "claude", ProviderID: "anthropic", ModelID: "claude-sonnet-5", Tokens: TokenBreakdown{Input: 5000, Output: 1000}, Cost: 8.0, Messages: 10},
				},
			},
		},
	}

	colors := NewModelColorMap(nil, graph)
	st := ComputeStats(graph, nil, colors, now)
	if st.ActiveDays != 3 || st.Streaks.Current != 3 || st.Streaks.Longest != 3 {
		t.Fatalf("unexpected stats: %+v", st)
	}
	if st.BestDayDate != "2026-09-24" || st.TodayTokens != 6000 {
		t.Fatalf("unexpected best/today: best=%s todayTok=%d", st.BestDayDate, st.TodayTokens)
	}

	bars, legend := BuildDayBars(graph, nil, StackByModel, MetricTokens, colors, 7, now)
	if len(bars) != 7 || len(legend) != 3 {
		t.Fatalf("bars=%d legend=%d", len(bars), len(legend))
	}

	hm := BuildHeatmap(graph, nil, MetricTokens, 4, now)
	if len(hm.Cells) != 4 || len(hm.Cells[0]) != 7 {
		t.Fatalf("unexpected heatmap grid dims")
	}

	dur := int64(5 * 3600)
	win := UsageWindow{
		CardID:           "session.v1",
		Label:            "Session",
		UsedPercent:      60,
		RemainingPercent: 40,
		ResetsAt:         now.Add(2*time.Hour + 30*time.Minute).Format(time.RFC3339),
		PaceStatus: &PaceStatus{
			State:           "learningHistory",
			WindowKey:       "session",
			DurationSeconds: &dur,
		},
	}
	pace := ComputePace(win, PaceHistorical, now)
	if pace == nil || !pace.IsDeficit() || pace.EtaSeconds == nil {
		t.Fatalf("expected deficit linear pace with ETA, got %+v", pace)
	}
	if pace.Label() != "超前 10%" {
		t.Fatalf("expected 超前 10%%, got %q", pace.Label())
	}
}

func TestQuotaSwitches(t *testing.T) {
	if !Available() {
		t.Skip("tb_core_ffi.dll not available")
	}
	for _, on := range []bool{true, false} {
		if err := SetCursorQuota(on); err != nil {
			t.Fatalf("SetCursorQuota(%v): %v", on, err)
		}
		if err := SetAntigravityLocalIDE(on); err != nil {
			t.Fatalf("SetAntigravityLocalIDE(%v): %v", on, err)
		}
		if err := SetAntigravityRemoteFallback(on); err != nil {
			t.Fatalf("SetAntigravityRemoteFallback(%v): %v", on, err)
		}
	}
}
