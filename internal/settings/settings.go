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
}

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
