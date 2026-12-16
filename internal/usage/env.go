package usage

import (
	"log"
	"os"
	"path/filepath"
	"strings"
)

// AgentDirSpec describes one agent's configurable home/data directory env var.
type AgentDirSpec struct {
	ID          string // stable key saved in settings
	Label       string // display label
	EnvVar      string // env var read by tokscale-core
	DefaultRel  string // relative to user home
	ReadOnly    bool   // shown for visibility, cannot be redirected via env var
	Description string
}

// AgentDirSpecs lists the coding agent directories configurable in Settings -> Agent data.
var AgentDirSpecs = []AgentDirSpec{
	{ID: "claude", Label: "Claude Code", EnvVar: "", DefaultRel: `.claude`, ReadOnly: true, Description: "預設主帳號目錄（額外帳號請在下方新增）"},
	{ID: "codex", Label: "Codex", EnvVar: "CODEX_HOME", DefaultRel: `.codex`, Description: "CODEX_HOME"},
	{ID: "gemini", Label: "Gemini / Antigravity CLI", EnvVar: "GEMINI_CLI_HOME", DefaultRel: `.gemini`, Description: "GEMINI_CLI_HOME"},
	{ID: "opencode", Label: "OpenCode (XDG)", EnvVar: "XDG_DATA_HOME", DefaultRel: `.local\share`, Description: "XDG_DATA_HOME"},
	{ID: "kimi", Label: "Kimi", EnvVar: "KIMI_CODE_HOME", DefaultRel: `.kimi`, Description: "KIMI_CODE_HOME"},
	{ID: "grok", Label: "Grok", EnvVar: "GROK_HOME", DefaultRel: `.grok`, Description: "GROK_HOME"},
	{ID: "hermes", Label: "Hermes", EnvVar: "HERMES_HOME", DefaultRel: `.hermes`, Description: "HERMES_HOME"},
	{ID: "codebuff", Label: "Codebuff", EnvVar: "CODEBUFF_DATA_DIR", DefaultRel: `.config\manicode`, Description: "CODEBUFF_DATA_DIR"},
}

// ExtraDirClients lists common client IDs offered when adding TOKSCALE_EXTRA_DIRS entries.
var ExtraDirClients = []string{
	"claude", "codex", "opencode", "gemini", "antigravity-cli", "cursor", "copilot", "grok", "kimi", "pi",
}

// ExtraDir is one client:path entry for TOKSCALE_EXTRA_DIRS.
type ExtraDir struct {
	Client string `json:"client"`
	Path   string `json:"path"`
}

// DataConfig holds user-configured agent paths applied to the Syrtis engine.
type DataConfig struct {
	AgentDirs         map[string]string `json:"agentDirs,omitempty"`         // spec.ID -> override path
	ExtraDirs         []ExtraDir        `json:"extraDirs,omitempty"`         // -> TOKSCALE_EXTRA_DIRS
	ClaudeConfigDir   []string          `json:"claudeConfigDirs,omitempty"`  // -> tb_set_claude_config_dirs + extra scan paths
	AntigravityRemote bool              `json:"antigravityRemote,omitempty"` // Tier 2: OAuth routes
	AntigravityIDE    bool              `json:"antigravityIDE,omitempty"`    // Tier 1: running IDE RPC
	CursorQuota       bool              `json:"cursorQuota,omitempty"`       // Cursor quota provider
	Devices           bool              `json:"devices,omitempty"`           // read paired devices' usage
	Share             bool              `json:"share,omitempty"`             // let them read this PC's
	Dir               string            `json:"-"`                           // where Wren keeps its files
}

// DefaultAgentDir returns the detected default path for spec.
func DefaultAgentDir(spec AgentDirSpec) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return spec.DefaultRel
	}
	return filepath.Join(home, spec.DefaultRel)
}

// EffectiveAgentDir returns the active directory for spec given cfg and the
// existing process environment (ignoring wingo overrides only if not in cfg).
func EffectiveAgentDir(spec AgentDirSpec, cfg DataConfig) (path string, overridden bool) {
	if !spec.ReadOnly && cfg.AgentDirs != nil {
		if v := strings.TrimSpace(cfg.AgentDirs[spec.ID]); v != "" {
			return v, true
		}
	}
	if spec.EnvVar != "" {
		if v := strings.TrimSpace(os.Getenv(spec.EnvVar)); v != "" {
			return v, false
		}
	}
	return DefaultAgentDir(spec), false
}

