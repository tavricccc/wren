package usage

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// ClientStyle holds display metadata for one coding agent client.
type ClientStyle struct {
	ID          string
	DisplayName string
	ShortName   string
	Color       string // #rrggbb
}

var clientTable = map[string]struct {
	display string
	color   string
}{
	"claude":                {"Claude Code", "#d97757"},
	"codex":                 {"Codex", "#7fd1a8"},
	"antigravity":           {"Antigravity", "#5aa9ff"},
	"antigravity-cli":       {"Antigravity CLI", "#6366f1"},
	"antigravity-extension": {"Antigravity Extension", "#0369a1"},
	"opencode":              {"OpenCode", "#9b8cff"},
	"cursor":                {"Cursor", "#0ea5e9"},
	"gemini":                {"Gemini CLI", "#60a5fa"},
	"copilot":               {"Copilot", "#64748b"},
	"grok":                  {"Grok Build", "#8b949e"},
	"grok-bot":              {"Grok Bot", "#6e7681"},
	"amp":                   {"Amp", "#10b981"},
	"droid":                 {"Droid", "#22c55e"},
	"hermes":                {"Hermes", "#a78bfa"},
	"pi":                    {"Pi", "#f472b6"},
	"kimi":                  {"Kimi", "#fbbf24"},
	"qwen":                  {"Qwen CLI", "#7c3aed"},
	"roocode":               {"Roo Code", "#ef4444"},
	"kilocode":              {"KiloCode", "#f97316"},
	"kilo":                  {"Kilo CLI", "#f59e0b"},
	"mux":                   {"Mux", "#06b6d4"},
	"crush":                 {"Crush", "#ec4899"},
	"goose":                 {"Goose", "#14b8a6"},
	"codebuff":              {"Codebuff", "#8b5cf6"},
	"zed":                   {"Zed", "#3b82f6"},
	"kiro":                  {"Kiro", "#9046ff"},
	"trae":                  {"Trae", "#ef4444"},
	"warp":                  {"Warp", "#01a4ff"},
	"cline":                 {"Cline", "#5b8def"},
	"openclaw":              {"OpenClaw", "#dc2626"},
	"jcode":                 {"Jcode", "#84cc16"},
	"micode":                {"MiMo Code", "#fb923c"},
	"gjc":                   {"gjc", "#e11d48"},
	"junie":                 {"Junie", "#6b7280"},
	"zcode":                 {"ZCode", "#3b5bdb"},
	"augment":               {"Augment Code", "#9333ea"},
	"hindsight":             {"Hindsight", "#0891b2"},
	"muse":                  {"Muse Code", "#0064e0"},
	"reasonix":              {"Reasonix", "#808000"},
	"kimchi":                {"Kimchi", "#b91c1c"},
	"senpi":                 {"Senpi", "#2f6f63"},
	"omp":                   {"Oh My Pi", "#d946ef"},
	"dsh":                   {"DeepSeek Harness", "#4d6bfe"},
}

var tabGroups = map[string]struct {
	members []string
	label   string
}{
	"antigravity": {[]string{"antigravity", "antigravity-cli", "antigravity-extension"}, "Antigravity"},
	"grok":        {[]string{"grok", "grok-bot"}, "Grok"},
}

var memberToTab = func() map[string]string {
	m := make(map[string]string)
	for tab, g := range tabGroups {
		for _, mem := range g.members {
			m[mem] = tab
		}
	}
	return m
}()

// CanonicalClient normalizes raw trace client aliases to registry IDs.
func CanonicalClient(id string) string {
	switch id {
	case "claude-code":
		return "claude"
	case "codex-cli":
		return "codex"
	case "gemini-cli":
		return "gemini"
	default:
		return id
	}
}

// FoldToTab maps a client ID to its grouped tab ID (e.g. antigravity-cli -> antigravity).
func FoldToTab(id string) string {
	id = CanonicalClient(id)
	if t, ok := memberToTab[id]; ok {
		return t
	}
	return id
}

// TabMembers returns all underlying client IDs represented by a client tab.
func TabMembers(tabID string) []string {
	if g, ok := tabGroups[tabID]; ok {
		return g.members
	}
	return []string{tabID}
}

// QuotaOwner returns the subscription/quota client ID that owns a client's usage.
func QuotaOwner(id string) string {
	id = CanonicalClient(id)
	switch id {
	case "antigravity-cli", "antigravity-extension":
		return "antigravity"
	default:
		return id
	}
}

// ClientInfo returns display metadata for a client ID.
func ClientInfo(id string) ClientStyle {
	id = CanonicalClient(id)
	if e, ok := clientTable[id]; ok {
		short := e.display
		for _, suf := range []string{" CLI", " Code", " IDE"} {
			if strings.HasSuffix(short, suf) {
				cand := strings.TrimSuffix(short, suf)
				if cand != "Antigravity" { // keep Antigravity CLI distinct
					short = cand
				}
				break
			}
		}
		return ClientStyle{ID: id, DisplayName: e.display, ShortName: short, Color: e.color}
	}
	name := id
	if len(name) > 0 {
		name = strings.ToUpper(name[:1]) + name[1:]
	}
	return ClientStyle{ID: id, DisplayName: name, ShortName: name, Color: "#8b949e"}
}

