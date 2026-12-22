// Package usage wraps Syrtis's tb_core_ffi.dll (tokscale-core) without cgo,
// providing token usage, cost and background polling.
package usage

import "math"

// TokenBreakdown splits a message or rollup into its five token classes.
type TokenBreakdown struct {
	Input      int64 `json:"input"`
	Output     int64 `json:"output"`
	CacheRead  int64 `json:"cacheRead"`
	CacheWrite int64 `json:"cacheWrite"`
	Reasoning  int64 `json:"reasoning"`
}

func (t TokenBreakdown) Total() int64 {
	return satAdd(satAdd(satAdd(satAdd(t.Input, t.Output), t.CacheRead), t.CacheWrite), t.Reasoning)
}

func satAdd(a, b int64) int64 {
	if b > 0 && a > math.MaxInt64-b {
		return math.MaxInt64
	}
	if b < 0 && a < math.MinInt64-b {
		return math.MinInt64
	}
	return a + b
}

// ProbeResult is returned by tb_probe.
type ProbeResult struct {
	OK       bool   `json:"ok"`
	Messages int64  `json:"messages"`
	Err      string `json:"err,omitempty"`
}

// DateRange holds inclusive YYYY-MM-DD endpoints.
type DateRange struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

// ExportMeta describes a graph payload's metadata.
type ExportMeta struct {
	GeneratedAt  string    `json:"generatedAt"`
	Version      string    `json:"version"`
	DateRange    DateRange `json:"dateRange"`
	PricingMode  string    `json:"pricingMode"`
	CostCoverage string    `json:"costCoverage"`
}

// DataSummary is the top-level summary inside UsagePayload.
type DataSummary struct {
	TotalTokens        int64    `json:"totalTokens"`
	TotalCost          float64  `json:"totalCost"`
	TotalDays          int      `json:"totalDays"`
	ActiveDays         int      `json:"activeDays"`
	AveragePerDay      float64  `json:"averagePerDay"`
	MaxCostInSingleDay float64  `json:"maxCostInSingleDay"`
	Clients            []string `json:"clients"`
	Models             []string `json:"models"`
}

// YearSummary describes one calendar year present in local usage logs.
type YearSummary struct {
	Year        string    `json:"year"`
	TotalTokens int64     `json:"totalTokens"`
	TotalCost   float64   `json:"totalCost"`
	Range       DateRange `json:"range"`
}

// DailyTotals aggregates one day.
type DailyTotals struct {
	Tokens   int64   `json:"tokens"`
	Cost     float64 `json:"cost"`
	Messages int     `json:"messages"`
}

// ClientContribution is one (client, provider, model) slice inside a day.
type ClientContribution struct {
	Client     string         `json:"client"`
	ModelID    string         `json:"modelId"`
	ProviderID string         `json:"providerId"`
	Tokens     TokenBreakdown `json:"tokens"`
	Cost       float64        `json:"cost"`
	Messages   int            `json:"messages"`
}

// DailyContribution is one local calendar day inside UsagePayload.
type DailyContribution struct {
	Date           string               `json:"date"`
	Totals         DailyTotals          `json:"totals"`
	Intensity      int                  `json:"intensity"`
	TokenBreakdown TokenBreakdown       `json:"tokenBreakdown"`
	Clients        []ClientContribution `json:"clients"`
	TurnsByClient  map[string]int64     `json:"turnsByClient"`
}

// UsagePayload is returned by tb_graph and tb_refresh_graph.
type UsagePayload struct {
	Meta          ExportMeta          `json:"meta"`
	Summary       DataSummary         `json:"summary"`
	Years         []YearSummary       `json:"years"`
	Contributions []DailyContribution `json:"contributions"`
}

// HourlyEntry is one "YYYY-MM-DD HH:00" bucket of tb_hourly_report.
type HourlyEntry struct {
	Hour         string   `json:"hour"`
	Clients      []string `json:"clients"`
	Models       []string `json:"models"`
	Input        int64    `json:"input"`
	Output       int64    `json:"output"`
	CacheRead    int64    `json:"cacheRead"`
	CacheWrite   int64    `json:"cacheWrite"`
	Reasoning    int64    `json:"reasoning"`
	Total        int64    `json:"total"`
	MessageCount int      `json:"messageCount"`
	TurnCount    int      `json:"turnCount"`
	Cost         float64  `json:"cost"`
}

// HourlyReport is returned by tb_hourly_report.
type HourlyReport struct {
	Entries   []HourlyEntry `json:"entries"`
	TotalCost float64       `json:"totalCost"`
}

// WindowMessage is one message inside tb_window_usage.
type WindowMessage struct {
	Timestamp   int64   `json:"timestamp"`
	Client      string  `json:"client"`
	ProviderID  string  `json:"providerId"`
	ModelID     string  `json:"modelId"`
	Input       int64   `json:"input"`
	Output      int64   `json:"output"`
	CacheRead   int64   `json:"cacheRead"`
	CacheWrite  int64   `json:"cacheWrite"`
	Reasoning   int64   `json:"reasoning"`
	Cost        float64 `json:"cost"`
	IsTurnStart bool    `json:"isTurnStart"`

	// A rollup stands for Count messages of another device, see remoteMessages.
	Rollup    bool `json:"-"`
	Count     int  `json:"-"`
	Turns     int  `json:"-"`
	Estimated bool `json:"-"` // its hour's split between models is a fit
	Unpriced  bool `json:"-"`
}

// Requests is how many messages m stands for.
func (m WindowMessage) Requests() int {
	if m.Rollup {
		return m.Count
	}
	return 1
}

func (m WindowMessage) Tokens() int64 {
	return satAdd(satAdd(satAdd(satAdd(m.Input, m.Output), m.CacheRead), m.CacheWrite), m.Reasoning)
}

// WindowUsage is returned by tb_window_usage.
type WindowUsage struct {
	Messages         []WindowMessage `json:"messages"`
	UndatedCount     int             `json:"undatedCount"`
	ProcessingTimeMs int             `json:"processingTimeMs"`
}

// RootRejection is one rejected entry from tb_set_claude_config_dirs / tb_set_extra_scan_paths.
type RootRejection struct {
	Client string `json:"client,omitempty"`
	Index  int    `json:"index"`
	Reason string `json:"reason"`
}

// RootsResult is returned by tb_set_claude_config_dirs and tb_set_extra_scan_paths.
type RootsResult struct {
	RegisteredCount int             `json:"registeredCount"`
	Rejected        []RootRejection `json:"rejected"`
	Unreadable      []RootRejection `json:"unreadable,omitempty"`
}

// ClaudeConfigDirCheck is returned by tb_validate_claude_config_dir.
type ClaudeConfigDirCheck struct {
	Reason *string `json:"reason"`
}
