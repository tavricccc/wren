package usage

import (
	"math"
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
	"claude":                {"Claude", "#d97757"},
	"codex":                 {"ChatGPT", "#7fd1a8"},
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

func isFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