// TabLabel returns the short label shown on client filter tabs.
func TabLabel(tabID string) string {
	if g, ok := tabGroups[tabID]; ok {
		return g.label
	}
	return ClientInfo(tabID).ShortName
}

// IconID returns the canonical asset icon key for a client ID.
func IconID(clientID string) string {
	id := CanonicalClient(clientID)
	switch id {
	case "antigravity-cli", "antigravity-extension":
		return "antigravity"
	case "kilo":
		return "kilocode"
	case "grok-bot":
		return "grok"
	default:
		return id
	}
}

// Preferred order of client tabs so familiar agents stay stable on the left.
var clientOrder = []string{
	"claude", "codex", "antigravity", "opencode", "cursor", "gemini", "copilot", "grok",
	"kiro", "amp", "kimi", "pi", "cline", "roocode", "kilocode", "zed", "warp",
}

// BuildClientTabs produces the deduplicated, ordered list of client tab IDs
// from present usage clients and configured quota snapshots.
func BuildClientTabs(graph *UsagePayload, quota *AgentUsagePayload) []string {
	seen := map[string]bool{}
	var raw []string
	add := func(id string) {
		tab := FoldToTab(id)
		if tab == "" || seen[tab] {
			return
		}
		seen[tab] = true
		raw = append(raw, tab)
	}
	if graph != nil {
		for _, c := range graph.Summary.Clients {
			add(c)
		}
		for _, d := range graph.Contributions {
			for _, cc := range d.Clients {
				if cc.Tokens.Total() > 0 || cc.Cost > 0 || cc.Messages > 0 {
					add(cc.Client)
				}
			}
		}
	}
	if quota != nil {
		for _, a := range quota.Agents {
			if !a.IsSetupPlaceholder() && (len(a.Windows) > 0 || a.Error != "") {
				add(a.ClientID)
			}
		}
	}
	orderPos := func(id string) int {
		if i := slices.Index(clientOrder, id); i >= 0 {
			return i
		}
		return len(clientOrder)
	}
	slices.SortStableFunc(raw, func(a, b string) int {
		pa, pb := orderPos(a), orderPos(b)
		if pa != pb {
			return pa - pb
		}
		return strings.Compare(a, b)
	})
	return raw
}

// Model display grouping (mirrors tokscale-core / TokenBar.Core ModelGrouping).
var geminiFolds = map[string]string{
	"gemini-4-argon-c":           "gemini-4-argon",
	"gemini-4-argon-trial":       "gemini-4-argon",
	"gemini-3.5-flash-high":      "gemini-3.5-flash",
	"gemini-3.5-flash-medium":    "gemini-3.5-flash",
	"gemini-3.5-flash-low":       "gemini-3.5-flash",
	"gemini-3.5-flash-extra-low": "gemini-3.5-flash",
}

// GroupModelID folds presentation-only suffixes (e.g. grok-4.6-build -> grok-4.6).
func GroupModelID(id string) string {
	if bare, ok := geminiFolds[id]; ok {
		return bare
	}
	if len(id) > len("grok--build") && strings.HasPrefix(id, "grok-") && strings.HasSuffix(id, "-build") {
		ver := id[len("grok-") : len(id)-len("-build")]
		ok := true
		for _, part := range strings.Split(ver, ".") {
			if part == "" {
				ok = false
				break
			}
			for i := range len(part) {
				if part[i] < '0' || part[i] > '9' {
					ok = false
					break
				}
			}
		}
		if ok {
			return "grok-" + ver
		}
	}
	return id
}

// ProviderBaseColors are rank-0 base colors per model family (Syrtis palette).
var ProviderBaseColors = map[string]string{
	"anthropic": "#da7756",
	"openai":    "#4c8dff",
	"google":    "#14b8cf",
	"cursor":    "#a855f7",
	"deepseek":  "#5c7cfa",
	"xai":       "#64748b",
	"meta":      "#3b82f6",
	"mistral":   "#f97316",
	"unknown":   "#8b949e",
}

var shadeFactors = []float64{0.0, 0.12, 0.24, 0.36, 0.48, 0.58, 0.68}

