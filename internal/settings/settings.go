// Package settings keeps Wren's preferences in %APPDATA%\Wren\settings.json.
package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// ExtraDir is one client:path entry for TOKSCALE_EXTRA_DIRS.
type ExtraDir struct {
	Client string `json:"client"`
	Path   string `json:"path"`
}

type Settings struct {
	Accent string `json:"accent"`
	// NoLauncher turns the launcher off: no window, index, hotkey or Win
	// key hook. The tray and the monitor are always on.
	NoLauncher bool `json:"noLauncher,omitempty"`
	// NoWinKey keeps the Start menu on a lone Win press.
	NoWinKey bool `json:"noWinKey,omitempty"`
	// LoginSeen: the first run of the installed app has turned on opening
	// at login, which the user may since have turned off.
	LoginSeen bool `json:"loginSeen,omitempty"`
	// Font is the text font's family; "" is the default.
	Font string `json:"font,omitempty"`
	// MonoFont is the monospace font's family; "" is the default.
	MonoFont string `json:"monoFont,omitempty"`
	// NetBits shows network speeds in bits per second.
	NetBits bool `json:"netBits,omitempty"`
	// Hotkey opens the launcher, as an accelerator such as "Alt+Space".
	Hotkey string `json:"hotkey,omitempty"`
	// NoHotkey turns the launcher's shortcut off; the Win key stays on then.
	NoHotkey bool `json:"noHotkey,omitempty"`
	// Theme is "light", "dark", or "" to follow the system.
	Theme string `json:"theme,omitempty"`

	// Usage / Agent data preferences.
	// AgentDirs maps agent spec id -> overridden directory path (empty = default).
	AgentDirs map[string]string `json:"agentDirs,omitempty"`
	// ExtraDirs lists extra client:path roots applied through TOKSCALE_EXTRA_DIRS.
	ExtraDirs []ExtraDir `json:"extraDirs,omitempty"`
	// ClaudeConfigDirs lists extra CLAUDE_CONFIG_DIR accounts.
	ClaudeConfigDirs []string `json:"claudeConfigDirs,omitempty"`
	// QuotaUsed renders quota bars as used % instead of remaining %.
	QuotaUsed bool `json:"quotaUsed,omitempty"`
	// PaceMode is "historical" (default), "linear", or "off".
	PaceMode string `json:"paceMode,omitempty"`
	// AntigravityRemote allows the Antigravity quota's OAuth routes (Google's
	// internal Code Assist API). The agy CLI route needs no switch.
	AntigravityRemote bool `json:"antigravityRemote,omitempty"`
	// AntigravityIDE asks the running Antigravity IDE's local RPC before agy.
	AntigravityIDE bool `json:"antigravityIDE,omitempty"`
	// CursorQuota shows Cursor plan usage read from the Cursor app's login.
	CursorQuota bool `json:"cursorQuota,omitempty"`
	// Devices reads the usage of other devices paired with this PC.
	Devices bool `json:"devices,omitempty"`
	// Share lets paired devices read this PC's usage.
	Share bool `json:"share,omitempty"`
	// DashRange remembers the last selected period in usage analytics (0=today, 1=7d, 2=30d).
	DashRange int `json:"dashRange,omitempty"`
}

// DefaultHotkey opens the launcher unless the user chose another.
const DefaultHotkey = "Alt+Space"

// Dir is the folder of Wren's files.
func Dir() string {
	d, err := os.UserConfigDir()
	if err != nil {
		d = "."
	}
	return filepath.Join(d, "Wren")
}

func path() string {
	return filepath.Join(Dir(), "settings.json")
}

// Migrate copies user data (settings.json, usage.json, memory.json) from the
// legacy wingo config folder to Wren when the target files do not exist yet.
func Migrate() {
	base, err := os.UserConfigDir()
	if err != nil {
		return
	}
	oldDir := filepath.Join(base, "wingo")
	entries, err := os.ReadDir(oldDir)
	if err != nil {
		return
	}
	newDir := filepath.Join(base, "Wren")
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		dst := filepath.Join(newDir, e.Name())
		if _, err := os.Stat(dst); err == nil {
			continue
		}
		data, err := os.ReadFile(filepath.Join(oldDir, e.Name()))
		if err != nil {
			continue
		}
		if err := os.MkdirAll(newDir, 0o755); err != nil {
			return
		}
		tmp := dst + ".tmp"
		if err := os.WriteFile(tmp, data, 0o644); err == nil {
			_ = os.Rename(tmp, dst)
		} else {
			_ = os.Remove(tmp)
		}
	}
}

// Load returns the saved settings, or defaults.
func Load() Settings {
	s := Settings{Accent: "ice"}
	if b, err := os.ReadFile(path()); err == nil {
		_ = json.Unmarshal(b, &s)
	}
	if s.Hotkey == "" {
		s.Hotkey = DefaultHotkey
	}
	if s.PaceMode == "" {
		s.PaceMode = "historical"
	}
	if s.DashRange < 0 || s.DashRange > 2 {
		s.DashRange = 0
	}
	return s
}

func (s Settings) Save() error {
	p := path()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(s, "", "  ")
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}
