package usage

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32     = windows.NewLazySystemDLL("kernel32.dll")
	procLstrlenA = kernel32.NewProc("lstrlenA")
	procCopyMem  = kernel32.NewProc("RtlMoveMemory")

	dllOnce sync.Once
	dll     *windows.LazyDLL
	dllErr  error
	dllPath string

	procFree                     *windows.LazyProc
	procProbe                    *windows.LazyProc
	procTokensPerMin             *windows.LazyProc
	procUsageTrace               *windows.LazyProc
	procGraph                    *windows.LazyProc
	procRefreshGraph             *windows.LazyProc
	procModelReport              *windows.LazyProc
	procAgentsReport             *windows.LazyProc
	procHourlyReport             *windows.LazyProc
	procAgentUsage               *windows.LazyProc
	procQuotaHistory             *windows.LazyProc
	procWindowUsage              *windows.LazyProc
	procSetClaudeConfigDirs      *windows.LazyProc
	procValidateClaudeConfigDir  *windows.LazyProc
	procSetExtraScanPaths        *windows.LazyProc
	procSetKeychainConsent       *windows.LazyProc
	procSetAntigravityRemoteFall *windows.LazyProc
	procSetAntigravityLocalIDE   *windows.LazyProc
	procSetCursorQuota           *windows.LazyProc
)

// ErrUnavailable means tb_core_ffi.dll could not be located or loaded.
var ErrUnavailable = errors.New("tb_core_ffi.dll 無法載入")

func findDLL() string {
	if env := strings.TrimSpace(os.Getenv("WINGO_TB_CORE_DLL")); env != "" {
		if _, err := os.Stat(env); err == nil {
			return env
		}
	}
	var candidates []string
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(dir, "tb_core_ffi.dll"),
			filepath.Join(dir, "resources", "windows", "tb_core_ffi.dll"),
		)
	}
	if wd, err := os.Getwd(); err == nil {
		// Walk up a few parents so `go test ./internal/usage` finds the repo's staged DLL.
		cur := wd
		for range 5 {
			candidates = append(candidates,
				filepath.Join(cur, "tb_core_ffi.dll"),
				filepath.Join(cur, "resources", "windows", "tb_core_ffi.dll"),
				filepath.Join(cur, "third_party", "syrtis", "target", "release", "tb_core_ffi.dll"),
			)
			parent := filepath.Dir(cur)
			if parent == cur {
				break
			}
			cur = parent
		}
	}
	candidates = append(candidates, `R:\cargo-target-wingo\release\tb_core_ffi.dll`)
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return "tb_core_ffi.dll"
}

func initDLL() error {
	dllOnce.Do(func() {
		dllPath = findDLL()
		dll = windows.NewLazyDLL(dllPath)
		if err := dll.Load(); err != nil {
			dllErr = fmt.Errorf("%w (%s): %v", ErrUnavailable, dllPath, err)
			return
		}
		procFree = dll.NewProc("tb_free")
		procProbe = dll.NewProc("tb_probe")
		procTokensPerMin = dll.NewProc("tb_tokens_per_min")
		procUsageTrace = dll.NewProc("tb_usage_trace")
		procGraph = dll.NewProc("tb_graph")
		procRefreshGraph = dll.NewProc("tb_refresh_graph")
		procModelReport = dll.NewProc("tb_model_report")
		procAgentsReport = dll.NewProc("tb_agents_report")
		procHourlyReport = dll.NewProc("tb_hourly_report")
		procAgentUsage = dll.NewProc("tb_agent_usage")
		procQuotaHistory = dll.NewProc("tb_quota_history")
		procWindowUsage = dll.NewProc("tb_window_usage")
		procSetClaudeConfigDirs = dll.NewProc("tb_set_claude_config_dirs")
		procValidateClaudeConfigDir = dll.NewProc("tb_validate_claude_config_dir")
		procSetExtraScanPaths = dll.NewProc("tb_set_extra_scan_paths")
		procSetKeychainConsent = dll.NewProc("tb_set_keychain_consent")
		procSetAntigravityRemoteFall = dll.NewProc("tb_set_antigravity_remote_fallback")
		procSetAntigravityLocalIDE = dll.NewProc("tb_set_antigravity_local_ide_rpc")
		procSetCursorQuota = dll.NewProc("tb_set_cursor_quota")
	})
	return dllErr
}

// Available reports whether tb_core_ffi.dll is loaded and ready.
func Available() bool { return initDLL() == nil }

// DLLPath returns the resolved path of tb_core_ffi.dll.
func DLLPath() string {
	_ = initDLL()
	return dllPath
}

func cstr(s string) ([]byte, uintptr) {
	if s == "" {
		return nil, 0
	}
	b := make([]byte, len(s)+1)
	copy(b, s)
	return b, uintptr(unsafe.Pointer(&b[0]))
}

func cstrNonNull(s string) ([]byte, uintptr) {
	b := make([]byte, len(s)+1)
	copy(b, s)
	return b, uintptr(unsafe.Pointer(&b[0]))
}