// ProviderColorKey infers the color family from provider ID and model name.
func ProviderColorKey(providerID, modelID string) string {
	p := strings.ToLower(providerID)
	if p != "" && !strings.Contains(p, ", ") {
		switch {
		case strings.Contains(p, "anthropic"):
			return "anthropic"
		case strings.Contains(p, "openai"):
			return "openai"
		case strings.Contains(p, "google") || strings.Contains(p, "gemini"):
			return "google"
		case strings.Contains(p, "deepseek"):
			return "deepseek"
		case strings.Contains(p, "xai") || strings.Contains(p, "grok"):
			return "xai"
		case strings.Contains(p, "meta") || strings.Contains(p, "llama"):
			return "meta"
		case strings.Contains(p, "mistral"):
			return "mistral"
		case strings.Contains(p, "cursor"):
			return "cursor"
		}
		if _, ok := ProviderBaseColors[p]; ok {
			return p
		}
	}
	m := strings.ToLower(modelID)
	switch {
	case strings.Contains(m, "claude") || strings.Contains(m, "sonnet") || strings.Contains(m, "opus") || strings.Contains(m, "haiku") || strings.Contains(m, "fable"):
		return "anthropic"
	case strings.Contains(m, "gpt") || strings.HasPrefix(m, "o1") || strings.HasPrefix(m, "o3") || strings.HasPrefix(m, "o4") || strings.Contains(m, "codex"):
		return "openai"
	case strings.Contains(m, "gemini"):
		return "google"
	case strings.Contains(m, "deepseek"):
		return "deepseek"
	case strings.Contains(m, "grok"):
		return "xai"
	case strings.Contains(m, "llama"):
		return "meta"
	case strings.Contains(m, "mistral") || strings.Contains(m, "mixtral"):
		return "mistral"
	case m == "auto" || strings.Contains(m, "cursor") || strings.Contains(m, "composer"):
		return "cursor"
	default:
		return "unknown"
	}
}

func shadeHex(hex string, rank int) string {
	s := strings.TrimPrefix(hex, "#")
	if len(s) != 6 {
		return hex
	}
	rv, err1 := strconv.ParseInt(s[0:2], 16, 32)
	gv, err2 := strconv.ParseInt(s[2:4], 16, 32)
	bv, err3 := strconv.ParseInt(s[4:6], 16, 32)
	if err1 != nil || err2 != nil || err3 != nil {
		return hex
	}
	f := shadeFactors[min(max(rank, 0), len(shadeFactors)-1)]
	lerp := func(c int64) int { return int(math.Round(float64(c) + (255.0-float64(c))*f)) }
	return fmt.Sprintf("#%02x%02x%02x", lerp(rv), lerp(gv), lerp(bv))
}

// ModelColorMap assigns stable, harmonious shades to models ranked by cost within each provider.
type ModelColorMap struct {
	colors map[string]string
}

// NewModelColorMap builds a ModelColorMap from a ModelReport and/or UsagePayload.
func NewModelColorMap(models *ModelReport, graph *UsagePayload) *ModelColorMap {
	byProv := map[string]map[string]float64{}
	add := func(prov, model string, cost float64) {
		if !isFinite(cost) {
			cost = 0
		}
		pk := ProviderColorKey(prov, model)
		gm := GroupModelID(model)
		if byProv[pk] == nil {
			byProv[pk] = map[string]float64{}
		}
		byProv[pk][gm] += cost
	}
	if models != nil {
		for _, e := range models.Entries {
			add(e.Provider, e.Model, e.Cost)
		}
	}
	if graph != nil {
		for _, d := range graph.Contributions {
			for _, cc := range d.Clients {
				pk := ProviderColorKey(cc.ProviderID, cc.ModelID)
				gm := GroupModelID(cc.ModelID)
				if byProv[pk] == nil {
					byProv[pk] = map[string]float64{}
				}
				if _, exists := byProv[pk][gm]; !exists {
					byProv[pk][gm] = cc.Cost
				}
			}
		}
	}
	m := &ModelColorMap{colors: make(map[string]string)}
	type pair struct {
		model string
		cost  float64
	}
	for pk, mods := range byProv {
		base := ProviderBaseColors[pk]
		if base == "" {
			base = ProviderBaseColors["unknown"]
		}
		ranked := make([]pair, 0, len(mods))
		for mod, c := range mods {
			ranked = append(ranked, pair{mod, c})
		}
		slices.SortFunc(ranked, func(a, b pair) int {
			if a.cost != b.cost {
				if a.cost > b.cost {
					return -1
				}
				return 1
			}
			return strings.Compare(a.model, b.model)
		})
		for rank, p := range ranked {
			m.colors[pk+" "+p.model] = shadeHex(base, rank)
		}
	}
	return m
}

// Color returns the hex color for (providerID, modelID).
func (m *ModelColorMap) Color(providerID, modelID string) string {
	pk := ProviderColorKey(providerID, modelID)
	if m != nil {
		if hit, ok := m.colors[pk+" "+GroupModelID(modelID)]; ok {
			return hit
		}
	}
	base := ProviderBaseColors[pk]
	if base == "" {
		base = ProviderBaseColors["unknown"]
	}
	return base
}

func isFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
