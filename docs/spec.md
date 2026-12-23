# Wren spec

Windows 11 (22H2+) only. Go + [mygo](https://mygo.run) native UI (Direct3D, no webview).
License: GPL-3.0. The launcher's search memory and the spring animation are ported from
[Pane](https://github.com/LBEILC/Pane) (GPL-3.0); its pinyin table comes from there too.

## 1. Launcher

- Frosted-glass search window (mygo `Vibrancy`), layout: query row, action row, results, key-hint footer.
- Only native hook kept: Win key / Start button opens the launcher instead of the Start menu.
- Sources
  - Start menu shortcuts (user + common), UWP/packaged apps, `.exe` remembered after first launch.
  - Everything (voidtools) for files.
  - System items: `.cpl`, `.msc`, `ms-settings:` pages, power commands, and every Control Panel page
    and task Windows lists (檢視進階系統設定), also found by the keywords Windows gives them.
- Matching (no pinyin)
  - Display name, and the shortcut's on-disk (usually English) name when `desktop.ini` localizes it.
  - Executable name (`notepad`, `taskmgr`).
  - Aliases in several languages (控制台 → `control`; 關機 → `shutdown`).
  - Zhuyin: Bopomofo symbols *or* the standard (大千) key layout typed with IME off; tones optional;
    full syllables, initials, partial syllables and mixes all match; every reading of polyphones indexed.
- Process search shares the monitor: `kill node`, `:3000`, `claude` list matching processes.

## 2. Monitor

Tray icon; click opens a wide bento popup anchored above the tray (design: `docs/design/popup.html`).

| Card | Content |
|---|---|
| CPU | ring %, temp, clock; processes by CPU high→low |
| RAM | ring %, used/total chip; processes by working set |
| GPU | ring %, temp, VRAM chip; processes by GPU engine usage |
| Network | ↓/↑ totals; processes by bytes/s (needs service) |
| Disk | read/write totals; processes by I/O |
| Drives | per-volume usage |
| Agents (tall) | process trees grouped by agent root (agy, opencode, claude, codex, pi, orca, t3) + orphans; ports, uptime, kill-group |
| Filter bar | filters every card by name / command / port |

- All lists scroll. Clicking a row opens details in the Agents column (glass, same as cards):
  full command line, cwd, start time + uptime, listening ports, launch chain (each node clickable),
  CPU/RAM/Disk/Net, children; actions: open folder, copy command, kill, kill tree.
- Every kill is two-click confirm.

## 3. Architecture

```
Wren.exe   (user)    UI, launcher, tray, unprivileged collectors
   ⇅ named pipe
wren-svc   (SYSTEM)  PawnIO temps, ETW per-process net/disk, elevated process info
```

Without the service those fields are hidden, never faked.

- Temps: PawnIO modules — CPU (Intel MSR, AMD Zen SMN) in Go; GPU via NVML / ADLX. No motherboard/fans.
- Process info: Toolhelp snapshot (parent PID) + create time to guard PID reuse;
  `NtQueryInformationProcess` for command line / PEB cwd; `GetExtendedTcpTable` for ports.

## Open

- Elevation strategy for the Win-key hook over elevated windows (optional run-as-admin).
