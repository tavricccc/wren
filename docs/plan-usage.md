# Plan: agent usage (Syrtis core)

Goal: token usage, cost and subscription quota for every coding agent, inside the
existing popup. The parsing core comes from
[Syrtis-Windows](https://github.com/Nanako0129/Syrtis-Windows) (MIT, which vendors
`tokscale-core`, also MIT); every pixel of UI is our own Go/mygo code.

Reference: the original's screenshots (Overview, Quota, Models, Daily, Hourly,
Agents) at `Nanako0129/syrtis/docs/screenshots/`. Its flyout is ~400pt wide, the
same as our popup, so its layout carries over without shrinking.

## 1. Engine

- `third_party/syrtis` — git submodule → `Nanako0129/Syrtis-Windows`, pinned to a
  commit; its own `vendor/tokscale-core` submodule is initialised recursively.
- `build.ps1` runs `cargo build --release -p tb_core_ffi` (target dir on `R:\`
  when mounted) and copies `tb_core_ffi.dll` next to `wingo.exe`; the NSIS
  installer ships it. Bumping the engine = moving the submodule pin.
- Third-party notices: Syrtis-Windows and tokscale-core MIT texts.
- No cgo: `syscall.NewLazyDLL`. Every export returns a UTF-8 JSON
  `{"ok":…,"data":…}` string released with `tb_free` (verified with a Go smoke
  test: `tb_tokens_per_min`, `tb_agents_report` work against live data).

### `internal/usage`

Thin wrapper over the exports we use, plus typed structs for their JSON:

| Export | Use |
|---|---|
| `tb_tokens_per_min` | live rate in the header |
| `tb_graph` / `tb_refresh_graph` | daily stacked bars (by model / by agent) |
| `tb_model_report` | Models lens |
| `tb_agents_report` | sub-agents by cost |
| `tb_hourly_report` | Hourly lens |
| `tb_agent_usage` | OAuth quota cards (claude, codex, antigravity, copilot, grok) |
| `tb_quota_history`, `tb_window_usage` | Quota lens: daily by subscription, past windows |
| `tb_set_claude_config_dirs`, `tb_validate_claude_config_dir` | extra Claude accounts |
| `tb_set_extra_scan_paths` | extra Claude scan roots |

Calls block, so they run on a background goroutine that publishes snapshots to
the UI: rate every 10 s, reports every 30 s (engine caches ≤30 s), quota every
5 min and on popup open. Only while the popup is visible, except quota.

## 2. Settings inside the popup

- Gear button right of the filter bar; clicking slides the popup to a settings
  page (same motion as tab switches), ← returns. The separate settings window
  goes away; everything it had moves here.
- New section **Agent data**:
  - one row per agent with its detected directory, editable — applied through
    the env vars the engine reads (`CODEX_HOME`, `GEMINI_CLI_HOME`,
    `KIMI_CODE_HOME`, `GROK_HOME`, `XDG_DATA_HOME` for OpenCode, …), set with
    `os.Setenv` before the first engine call (the DLL shares our process env);
  - extra directories list → `TOKSCALE_EXTRA_DIRS` (`client:path,…`);
  - extra Claude config dirs (`CLAUDE_CONFIG_DIR` accounts) → each its own quota
    card; validated with `tb_validate_claude_config_dir` before saving.
- Changing any of these re-applies and refreshes reports.

## 3. Usage UI

Top tabs become **Monitor / 用量 / Agents / Ports** (Agents keeps the running
process trees and kill actions).

用量 layout, top to bottom, following the original:

1. Header: live `tok/min`, refresh.
2. Client tabs: 全部 · Claude · Codex · Antigravity · OpenCode … (only clients
   with data; icons as in the Agents page). Scopes every lens below.
3. Lens pills: 總覽 · 配額 · 模型 · 每日 · 每小時.
4. Lenses:
   - **總覽** — summary card (tightest window: % left, reset in; today tokens ·
     cost); **Token Usage** stacked bar chart per day with Model/Agent and
     Tokens/Price toggles, totals row (total cost, tokens, best day), legend;
     **Agent limits** — per-agent quota bars (Session / Weekly / model-only),
     % left, reset countdown.
   - **配額** — daily-by-subscription bars; past windows strips.
   - **模型** — models by cost (In / Out / Cache R / Cache W), toggle to
     sub-agents by cost.
   - **每日** — one row per active day, expands to per-model lines.
   - **每小時** — 24 horizontal bars, tokens and cost.
- Cost always next to tokens; quota/subscription contexts say "API 等值".
- Styling is ours: existing glass cards, one accent, semantic colours on quota
  bars (accent → amber → red as remaining drops), model colours from a fixed
  palette.

## 4. Tray right-click menu

Replace the native menu with a custom-drawn popup: rounded 22 frosted glass,
same spring/fade motion as the popup, keyboard navigation, closes on focus loss
or Esc. Items: 監控 / 啟動器 / 設定… / 結束.

## Order

1. Engine submodule, build, `internal/usage` + smoke test.
2. Settings into the popup, including Agent data.
3. 用量 tab: 總覽 → 每日 / 每小時 / 模型 → 配額.
4. Tray menu.

## Open questions

- Top tabs vs. a sub-pill row inside Agents (plan assumes a new 用量 tab).
- Token Usage: bars only first; Heatmap / 3D later or never.
- Monthly and Stats lenses: skipped for now.
- Quota forecasts (pace, "projected empty in …"): first version or later.