func takeCString(ptr uintptr) []byte {
	if ptr == 0 {
		return nil
	}
	defer procFree.Call(ptr)
	n, _, _ := procLstrlenA.Call(ptr)
	if n == 0 {
		return nil
	}
	buf := make([]byte, n)
	procCopyMem.Call(uintptr(unsafe.Pointer(&buf[0])), ptr, n)
	return buf
}

type envelope struct {
	OK   bool            `json:"ok"`
	Data json.RawMessage `json:"data"`
	Err  string          `json:"err"`
}

func decodeEnvelope[T any](raw []byte) (T, error) {
	var zero T
	if len(raw) == 0 {
		return zero, errors.New("empty response from tb_core_ffi")
	}
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return zero, fmt.Errorf("decode envelope: %w", err)
	}
	if !env.OK {
		if env.Err == "" {
			return zero, errors.New("tb_core_ffi error")
		}
		return zero, errors.New(env.Err)
	}
	if len(env.Data) == 0 || string(env.Data) == "null" {
		return zero, nil
	}
	var out T
	if err := json.Unmarshal(env.Data, &out); err != nil {
		return zero, fmt.Errorf("decode payload: %w", err)
	}
	return out, nil
}

// Probe calls tb_probe.
func Probe() (ProbeResult, error) {
	if err := initDLL(); err != nil {
		return ProbeResult{}, err
	}
	r, _, _ := procProbe.Call()
	raw := takeCString(r)
	var out ProbeResult
	if err := json.Unmarshal(raw, &out); err != nil {
		return ProbeResult{}, fmt.Errorf("decode probe: %w", err)
	}
	if !out.OK && out.Err != "" {
		return out, errors.New(out.Err)
	}
	return out, nil
}

// TokensPerMin returns the 10-minute trailing token rate.
func TokensPerMin() (float64, error) {
	if err := initDLL(); err != nil {
		return 0, err
	}
	r, _, _ := procTokensPerMin.Call()
	p, err := decodeEnvelope[TokensPerMinPayload](takeCString(r))
	return p.TokensPerMin, err
}

// UsageTrace returns live trace buckets over the trailing windowSecs.
func UsageTrace(windowSecs int64) ([]TraceBucket, error) {
	if err := initDLL(); err != nil {
		return nil, err
	}
	r, _, _ := procUsageTrace.Call(uintptr(windowSecs))
	return decodeEnvelope[[]TraceBucket](takeCString(r))
}

