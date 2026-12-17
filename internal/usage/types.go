// Package usage wraps Syrtis's tb_core_ffi.dll (tokscale-core) without cgo,
// providing token usage, cost, quota, pace forecasts, and background polling.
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

func (t TokenBreakdown) ExCacheRead() int64 {
	return satAdd(satAdd(satAdd(t.Input, t.Output), t.CacheWrite), t.Reasoning)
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

// TokensPerMinPayload is returned by tb_tokens_per_min.
type TokensPerMinPayload struct {
	TokensPerMin float64 `json:"tokensPerMin"`
}

// TraceBucket is one entry from tb_usage_trace.
type TraceBucket struct {
	Client       string  `json:"client"`
	Agent        string  `json:"agent"`
	Model        string  `json:"model"`
	Tokens       int64   `json:"tokens"`
	Messages     int     `json:"messages"`
	TokensPerMin float64 `json:"tokens_per_min"`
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

// ModelEntry is one row of tb_model_report.
type ModelEntry struct {
	Client        string   `json:"client"`
	Model         string   `json:"model"`
	Provider      string   `json:"provider"`
	Input         int64    `json:"input"`
	Output        int64    `json:"output"`
	CacheRead     int64    `json:"cacheRead"`
	CacheWrite    int64    `json:"cacheWrite"`
	Reasoning     int64    `json:"reasoning"`
	Total         int64    `json:"total"`
	MessageCount  int      `json:"messageCount"`
	Cost          float64  `json:"cost"`
	MsPer1kTokens *float64 `json:"msPer1kTokens,omitempty"`
	CostEstimate  *float64 `json:"costEstimate,omitempty"`
}

// ModelReport is returned by tb_model_report.
type ModelReport struct {
	Entries          []ModelEntry `json:"entries"`
	TotalInput       int64        `json:"totalInput"`
	TotalOutput      int64        `json:"totalOutput"`
	TotalCacheRead   int64        `json:"totalCacheRead"`
	TotalCacheWrite  int64        `json:"totalCacheWrite"`
	TotalMessages    int          `json:"totalMessages"`
	TotalCost        float64      `json:"totalCost"`
	PricingUpdatedAt *uint64      `json:"pricingUpdatedAt,omitempty"`
}

// AgentEntry is one sub-agent row of tb_agents_report.
type AgentEntry struct {
	Agent      string   `json:"agent"`
	Clients    []string `json:"clients"`
	Input      int64    `json:"input"`
	Output     int64    `json:"output"`
	CacheRead  int64    `json:"cacheRead"`
	CacheWrite int64    `json:"cacheWrite"`
	Reasoning  int64    `json:"reasoning"`
	Total      int64    `json:"total"`
	Cost       float64  `json:"cost"`
	Messages   int      `json:"messages"`
}

// AgentsReport is returned by tb_agents_report.
type AgentsReport struct {
	Entries       []AgentEntry `json:"entries"`
	TotalCost     float64      `json:"totalCost"`
	TotalMessages int          `json:"totalMessages"`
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

// AgentIdentity identifies the logged-in account on a quota card.
type AgentIdentity struct {
	Email string `json:"email,omitempty"`
	Plan  string `json:"plan,omitempty"`
}

// AccountScopeStatus carries either Scope or Error.
type AccountScopeStatus struct {
	Scope string `json:"scope,omitempty"`
	Error string `json:"error,omitempty"`
}

// HistoricalPace is the Rust-computed historical quota forecast.
type HistoricalPace struct {
	ExpectedUsedPercent float64  `json:"expectedUsedPercent"`
	EtaSeconds          *float64 `json:"etaSeconds,omitempty"`
	WillLastToReset     bool     `json:"willLastToReset"`
	RunOutProbability   *float64 `json:"runOutProbability,omitempty"`
}

// PaceStatus describes the pace-learning state of a quota window.
type PaceStatus struct {
	State           string `json:"state"` // learningDuration, learningHistory, available, unavailable
	WindowKey       string `json:"windowKey,omitempty"`
	DurationSeconds *int64 `json:"durationSeconds,omitempty"`
	DurationSource  string `json:"durationSource,omitempty"`
	CompleteCycles  int64  `json:"completeCycles"`
	Reason          string `json:"reason,omitempty"`
}

// UsageWindow is one quota bar inside an AgentUsageSnapshot.
type UsageWindow struct {
	CardID           string          `json:"cardId"`
	Label            string          `json:"label"`
	UsedPercent      float64         `json:"usedPercent"`
	RemainingPercent float64         `json:"remainingPercent"`
	ResetsAt         string          `json:"resetsAt,omitempty"`
	ResetText        string          `json:"resetText,omitempty"`
	WindowMinutes    *int64          `json:"windowMinutes,omitempty"`
	PaceStatus       *PaceStatus     `json:"paceStatus,omitempty"`
	HistoricalPace   *HistoricalPace `json:"historicalPace,omitempty"`
	ModelScope       string          `json:"modelScope,omitempty"`
}

// DurationSeconds returns the authoritative window length in seconds, or 0.
func (w UsageWindow) DurationSeconds() int64 {
	if w.PaceStatus != nil && w.PaceStatus.DurationSeconds != nil && *w.PaceStatus.DurationSeconds > 0 {
		return *w.PaceStatus.DurationSeconds
	}
	if w.WindowMinutes != nil && *w.WindowMinutes > 0 {
		return *w.WindowMinutes * 60
	}
	return 0
}

// CreditsSnapshot holds optional credits remaining info.
type CreditsSnapshot struct {
	Unlimited bool     `json:"unlimited"`
	Remaining *float64 `json:"remaining,omitempty"`
}

// AgentUsageSnapshot is one OAuth quota card.
type AgentUsageSnapshot struct {
	ClientID       string              `json:"clientId"`
	Source         string              `json:"source"`
	UpdatedAt      string              `json:"updatedAt"`
	Windows        []UsageWindow       `json:"windows"`
	Identity       *AgentIdentity      `json:"identity,omitempty"`
	Credits        *CreditsSnapshot    `json:"credits,omitempty"`
	Error          string              `json:"error,omitempty"`
	AccountScope   *AccountScopeStatus `json:"accountScope,omitempty"`
	HistoryScope   *AccountScopeStatus `json:"historyScope,omitempty"`
	AccountKey     string              `json:"accountKey,omitempty"`
	AgyLoginMarker string              `json:"agyLoginMarker,omitempty"`
}

// IsSetupPlaceholder reports whether this card is only a prompt to sign in.
func (a AgentUsageSnapshot) IsSetupPlaceholder() bool {
	return a.Source == "unconfigured" || a.Source == "keychain-consent" || a.Source == "keychain-denied"
}

// UniqueWindows deduplicates windows by CardID preserving order.
func (a AgentUsageSnapshot) UniqueWindows() []UsageWindow {
	if len(a.Windows) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(a.Windows))
	out := make([]UsageWindow, 0, len(a.Windows))
	for _, w := range a.Windows {
		k := w.CardID
		if k == "" {
			k = w.Label
		}
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, w)
	}
	return out
}

// AgentUsagePayload is returned by tb_agent_usage.
type AgentUsagePayload struct {
	GeneratedAt           string               `json:"generatedAt"`
	PublicationGeneration *uint64              `json:"publicationGeneration,omitempty"`
	Agents                []AgentUsageSnapshot `json:"agents"`
	OpencodeSubscriptions []string             `json:"opencodeSubscriptions,omitempty"`
}

// QuotaHistorySample is one stored sample from tb_quota_history.
type QuotaHistorySample struct {
	ResetAt         int64   `json:"resetAt"`
	DurationSeconds int64   `json:"durationSeconds"`
	DurationSource  string  `json:"durationSource"`
	UsedPercent     float64 `json:"usedPercent"`
	SampledAt       int64   `json:"sampledAt"`
	Origin          string  `json:"origin"`
	IsActiveGroup   bool    `json:"isActiveGroup"`
}

// QuotaHistorySeries is one series from tb_quota_history.
type QuotaHistorySeries struct {
	ProviderID   string               `json:"providerId"`
	AccountScope string               `json:"accountScope"`
	WindowKey    string               `json:"windowKey"`
	Samples      []QuotaHistorySample `json:"samples"`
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
