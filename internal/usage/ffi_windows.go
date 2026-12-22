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

	procFree                    *windows.LazyProc
	procProbe                   *windows.LazyProc
	procWindowUsage             *windows.LazyProc
	procSetClaudeConfigDirs     *windows.LazyProc
	procValidateClaudeConfigDir *windows.LazyProc
	procSetExtraScanPaths       *windows.LazyProc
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
		procWindowUsage = dll.NewProc("tb_window_usage")
		procSetClaudeConfigDirs = dll.NewProc("tb_set_claude_config_dirs")
		procValidateClaudeConfigDir = dll.NewProc("tb_validate_claude_config_dir")
		procSetExtraScanPaths = dll.NewProc("tb_set_extra_scan_paths")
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
