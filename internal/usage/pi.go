package usage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
)

// piProviders names the plans pi can sign in to as the quota cards do.
var piProviders = map[string]string{
	"anthropic":       "Claude",
	"openai":          "ChatGPT",
	"openai-codex":    "ChatGPT",
	"github-copilot":  "Copilot",
	"google-ai-ultra": "Google AI Ultra",
	"kimi-coding":     "Kimi",
	"meta":            "Muse",
	"xai":             "Grok",
}

// PiSubscriptions lists the plans pi is signed in to. Pi has no limits of its
// own: it spends those of the plans behind it. Nil when pi has none.
func PiSubscriptions() []string {
	dir := os.Getenv("PI_CODING_AGENT_DIR")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil
		}
		dir = filepath.Join(home, ".pi", "agent")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "auth.json"))
	if err != nil {
		return nil // pi is not installed, or never signed in
	}
	return piSubscriptions(raw)
}

// piSubscriptions reads the providers signed in by OAuth from pi's auth.json.
func piSubscriptions(raw []byte) []string {
	var entries map[string]struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(raw, &entries) != nil {
		return nil
	}
	var out []string
	for id, e := range entries {
		// OpenRouter signs in by OAuth but bills by use: not a plan
		if e.Type != "oauth" || id == "openrouter" {
			continue
		}
		name := piProviders[id]
		if name == "" {
			name = id
		}
		out = append(out, name)
	}
	slices.Sort(out)
	return slices.Compact(out)
}