// DirExists reports whether path exists as a directory (never touching UNC WSL paths if empty).
func DirExists(path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

// initialEnv snapshots the host process's original env vars before wingo modifies them,
// so clearing an override restores the user's original environment variable.
var initialEnv = func() map[string]string {
	m := map[string]string{}
	for _, s := range AgentDirSpecs {
		if s.EnvVar != "" {
			if v, ok := os.LookupEnv(s.EnvVar); ok {
				m[s.EnvVar] = v
			}
		}
	}
	if v, ok := os.LookupEnv("TOKSCALE_EXTRA_DIRS"); ok {
		m["TOKSCALE_EXTRA_DIRS"] = v
	}
	return m
}()

// ApplyEnv sets the engine's process environment variables from cfg.
// Call before the first engine call, and before PushRoots on any config change.
func ApplyEnv(cfg DataConfig) {
	for _, spec := range AgentDirSpecs {
		if spec.ReadOnly || spec.EnvVar == "" {
			continue
		}
		override := ""
		if cfg.AgentDirs != nil {
			override = strings.TrimSpace(cfg.AgentDirs[spec.ID])
		}
		if override != "" {
			_ = os.Setenv(spec.EnvVar, override)
		} else if orig, ok := initialEnv[spec.EnvVar]; ok {
			_ = os.Setenv(spec.EnvVar, orig)
		} else {
			_ = os.Unsetenv(spec.EnvVar)
		}
	}
	var extraParts []string
	if orig := strings.TrimSpace(initialEnv["TOKSCALE_EXTRA_DIRS"]); orig != "" {
		extraParts = append(extraParts, orig)
	}
	for _, ed := range cfg.ExtraDirs {
		c := strings.TrimSpace(ed.Client)
		p := strings.TrimSpace(ed.Path)
		if c != "" && p != "" {
			extraParts = append(extraParts, c+":"+p)
		}
	}
	if len(extraParts) > 0 {
		_ = os.Setenv("TOKSCALE_EXTRA_DIRS", strings.Join(extraParts, ","))
	} else {
		_ = os.Unsetenv("TOKSCALE_EXTRA_DIRS")
	}
}

// PushRoots pushes extra Claude config directories and their scan roots into
// tb_core_ffi.dll, forcing the DLL to re-capture its LocalSourceContext from
// the updated process environment and clear scan caches.
func PushRoots(cfg DataConfig) error {
	if !Available() {
		return ErrUnavailable
	}
	if err := SetAntigravityRemoteFallback(cfg.AntigravityRemote); err != nil {
		log.Printf("usage: antigravity oauth switch: %v", err)
	}
	if err := SetAntigravityLocalIDE(cfg.AntigravityIDE); err != nil {
		log.Printf("usage: antigravity ide switch: %v", err)
	}
	if err := SetCursorQuota(cfg.CursorQuota); err != nil {
		log.Printf("usage: cursor quota switch: %v", err)
	}
	dirs := make([]string, 0, len(cfg.ClaudeConfigDir))
	for _, d := range cfg.ClaudeConfigDir {
		if d = strings.TrimSpace(d); d != "" {
			dirs = append(dirs, d)
		}
	}
	res, err := SetClaudeConfigDirs(dirs)
	if err != nil {
		return err
	}
	rejected := map[int]bool{}
	for _, r := range res.Rejected {
		rejected[r.Index] = true
	}
	var claudeRoots []string
	for i, d := range dirs {
		if rejected[i] {
			continue
		}
		base := strings.TrimRight(d, `\/`)
		claudeRoots = append(claudeRoots, base+`\projects`, base+`\transcripts`)
	}
	scanMap := map[string][]string{}
	if len(claudeRoots) > 0 {
		scanMap["claude"] = claudeRoots
	}
	_, err = SetExtraScanPaths(scanMap)
	return err
}

// ClaudeDirReasonText returns a human-readable Traditional Chinese message for
// tb_validate_claude_config_dir rejection codes.
func ClaudeDirReasonText(code string) string {
	switch code {
	case "":
		return ""
	case "empty":
		return "請輸入資料夾路徑"
	case "unsupportedPath":
		return "請使用本機磁碟機的絕對路徑（例如 C:\\Users\\...）"
	case "rootDirectory":
		return "不能選擇磁碟根目錄"
	case "invalidComponent":
		return "路徑包含無效字元或相對元件"
	case "homeDirectory":
		return "不能選擇使用者家目錄本身"
	case "defaultConfigDir":
		return "這是預設主帳號的 .claude 目錄，已自動掃描"
	case "duplicate":
		return "這個目錄已經加入過了"
	case "overlappingRoot":
		return "與已加入的目錄範圍重疊"
	case "limitExceeded":
		return "已達額外帳號數量上限"
	default:
		return "無效目錄（" + code + "）"
	}
}