// Graph returns the contribution graph for year ("" for all time).
// When refresh is true, calls tb_refresh_graph to bypass the 30s cache.
func Graph(year string, refresh bool) (*UsagePayload, error) {
	if err := initDLL(); err != nil {
		return nil, err
	}
	yb, yp := cstr(year)
	proc := procGraph
	if refresh {
		proc = procRefreshGraph
	}
	r, _, _ := proc.Call(yp)
	runtime.KeepAlive(yb)
	p, err := decodeEnvelope[UsagePayload](takeCString(r))
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// ModelReportFetch returns the per-model report for year ("" for all time).
func ModelReportFetch(year string) (*ModelReport, error) {
	if err := initDLL(); err != nil {
		return nil, err
	}
	yb, yp := cstr(year)
	r, _, _ := procModelReport.Call(yp)
	runtime.KeepAlive(yb)
	p, err := decodeEnvelope[ModelReport](takeCString(r))
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// AgentsReportFetch returns sub-agents by cost for year and optional client filter.
func AgentsReportFetch(year string, clients []string) (*AgentsReport, error) {
	if err := initDLL(); err != nil {
		return nil, err
	}
	yb, yp := cstr(year)
	cb, cp := cstr(strings.Join(clients, ","))
	r, _, _ := procAgentsReport.Call(yp, cp)
	runtime.KeepAlive(yb)
	runtime.KeepAlive(cb)
	p, err := decodeEnvelope[AgentsReport](takeCString(r))
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// HourlyReportFetch returns per-hour buckets for year and optional client filter.
func HourlyReportFetch(year string, clients []string) (*HourlyReport, error) {
	if err := initDLL(); err != nil {
		return nil, err
	}
	yb, yp := cstr(year)
	cb, cp := cstr(strings.Join(clients, ","))
	r, _, _ := procHourlyReport.Call(yp, cp)
	runtime.KeepAlive(yb)
	runtime.KeepAlive(cb)
	p, err := decodeEnvelope[HourlyReport](takeCString(r))
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// AgentUsageFetch fetches OAuth quota cards (network-bound; call off UI thread).
func AgentUsageFetch() (*AgentUsagePayload, error) {
	if err := initDLL(); err != nil {
		return nil, err
	}
	r, _, _ := procAgentUsage.Call()
	p, err := decodeEnvelope[AgentUsagePayload](takeCString(r))
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// QuotaHistoryFetch returns persisted quota pace history series.
func QuotaHistoryFetch() ([]QuotaHistorySeries, error) {
	if err := initDLL(); err != nil {
		return nil, err
	}
	r, _, _ := procQuotaHistory.Call()
	return decodeEnvelope[[]QuotaHistorySeries](takeCString(r))
}

// WindowUsageFetch returns raw messages in [fromMs, untilMs) for the primary
// Claude account (accountKey == "") or a registered extra Claude config dir.
func WindowUsageFetch(accountKey string, fromMs, untilMs int64) (*WindowUsage, error) {
	if err := initDLL(); err != nil {
		return nil, err
	}
	ab, ap := cstr(accountKey)
	r, _, _ := procWindowUsage.Call(ap, uintptr(fromMs), uintptr(untilMs))
	runtime.KeepAlive(ab)
	p, err := decodeEnvelope[WindowUsage](takeCString(r))
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// SetClaudeConfigDirs replaces the extra CLAUDE_CONFIG_DIR registry.
func SetClaudeConfigDirs(dirs []string) (RootsResult, error) {
	if err := initDLL(); err != nil {
		return RootsResult{}, err
	}
	if dirs == nil {
		dirs = []string{}
	}
	raw, err := json.Marshal(dirs)
	if err != nil {
		return RootsResult{}, err
	}
	jb, jp := cstrNonNull(string(raw))
	r, _, _ := procSetClaudeConfigDirs.Call(jp)
	runtime.KeepAlive(jb)
	return decodeEnvelope[RootsResult](takeCString(r))
}

// ValidateClaudeConfigDir checks a candidate extra Claude config directory before saving.
// Returns "" when accepted, or a fixed rejection reason code.
func ValidateClaudeConfigDir(candidate string, existing []string) (string, error) {
	if err := initDLL(); err != nil {
		return "", err
	}
	if existing == nil {
		existing = []string{}
	}
	payload := struct {
		Candidate string   `json:"candidate"`
		Existing  []string `json:"existing"`
	}{Candidate: candidate, Existing: existing}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	jb, jp := cstrNonNull(string(raw))
	r, _, _ := procValidateClaudeConfigDir.Call(jp)
	runtime.KeepAlive(jb)
	res, err := decodeEnvelope[ClaudeConfigDirCheck](takeCString(r))
	if err != nil {
		return "", err
	}
	if res.Reason == nil {
		return "", nil
	}
	return *res.Reason, nil
}

// SetExtraScanPaths replaces the extra scan-root registry ({"claude":[...]}).
// Also re-captures the process source context from current environment variables
// and clears internal scan caches.
func SetExtraScanPaths(paths map[string][]string) (RootsResult, error) {
	if err := initDLL(); err != nil {
		return RootsResult{}, err
	}
	if paths == nil {
		paths = map[string][]string{}
	}
	raw, err := json.Marshal(paths)
	if err != nil {
		return RootsResult{}, err
	}
	jb, jp := cstrNonNull(string(raw))
	r, _, _ := procSetExtraScanPaths.Call(jp)
	runtime.KeepAlive(jb)
	return decodeEnvelope[RootsResult](takeCString(r))
}

// SetKeychainConsent updates credential read grants (e.g. {"grok-bot": true}).
func SetKeychainConsent(grants map[string]bool) error {
	if err := initDLL(); err != nil {
		return err
	}
	if grants == nil {
		grants = map[string]bool{}
	}
	raw, err := json.Marshal(grants)
	if err != nil {
		return err
	}
	jb, jp := cstrNonNull(string(raw))
	r, _, _ := procSetKeychainConsent.Call(jp)
	runtime.KeepAlive(jb)
	_, err = decodeEnvelope[json.RawMessage](takeCString(r))
	return err
}

// SetAntigravityRemoteFallback allows or forbids the primary Antigravity
// card's OAuth routes (Tier 2): oauth_creds.json, token refresh and Google's
// Code Assist endpoints. The agy CLI route (Tier 0) is never gated.
func SetAntigravityRemoteFallback(allowed bool) error {
	return setFlag(procSetAntigravityRemoteFall, "allowed", allowed)
}

// SetAntigravityLocalIDE allows or forbids the primary Antigravity card's
// local IDE route (Tier 1): the running IDE's loopback language-server RPC,
// tried before agy while on.
func SetAntigravityLocalIDE(allowed bool) error {
	return setFlag(procSetAntigravityLocalIDE, "allowed", allowed)
}

// SetCursorQuota turns the Cursor quota provider on or off. The engine keeps
// it in memory only, off at every launch.
func SetCursorQuota(enabled bool) error {
	return setFlag(procSetCursorQuota, "enabled", enabled)
}

// setFlag calls a one-bool setter export with {"<field>":bool}.
func setFlag(proc *windows.LazyProc, field string, on bool) error {
	if err := initDLL(); err != nil {
		return err
	}
	raw, err := json.Marshal(map[string]bool{field: on})
	if err != nil {
		return err
	}
	jb, jp := cstrNonNull(string(raw))
	r, _, _ := proc.Call(jp)
	runtime.KeepAlive(jb)
	_, err = decodeEnvelope[json.RawMessage](takeCString(r))
	return err
}
