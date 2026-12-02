// Package settings keeps wingo's preferences in %APPDATA%\wingo\settings.json.
package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type Settings struct {
	Accent string `json:"accent"`
	// NoWinKey keeps the Start menu on a lone Win press.
	NoWinKey bool `json:"noWinKey,omitempty"`
	// LoginSeen: the first run of the installed app has turned on opening
	// at login, which the user may since have turned off.
	LoginSeen bool `json:"loginSeen,omitempty"`
	// Font is the text font's family; "" is the default.
	Font string `json:"font,omitempty"`
	// NetBits shows network speeds in bits per second.
	NetBits bool `json:"netBits,omitempty"`
	// Hotkey opens the launcher, as an accelerator such as "Alt+Space".
	Hotkey string `json:"hotkey,omitempty"`
	// NoHotkey turns the launcher's shortcut off; the Win key stays on then.
	NoHotkey bool `json:"noHotkey,omitempty"`
	// Theme is "light", "dark", or "" to follow the system.
	Theme string `json:"theme,omitempty"`
}

// DefaultHotkey opens the launcher unless the user chose another.
const DefaultHotkey = "Alt+Space"

func path() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "wingo", "settings.json")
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
